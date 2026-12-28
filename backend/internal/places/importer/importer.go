// Package importer reads a file of place records (one JSON object per line), validates every
// record with places.Validate and writes the accepted ones with db.UpsertPlace, in batches.
//
// Privacy rule of the whole package: nothing it returns, prints or counts holds a value of a
// record (name, coordinates, ids, the failing row). Reports carry counts, reason names, taxonomy
// labels (vocabulary, not data), line numbers, SQLSTATE codes and constraint names, nothing else.
package importer

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/d4vops444/outsy/backend/internal/db"
	"github.com/d4vops444/outsy/backend/internal/places"
)

// Defaults of Options. The batch size is the one the issue asks for.
const (
	DefaultBatchSize    = 500
	DefaultMaxLineBytes = 16 << 10  // a record is about 1 to 6 KiB; this is generous
	DefaultMaxFileBytes = 256 << 20 // 256 MiB
	DefaultMaxRecords   = 500_000
	DefaultBatchTimeout = 30 * time.Second
	DefaultMaxDBErrors  = 100

	maxSampleLines = 3   // line numbers kept per reason, to find the lines in the file
	maxLabelCounts = 200 // distinct labels counted per label map, so a hostile file cannot grow it
	overflowLabel  = "_other_labels"
	devNamePrefix  = "[dev] " // the rows of db/seeds/dev_places.sql
)

// The errors are fixed texts: never a value of the input and never the driver's message.
var (
	ErrInputTooLarge   = errors.New("input file is larger than the limit")
	ErrTooManyRecords  = errors.New("input has more records than the limit")
	ErrTooManyDBErrors = errors.New("too many records refused by the database")
	ErrRead            = errors.New("cannot read the input")
	ErrCanceled        = errors.New("interrupted")
	ErrRunTimeout      = errors.New("run timeout reached")
	ErrDatabase        = errors.New("database error") // wrapped with a safe kind (see classify)
)

// Options of Run. A zero or negative limit means its default.
type Options struct {
	DryRun       bool // validate and report, write nothing
	BatchSize    int
	MaxLineBytes int // longest line, newline included
	MaxRecords   int // non-blank lines
	MaxDBErrors  int // rows the database may refuse before the run stops
	BatchTimeout time.Duration
	Validate     places.Options // box, clock; the zero value is the default
}

func (o Options) withDefaults() Options {
	if o.BatchSize <= 0 {
		o.BatchSize = DefaultBatchSize
	}
	if o.MaxLineBytes <= 0 {
		o.MaxLineBytes = DefaultMaxLineBytes
	}
	if o.MaxRecords <= 0 {
		o.MaxRecords = DefaultMaxRecords
	}
	if o.MaxDBErrors <= 0 {
		o.MaxDBErrors = DefaultMaxDBErrors
	}
	if o.BatchTimeout <= 0 {
		o.BatchTimeout = DefaultBatchTimeout
	}
	return o
}

// Store is the database side of the importer, so the logic runs in unit tests without one.
type Store interface {
	// UpsertBatch writes the places in one round trip. On an error nothing was written.
	UpsertBatch(ctx context.Context, ps []db.UpsertPlaceParams) ([]db.UpsertPlaceResult, error)
	// Upsert writes one place; pgx.ErrNoRows means "ignored, the stored row is newer".
	Upsert(ctx context.Context, p db.UpsertPlaceParams) (db.UpsertPlaceRow, error)
}

// Report is the outcome of a run: counts only.
type Report struct {
	DryRun               bool
	Lines                int // non-blank lines read; Lines = Accepted + Rejected
	Accepted             int // passed validation
	Rejected             int
	Inserted             int
	Updated              int
	IgnoredOlder         int // the stored row is newer (pgx.ErrNoRows): normal, not an error
	DBErrors             int // refused by the database (SQLSTATE class 22 or 23), the others were written
	Reasons              map[string]int
	ReasonLines          map[string][]int // the first lines of each reason (line numbers only)
	Categories           map[string]int   // accepted records by category
	UnlistedStayLabels   map[string]int   // rejected under "lodging" but not on the allowlist, by label
	PrivateLodgingLabels map[string]int   // rejected by ADR 0008, by label
	DBErrorKinds         map[string]int   // "<SQLSTATE> <constraint>" of each refused row
}

func newReport(dry bool) Report {
	return Report{
		DryRun: dry, Reasons: map[string]int{}, ReasonLines: map[string][]int{}, Categories: map[string]int{},
		UnlistedStayLabels: map[string]int{}, PrivateLodgingLabels: map[string]int{}, DBErrorKinds: map[string]int{},
	}
}

