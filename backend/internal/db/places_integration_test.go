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
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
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

// The fixtures are shared with the cmd/api tests, so they live in dbtest.
const (
	centerLon = dbtest.CenterLon
	centerLat = dbtest.CenterLat
)

func seed(t *testing.T, tx pgx.Tx) {
	t.Helper()
	dbtest.SeedPlaces(t, tx)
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
				"INSERT INTO places (name, geom, category_slug) VALUES ($1, ST_Point($2::float8, $3::float8, 4326), 'eat')",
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
			`INSERT INTO places (name, geom, category_slug)
			 SELECT 't' || g, ST_Point($1::float8, $2::float8, 4326), 'eat' FROM generate_series(1, 60) g`,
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
				`INSERT INTO places (name, geom, category_slug)
				 SELECT 'g' || g, ST_Point($1::float8 + g * 0.0001, $2::float8, 4326), 'eat' FROM generate_series(60, 1, -1) g`,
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
				"INSERT INTO places (name, geom, category_slug) VALUES ($1, "+tt.geom+", 'eat')", tt.placeNm)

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

// A row from a source, as the importer writes it. The fixtures are invented (src_a,
// dataset_a): no real provider name appears in the repository.
const (
	fullSourceCols = "source_key, source_record_id, sources, source_label"
	goodSources    = `'[{"dataset":"dataset_a","id":"r1","license":"CC-BY-4.0"}]'::jsonb`
)

// sourcesEntries is a jsonb with n valid entries.
func sourcesEntries(n int) string {
	return fmt.Sprintf(`(SELECT jsonb_agg(jsonb_build_object('dataset', 'a', 'id', 'r' || g, 'license', 'c')) FROM generate_series(1, %d) AS g)`, n)
}

// sourcesValue is a one-entry jsonb where key has the SQL text expression value and the other two are valid.
func sourcesValue(key, value string) string {
	return fmt.Sprintf(`jsonb_build_array(jsonb_build_object('dataset', 'a', 'id', 'b', 'license', 'c') || jsonb_build_object('%s', %s))`, key, value)
}

func fullSourceVals(key, recordID, sources, label string) string {
	return key + ", " + recordID + ", " + sources + ", " + label
}

