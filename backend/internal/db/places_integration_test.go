//go:build integration

package db

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/d4vops444/outsy/backend/internal/dbtest"
)

var pool *pgxpool.Pool

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

// run is separate from TestMain so the deferred cleanups run before os.Exit.
func run(m *testing.M) int {
	ctx := context.Background()
	d, err := dbtest.Start(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "db tests:", err)
		return 1
	}
	defer d.Close()

	pool, err = pgxpool.New(ctx, d.URL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "db tests: pool:", err)
		return 1
	}
	defer pool.Close()
	return m.Run()
}

// The centre is the Se of Braga. ST_Point takes (lon, lat).
const (
	centerLon = -8.4270
	centerLat = 41.5503
)

// Deliberately NOT in distance order: the expected order comes from ORDER BY, not from
// the order of insertion (ids).
var seedPlaces = []struct {
	name     string
	lon, lat float64
}{
	{"porto", -8.6110, 41.1496}, // ~47 km: inside the maximum radius
	{"6km-north", -8.4270, 41.6043},
	{"4.5km-east", -8.3730, 41.5503}, // east-west degrees are shorter than north-south ones
	{"lisbon", -9.1393, 38.7223},     // ~320 km: never inside it
	{"1km-north", -8.4270, 41.5593},
	{"swapped", 41.5503, -8.4270}, // lat and lon swapped: another continent
}

// seed fills the table inside tx.
func seed(t *testing.T, tx pgx.Tx) {
	t.Helper()
	for _, p := range seedPlaces {
		if _, err := tx.Exec(context.Background(),
			"INSERT INTO places (name, geom) VALUES ($1, ST_Point($2::float8, $3::float8, 4326))",
			p.name, p.lon, p.lat); err != nil {
			t.Fatalf("insert %s: %v", p.name, err)
		}
	}
}

func names(rows []PlacesWithinRadiusRow) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Name
	}
	return out
}

func TestPlacesWithinRadius(t *testing.T) {
	tests := []struct {
		name    string
		radiusM float64
		limit   int32
		want    []string
	}{
		{"5 km", 5000, 0, []string{"1km-north", "4.5km-east"}},
		{"limit 1", 5000, 1, []string{"1km-north"}},
		{"100 m is empty, not an error", 100, 0, []string{}},
		{"the maximum radius reaches Porto, not Lisbon", MaxRadiusM, 0, []string{"1km-north", "4.5km-east", "6km-north", "porto"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx := dbtest.Tx(t, pool)
			seed(t, tx)

			got, err := New(tx).PlacesNear(context.Background(), centerLon, centerLat, tt.radiusM, tt.limit)
			if err != nil {
				t.Fatalf("PlacesNear() error = %v", err)
			}
			if !slices.Equal(names(got), tt.want) {
				t.Errorf("PlacesNear() = %v, want %v", names(got), tt.want)
			}
		})
	}

	t.Run("distance is in metres and the columns are filled", func(t *testing.T) {
		tx := dbtest.Tx(t, pool)
		seed(t, tx)

		got, err := New(tx).PlacesNear(context.Background(), centerLon, centerLat, 5000, 0)
		if err != nil || len(got) == 0 {
			t.Fatalf("PlacesNear() = %v, %v, want rows", got, err)
		}
		first := got[0]
		if first.DistanceM < 990 || first.DistanceM > 1010 {
			t.Errorf("distance_m = %v, want between 990 and 1010", first.DistanceM)
		}
		if first.ID == 0 || first.Lon != -8.4270 || first.Lat != 41.5593 {
			t.Errorf("row = %+v, want id set, lon -8.4270 and lat 41.5593", first)
		}
		if len(got) == 2 && (got[1].DistanceM < 4400 || got[1].DistanceM > 4600) {
			t.Errorf("4.5km-east distance_m = %v, want about 4500", got[1].DistanceM)
		}
	})

	// Same point, so exactly the same distance: only the "id" in ORDER BY decides. The
	// names are in reverse alphabetical order and a closer place is inserted between them.
	t.Run("equal distances come out by ascending id", func(t *testing.T) {
		tx := dbtest.Tx(t, pool)
		for _, p := range []struct {
			name     string
			lon, lat float64
		}{{"tie-z", -8.4270, 41.5693}, {"1km-north", -8.4270, 41.5593}, {"tie-a", -8.4270, 41.5693}} {
			if _, err := tx.Exec(context.Background(),
				"INSERT INTO places (name, geom) VALUES ($1, ST_Point($2::float8, $3::float8, 4326))",
				p.name, p.lon, p.lat); err != nil {
				t.Fatal(err)
			}
		}

		got, err := New(tx).PlacesNear(context.Background(), centerLon, centerLat, 5000, 0)
		if err != nil {
			t.Fatal(err)
		}
		if want := []string{"1km-north", "tie-z", "tie-a"}; !slices.Equal(names(got), want) {
			t.Fatalf("PlacesNear() = %v, want %v", names(got), want)
		}
		if got[1].DistanceM != got[2].DistanceM || got[1].ID >= got[2].ID {
			t.Errorf("ties = %+v and %+v, want the same distance and ascending id", got[1], got[2])
		}
	})

	// Two ties come out in insertion order even without "id" in ORDER BY. With many ties
	// and a small LIMIT Postgres switches to a top-N heapsort, which is not stable: this
	// is the case that fails if "id" is dropped (checked by hand on a mutated query).
	t.Run("many equal distances and a small limit keep the lowest ids in order", func(t *testing.T) {
		tx := dbtest.Tx(t, pool)
		if _, err := tx.Exec(context.Background(),
			`INSERT INTO places (name, geom)
			 SELECT 't' || g, ST_Point($1::float8, $2::float8, 4326) FROM generate_series(1, 60) g`,
			centerLon, centerLat+0.01); err != nil {
			t.Fatal(err)
		}

		got, err := New(tx).PlacesNear(context.Background(), centerLon, centerLat, 5000, 5)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 5 {
			t.Fatalf("got %d rows, want 5", len(got))
		}
		for i, r := range got {
			if want := fmt.Sprintf("t%d", i+1); r.Name != want {
				t.Fatalf("row %d = %s, want %s (names: %v)", i, r.Name, want, names(got))
			}
		}
	})
}