func (r *Report) reject(reason string, line int) {
	r.Rejected++
	r.Reasons[reason]++
	if l := r.ReasonLines[reason]; len(l) < maxSampleLines {
		r.ReasonLines[reason] = append(l, line)
	}
}

// countedUnlistedStay are the labels under "lodging" that the stay decision (T1 of review 0057)
// leaves out and wants numbers for. Add a label here when the decision needs it.
var countedUnlistedStay = []string{"bed_and_breakfast", "cottage", "cabin", "lodge", "inn", "lodging"}

// rejectValidated records a places.Validate rejection. The labels are checked taxonomy
// vocabulary (Validate ran its label rules first), so counting them is safe.
func (r *Report) rejectValidated(reason places.Reason, c places.Candidate, line int) {
	r.reject(reason.String(), line)
	switch reason {
	case places.ReasonUnlistedStayLabel:
		// The validator only checks the shape of a label, so a file could put free text here: count
		// only the labels the stay decision (T1) names, and the rest as one bucket.
		l := c.PrimaryLabel
		if !slices.Contains(countedUnlistedStay, l) {
			l = overflowLabel
		}
		bump(r.UnlistedStayLabels, l)
	case places.ReasonPrivateLodging:
		for _, l := range places.PrivateLodgingLabels() {
			if c.PrimaryLabel == l || slices.Contains(c.Hierarchy, l) {
				bump(r.PrivateLodgingLabels, l)
			}
		}
	}
}

func bump(m map[string]int, key string) {
	if _, ok := m[key]; !ok && len(m) >= maxLabelCounts {
		key = overflowLabel
	}
	m[key]++
}

// Exit codes of the command.
const (
	ExitOK      = 0 // the run finished; validation rejections alone are normal and still exit 0
	ExitFailure = 1 // the run did not finish, or the setup is wrong
	ExitUsage   = 2 // bad command line
	ExitPartial = 3 // the run finished, but the database refused some rows
)

// ExitCode says how the run ended.
func (r Report) ExitCode(err error) int {
	switch {
	case err != nil:
		return ExitFailure
	case r.DBErrors > 0:
		return ExitPartial
	}
	return ExitOK
}

// Run reads r line by line and imports what passes validation. It always returns the report of
// what happened so far, also with an error. Cancel ctx to stop: the batch in flight is abandoned
// (it is one transaction, so it is written whole or not at all) and Run returns ErrCanceled.
// store may be nil when o.DryRun is set.
func Run(ctx context.Context, r io.Reader, store Store, o Options) (Report, error) {
	o = o.withDefaults()
	if store == nil && !o.DryRun {
		return newReport(o.DryRun), errors.New("importer: a store is required unless DryRun is set")
	}
	x := &runner{store: store, o: o, rep: newReport(o.DryRun)}
	err := x.read(ctx, newLineReader(r, o.MaxLineBytes))
	// A limit hit or a bad line does not lose the valid records read before it: write them. After a
	// cancel or a database failure there is nothing safe to write.
	if err == nil || errors.Is(err, ErrTooManyRecords) || errors.Is(err, ErrInputTooLarge) {
		if ferr := x.flush(ctx); ferr != nil {
			err = ferr
		}
	}
	return x.rep, err
}

type runner struct {
	store Store
	o     Options
	rep   Report
	batch []db.UpsertPlaceParams
}

func (x *runner) read(ctx context.Context, lr *lineReader) error {
	for lineNo := 1; ; lineNo++ {
		if err := ctx.Err(); err != nil {
			return ctxError(err)
		}
		line, tooLong, err := lr.next()
		switch {
		case errors.Is(err, io.EOF):
			return nil
		case errors.Is(err, ErrInputTooLarge):
			return ErrInputTooLarge
		case err != nil:
			return ErrRead
		}
		if !tooLong && len(bytes.TrimSpace(line)) == 0 {
			continue // blank lines are not records
		}
		if x.rep.Lines >= x.o.MaxRecords {
			return ErrTooManyRecords
		}
		x.rep.Lines++
		if tooLong {
			x.rep.reject(reasonLineTooLong, lineNo)
			continue
		}
		if err := x.record(ctx, line, lineNo); err != nil {
			return err
		}
	}
}