// The new columns and their CHECKs. Each case has its own transaction. The "constraint"
// column names the CHECK that must fire: Postgres tests the CHECKs in name order, so a
// case that breaks one rule must not break another one that sorts earlier.
func TestPlacesProvenanceConstraints(t *testing.T) {
	good := fullSourceVals("'src_a'", "'r1'", goodSources, "'hotel'")
	tests := []struct {
		name       string
		cols, vals string // extra columns of the INSERT; empty means only name and geom
		wantCode   string // SQLSTATE; empty means the insert must work
		constraint string
	}{
		{"only name, geom and category, like the [dev] rows", "", "", "", ""},
		{"category NULL", "category_slug", "NULL", "23502", ""}, // 00004: a NOT NULL error names no constraint
		{"category eat", "category_slug", "'eat'", "", ""},
		{"category cafe", "category_slug", "'cafe'", "", ""},
		{"category nature", "category_slug", "'nature'", "", ""},
		{"category culture", "category_slug", "'culture'", "", ""},
		{"category stay", "category_slug", "'stay'", "", ""},
		{"category do", "category_slug", "'do'", "", ""},
		{"category other is not stored", "category_slug", "'other'", "23514", "places_category_slug_check"},
		{"category in capitals", "category_slug", "'EAT'", "23514", "places_category_slug_check"},
		{"empty category", "category_slug", "''", "23514", "places_category_slug_check"},

		{"complete row from a source", fullSourceCols, good, "", ""},
		{"complete row with external_updated_at and ingested_at",
			fullSourceCols + ", external_updated_at, ingested_at", good + ", now(), now()", "", ""},
		{"source_key without source_record_id", "source_key, sources, source_label",
			"'src_a', " + goodSources + ", 'hotel'", "23514", "places_source_complete"},
		{"source_key without sources", "source_key, source_record_id, source_label",
			"'src_a', 'r1', 'hotel'", "23514", "places_source_complete"},
		{"source_key with an empty sources array", fullSourceCols,
			fullSourceVals("'src_a'", "'r1'", "'[]'::jsonb", "'hotel'"), "23514", "places_source_complete"},
		{"source_key without source_label", "source_key, source_record_id, sources",
			"'src_a', 'r1', " + goodSources, "23514", "places_source_complete"},
		{"empty source_key", fullSourceCols, fullSourceVals("''", "'r1'", goodSources, "'hotel'"), "23514", "places_source_key_check"},
		{"empty source_record_id", fullSourceCols, fullSourceVals("'src_a'", "''", goodSources, "'hotel'"), "23514", "places_source_record_id_check"},

		// ADR 0008: the three labels of private lodging are refused, with or without a source.
		{"guest_house", fullSourceCols, fullSourceVals("'src_a'", "'r1'", goodSources, "'guest_house'"), "23514", "places_no_private_lodging"},
		{"holiday_rental_home", fullSourceCols, fullSourceVals("'src_a'", "'r1'", goodSources, "'holiday_rental_home'"), "23514", "places_no_private_lodging"},
		{"private_lodging", fullSourceCols, fullSourceVals("'src_a'", "'r1'", goodSources, "'private_lodging'"), "23514", "places_no_private_lodging"},
		{"guest_house without source_key", "source_label", "'guest_house'", "23514", "places_no_private_lodging"},
		{"holiday_rental_home without source_key", "source_label", "'holiday_rental_home'", "23514", "places_no_private_lodging"},
		{"private_lodging without source_key", "source_label", "'private_lodging'", "23514", "places_no_private_lodging"},
		{"lodging is not guest_house (exact match)", "source_label", "'lodging'", "", ""},
		{"guest_houses is not guest_house (exact match)", "source_label", "'guest_houses'", "", ""},
		{"label in capitals", "source_label", "'Hotel'", "23514", "places_source_label_check"},
		{"label with a pipe", "source_label", "'a|b'", "23514", "places_source_label_check"},
		{"empty label", "source_label", "''", "23514", "places_source_label_check"},

		// D4: sources holds attribution only, never the raw record.
		// Every element must have all three keys, as text, and no other key.
		{"sources with three text keys", "sources", `'[{"dataset":"a","id":"b","license":"c"}]'::jsonb`, "", ""},
		{"sources with two full entries", "sources", `'[{"dataset":"a","id":"b","license":"c"},{"dataset":"d","id":"e","license":"f"}]'::jsonb`, "", ""},
		{"sources with an empty object", "sources", `'[{}]'::jsonb`, "23514", "places_sources_check"},
		{"sources with only dataset", "sources", `'[{"dataset":"a"}]'::jsonb`, "23514", "places_sources_check"},
		{"sources without id", "sources", `'[{"dataset":"a","license":"c"}]'::jsonb`, "23514", "places_sources_check"},
		{"sources without license", "sources", `'[{"dataset":"a","id":"b"}]'::jsonb`, "23514", "places_sources_check"},
		{"sources without dataset", "sources", `'[{"id":"b","license":"c"}]'::jsonb`, "23514", "places_sources_check"},
		{"sources with an extra key", "sources", `'[{"dataset":"a","id":"b","license":"c","phone":"x"}]'::jsonb`, "23514", "places_sources_check"},
		{"sources with a null value", "sources", `'[{"dataset":"a","id":"b","license":null}]'::jsonb`, "23514", "places_sources_check"},
		{"sources with a number id", "sources", `'[{"dataset":"a","id":1,"license":"c"}]'::jsonb`, "23514", "places_sources_check"},
		{"sources with a full entry and an incomplete one", "sources", `'[{"dataset":"a","id":"b","license":"c"},{"dataset":"d"}]'::jsonb`, "23514", "places_sources_check"},
		{"sources with a full entry and a bad one", "sources", `'[{"dataset":"a","id":"b","license":"c"},{"phone":"x"}]'::jsonb`, "23514", "places_sources_check"},
		{"sources with a full entry and a number", "sources", `'[{"dataset":"a","id":"b","license":"c"},1]'::jsonb`, "23514", "places_sources_check"},
		{"sources as an object", "sources", `'{}'::jsonb`, "23514", "places_sources_check"},
		{"sources as a string", "sources", `'"x"'::jsonb`, "23514", "places_sources_check"},
		{"sources as JSON null", "sources", `'null'::jsonb`, "23514", "places_sources_check"},
		{"sources with a number in the array", "sources", `'[1]'::jsonb`, "23514", "places_sources_check"},
		{"sources with a phone key", "sources", `'[{"phone":"x"}]'::jsonb`, "23514", "places_sources_check"},
		{"sources with a nested value", "sources", `'[{"dataset":{"x":"y"},"id":"b","license":"c"}]'::jsonb`, "23514", "places_sources_check"},
		{"sources as an array in an array", "sources", `'[[{"dataset":"a","id":"b","license":"c"}]]'::jsonb`, "23514", "places_sources_check"},
		{"sources with a null element", "sources", `'[null]'::jsonb`, "23514", "places_sources_check"},

		// M1: size of the array and content of the values.
		{"sources empty array", "sources", `'[]'::jsonb`, "23514", "places_sources_check"},
		{"sources with 8 entries", "sources", sourcesEntries(8), "", ""},
		{"sources with 9 entries", "sources", sourcesEntries(9), "23514", "places_sources_check"},
		{"sources with real-looking ids", "sources",
			`'[{"dataset":"dataset_a","id":"node/123:v2","license":"CDLA-Permissive-2.0"},{"dataset":"b.c","id":"0a1B2c","license":"GPL-2.0+"},{"dataset":"d","id":"e","license":"Apache-2.0"}]'::jsonb`, "", ""},
		{"sources with a 128 character id", "sources", sourcesValue("id", "repeat('x', 128)"), "", ""},
		{"sources with a 129 character id", "sources", sourcesValue("id", "repeat('x', 129)"), "23514", "places_sources_check"},
		{"sources with a 129 character dataset", "sources", sourcesValue("dataset", "repeat('x', 129)"), "23514", "places_sources_check"},
		{"sources with a 129 character license", "sources", sourcesValue("license", "repeat('x', 129)"), "23514", "places_sources_check"},
		{"sources with an empty dataset", "sources", sourcesValue("dataset", "''"), "23514", "places_sources_check"},
		{"sources with an empty id", "sources", sourcesValue("id", "''"), "23514", "places_sources_check"},
		{"sources with an empty license", "sources", sourcesValue("license", "''"), "23514", "places_sources_check"},
		{"sources with all values empty", "sources", `'[{"dataset":"","id":"","license":""}]'::jsonb`, "23514", "places_sources_check"},
		{"sources with a record in the id", "sources", `'[{"dataset":"a","id":"{\"phone\":\"x\"}","license":"c"}]'::jsonb`, "23514", "places_sources_check"},
		{"sources with a brace in the id", "sources", sourcesValue("id", "'a{b'"), "23514", "places_sources_check"},
		{"sources with a quote in the id", "sources", sourcesValue("id", `'a"b'`), "23514", "places_sources_check"},
		{"sources with a comma in the license", "sources", sourcesValue("license", "'a,b'"), "23514", "places_sources_check"},
		{"sources with a space in the dataset", "sources", sourcesValue("dataset", "'a b'"), "23514", "places_sources_check"},
		{"sources with a newline at the end of the id", "sources", `'[{"dataset":"a","id":"b\n","license":"c"}]'::jsonb`, "23514", "places_sources_check"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx := dbtest.Tx(t, pool)
			// category_slug is NOT NULL (00004): every row has one, except in the cases that test it.
			cols, vals := "category_slug", "'eat'"
			switch {
			case tt.cols == "category_slug":
				vals = tt.vals
			case tt.cols != "":
				cols, vals = cols+", "+tt.cols, vals+", "+tt.vals
			}
			q := "INSERT INTO places (name, geom, " + cols + ") VALUES ('x', ST_Point(-8.427, 41.5503, 4326), " + vals + ")"

			_, err := tx.Exec(context.Background(), q)

			if tt.wantCode == "" {
				if err != nil {
					t.Fatalf("insert error = %v, want none", err)
				}
				return
			}
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != tt.wantCode || pgErr.ConstraintName != tt.constraint {
				t.Errorf("insert error = %v, want SQLSTATE %s on %s", err, tt.wantCode, tt.constraint)
			}
		})
	}
}