func TestPlacesNearResultLimits(t *testing.T) {
	tests := []struct {
		name  string
		limit int32
		want  int
	}{
		{"default is 20", 0, DefaultResults},
		{"the maximum is 50", MaxResults, MaxResults},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx := dbtest.Tx(t, pool)
			// 60 places in a line east of the centre, all within about 500 m, inserted from the
			// farthest (g60) to the nearest (g1): ids rise as the distance falls.
			if _, err := tx.Exec(context.Background(),
				`INSERT INTO places (name, geom)
				 SELECT 'g' || g, ST_Point($1::float8 + g * 0.0001, $2::float8, 4326) FROM generate_series(60, 1, -1) g`,
				centerLon, centerLat); err != nil {
				t.Fatal(err)
			}

			got, err := New(tx).PlacesNear(context.Background(), centerLon, centerLat, 1000, tt.limit)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != tt.want {
				t.Fatalf("got %d rows, want %d", len(got), tt.want)
			}
			if !slices.IsSortedFunc(got, func(a, b PlacesWithinRadiusRow) int {
				switch {
				case a.DistanceM < b.DistanceM:
					return -1
				case a.DistanceM > b.DistanceM:
					return 1
				}
				return 0
			}) {
				t.Error("rows are not in ascending distance_m order")
			}
			// LIMIT keeps the nearest rows, not the first ones inserted.
			for i, r := range got {
				if want := fmt.Sprintf("g%d", i+1); r.Name != want {
					t.Fatalf("row %d = %s, want %s", i, r.Name, want)
				}
			}
		})
	}
}

// With seq scans off the planner must pick places_geog_gist: that only happens when
// the WHERE uses the same expression as the index.
func TestPlacesWithinRadiusUsesIndex(t *testing.T) {
	tx := dbtest.Tx(t, pool)
	seed(t, tx)
	ctx := context.Background()
	if _, err := tx.Exec(ctx, "SET LOCAL enable_seqscan = off"); err != nil {
		t.Fatal(err)
	}

	var plan string
	err := tx.QueryRow(ctx, "EXPLAIN (FORMAT JSON) "+placesWithinRadius, centerLon, centerLat, 5000.0, int32(20)).Scan(&plan)
	if err != nil {
		t.Fatalf("EXPLAIN: %v", err)
	}
	if !strings.Contains(plan, "places_geog_gist") {
		t.Errorf("plan does not use places_geog_gist: %s", plan)
	}
}

// The table itself refuses what the application should never insert: a blank name
// and any geometry that is not a WGS84 point. Each case has its own transaction,
// because a failed statement aborts the one it ran in.
func TestPlacesTableConstraints(t *testing.T) {
	tests := []struct {
		name     string
		geom     string // SQL expression for the geom column
		placeNm  string
		wantCode string // SQLSTATE; empty means the insert must work
	}{
		{"valid point", "ST_Point(-8.427, 41.5503, 4326)", "ok", ""},
		{"blank name", "ST_Point(-8.427, 41.5503, 4326)", "  ", "23514"},                          // check_violation
		{"point in SRID 3857", "ST_SetSRID(ST_Point(-938000, 5100000), 3857)", "x", "22023"},      // invalid_parameter_value: typmod
		{"linestring", "ST_GeomFromText('LINESTRING(-8.4 41.5, -8.3 41.6)', 4326)", "x", "22023"}, // same
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx := dbtest.Tx(t, pool)

			_, err := tx.Exec(context.Background(),
				"INSERT INTO places (name, geom) VALUES ($1, "+tt.geom+")", tt.placeNm)

			if tt.wantCode == "" {
				if err != nil {
					t.Fatalf("insert error = %v, want none", err)
				}
				return
			}
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != tt.wantCode {
				t.Errorf("insert error = %v, want SQLSTATE %s", err, tt.wantCode)
			}
		})
	}
}
