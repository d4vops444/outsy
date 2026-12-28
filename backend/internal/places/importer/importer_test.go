package importer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/d4vops444/outsy/backend/internal/db"
	"github.com/d4vops444/outsy/backend/internal/places"
)

// Every value is invented: dataset_a, rec_N, "Cafe Central". No provider or dataset name.

var testNow = time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

func testOpts() Options {
	return Options{Validate: places.Options{Now: func() time.Time { return testNow }}}
}

// rec is a valid record as a map, so a test can change one key. n makes the record unique.
func rec(n int) map[string]any {
	id := fmt.Sprintf("rec_%d", n)
	return map[string]any{
		"source_key": "dataset_a", "source_record_id": id, "name": "Cafe Central",
		"lon": -8.42, "lat": 41.55, "label": "coffee_shop",
		"hierarchy":           []string{"food_and_drink", "cafe", "coffee_shop"},
		"confidence":          0.9,
		"operating_status":    "open",
		"sources":             []map[string]string{{"dataset": "dataset_a", "id": id, "license": "CC0-1.0"}},
		"external_updated_at": "2026-11-01T10:00:00Z",
	}
}

// with returns a valid record (number n) after mut changed it.
func with(n int, mut func(map[string]any)) string {
	m := rec(n)
	if mut != nil {
		mut(m)
	}
	b, err := json.Marshal(m)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func lines(ls ...string) io.Reader { return strings.NewReader(strings.Join(ls, "\n") + "\n") }

// fakeStore records what it receives. bad says which params the "database" refuses.
type fakeStore struct {
	batches   [][]db.UpsertPlaceParams
	singles   []db.UpsertPlaceParams
	bad       func(db.UpsertPlaceParams) error // refuses the row (single) or the whole batch holding it
	batchFail error                            // an error for every batch (not about a row)
	older     func(db.UpsertPlaceParams) bool  // the stored row is newer
	onBatch   func()
}

func (f *fakeStore) UpsertBatch(_ context.Context, ps []db.UpsertPlaceParams) ([]db.UpsertPlaceResult, error) {
	f.batches = append(f.batches, append([]db.UpsertPlaceParams(nil), ps...))
	if f.onBatch != nil {
		f.onBatch()
	}
	if f.batchFail != nil {
		return nil, f.batchFail
	}
	out := make([]db.UpsertPlaceResult, len(ps))
	for i, p := range ps {
		if f.bad != nil {
			if err := f.bad(p); err != nil {
				return nil, err
			}
		}
		out[i] = db.UpsertPlaceResult{UpsertPlaceRow: db.UpsertPlaceRow{ID: int64(i + 1), Inserted: true}}
		if f.older != nil && f.older(p) {
			out[i] = db.UpsertPlaceResult{Ignored: true}
		}
	}
	return out, nil
}

func (f *fakeStore) Upsert(_ context.Context, p db.UpsertPlaceParams) (db.UpsertPlaceRow, error) {
	f.singles = append(f.singles, p)
	if f.bad != nil {
		if err := f.bad(p); err != nil {
			return db.UpsertPlaceRow{}, err
		}
	}
	if f.older != nil && f.older(p) {
		return db.UpsertPlaceRow{}, pgx.ErrNoRows
	}
	return db.UpsertPlaceRow{ID: 1, Inserted: true}, nil
}

// pgErr is a refusal as Postgres sends it: the message and the detail hold the row.
func pgErr(code, constraint string) error {
	return &pgconn.PgError{Code: code, ConstraintName: constraint,
		Message: "new row violates check constraint", Detail: "Failing row contains (zz-sentinel-name, -8.123456789)"}
}

func TestDecodeLine(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		line string
		want string // reason; "" means decoded
	}{
		{"valid", with(1, nil), ""},
		{"a phone is not in the schema", with(1, func(m map[string]any) { m["phone"] = "+000" }), reasonUnknownField},
		{"an address is not in the schema", with(1, func(m map[string]any) { m["address"] = "x" }), reasonUnknownField},
		{"a website is not in the schema", with(1, func(m map[string]any) { m["website"] = "https://example.com" }), reasonUnknownField},
		{"an email is not in the schema", with(1, func(m map[string]any) { m["email"] = "a@b.c" }), reasonUnknownField},
		{"an unknown key inside sources", with(1, func(m map[string]any) {
			m["sources"] = []map[string]string{{"dataset": "dataset_a", "id": "rec_1", "license": "CC0-1.0", "phone": "x"}}
		}), reasonUnknownField},
		{"a raw record under an unknown key", with(1, func(m map[string]any) { m["raw"] = map[string]any{"phones": []string{"x"}} }), reasonUnknownField},
		{"not JSON", `not json`, reasonMalformed},
		{"truncated", `{"name":"x"`, reasonMalformed},
		{"an array", `[1,2]`, reasonMalformed},
		{"a number", `7`, reasonMalformed},
		{"two objects on one line", with(1, nil) + with(2, nil), reasonMalformed},
		{"trailing text", with(1, nil) + " x", reasonMalformed},
		{"a string where a number goes", with(1, func(m map[string]any) { m["lon"] = "-8.4" }), reasonMalformed},
		{"a bad date", with(1, func(m map[string]any) { m["external_updated_at"] = "yesterday" }), reasonMalformed},
		{"a number out of range", `{"lon":1e999}`, reasonMalformed},
		{"an empty object decodes (Validate rejects it)", `{}`, ""},
		{"JSON null decodes (Validate rejects it)", `null`, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, got := decodeLine([]byte(tc.line)); got != tc.want {
				t.Errorf("reason = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRunRejectionsAndReport(t *testing.T) {
	t.Parallel()
	input := strings.Join([]string{
		with(1, nil), // line 1: accepted (cafe)
		"",           // line 2: blank, not a record
		with(2, func(m map[string]any) { m["phone"] = "x" }), // 3 unknown_field
		`{"name":`, // 4 malformed_json
		with(5, func(m map[string]any) { m["lon"], m["lat"] = 41.55, -8.42 }),                                      // 5 outside_bbox
		with(6, func(m map[string]any) { delete(m, "lon") }),                                                       // 6 invalid_coordinates
		with(7, func(m map[string]any) { m["label"], m["hierarchy"] = "bed_and_breakfast", []string{"lodging"} }),  // 7 unlisted
		with(8, func(m map[string]any) { m["label"], m["hierarchy"] = "cottage", []string{"lodging", "cottage"} }), // 8 unlisted
		with(9, func(m map[string]any) { m["label"], m["hierarchy"] = "guest_house", []string{"lodging"} }),        // 9 private
		with(10, func(m map[string]any) {
			m["label"], m["hierarchy"] = "hotel", []string{"lodging", "private_lodging", "hotel"}
		}), // 10 private
		with(11, func(m map[string]any) { m["name"] = "[dev] Braga" }),      // 11 dev_name
		with(12, func(m map[string]any) { m["name"] = "  [dev]   Braga " }), // 12 dev_name (after normalising)
		with(13, func(m map[string]any) { m["name"] = "[dev]Braga" }),       // 13 accepted
		with(14, func(m map[string]any) {
			m["sources"] = []map[string]string{{"dataset": "dataset_b", "id": "rec_14", "license": "CC0-1.0"}}
		}), // 14 source_key_mismatch (T5)
		with(15, func(m map[string]any) {
			m["label"], m["hierarchy"], m["confidence"] = "some_new_trail", []string{"geographic_entities", "some_new_trail"}, 0.5
		}), // 15 nature through the parent
		with(16, func(m map[string]any) { m["label"], m["hierarchy"] = "hotel", []string{"lodging", "hotel"} }),  // 16 stay
		with(17, func(m map[string]any) { delete(m, "confidence") }),                                             // 17 missing_confidence
		with(18, func(m map[string]any) { m["label"], m["hierarchy"] = "free_text_label", []string{"lodging"} }), // unlisted, not a counted label
	}, "\r\n") // CRLF, and no newline after the last line

	rep, err := Run(context.Background(), strings.NewReader(input), nil, withDry(testOpts()))
	if err != nil {
		t.Fatal(err)
	}
	if rep.Lines != 17 || rep.Accepted != 4 || rep.Rejected != 13 || rep.Lines != rep.Accepted+rep.Rejected {
		t.Errorf("lines %d accepted %d rejected %d, want 17, 4, 13", rep.Lines, rep.Accepted, rep.Rejected)
	}
	wantReasons := map[string]int{
		"unknown_field": 1, "malformed_json": 1, "outside_bbox": 1, "invalid_coordinates": 1,
		"unlisted_stay_label": 3, "private_lodging": 2, "dev_name": 2, "source_key_mismatch": 1, "missing_confidence": 1,
	}
	if !equalCounts(rep.Reasons, wantReasons) {
		t.Errorf("reasons = %v, want %v", rep.Reasons, wantReasons)
	}
	if got := rep.ReasonLines["dev_name"]; len(got) != 2 || got[0] != 11 || got[1] != 12 {
		t.Errorf("dev_name lines = %v, want [11 12] (line numbers count blank lines)", got)
	}
	if want := map[string]int{"cafe": 2, "nature": 1, "stay": 1}; rep.Categories["cafe"] != 2 || rep.Categories["nature"] != 1 || rep.Categories["stay"] != 1 || len(rep.Categories) != 3 {
		t.Errorf("categories = %v, want %v", rep.Categories, want)
	}
	if want := map[string]int{"bed_and_breakfast": 1, "cottage": 1, "_other_labels": 1}; !equalCounts(rep.UnlistedStayLabels, want) {
		t.Errorf("unlisted stay labels = %v, want %v", rep.UnlistedStayLabels, want)
	}
	if want := map[string]int{"guest_house": 1, "private_lodging": 1}; !equalCounts(rep.PrivateLodgingLabels, want) {
		t.Errorf("private lodging labels = %v, want %v", rep.PrivateLodgingLabels, want)
	}
	if rep.Inserted+rep.Updated+rep.IgnoredOlder+rep.DBErrors != 0 {
		t.Errorf("a dry run wrote: %+v", rep)
	}
	if code := rep.ExitCode(nil); code != ExitOK {
		t.Errorf("exit code = %d, want %d (rejections alone are not a failure)", code, ExitOK)
	}
}

func withDry(o Options) Options { o.DryRun = true; return o }

func equalCounts(a, b map[string]int) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func TestRunBatchesOf500(t *testing.T) {
	t.Parallel()
	var ls []string
	for i := 1; i <= 1201; i++ {
		ls = append(ls, with(i, nil))
	}
	st := &fakeStore{}
	rep, err := Run(context.Background(), lines(ls...), st, testOpts())
	if err != nil {
		t.Fatal(err)
	}
	var sizes []int
	for _, b := range st.batches {
		sizes = append(sizes, len(b))
	}
	if fmt.Sprint(sizes) != "[500 500 201]" || rep.Inserted != 1201 || rep.Accepted != 1201 || len(st.singles) != 0 {
		t.Errorf("batches %v, inserted %d, accepted %d, singles %d; want [500 500 201], 1201, 1201, 0", sizes, rep.Inserted, rep.Accepted, len(st.singles))
	}
	if code := rep.ExitCode(nil); code != ExitOK {
		t.Errorf("exit code = %d, want 0", code)
	}
}

func TestRunMapsFieldsToTheUpsert(t *testing.T) {
	t.Parallel()
	st := &fakeStore{}
	_, err := Run(context.Background(), lines(with(1, func(m map[string]any) {
		m["name"], m["lon"], m["lat"] = "  Cafe\u0301  Central ", -8.5, 41.6
	})), st, testOpts())
	if err != nil || len(st.batches) != 1 {
		t.Fatalf("err %v, batches %d", err, len(st.batches))
	}
	got := st.batches[0][0]
	if got.Name != "Caf\u00e9 Central" || got.Lon != -8.5 || got.Lat != 41.6 || got.CategorySlug != "cafe" ||
		got.SourceKey != "dataset_a" || got.SourceRecordID != "rec_1" || got.SourceLabel != "coffee_shop" ||
		string(got.Sources) != `[{"dataset":"dataset_a","id":"rec_1","license":"CC0-1.0"}]` ||
		!got.ExternalUpdatedAt.Valid || !got.ExternalUpdatedAt.Time.Equal(time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("params = %+v", got)
	}
}

// A refused row rolls its whole batch back. The importer must keep the other rows, count the bad
// one by SQLSTATE and constraint, and go on with the next batches.
func TestRunIsolatesABadRow(t *testing.T) {
	t.Parallel()
	var ls []string
	for i := 1; i <= 1201; i++ {
		ls = append(ls, with(i, nil))
	}
	st := &fakeStore{bad: func(p db.UpsertPlaceParams) error {
		if p.SourceRecordID == "rec_700" { // in the second batch
			return pgErr("23514", "places_example_check")
		}
		return nil
	}}
	rep, err := Run(context.Background(), lines(ls...), st, testOpts())
	if err != nil {
		t.Fatal(err)
	}
	if len(st.batches) != 3 || len(st.singles) != 500 {
		t.Errorf("batches %d singles %d, want 3 and 500 (only the failed batch is retried one by one)", len(st.batches), len(st.singles))
	}
	if rep.Inserted != 1200 || rep.DBErrors != 1 || rep.Accepted != 1201 {
		t.Errorf("inserted %d db_error %d accepted %d, want 1200, 1, 1201", rep.Inserted, rep.DBErrors, rep.Accepted)
	}
	if want := map[string]int{"23514 places_example_check": 1}; !equalCounts(rep.DBErrorKinds, want) {
		t.Errorf("kinds = %v, want %v", rep.DBErrorKinds, want)
	}
	if code := rep.ExitCode(nil); code != ExitPartial {
		t.Errorf("exit code = %d, want %d", code, ExitPartial)
	}
}

func TestRunOlderRowsAreIgnoredNotErrors(t *testing.T) {
	t.Parallel()
	old := func(p db.UpsertPlaceParams) bool { return p.SourceRecordID == "rec_2" }
	t.Run("in a batch", func(t *testing.T) {
		t.Parallel()
		rep, err := Run(context.Background(), lines(with(1, nil), with(2, nil)), &fakeStore{older: old}, testOpts())
		if err != nil || rep.Inserted != 1 || rep.IgnoredOlder != 1 || rep.DBErrors != 0 || rep.ExitCode(err) != ExitOK {
			t.Errorf("err %v, %+v", err, rep)
		}
	})
	t.Run("one by one", func(t *testing.T) {
		t.Parallel()
		st := &fakeStore{older: old, bad: func(p db.UpsertPlaceParams) error {
			if p.SourceRecordID == "rec_3" {
				return pgErr("23514", "places_example_check")
			}
			return nil
		}}
		rep, err := Run(context.Background(), lines(with(1, nil), with(2, nil), with(3, nil)), st, testOpts())
		if err != nil || rep.Inserted != 1 || rep.IgnoredOlder != 1 || rep.DBErrors != 1 {
			t.Errorf("err %v, %+v", err, rep)
		}
	})
}

func TestRunStopsOnErrorsThatAreNotAboutARow(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		err  error
		want string
	}{
		{"connection lost", errors.New("write: connection reset host=db user=outsy password=hunter2"), "(other)"},
		{"missing table", pgErr("42P01", ""), "(42P01)"},
		{"admin shutdown", pgErr("57P01", ""), "(57P01)"},
		{"timeout", context.DeadlineExceeded, "(timeout)"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var ls []string
			for i := 1; i <= 1001; i++ {
				ls = append(ls, with(i, nil))
			}
			st := &fakeStore{batchFail: tc.err}
			rep, err := Run(context.Background(), lines(ls...), st, testOpts())
			if !errors.Is(err, ErrDatabase) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want ErrDatabase %s", err, tc.want)
			}
			for _, secret := range []string{"hunter2", "host=db", "sentinel", "8.1234"} {
				if strings.Contains(err.Error(), secret) {
					t.Errorf("error %q leaks %q", err, secret)
				}
			}
			if len(st.batches) != 1 || len(st.singles) != 0 || rep.ExitCode(err) != ExitFailure {
				t.Errorf("batches %d singles %d exit %d, want 1, 0, %d (stop at the first one)", len(st.batches), len(st.singles), rep.ExitCode(err), ExitFailure)
			}
		})
	}
}

func TestRunStopsAfterTooManyDatabaseRefusals(t *testing.T) {
	t.Parallel()
	var ls []string
	for i := 1; i <= 10; i++ {
		ls = append(ls, with(i, nil))
	}
	st := &fakeStore{bad: func(db.UpsertPlaceParams) error { return pgErr("23514", "places_example_check") }}
	o := testOpts()
	o.MaxDBErrors = 3
	rep, err := Run(context.Background(), lines(ls...), st, o)
	if !errors.Is(err, ErrTooManyDBErrors) || rep.DBErrors != 4 {
		t.Errorf("err %v, db_error %d, want ErrTooManyDBErrors and 4", err, rep.DBErrors)
	}
}

func TestRunLimits(t *testing.T) {
	t.Parallel()
	t.Run("a line over the limit is counted, with its number, and the run goes on", func(t *testing.T) {
		t.Parallel()
		o := withDry(testOpts())
		o.MaxLineBytes = len(with(1, nil)) + 1 // the record plus its newline fits exactly
		big := with(2, func(m map[string]any) { m["name"] = strings.Repeat("a", 100) })
		rep, err := Run(context.Background(), lines(with(1, nil), big, with(3, nil)), nil, o)
		if err != nil || rep.Accepted != 2 || rep.Reasons["line_too_long"] != 1 || fmt.Sprint(rep.ReasonLines["line_too_long"]) != "[2]" {
			t.Errorf("err %v, %+v", err, rep)
		}
	})
	t.Run("a giant line is skipped in constant memory", func(t *testing.T) {
		t.Parallel()
		huge := strings.Repeat("x", 3<<20)
		rep, err := Run(context.Background(), lines(with(1, nil), huge, with(3, nil)), nil, withDry(testOpts()))
		if err != nil || rep.Accepted != 2 || rep.Reasons["line_too_long"] != 1 {
			t.Errorf("err %v, %+v", err, rep)
		}
	})
	t.Run("a giant last line with no newline", func(t *testing.T) {
		t.Parallel()
		rep, err := Run(context.Background(), strings.NewReader(with(1, nil)+"\n"+strings.Repeat("x", 1<<20)), nil, withDry(testOpts()))
		if err != nil || rep.Accepted != 1 || rep.Reasons["line_too_long"] != 1 {
			t.Errorf("err %v, %+v", err, rep)
		}
	})
	t.Run("too many records stops the run, after writing the ones before", func(t *testing.T) {
		t.Parallel()
		o := testOpts()
		o.MaxRecords = 3
		st := &fakeStore{}
		rep, err := Run(context.Background(), lines(with(1, nil), "", with(2, nil), with(3, nil), with(4, nil)), st, o)
		if !errors.Is(err, ErrTooManyRecords) || rep.Lines != 3 || rep.Inserted != 3 || rep.ExitCode(err) != ExitFailure {
			t.Errorf("err %v, lines %d, inserted %d", err, rep.Lines, rep.Inserted)
		}
	})
	t.Run("exactly the maximum is fine", func(t *testing.T) {
		t.Parallel()
		o := withDry(testOpts())
		o.MaxRecords = 2
		if _, err := Run(context.Background(), lines(with(1, nil), with(2, nil)), nil, o); err != nil {
			t.Error(err)
		}
	})
	t.Run("a read that grows past the file limit stops the run", func(t *testing.T) {
		t.Parallel()
		in := &capReader{r: lines(with(1, nil), with(2, nil), with(3, nil)), left: int64(len(with(1, nil))) + 10}
		rep, err := Run(context.Background(), in, &fakeStore{}, testOpts())
		if !errors.Is(err, ErrInputTooLarge) || rep.Inserted != 1 {
			t.Errorf("err %v, inserted %d, want ErrInputTooLarge and 1", err, rep.Inserted)
		}
	})
	t.Run("a read error is a fixed error", func(t *testing.T) {
		t.Parallel()
		_, err := Run(context.Background(), io.MultiReader(lines(with(1, nil)), errReader{}), &fakeStore{}, testOpts())
		if !errors.Is(err, ErrRead) || strings.Contains(err.Error(), "secret-path") {
			t.Errorf("err = %v, want ErrRead without the cause", err)
		}
	})
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("read /secret-path/file: boom") }

func TestRunStopsOnCancelAndTimeout(t *testing.T) {
	t.Parallel()
	t.Run("already cancelled", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		st := &fakeStore{}
		rep, err := Run(ctx, lines(with(1, nil)), st, testOpts())
		if !errors.Is(err, ErrCanceled) || len(st.batches) != 0 || rep.ExitCode(err) != ExitFailure {
			t.Errorf("err %v, batches %d", err, len(st.batches))
		}
	})
	t.Run("cancelled while a batch runs", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		st := &fakeStore{onBatch: cancel, batchFail: context.Canceled}
		o := testOpts()
		o.BatchSize = 2
		_, err := Run(ctx, lines(with(1, nil), with(2, nil), with(3, nil), with(4, nil)), st, o)
		if !errors.Is(err, ErrCanceled) || len(st.batches) != 1 {
			t.Errorf("err %v, batches %d, want ErrCanceled after 1 batch", err, len(st.batches))
		}
	})
	t.Run("run timeout", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
		defer cancel()
		<-ctx.Done()
		_, err := Run(ctx, lines(with(1, nil)), &fakeStore{}, testOpts())
		if !errors.Is(err, ErrRunTimeout) {
			t.Errorf("err = %v, want ErrRunTimeout", err)
		}
	})
}