// (source_key, source_record_id) is a plain UNIQUE: NULLs are distinct, so the [dev]
// rows and hand-made rows never collide, and only a real repeated key fails.
func TestPlacesSourceUnique(t *testing.T) {
	type key struct{ source, record string } // "" means SQL NULL
	tests := []struct {
		name     string
		rows     []key
		wantCode string // SQLSTATE of the last insert; empty means all must work
	}{
		{"two rows without a source", []key{{"", ""}, {"", ""}}, ""},
		{"two rows with a NULL source_key and the same record", []key{{"", "r1"}, {"", "r1"}}, ""},
		{"the same source and record twice", []key{{"src_a", "r1"}, {"src_a", "r1"}}, "23505"},
		{"the same record in two sources", []key{{"src_a", "r1"}, {"src_b", "r1"}}, ""},
		{"two records in the same source", []key{{"src_a", "r1"}, {"src_a", "r2"}}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx := dbtest.Tx(t, pool)
			var err error
			for _, r := range tt.rows {
				// A source_key needs the rest of the row (places_source_complete); without it, only the record id.
				q := "INSERT INTO places (name, geom, category_slug, source_record_id) VALUES ('x', ST_Point(-8.4, 41.5, 4326), 'eat', NULLIF($1, ''))"
				args := []any{r.record}
				if r.source != "" {
					q = "INSERT INTO places (name, geom, category_slug, source_key, source_record_id, sources, source_label) VALUES ('x', ST_Point(-8.4, 41.5, 4326), 'eat', $1, $2, " + goodSources + ", 'hotel')"
					args = []any{r.source, r.record}
				}
				if _, err = tx.Exec(context.Background(), q, args...); err != nil {
					break
				}
			}
			if tt.wantCode == "" {
				if err != nil {
					t.Fatalf("insert error = %v, want none", err)
				}
				return
			}
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != tt.wantCode || pgErr.ConstraintName != "places_source_unique" {
				t.Errorf("insert error = %v, want SQLSTATE %s on places_source_unique", err, tt.wantCode)
			}
		})
	}
}

