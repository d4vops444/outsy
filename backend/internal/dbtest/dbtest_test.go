//go:build integration

package dbtest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// A made-up digest: the real one lives only in infra/docker-compose.yml.
var digest = "sha256:" + strings.Repeat("ab", 32)

func TestImageFrom(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		compose string
		want    string // empty means an error
	}{
		{"pinned by digest", "services:\n  db:\n    image: postgis/postgis:18-3.6@" + digest + "\n    user: postgres\n", "postgis/postgis:18-3.6@" + digest},
		{"windows line endings", "services:\r\n  db:\r\n    image: postgis/postgis:18-3.6@" + digest + "\r\n    user: postgres\r\n", "postgis/postgis:18-3.6@" + digest},
		{"tag without digest", "    image: postgis/postgis:18-3.6\n", ""},
		{"digest too short", "    image: postgis/postgis:18-3.6@sha256:abab12\n", ""},
		{"another image", "    image: postgres:18@" + digest + "\n", ""},
		{"commented out", "    # image: postgis/postgis:18-3.6@" + digest + "\n", ""},
		{"empty file", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := imageFrom([]byte(tt.compose))
			if tt.want == "" {
				if err == nil {
					t.Fatalf("imageFrom() = %q, want an error", got)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Errorf("imageFrom() = %q, %v, want %q", got, err, tt.want)
			}
		})
	}
}

// The real compose file must keep the PostGIS image pinned, or Start would fail.
func TestComposeFileHasPinnedImage(t *testing.T) {
	t.Parallel()
	compose, err := os.ReadFile(repoRoot() + "/infra/docker-compose.yml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := imageFrom(compose); err != nil {
		t.Error(err)
	}
}

var shared *DB

func TestMain(m *testing.M) {
	d, err := Start(context.Background())
	if err != nil {
		fmt.Fprintln(os.Stderr, "dbtest:", err)
		os.Exit(1)
	}
	shared = d
	code := m.Run()
	d.Close()
	os.Exit(code)
}

func newPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), shared.URL)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// Up, all the way Down and Up again: keeps every Down section working.
func TestMigrationsRoundTrip(t *testing.T) {
	ctx := context.Background()
	p := Provider(t, shared.URL)

	if _, err := p.DownTo(ctx, 0); err != nil {
		t.Fatalf("DownTo(0): %v", err)
	}
	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("Up after down: %v", err)
	}

	pool := newPool(t)
	var exists bool
	if err := pool.QueryRow(ctx, "SELECT to_regclass('places') IS NOT NULL").Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if !exists {
		t.Error("table places does not exist after the round trip")
	}
	var idx string
	if err := pool.QueryRow(ctx, "SELECT indexdef FROM pg_indexes WHERE indexname = 'places_geog_gist'").Scan(&idx); err != nil {
		t.Fatalf("index places_geog_gist: %v", err)
	}
	if !strings.Contains(idx, "gist") || !strings.Contains(idx, "geography") {
		t.Errorf("index = %q, want a GiST index on the geography expression", idx)
	}
}