// Nothing a record holds may reach the report or an error: the name and the coordinates of the
// failing row are sentinels here, and the fake driver error carries them in Message and Detail.
func TestNoRecordValueReachesTheOutput(t *testing.T) {
	t.Parallel()
	const name, lon, lat = "zz-sentinel-name", -8.123456789, 41.512345678
	row := with(1, func(m map[string]any) { m["name"], m["lon"], m["lat"] = name, lon, lat })
	rejected := with(2, func(m map[string]any) { m["name"], m["lon"], m["lat"], m["phone"] = name, lon, lat, "+000555123" })
	other := with(3, func(m map[string]any) { m["name"], m["label"], m["hierarchy"] = name, "cottage", []string{"lodging"} })
	st := &fakeStore{bad: func(db.UpsertPlaceParams) error { return pgErr("23514", "places_example_check") }}

	rep, err := Run(context.Background(), lines(row, rejected, other), st, testOpts())
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	rep.Write(&out)
	fmt.Fprintf(&out, "%+v %v", rep, err)
	for _, s := range []string{"zz-sentinel", "8.1234", "41.5123", "555123", "rec_1", "dataset_a", "Failing row", "new row violates"} {
		if strings.Contains(out.String(), s) {
			t.Errorf("the output holds %q:\n%s", s, out.String())
		}
	}
	if !strings.Contains(out.String(), "23514 places_example_check") || !strings.Contains(out.String(), "cottage") {
		t.Errorf("the output lacks the SQLSTATE or the label:\n%s", out.String())
	}
}