func upsertParams(key, record, name string) UpsertPlaceParams {
	return UpsertPlaceParams{
		Name: name, Lon: centerLon, Lat: centerLat,
		CategorySlug: "eat", SourceKey: key, SourceRecordID: record, SourceLabel: "restaurant",
		Sources: []byte(`[{"dataset":"dataset_a","id":"` + record + `","license":"CC-BY-4.0"}]`),
	}
}

func TestUpsertPlace(t *testing.T) {
	ctx := context.Background()

	t.Run("insert, then the same key updates the same row", func(t *testing.T) {
		tx := dbtest.Tx(t, pool)
		q := New(tx)

		r1, err := q.UpsertPlace(ctx, upsertParams("src_a", "r1", "first"))
		if err != nil || r1.ID == 0 || !r1.Inserted {
			t.Fatalf("first UpsertPlace() = %+v, %v, want an id and inserted", r1, err)
		}
		updated := upsertParams("src_a", "r1", "second")
		updated.CategorySlug = "cafe"
		updated.Sources = []byte(`[{"dataset":"dataset_b","id":"r1","license":"ODbL-1.0"}]`)
		r2, err := q.UpsertPlace(ctx, updated)
		if err != nil {
			t.Fatalf("second UpsertPlace() error = %v", err)
		}
		if r2.ID != r1.ID || r2.Inserted {
			t.Errorf("second result = %+v, want the same id %d and not inserted", r2, r1.ID)
		}

		var (
			n                    int
			name, category       string
			sources              string
			ingestedAtIsNotNull  bool
			externalUpdatedIsNil bool
		)
		err = tx.QueryRow(ctx, `SELECT count(*), max(name), max(category_slug), max(sources::text),
			bool_and(ingested_at IS NOT NULL), bool_and(external_updated_at IS NULL) FROM places`).
			Scan(&n, &name, &category, &sources, &ingestedAtIsNotNull, &externalUpdatedIsNil)
		if err != nil {
			t.Fatal(err)
		}
		if n != 1 || name != "second" || category != "cafe" || !strings.Contains(sources, "dataset_b") {
			t.Errorf("row = (%d rows, %q, %q, %s), want one row with the second values", n, name, category, sources)
		}
		if !ingestedAtIsNotNull || !externalUpdatedIsNil {
			t.Errorf("ingested_at set = %v, external_updated_at NULL = %v, want true and true", ingestedAtIsNotNull, externalUpdatedIsNil)
		}
	})

	t.Run("another record or another source is another row", func(t *testing.T) {
		tx := dbtest.Tx(t, pool)
		q := New(tx)
		seen := map[int64]bool{}
		for _, k := range [][2]string{{"src_a", "r1"}, {"src_a", "r2"}, {"src_b", "r1"}} {
			r, err := q.UpsertPlace(ctx, upsertParams(k[0], k[1], "p"))
			if err != nil {
				t.Fatal(err)
			}
			seen[r.ID] = true
		}
		if len(seen) != 3 {
			t.Errorf("distinct ids = %d, want 3", len(seen))
		}
	})

	t.Run("external_updated_at is stored when given", func(t *testing.T) {
		tx := dbtest.Tx(t, pool)
		p := upsertParams("src_a", "r1", "p")
		want := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
		p.ExternalUpdatedAt = pgtype.Timestamptz{Time: want, Valid: true}
		if _, err := New(tx).UpsertPlace(ctx, p); err != nil {
			t.Fatal(err)
		}
		var got time.Time
		if err := tx.QueryRow(ctx, "SELECT external_updated_at FROM places").Scan(&got); err != nil {
			t.Fatal(err)
		}
		if !got.Equal(want) {
			t.Errorf("external_updated_at = %v, want %v", got, want)
		}
	})

	// ST_Point takes (lon, lat). With the right order the place is at the Se of Braga;
	// with the two swapped it would be on another continent.
	t.Run("longitude and latitude are written in the right order", func(t *testing.T) {
		tx := dbtest.Tx(t, pool)
		q := New(tx)
		if _, err := q.UpsertPlace(ctx, upsertParams("src_a", "right", "right")); err != nil {
			t.Fatal(err)
		}
		swapped := upsertParams("src_a", "swapped", "swapped")
		swapped.Lon, swapped.Lat = centerLat, centerLon
		if _, err := q.UpsertPlace(ctx, swapped); err != nil {
			t.Fatal(err)
		}

		var x, y float64
		if err := tx.QueryRow(ctx, "SELECT ST_X(geom), ST_Y(geom) FROM places WHERE name = 'right'").Scan(&x, &y); err != nil {
			t.Fatal(err)
		}
		if x != centerLon || y != centerLat {
			t.Errorf("ST_X, ST_Y = %v, %v, want %v, %v", x, y, centerLon, centerLat)
		}
		got, err := q.PlacesNear(ctx, centerLon, centerLat, 5000, 0)
		if err != nil {
			t.Fatal(err)
		}
		if want := []string{"right"}; !slices.Equal(names(got), want) {
			t.Fatalf("PlacesNear() = %v, want %v", names(got), want)
		}
		if got[0].DistanceM >= 1 {
			t.Errorf("distance_m = %v, want under 1 m", got[0].DistanceM)
		}
	})

	t.Run("private lodging labels are refused and nothing is stored", func(t *testing.T) {
		for _, label := range []string{"guest_house", "holiday_rental_home", "private_lodging"} {
			t.Run(label, func(t *testing.T) {
				tx := dbtest.Tx(t, pool)
				sp, err := tx.Begin(ctx) // a savepoint: the failure must not abort tx
				if err != nil {
					t.Fatal(err)
				}
				p := upsertParams("src_a", "r1", "home")
				p.SourceLabel = label

				_, err = New(sp).UpsertPlace(ctx, p)

				var pgErr *pgconn.PgError
				if !errors.As(err, &pgErr) || pgErr.Code != "23514" || pgErr.ConstraintName != "places_no_private_lodging" {
					t.Fatalf("UpsertPlace() error = %v, want SQLSTATE 23514 on places_no_private_lodging", err)
				}
				if err := sp.Rollback(ctx); err != nil {
					t.Fatal(err)
				}
				var n int
				if err := tx.QueryRow(ctx, "SELECT count(*) FROM places").Scan(&n); err != nil || n != 0 {
					t.Errorf("rows after the refused upsert = %d, %v, want 0", n, err)
				}
			})
		}
	})
}

