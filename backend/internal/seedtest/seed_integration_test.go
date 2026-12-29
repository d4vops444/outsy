//go:build integration

// Package seedtest runs db/seeds/dev_places.sql against a real PostGIS container.
//
// It has its own package (and container) because the seed COMMITs, while the tests of
// internal/db rely on a rollback to see an empty table. Each test here empties the
// table before and after itself.
package seedtest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/d4vops444/outsy/backend/internal/db"
	"github.com/d4vops444/outsy/backend/internal/dbtest"
)

const (
	// 6 named places + 51 x 51 grid points (plan 25, section 5.2).
	devRows = 2607

	// The same statement as in backend/README.md ("Development data").
	deleteSeed = `DELETE FROM places WHERE name LIKE '[dev] %'`
)

var (
	dbURL string
	pool  *pgxpool.Pool
)

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

// run is separate from TestMain so the deferred cleanups run before os.Exit.
func run(m *testing.M) int {
	ctx := context.Background()
	d, err := dbtest.Start(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "seed tests:", err)
		return 1
	}
	defer d.Close()

	dbURL = d.URL
	pool, err = pgxpool.New(ctx, d.URL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "seed tests: pool:", err)
		return 1
	}
	defer pool.Close()
	return m.Run()
}

// seedSQL reads the seed from the repository. A missing file fails the test: it is
// never skipped, because a skip would look green.
func seedSQL(t *testing.T) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0) // like dbtest: independent of the working directory
	path := filepath.Join(filepath.Dir(file), "..", "..", "..", "db", "seeds", "dev_places.sql")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("cannot read the seed (the integration command must mount db/seeds at /src/db/seeds, see backend/README.md): %v", err)
	}
	return string(b)
}

// runSQL sends script as one simple-protocol query on a connection of its own and
// closes it afterwards. That matches `psql -v ON_ERROR_STOP=1 < file`: on an error the
// connection ends inside the aborted transaction, and closing it rolls back.
func runSQL(t *testing.T, script string) error {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer conn.Close(ctx)
	_, err = conn.PgConn().Exec(ctx, script).ReadAll()
	return err
}

// emptyPlaces gives the test an empty table now and leaves it empty afterwards.
func emptyPlaces(t *testing.T) {
	t.Helper()
	empty := func() {
		if _, err := pool.Exec(context.Background(), "DELETE FROM places"); err != nil {
			t.Fatalf("empty places: %v", err)
		}
	}
	empty()
	t.Cleanup(empty)
}

