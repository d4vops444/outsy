//go:build integration

package dbtest

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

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