// The DO UPDATE guard: an older extraction never replaces newer data. A blocked update
// returns pgx.ErrNoRows (RETURNING has no row) and leaves the row untouched.
func TestUpsertPlaceKeepsNewerData(t *testing.T) {
	ctx := context.Background()
	day := func(d int) pgtype.Timestamptz {
		return pgtype.Timestamptz{Time: time.Date(2026, 3, d, 12, 0, 0, 0, time.UTC), Valid: true}
	}
	var null pgtype.Timestamptz
	tests := []struct {
		name         string
		stored, next pgtype.Timestamptz
		wantUpdated  bool
	}{
		{"older is blocked", day(10), day(9), false},
		{"equal updates", day(10), day(10), true},
		{"newer updates", day(10), day(11), true},
		{"stored NULL, new set: updates", null, day(9), true},
		{"stored set, new NULL: updates the fields and keeps the date", day(10), null, true},
		{"both NULL: updates", null, null, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx := dbtest.Tx(t, pool)
			q := New(tx)
			first := upsertParams("src_a", "r1", "old")
			first.ExternalUpdatedAt = tt.stored
			r1, err := q.UpsertPlace(ctx, first)
			if err != nil {
				t.Fatal(err)
			}
			id1 := r1.ID
			next := upsertParams("src_a", "r1", "new")
			next.Lon += 0.01
			next.CategorySlug = "cafe"
			next.Sources = []byte(`[{"dataset":"dataset_b","id":"r1","license":"ODbL-1.0"}]`)
			next.ExternalUpdatedAt = tt.next

			r2, err := q.UpsertPlace(ctx, next)
			id2 := r2.ID

			wantName, wantLon, wantCategory, wantDataset, wantDate := "old", centerLon, "eat", "dataset_a", tt.stored
			if tt.wantUpdated {
				if err != nil || id2 != id1 {
					t.Fatalf("UpsertPlace() = %d, %v, want the same id %d and no error", id2, err, id1)
				}
				wantName, wantLon, wantCategory, wantDataset = "new", centerLon+0.01, "cafe", "dataset_b"
				if tt.next.Valid { // a NULL new date keeps the stored one (COALESCE)
					wantDate = tt.next
				}
			} else if !errors.Is(err, pgx.ErrNoRows) {
				t.Fatalf("UpsertPlace() error = %v, want pgx.ErrNoRows (ignored, the stored row is newer)", err)
			}

			var (
				name, category, sources string
				lon                     float64
				date                    pgtype.Timestamptz
				n                       int
			)
			err = tx.QueryRow(ctx, `SELECT name, ST_X(geom), category_slug, sources::text, external_updated_at, count(*) OVER ()
				FROM places`).Scan(&name, &lon, &category, &sources, &date, &n)
			if err != nil {
				t.Fatal(err)
			}
			if n != 1 || name != wantName || lon != wantLon || category != wantCategory || !strings.Contains(sources, wantDataset) {
				t.Errorf("row = (%d rows, %q, lon %v, %q, %s), want (1, %q, %v, %q, %s)", n, name, lon, category, sources, wantName, wantLon, wantCategory, wantDataset)
			}
			if date.Valid != wantDate.Valid || !date.Time.Equal(wantDate.Time) {
				t.Errorf("external_updated_at = %+v, want %+v", date, wantDate)
			}
		})
	}
}

