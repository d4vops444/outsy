//go:build integration

package main

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/d4vops444/outsy/backend/internal/dbtest"
	"github.com/d4vops444/outsy/backend/internal/places/importer"
)

var dbURL string

func TestMain(m *testing.M) { os.Exit(runMain(m)) }

func runMain(m *testing.M) int {
	d, err := dbtest.Start(context.Background())
	if err != nil {
		fmt.Fprintln(os.Stderr, "places-import tests:", err)
		return 1
	}
	defer d.Close()
	dbURL = d.URL
	return m.Run()
}

// The command end to end on a real database: exit codes, the report, idempotence, and the URL
// (it holds the password) never printed.
func TestCommandAgainstARealDatabase(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	u, err := url.Parse(dbURL)
	if err != nil {
		t.Fatal(err)
	}
	password, _ := u.User.Password()
	env := map[string]string{"DATABASE_URL": dbURL}
	rows := func() int {
		var n int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM places WHERE source_key = 'dataset_a'").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	clean := goodRecord + "\n"
	withBad := goodRecord + "\n" + strings.Replace(goodRecord, `"name"`, `"phone":"x","name"`, 1) + "\n"

	// dry run: validates, writes nothing
	if code, out, _ := runCmd(t, env, "-file", writeFile(t, clean), "-dry-run"); code != importer.ExitOK || rows() != 0 || !strings.Contains(out, "dry-run") {
		t.Fatalf("dry run: code %d, rows %d", code, rows())
	}
	// first real run: inserted
	code, out, errs := runCmd(t, env, "-file", writeFile(t, clean))
	if code != importer.ExitOK || rows() != 1 || !strings.Contains(out, "inserted:       1") {
		t.Fatalf("first run: code %d, rows %d\n%s\n%s", code, rows(), out, errs)
	}
	// the same file again: same row, updated
	code, out, errs = runCmd(t, env, "-file", writeFile(t, clean))
	if code != importer.ExitOK || rows() != 1 || !strings.Contains(out, "inserted:       0") || !strings.Contains(out, "updated:        1") {
		t.Fatalf("second run: code %d, rows %d\n%s\n%s", code, rows(), out, errs)
	}
	// a rejected line: still exit 0 (only database refusals give 3)
	code, out, errs = runCmd(t, env, "-file", writeFile(t, withBad))
	if code != importer.ExitOK || rows() != 1 || !strings.Contains(out, "unknown_field") {
		t.Fatalf("partial run: code %d, rows %d\n%s\n%s", code, rows(), out, errs)
	}
	for _, s := range []string{password, "zz-sentinel", dbURL} {
		if strings.Contains(out+errs, s) {
			t.Errorf("the output holds %q", s)
		}
	}
}