func TestClassifySanitisesTheKind(t *testing.T) {
	t.Parallel()
	tests := []struct {
		err      error
		kind     string
		rowLevel bool
	}{
		{pgErr("23514", "places_x"), "23514 places_x", true},
		{pgErr("22021", ""), "22021", true},
		{pgErr("23505", "name with spaces and (zz-sentinel)"), "23505", true},
		{pgErr("not a code", "ok_name"), "????? ok_name", false},
		{pgErr("40001", ""), "40001", false},
		{fmt.Errorf("wrapped: %w", pgErr("23514", "places_x")), "23514 places_x", true},
		{context.DeadlineExceeded, "timeout", false},
		{context.Canceled, "canceled", false},
		{errors.New("anything"), "other", false},
	}
	for _, tc := range tests {
		if kind, rowLevel := classify(tc.err); kind != tc.kind || rowLevel != tc.rowLevel {
			t.Errorf("classify(%v) = %q, %v; want %q, %v", tc.err, kind, rowLevel, tc.kind, tc.rowLevel)
		}
	}
}

func TestCountedLabelsAreCapped(t *testing.T) {
	t.Parallel()
	m := map[string]int{}
	for i := 0; i < maxLabelCounts+50; i++ {
		bump(m, fmt.Sprintf("label_%d", i))
	}
	if len(m) != maxLabelCounts+1 || m[overflowLabel] != 50 {
		t.Errorf("%d entries, overflow %d, want %d and 50", len(m), m[overflowLabel], maxLabelCounts+1)
	}
}