// The DO UPDATE branch writes through the same CHECKs: an existing hotel cannot become a
// guest house, and the failed update leaves it as it was.
func TestUpsertPlaceUpdateToPrivateLodgingFails(t *testing.T) {
	ctx := context.Background()
	tx := dbtest.Tx(t, pool)
	hotel := upsertParams("src_a", "r1", "hotel place")
	hotel.SourceLabel = "hotel"
	if _, err := New(tx).UpsertPlace(ctx, hotel); err != nil {
		t.Fatal(err)
	}
	sp, err := tx.Begin(ctx) // a savepoint: the failure must not abort tx
	if err != nil {
		t.Fatal(err)
	}
	home := upsertParams("src_a", "r1", "now a home")
	home.SourceLabel = "guest_house"

	_, err = New(sp).UpsertPlace(ctx, home)

	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23514" || pgErr.ConstraintName != "places_no_private_lodging" {
		t.Fatalf("UpsertPlace() error = %v, want SQLSTATE 23514 on places_no_private_lodging", err)
	}
	if err := sp.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	var name, label string
	var n int
	if err := tx.QueryRow(ctx, "SELECT name, source_label, count(*) OVER () FROM places").Scan(&name, &label, &n); err != nil {
		t.Fatal(err)
	}
	if n != 1 || name != "hotel place" || label != "hotel" {
		t.Errorf("row = (%d rows, %q, %q), want (1, hotel place, hotel)", n, name, label)
	}
}

