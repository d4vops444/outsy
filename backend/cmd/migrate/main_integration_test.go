//go:build integration

package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/d4vops444/outsy/backend/internal/dbtest"
)

var dbURL string

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

// runTests is separate from TestMain so the deferred cleanup runs before os.Exit.
func runTests(m *testing.M) int {
	d, err := dbtest.Start(context.Background())
	if err != nil {
		fmt.Fprintln(os.Stderr, "migrate tests:", err)
		return 1
	}
	defer d.Close()
	dbURL = d.URL
	return m.Run()
}

// The happy path of the real command against a real database: up, status, one step
// down, status, and the two "nothing to do" answers. Only one test in this package
// touches the schema, so it can start from an empty database.
func TestMigrateUpStatusDown(t *testing.T) {
	ctx := context.Background()
	if _, err := dbtest.Provider(t, dbURL).DownTo(ctx, 0); err != nil {
		t.Fatalf("reset: %v", err)
	}
	// The working directory of a test is its package folder: backend/cmd/migrate.
	env := envFrom(map[string]string{"DATABASE_URL": dbURL, "MIGRATIONS_DIR": "../../../db/migrations"})

	do := func(cmd string) string {
		t.Helper()
		var out bytes.Buffer
		if err := run(ctx, []string{cmd}, env, &out); err != nil {
			t.Fatalf("migrate %s: %v", cmd, err)
		}
		return out.String()
	}
	// wantLines checks that out has one line per prefix, in order, each starting with it.
	wantLines := func(step, out string, prefixes ...string) {
		t.Helper()
		lines := strings.Split(strings.TrimSpace(out), "\n")
		if len(lines) != len(prefixes) {
			t.Fatalf("%s printed %d lines, want %d: %q", step, len(lines), len(prefixes), out)
		}
		for i, p := range prefixes {
			if !strings.HasPrefix(lines[i], p) {
				t.Errorf("%s line %d = %q, want prefix %q", step, i, lines[i], p)
			}
		}
	}

	wantLines("up", do("up"), "applied 00001_enable_postgis.sql", "applied 00002_create_places.sql", "applied 00003_places_provenance.sql", "applied 00004_places_category_not_null.sql")
	wantLines("up again", do("up"), "nothing to do")
	wantLines("status", do("status"), "applied", "applied", "applied", "applied")

	wantLines("down", do("down"), "rolled back 00004_places_category_not_null.sql")

	status := strings.Split(strings.TrimSpace(do("status")), "\n")
	if len(status) != 4 || !strings.HasPrefix(status[2], "applied") || !strings.HasPrefix(status[3], "pending") {
		t.Errorf("status after one down = %q, want three applied and the fourth pending", status)
	}

	wantLines("down 3", do("down"), "rolled back 00003_places_provenance.sql")

	// Roll back the rest, then one more: goose answers ErrNoNextVersion, run prints it as a normal end.
	wantLines("down 2", do("down"), "rolled back 00002_create_places.sql")
	wantLines("down 5", do("down"), "rolled back 00001_enable_postgis.sql")
	wantLines("down 6", do("down"), "nothing to roll back")
}