func (x *runner) record(ctx context.Context, line []byte, lineNo int) error {
	rec, reason := decodeLine(line)
	if reason != "" {
		x.rep.reject(reason, lineNo)
		return nil
	}
	c := rec.Candidate()
	p, r := places.Validate(c, x.o.Validate)
	switch {
	case r != places.ReasonNone:
		x.rep.rejectValidated(r, c, lineNo)
		return nil
	case strings.HasPrefix(p.Name, devNamePrefix):
		x.rep.reject(reasonDevName, lineNo)
		return nil
	}
	x.rep.Accepted++
	x.rep.Categories[string(p.Category)]++
	if x.o.DryRun {
		return nil
	}
	x.batch = append(x.batch, params(p))
	if len(x.batch) >= x.o.BatchSize {
		return x.flush(ctx)
	}
	return nil
}

func params(p places.Place) db.UpsertPlaceParams {
	up := db.UpsertPlaceParams{
		Name: p.Name, Lon: p.Lon, Lat: p.Lat, CategorySlug: string(p.Category),
		SourceKey: p.SourceKey, SourceRecordID: p.SourceRecordID, SourceLabel: p.SourceLabel, Sources: p.Sources,
	}
	if p.ExternalUpdatedAt != nil {
		up.ExternalUpdatedAt = pgtype.Timestamptz{Time: *p.ExternalUpdatedAt, Valid: true}
	}
	return up
}

// flush writes the pending batch. A batch is one implicit transaction: when the database refuses
// one row (a CHECK, a bad value) the whole batch is rolled back and the other rows would be lost
// with it. So on a row-level error the batch is retried one row at a time: each good row is
// written, each bad row is counted by SQLSTATE and constraint name, and nothing aborts the run.
// Any other error (connection, timeout, schema) is not about a row: the run stops.
func (x *runner) flush(ctx context.Context) error {
	batch := x.batch
	x.batch = x.batch[:0]
	if len(batch) == 0 {
		return nil
	}
	bctx, cancel := context.WithTimeout(ctx, x.o.BatchTimeout)
	res, err := x.store.UpsertBatch(bctx, batch)
	cancel()
	if err == nil {
		for _, r := range res {
			x.tally(r)
		}
		return nil
	}
	if _, rowLevel := classify(err); !rowLevel {
		return fatal(ctx, err)
	}
	for _, p := range batch {
		sctx, cancel := context.WithTimeout(ctx, x.o.BatchTimeout)
		row, err := x.store.Upsert(sctx, p)
		cancel()
		switch {
		case err == nil:
			x.tally(db.UpsertPlaceResult{UpsertPlaceRow: row})
		case errors.Is(err, pgx.ErrNoRows):
			x.rep.IgnoredOlder++
		default:
			kind, rowLevel := classify(err)
			if !rowLevel {
				return fatal(ctx, err)
			}
			x.rep.DBErrors++
			x.rep.DBErrorKinds[kind]++
			if x.rep.DBErrors > x.o.MaxDBErrors {
				return ErrTooManyDBErrors
			}
		}
	}
	return nil
}

func (x *runner) tally(r db.UpsertPlaceResult) {
	switch {
	case r.Ignored:
		x.rep.IgnoredOlder++
	case r.Inserted:
		x.rep.Inserted++
	default:
		x.rep.Updated++
	}
}

var (
	sqlstateRE = regexp.MustCompile(`^[0-9A-Z]{5}$`)
	identRE    = regexp.MustCompile(`^[a-z0-9_]{1,63}$`)
)

// classify turns a database error into a kind that is safe to print, and says whether the error
// is about one row (SQLSTATE class 22, data exception, or 23, integrity constraint violation).
// It never uses the text of the error: PgError.Message and .Detail can hold the failing row.
func classify(err error) (kind string, rowLevel bool) {
	var pg *pgconn.PgError
	switch {
	case errors.As(err, &pg):
		code := "?????"
		if sqlstateRE.MatchString(pg.Code) {
			code = pg.Code
		}
		kind = code
		if identRE.MatchString(pg.ConstraintName) {
			kind += " " + pg.ConstraintName
		}
		return kind, strings.HasPrefix(code, "22") || strings.HasPrefix(code, "23")
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout", false
	case errors.Is(err, context.Canceled):
		return "canceled", false
	}
	return "other", false
}

// fatal is the error that stops the run: the interrupt or the run timeout when ctx says so,
// otherwise a database error with its safe kind.
func fatal(ctx context.Context, err error) error {
	if cerr := ctx.Err(); cerr != nil {
		return ctxError(cerr)
	}
	kind, _ := classify(err)
	return fmt.Errorf("%w (%s)", ErrDatabase, kind)
}

func ctxError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return ErrRunTimeout
	}
	return ErrCanceled
}