func TestExitCode(t *testing.T) {
	t.Parallel()
	tests := []struct {
		rep  Report
		err  error
		want int
	}{
		{Report{}, nil, ExitOK},
		{Report{Rejected: 1}, nil, ExitOK},
		{Report{DBErrors: 1}, nil, ExitPartial},
		{Report{}, ErrCanceled, ExitFailure},
		{Report{Rejected: 5}, ErrDatabase, ExitFailure},
	}
	for _, tc := range tests {
		if got := tc.rep.ExitCode(tc.err); got != tc.want {
			t.Errorf("ExitCode(%+v, %v) = %d, want %d", tc.rep, tc.err, got, tc.want)
		}
	}
}

func TestOpen(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	good := filepath.Join(dir, "in.ndjson")
	if err := os.WriteFile(good, []byte(with(1, nil)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("a regular file outside any repository", func(t *testing.T) {
		t.Parallel()
		f, err := Open(good, 1<<20)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if b, _ := io.ReadAll(f); len(b) == 0 {
			t.Error("empty read")
		}
	})
	t.Run("a file over the limit", func(t *testing.T) {
		t.Parallel()
		if _, err := Open(good, 10); !errors.Is(err, ErrInputTooLarge) {
			t.Errorf("err = %v, want ErrInputTooLarge", err)
		}
	})
	t.Run("a directory", func(t *testing.T) {
		t.Parallel()
		if _, err := Open(dir, 1<<20); !errors.Is(err, ErrNotRegular) {
			t.Errorf("err = %v, want ErrNotRegular", err)
		}
	})
	t.Run("a missing file", func(t *testing.T) {
		t.Parallel()
		if _, err := Open(filepath.Join(dir, "nope"), 1<<20); err == nil {
			t.Error("want an error")
		}
	})
	t.Run("inside a git working tree", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		if err := os.Mkdir(filepath.Join(repo, ".git"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(repo, "data", "sub"), 0o700); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(repo, "data", "sub", "in.ndjson")
		if err := os.WriteFile(p, []byte("{}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Open(p, 1<<20); !errors.Is(err, ErrInsideRepo) {
			t.Errorf("err = %v, want ErrInsideRepo", err)
		}
	})
	t.Run("a worktree has a .git file, not a folder", func(t *testing.T) {
		t.Parallel()
		repo := t.TempDir()
		if err := os.WriteFile(filepath.Join(repo, ".git"), []byte("gitdir: elsewhere\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(repo, "in.ndjson")
		if err := os.WriteFile(p, []byte("{}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Open(p, 1<<20); !errors.Is(err, ErrInsideRepo) {
			t.Errorf("err = %v, want ErrInsideRepo", err)
		}
	})
}

func TestCapReader(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		size, limit int
		wantErr     bool
	}{{10, 10, false}, {11, 10, true}, {0, 0, false}, {1, 0, true}} {
		_, err := io.ReadAll(&capReader{r: bytes.NewReader(make([]byte, tc.size)), left: int64(tc.limit)})
		if (err != nil) != tc.wantErr || (err != nil && !errors.Is(err, ErrInputTooLarge)) {
			t.Errorf("size %d limit %d: err = %v, wantErr %v", tc.size, tc.limit, err, tc.wantErr)
		}
	}
}

func TestLineReader(t *testing.T) {
	t.Parallel()
	type line struct {
		s       string
		tooLong bool
	}
	tests := []struct {
		name, in string
		max      int
		want     []line
	}{
		{"lines with LF, CRLF and no final newline", "a\nb\r\nc", 16, []line{{"a", false}, {"b", false}, {"c", false}}},
		{"a trailing newline gives no empty last line", "a\n", 16, []line{{"a", false}}},
		{"empty input", "", 16, nil},
		{"an empty line is a line", "\n\na\n", 16, []line{{"", false}, {"", false}, {"a", false}}},
		{"a long line is skipped, the next one is read", strings.Repeat("x", 40) + "\nok\n", 16, []line{{"", true}, {"ok", false}}},
		{"two long lines", strings.Repeat("x", 40) + "\n" + strings.Repeat("y", 100) + "\nok", 16, []line{{"", true}, {"", true}, {"ok", false}}},
		{"a long last line", "ok\n" + strings.Repeat("x", 40), 16, []line{{"ok", false}, {"", true}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			lr := newLineReader(strings.NewReader(tc.in), tc.max)
			var got []line
			for {
				b, long, err := lr.next()
				if errors.Is(err, io.EOF) {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
				got = append(got, line{string(b), long})
			}
			if fmt.Sprint(got) != fmt.Sprint(tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

// Random bytes must never panic, every non-blank line must be accepted or rejected exactly once,
// and the report must never hold the input.
func FuzzRun(f *testing.F) {
	f.Add([]byte(with(1, nil) + "\n" + with(2, func(m map[string]any) { m["phone"] = "x" }) + "\n"))
	f.Add([]byte("{}\n\n[]\nnull\n\xff\xfe\n"))
	f.Add([]byte(`{"name":"` + strings.Repeat("a", 100) + `"`))
	f.Fuzz(func(t *testing.T, data []byte) {
		o := withDry(testOpts())
		o.MaxLineBytes = 256
		rep, err := Run(context.Background(), bytes.NewReader(data), nil, o)
		if err != nil {
			t.Fatalf("a dry run on any bytes must not fail: %v", err)
		}
		sum := 0
		for _, n := range rep.Reasons {
			sum += n
		}
		if rep.Lines != rep.Accepted+rep.Rejected || sum != rep.Rejected {
			t.Fatalf("counts do not add up: %+v", rep)
		}
	})
}
