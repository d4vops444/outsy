// Command places-import loads a file of place records into the places table.
//
//	places-import -file places.ndjson [-dry-run]
//
// The file is NDJSON, one record per line (the format is in backend/README.md, "Importing
// places"). The records are validated with places.Validate and written with db.UpsertPlace, in
// batches of 500; running it twice with the same file gives the same rows. -dry-run validates
// and reports without touching the database (and without DATABASE_URL).
//
// DATABASE_URL comes from the environment only and is never printed. Nothing the command prints
// holds a record value: the report is counts, reason names, labels and line numbers.
//
// Exit codes: 0 the run finished (validation rejections alone are normal), 1 the run failed or
// was interrupted, 2 bad command line, 3 the run finished but the database refused some rows.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/d4vops444/outsy/backend/internal/places/importer"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Getenv, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

// run takes its dependencies as parameters, like cmd/migrate, so tests never touch the real
// environment, the terminal or a signal.
func run(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("places-import", flag.ContinueOnError)
	fs.SetOutput(stderr)
	file := fs.String("file", "", "NDJSON file to import (required; must be outside the git working tree)")
	dry := fs.Bool("dry-run", false, "validate and report, write nothing (no database needed)")
	maxRecords := fs.Int("max-records", importer.DefaultMaxRecords, "stop (exit 1) after this many records")
	maxFileMiB := fs.Int("max-file-mib", importer.DefaultMaxFileBytes>>20, "refuse a file larger than this (MiB)")
	timeout := fs.Duration("timeout", 30*time.Minute, "limit for the whole run")
	batchTimeout := fs.Duration("batch-timeout", importer.DefaultBatchTimeout, "limit for one batch of 500 records")
	if err := fs.Parse(args); err != nil {
		return importer.ExitUsage
	}
	switch {
	case fs.NArg() != 0:
		fmt.Fprintln(stderr, "places-import: unexpected argument; use -file")
		return importer.ExitUsage
	case *file == "":
		fmt.Fprintln(stderr, "places-import: -file is required")
		return importer.ExitUsage
	case *maxRecords <= 0 || *maxFileMiB <= 0 || *timeout <= 0 || *batchTimeout <= 0:
		fmt.Fprintln(stderr, "places-import: -max-records, -max-file-mib, -timeout and -batch-timeout must be positive")
		return importer.ExitUsage
	}

	in, err := importer.Open(*file, int64(*maxFileMiB)<<20)
	if err != nil {
		return fail(stderr, err)
	}
	defer in.Close()

	var store importer.Store
	if !*dry {
		pool, err := connect(ctx, getenv("DATABASE_URL"), *batchTimeout)
		if err != nil {
			return fail(stderr, err)
		}
		defer pool.Close()
		store = importer.PGStore{Pool: pool}
	}

	ctx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()
	rep, err := importer.Run(ctx, in, store, importer.Options{
		DryRun: *dry, MaxRecords: *maxRecords, BatchTimeout: *batchTimeout,
	})
	rep.Write(stdout) // counts only, also when the run failed halfway
	if err != nil {
		fmt.Fprintln(stderr, "places-import:", err)
	}
	return rep.ExitCode(err)
}

func fail(stderr io.Writer, err error) int {
	fmt.Fprintln(stderr, "places-import:", err)
	return importer.ExitFailure
}

// connect opens a small pool. Fixed messages: the URL holds the password, so neither it nor the
// parse or connect error (which can name the host and the user) is repeated.
func connect(ctx context.Context, url string, statementTimeout time.Duration) (*pgxpool.Pool, error) {
	if url == "" {
		return nil, errors.New("DATABASE_URL is required (or use -dry-run)")
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, errors.New("DATABASE_URL must be a valid PostgreSQL connection string")
	}
	cfg.MaxConns = 2 // the run is sequential: one batch at a time
	cfg.MaxConnLifetime = time.Hour
	if cfg.ConnConfig.ConnectTimeout == 0 {
		cfg.ConnConfig.ConnectTimeout = 10 * time.Second
	}
	// Server-side limit too, in case a context is ever forgotten; a value in the URL wins.
	if _, ok := cfg.ConnConfig.RuntimeParams["statement_timeout"]; !ok {
		cfg.ConnConfig.RuntimeParams["statement_timeout"] = strconv.FormatInt(statementTimeout.Milliseconds(), 10)
	}
	cfg.ConnConfig.RuntimeParams["application_name"] = "outsy-places-import"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, errors.New("cannot set up the database connection")
	}
	pctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := pool.Ping(pctx); err != nil {
		pool.Close()
		return nil, errors.New("cannot reach the database (check DATABASE_URL and that it is up)")
	}
	return pool, nil
}