func count(t *testing.T, where string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM places WHERE "+where).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}

func ids(t *testing.T, where string) []int64 {
	t.Helper()
	rows, err := pool.Query(context.Background(), "SELECT id FROM places WHERE "+where+" ORDER BY id")
	if err != nil {
		t.Fatalf("ids: %v", err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		t.Fatalf("ids: %v", err)
	}
	return out
}

func insertReal(t *testing.T) {
	t.Helper()
	if _, err := pool.Exec(context.Background(),
		"INSERT INTO places (name, geom, category_slug) VALUES ('real', ST_Point(-8.4, 41.5, 4326), 'eat')"); err != nil {
		t.Fatalf("insert real place: %v", err)
	}
}

func TestSeedIsASCII(t *testing.T) {
	// The file goes through a PowerShell pipe, so its encoding must not matter.
	for i, r := range seedSQL(t) {
		if r > 127 {
			t.Fatalf("non-ASCII character %q at byte %d", r, i)
		}
	}
}

func TestSeedInsertsTheExpectedRows(t *testing.T) {
	emptyPlaces(t)

	if err := runSQL(t, seedSQL(t)); err != nil {
		t.Fatalf("seed: %v", err)
	}

	if got := count(t, "name LIKE '[dev] %'"); got != devRows {
		t.Errorf("[dev] rows = %d, want %d", got, devRows)
	}
	if got := count(t, "true"); got != devRows {
		t.Errorf("all rows = %d, want %d: the seed must only create [dev] rows", got, devRows)
	}
	for _, name := range []string{
		"[dev] Braga 1 km N", "[dev] Braga 4.5 km E", "[dev] Braga 6 km N",
		"[dev] Guimaraes", "[dev] Porto", "[dev] Lisboa",
	} {
		if got := count(t, "name = '"+name+"'"); got != 1 {
			t.Errorf("rows named %q = %d, want 1", name, got)
		}
	}
	if got := count(t, "name LIKE '[dev] grid %'"); got != 2601 {
		t.Errorf("grid rows = %d, want 2601", got)
	}
}

func TestSeedIsIdempotent(t *testing.T) {
	emptyPlaces(t)
	script := seedSQL(t)

	for run := 1; run <= 2; run++ {
		if err := runSQL(t, script); err != nil {
			t.Fatalf("seed run %d: %v", run, err)
		}
		if got := count(t, "true"); got != devRows {
			t.Errorf("rows after run %d = %d, want %d", run, got, devRows)
		}
	}
}

func TestSeedRefusesWhenThereIsARealRow(t *testing.T) {
	tests := []struct {
		name      string
		seedFirst bool
	}{
		{"empty table apart from the real row", false},
		{"[dev] rows already there are left untouched", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			emptyPlaces(t)
			script := seedSQL(t)
			if tt.seedFirst {
				if err := runSQL(t, script); err != nil {
					t.Fatalf("first seed: %v", err)
				}
			}
			insertReal(t)
			devBefore := ids(t, "name LIKE '[dev] %'")

			err := runSQL(t, script)

			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != "P0001" || !strings.Contains(pgErr.Message, "refusing") {
				t.Fatalf("seed error = %v, want the guard (SQLSTATE P0001, message with \"refusing\")", err)
			}
			if got := count(t, "name = 'real'"); got != 1 {
				t.Errorf("real rows = %d, want 1", got)
			}
			// Same ids, not only the same count: a delete and re-insert would change them.
			if devAfter := ids(t, "name LIKE '[dev] %'"); !slices.Equal(devAfter, devBefore) {
				t.Errorf("[dev] rows changed: %d before, %d after (ids differ or rows were added)", len(devBefore), len(devAfter))
			}
		})
	}
}

func TestDeleteCommandRemovesOnlyDevRows(t *testing.T) {
	emptyPlaces(t)
	if err := runSQL(t, seedSQL(t)); err != nil {
		t.Fatalf("seed: %v", err)
	}
	insertReal(t)

	if _, err := pool.Exec(context.Background(), deleteSeed); err != nil {
		t.Fatalf("delete command: %v", err)
	}

	if got := count(t, "name LIKE '[dev] %'"); got != 0 {
		t.Errorf("[dev] rows left = %d, want 0", got)
	}
	if got := count(t, "name = 'real'"); got != 1 {
		t.Errorf("real rows = %d, want 1", got)
	}
}

func TestPlacesNearOverTheSeed(t *testing.T) {
	emptyPlaces(t)
	if err := runSQL(t, seedSQL(t)); err != nil {
		t.Fatalf("seed: %v", err)
	}
	q := db.New(pool)
	// The Se of Braga, as in the internal/db tests.
	bragaLon, bragaLat := -8.4270, 41.5503

	byDistance := func(a, b db.PlacesWithinRadiusRow) int {
		switch {
		case a.DistanceM < b.DistanceM:
			return -1
		case a.DistanceM > b.DistanceM:
			return 1
		}
		return 0
	}

	t.Run("5 km around Braga: the named places come first, nearest first", func(t *testing.T) {
		got, err := q.PlacesNear(context.Background(), bragaLon, bragaLat, 5000, db.MaxResults)
		if err != nil {
			t.Fatalf("PlacesNear() error = %v", err)
		}
		if len(got) == 0 || got[0].Name != "[dev] Braga 1 km N" {
			t.Fatalf("first result = %+v, want [dev] Braga 1 km N", got)
		}
		if d := got[0].DistanceM; d < 990 || d > 1010 {
			t.Errorf("distance_m = %v, want about 1000", d)
		}
		if !slices.IsSortedFunc(got, byDistance) {
			t.Error("results are not in ascending distance order")
		}
		var names []string
		for _, r := range got {
			names = append(names, r.Name)
		}
		if !slices.Contains(names, "[dev] Braga 4.5 km E") {
			t.Error("[dev] Braga 4.5 km E is missing from the 5 km results")
		}
		for _, far := range []string{"[dev] Braga 6 km N", "[dev] Porto", "[dev] Lisboa"} {
			if slices.Contains(names, far) {
				t.Errorf("%s is outside 5 km and must not be returned", far)
			}
		}
	})

	t.Run("the maximum radius fills the maximum page and never reaches Lisbon", func(t *testing.T) {
		got, err := q.PlacesNear(context.Background(), bragaLon, bragaLat, db.MaxRadiusM, db.MaxResults)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != db.MaxResults {
			t.Errorf("got %d rows, want %d", len(got), db.MaxResults)
		}
		if !slices.IsSortedFunc(got, byDistance) {
			t.Error("results are not in ascending distance order")
		}
		for _, r := range got {
			if r.Name == "[dev] Lisboa" {
				t.Error("[dev] Lisboa is about 320 km away and must not be returned")
			}
		}
	})

	for _, p := range []struct {
		name     string
		lon, lat float64
	}{{"[dev] Porto", -8.6110, 41.1496}, {"[dev] Lisboa", -9.1393, 38.7223}} {
		t.Run("100 m around "+p.name+" finds only it", func(t *testing.T) {
			got, err := q.PlacesNear(context.Background(), p.lon, p.lat, 100, 0)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 || got[0].Name != p.name {
				t.Errorf("got %+v, want only %s", got, p.name)
			}
		})
	}
}

// The categories are synthetic (hand-written for the named places, k % 6 for the grid).
func TestSeedCategories(t *testing.T) {
	emptyPlaces(t)
	if err := runSQL(t, seedSQL(t)); err != nil {
		t.Fatalf("seed: %v", err)
	}

	t.Run("count by category", func(t *testing.T) {
		want := map[string]int{"eat": 435, "cafe": 435, "nature": 435, "culture": 434, "stay": 434, "do": 434}
		for slug, n := range want {
			if got := count(t, "name LIKE '[dev] %' AND category_slug = '"+slug+"'"); got != n {
				t.Errorf("[dev] rows with category %s = %d, want %d", slug, got, n)
			}
		}
		if got := count(t, "category_slug IS NULL"); got != 0 {
			t.Errorf("rows without a category = %d, want 0", got)
		}
	})

	t.Run("the named places", func(t *testing.T) {
		want := map[string]string{
			"[dev] Braga 1 km N": "eat", "[dev] Braga 4.5 km E": "cafe", "[dev] Braga 6 km N": "nature",
			"[dev] Guimaraes": "culture", "[dev] Porto": "stay", "[dev] Lisboa": "do",
		}
		for name, slug := range want {
			if got := count(t, "name = '"+name+"' AND category_slug = '"+slug+"'"); got != 1 {
				t.Errorf("%s with category %s: %d rows, want 1", name, slug, got)
			}
		}
	})

	t.Run("the grid cycles with k % 6", func(t *testing.T) {
		// k = 6 -> eat, k = 7 -> cafe, k = 2600 -> 2600 % 6 = 2 -> nature.
		for name, slug := range map[string]string{"[dev] grid 0006": "eat", "[dev] grid 0007": "cafe", "[dev] grid 2600": "nature"} {
			if got := count(t, "name = '"+name+"' AND category_slug = '"+slug+"'"); got != 1 {
				t.Errorf("%s with category %s: %d rows, want 1", name, slug, got)
			}
		}
	})

	t.Run("the [dev] rows come from no source", func(t *testing.T) {
		if got := count(t, `source_key IS NOT NULL OR source_record_id IS NOT NULL OR sources IS NOT NULL
			OR source_label IS NOT NULL OR external_updated_at IS NOT NULL OR ingested_at IS NOT NULL`); got != 0 {
			t.Errorf("rows with a provenance column set = %d, want 0", got)
		}
	})
}

// A row with a source is never a [dev] row, even when its name starts with "[dev] ": the
// guard refuses and nothing changes (the seed would otherwise delete it).
func TestSeedRefusesARowWithASource(t *testing.T) {
	tests := []struct {
		name, rowName string
	}{
		{"name starts with [dev]", "[dev] with a source"},
		{"name does not start with [dev]", "with a source"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			emptyPlaces(t)
			script := seedSQL(t)
			if err := runSQL(t, script); err != nil {
				t.Fatalf("first seed: %v", err)
			}
			if _, err := pool.Exec(context.Background(),
				`INSERT INTO places (name, geom, category_slug, source_key, source_record_id, sources, source_label)
				 VALUES ($1, ST_Point(-8.4, 41.5, 4326), 'eat', 'src_a', 'r1', '[{"dataset":"dataset_a","id":"r1","license":"c"}]', 'hotel')`,
				tt.rowName); err != nil {
				t.Fatalf("insert row with a source: %v", err)
			}
			before := ids(t, "true")

			err := runSQL(t, script)

			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != "P0001" || !strings.Contains(pgErr.Message, "refusing") {
				t.Fatalf("seed error = %v, want the guard (SQLSTATE P0001, message with \"refusing\")", err)
			}
			if after := ids(t, "true"); !slices.Equal(after, before) {
				t.Errorf("rows changed: %d before, %d after (ids differ)", len(before), len(after))
			}
			if got := count(t, "source_key = 'src_a'"); got != 1 {
				t.Errorf("rows with a source = %d, want 1", got)
			}
		})
	}
}