// UpsertPlaces is UpsertPlace for many rows in one round trip. A batch sent on the pool is one
// implicit transaction, so these tests commit: they use the pool, not a rolled-back transaction,
// and delete their rows at the end (the other tests count the whole table).
func TestUpsertPlacesBatch(t *testing.T) {
	ctx := context.Background()
	clean := func() {
		if _, err := pool.Exec(ctx, "DELETE FROM places WHERE source_key LIKE 'src_batch%'"); err != nil {
			t.Error(err)
		}
	}
	clean()
	t.Cleanup(clean)
	day := func(d int) pgtype.Timestamptz {
		return pgtype.Timestamptz{Time: time.Date(2026, 3, d, 12, 0, 0, 0, time.UTC), Valid: true}
	}

	t.Run("same results as UpsertPlace: inserted, updated, ignored as older", func(t *testing.T) {
		defer clean()
		stored := upsertParams("src_batch", "r2", "stored")
		stored.ExternalUpdatedAt = day(10)
		first, err := New(pool).UpsertPlace(ctx, stored)
		if err != nil || !first.Inserted {
			t.Fatalf("setup: %+v, %v", first, err)
		}
		a := upsertParams("src_batch", "r1", "a")
		older := upsertParams("src_batch", "r2", "older")
		older.ExternalUpdatedAt = day(9)
		c := upsertParams("src_batch", "r3", "c")
		a2 := upsertParams("src_batch", "r1", "a again") // the same key twice in one batch

		got, err := UpsertPlaces(ctx, pool, []UpsertPlaceParams{a, older, c, a2})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 4 || !got[0].Inserted || got[0].ID == 0 || !got[1].Ignored || !got[2].Inserted ||
			got[3].Inserted || got[3].Ignored || got[3].ID != got[0].ID {
			t.Fatalf("results = %+v", got)
		}
		var names []string
		rows, err := pool.Query(ctx, "SELECT name FROM places WHERE source_key = 'src_batch' ORDER BY source_record_id")
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var n string
			if err := rows.Scan(&n); err != nil {
				t.Fatal(err)
			}
			names = append(names, n)
		}
		if want := []string{"a again", "stored", "c"}; !slices.Equal(names, want) {
			t.Errorf("names = %v, want %v (the older row is untouched)", names, want)
		}
	})

	t.Run("a refused row fails the batch and nothing of it is written", func(t *testing.T) {
		defer clean()
		good := upsertParams("src_batch2", "r1", "good")
		bad := upsertParams("src_batch2", "r2", "bad")
		bad.SourceLabel = "guest_house"
		after := upsertParams("src_batch2", "r3", "after")

		got, err := UpsertPlaces(ctx, pool, []UpsertPlaceParams{good, bad, after})

		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23514" || pgErr.ConstraintName != "places_no_private_lodging" || got != nil {
			t.Fatalf("UpsertPlaces() = %v, %v, want SQLSTATE 23514 on places_no_private_lodging and no results", got, err)
		}
		var n int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM places WHERE source_key = 'src_batch2'").Scan(&n); err != nil || n != 0 {
			t.Errorf("rows after the failed batch = %d, %v, want 0 (the good row before it was rolled back too)", n, err)
		}
	})

	t.Run("an empty batch does nothing", func(t *testing.T) {
		if got, err := UpsertPlaces(ctx, pool, nil); got != nil || err != nil {
			t.Errorf("UpsertPlaces(nil) = %v, %v", got, err)
		}
	})
}

// geoJSONBox is a Polygon (counter-clockwise, closed) around the given limits.
func geoJSONBox(minLon, minLat, maxLon, maxLat float64) string {
	return fmt.Sprintf(`{"type":"Polygon","coordinates":[[[%v,%v],[%v,%v],[%v,%v],[%v,%v],[%v,%v]]]}`,
		minLon, minLat, maxLon, minLat, maxLon, maxLat, minLon, maxLat, minLon, minLat)
}

// A box that holds the three nearest places of the seed (1 km north, 4.5 km east, 6 km north of the centre)
// and neither Porto nor Lisbon.
var areaAroundCenter = geoJSONBox(centerLon-0.06, centerLat-0.02, centerLon+0.06, centerLat+0.06)