// The seven columns of migration 00003 are there, with their constraints. All are nullable, except category_slug (NOT NULL since 00004).
func TestProvenanceColumnsAndConstraints(t *testing.T) {
	ctx := context.Background()
	if _, err := Provider(t, shared.URL).Up(ctx); err != nil {
		t.Fatalf("Up: %v", err)
	}
	pool := newPool(t)

	rows, err := pool.Query(ctx, `SELECT column_name, is_nullable FROM information_schema.columns
		WHERE table_name = 'places' AND column_name = ANY($1) ORDER BY column_name`,
		[]string{"source_key", "source_record_id", "sources", "category_slug", "external_updated_at", "ingested_at", "source_label"})
	if err != nil {
		t.Fatal(err)
	}
	cols := map[string]string{}
	for rows.Next() {
		var name, nullable string
		if err := rows.Scan(&name, &nullable); err != nil {
			t.Fatal(err)
		}
		cols[name] = nullable
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(cols) != 7 {
		t.Errorf("new columns found = %v, want 7", cols)
	}
	for name, nullable := range cols {
		if want := map[bool]string{true: "NO", false: "YES"}[name == "category_slug"]; nullable != want {
			t.Errorf("column %s is_nullable = %s, want %s", name, nullable, want)
		}
	}

	for _, c := range []struct{ name, typ string }{
		{"places_no_private_lodging", "c"}, {"places_source_complete", "c"}, {"places_source_unique", "u"},
		{"places_category_slug_check", "c"}, {"places_sources_check", "c"},
	} {
		var typ string
		err := pool.QueryRow(ctx, "SELECT contype::text FROM pg_constraint WHERE conrelid = 'places'::regclass AND conname = $1", c.name).Scan(&typ)
		if err != nil || typ != c.typ {
			t.Errorf("constraint %s: type %q, error %v, want type %q", c.name, typ, err, c.typ)
		}
	}
}

// A row written before 00003 (the old [dev] seed) survives Up to 00003, Down and Up again: the new
// columns are nullable with no default, and Down only drops what 00003 added.
func TestMigration00003KeepsExistingRows(t *testing.T) {
	ctx := context.Background()
	p := Provider(t, shared.URL)
	pool := newPool(t)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, "DELETE FROM places WHERE name = 'kept'")
		if _, err := p.Up(ctx); err != nil {
			t.Errorf("cleanup Up: %v", err)
		}
	})

	if _, err := p.DownTo(ctx, 2); err != nil {
		t.Fatalf("DownTo(2): %v", err)
	}
	if _, err := pool.Exec(ctx, "INSERT INTO places (name, geom) VALUES ('kept', ST_Point(-8.4, 41.5, 4326))"); err != nil {
		t.Fatalf("insert at version 2: %v", err)
	}

	for step := 1; step <= 2; step++ {
		if _, err := p.UpTo(ctx, 3); err != nil { // not 00004: the row has no category
			t.Fatalf("Up (round %d) with a row in the table: %v", step, err)
		}
		var n int
		err := pool.QueryRow(ctx, `SELECT count(*) FROM places WHERE name = 'kept' AND source_key IS NULL AND source_record_id IS NULL
			AND sources IS NULL AND category_slug IS NULL AND external_updated_at IS NULL AND ingested_at IS NULL AND source_label IS NULL`).Scan(&n)
		if err != nil || n != 1 {
			t.Fatalf("after Up (round %d): kept rows with the new columns NULL = %d, %v, want 1", step, n, err)
		}
		if _, err := p.DownTo(ctx, 2); err != nil {
			t.Fatalf("DownTo(2) (round %d): %v", step, err)
		}
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM places WHERE name = 'kept'").Scan(&n); err != nil || n != 1 {
			t.Fatalf("after Down (round %d): kept rows = %d, %v, want 1", step, n, err)
		}
	}
}

// 00004 refuses a place without a category; its Down takes the rule away again and keeps the rows.
func TestMigration00004CategoryNotNull(t *testing.T) {
	ctx := context.Background()
	p := Provider(t, shared.URL)
	pool := newPool(t)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, "DELETE FROM places WHERE name IN ('kept', 'no category')")
		if _, err := p.Up(ctx); err != nil {
			t.Errorf("cleanup Up: %v", err)
		}
	})
	const insert = "INSERT INTO places (name, geom, category_slug) VALUES ($1, ST_Point(-8.4, 41.5, 4326), $2)"

	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("Up: %v", err)
	}
	var pgErr *pgconn.PgError
	if _, err := pool.Exec(ctx, insert, "no category", nil); !errors.As(err, &pgErr) || pgErr.Code != "23502" {
		t.Errorf("insert without a category: error = %v, want SQLSTATE 23502 (not_null_violation)", err)
	}
	if _, err := pool.Exec(ctx, insert, "kept", "eat"); err != nil {
		t.Fatal(err)
	}

	if _, err := p.DownTo(ctx, 3); err != nil {
		t.Fatalf("DownTo(3): %v", err)
	}
	if _, err := pool.Exec(ctx, insert, "no category", nil); err != nil {
		t.Errorf("insert without a category after Down: %v, want none", err)
	}
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM places WHERE name = 'kept' AND category_slug = 'eat'").Scan(&n); err != nil || n != 1 {
		t.Errorf("after Down: kept rows = %d, %v, want 1", n, err)
	}
}