func TestPlacesInArea(t *testing.T) {
	ctx := context.Background()
	r5000 := 5000.0
	tests := []struct {
		name   string
		area   string
		radius *float64
		limit  int32
		want   []string
	}{
		{"the places inside, nearest first", areaAroundCenter, nil, 0, []string{"1km-north", "4.5km-east", "6km-north"}},
		{"a radius is one more condition", areaAroundCenter, &r5000, 0, []string{"1km-north", "4.5km-east"}},
		{"limit", areaAroundCenter, nil, 2, []string{"1km-north", "4.5km-east"}},
		{"an area with no places is [], not an error", geoJSONBox(-7.0, 40.0, -6.9, 40.1), nil, 0, []string{}},
		{"a hole leaves a place out", `{"type":"MultiPolygon","coordinates":[[` + holeAround() + `]]}`, nil, 0, []string{"4.5km-east", "6km-north"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx := dbtest.Tx(t, pool)
			seed(t, tx)

			got, err := New(tx).PlacesInArea(ctx, tt.area, centerLon, centerLat, tt.radius, tt.limit)
			if err != nil {
				t.Fatalf("PlacesInArea() error = %v", err)
			}
			if !slices.Equal(names(got), tt.want) {
				t.Errorf("PlacesInArea() = %v, want %v", names(got), tt.want)
			}
		})
	}

	// ST_Covers includes the boundary: a place exactly on the edge is inside.
	t.Run("a place on the edge is inside", func(t *testing.T) {
		tx := dbtest.Tx(t, pool)
		seed(t, tx)
		var lat float64
		if err := tx.QueryRow(ctx, "SELECT ST_Y(geom) FROM places WHERE name = '1km-north'").Scan(&lat); err != nil {
			t.Fatal(err)
		}
		area := geoJSONBox(centerLon-0.01, centerLat-0.01, centerLon+0.01, lat) // its north edge is the place

		got, err := New(tx).PlacesInArea(ctx, area, centerLon, centerLat, nil, 0)
		if err != nil || !slices.Equal(names(got), []string{"1km-north"}) {
			t.Errorf("PlacesInArea() = %v, %v, want [1km-north]", names(got), err)
		}
	})

	t.Run("the columns are filled and the distance is in metres", func(t *testing.T) {
		tx := dbtest.Tx(t, pool)
		seed(t, tx)
		got, err := New(tx).PlacesInArea(ctx, areaAroundCenter, centerLon, centerLat, nil, 0)
		if err != nil || len(got) == 0 {
			t.Fatalf("PlacesInArea() = %v, %v, want rows", got, err)
		}
		if g := got[0]; g.ID == 0 || g.Category == "" || g.DistanceM < 900 || g.DistanceM > 1100 {
			t.Errorf("first row = %+v, want an id, a category and about 1000 m", g)
		}
	})

	t.Run("the arguments are checked before the query", func(t *testing.T) {
		tx := dbtest.Tx(t, pool)
		zero, huge := 0.0, float64(MaxRadiusM)+1
		for name, tt := range map[string]struct {
			area   string
			lat    float64
			radius *float64
			limit  int32
			want   error
		}{
			"empty area":     {"", centerLat, nil, 0, ErrInvalidArea},
			"radius 0":       {areaAroundCenter, centerLat, &zero, 0, ErrInvalidRadius},
			"radius too big": {areaAroundCenter, centerLat, &huge, 0, ErrInvalidRadius},
			"limit too big":  {areaAroundCenter, centerLat, nil, MaxResults + 1, ErrInvalidLimit},
			"limit negative": {areaAroundCenter, centerLat, nil, -1, ErrInvalidLimit},
			"latitude 91":    {areaAroundCenter, 91, nil, 0, ErrInvalidCoordinates},
		} {
			if _, err := New(tx).PlacesInArea(ctx, tt.area, centerLon, tt.lat, tt.radius, tt.limit); !errors.Is(err, tt.want) {
				t.Errorf("%s: error = %v, want %v", name, err, tt.want)
			}
		}
	})

	// A GeoJSON that is not one fails in the database; the error must not be mistaken for an empty result.
	t.Run("a malformed area is an error", func(t *testing.T) {
		tx := dbtest.Tx(t, pool)
		if _, err := New(tx).PlacesInArea(ctx, `{"type":"Polygon","coordinates":"x"}`, centerLon, centerLat, nil, 0); err == nil {
			t.Error("PlacesInArea() error = nil, want an error")
		}
	})
}

// holeAround is a polygon that covers the whole box with a hole where the place 1 km north of the centre is.
func holeAround() string {
	outer := `[[` + fmt.Sprintf("%v,%v", centerLon-0.06, centerLat-0.02) + `],[` + fmt.Sprintf("%v,%v", centerLon+0.06, centerLat-0.02) +
		`],[` + fmt.Sprintf("%v,%v", centerLon+0.06, centerLat+0.06) + `],[` + fmt.Sprintf("%v,%v", centerLon-0.06, centerLat+0.06) +
		`],[` + fmt.Sprintf("%v,%v", centerLon-0.06, centerLat-0.02) + `]]`
	// 1 km north is about 0.009 degrees: the hole is 0.004 around it.
	n := centerLat + 0.009
	hole := fmt.Sprintf(`[[%v,%v],[%v,%v],[%v,%v],[%v,%v],[%v,%v]]`,
		centerLon-0.004, n-0.004, centerLon-0.004, n+0.004, centerLon+0.004, n+0.004, centerLon+0.004, n-0.004, centerLon-0.004, n-0.004)
	return outer + "," + hole
}

// With seq scans off the planner must pick places_geog_gist for the "&&" prefilter. It only can when the
// WHERE uses the same expression as the index (geom::geography), which is why the query is written as it is.
func TestPlacesWithinAreaUsesIndex(t *testing.T) {
	tx := dbtest.Tx(t, pool)
	seed(t, tx)
	ctx := context.Background()
	if _, err := tx.Exec(ctx, "SET LOCAL enable_seqscan = off"); err != nil {
		t.Fatal(err)
	}

	var plan string
	err := tx.QueryRow(ctx, "EXPLAIN (FORMAT JSON) "+placesWithinArea, centerLon, centerLat, 5000.0, int32(20), areaAroundCenter).Scan(&plan)
	if err != nil {
		t.Fatalf("EXPLAIN: %v", err)
	}
	if !strings.Contains(plan, "places_geog_gist") {
		t.Errorf("plan does not use places_geog_gist: %s", plan)
	}
}
