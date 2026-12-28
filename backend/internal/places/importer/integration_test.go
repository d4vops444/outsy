//go:build integration

package importer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/d4vops444/outsy/backend/internal/dbtest"
	"github.com/d4vops444/outsy/backend/internal/places"
)

// These tests run the whole path on a real PostGIS: Validate, the batches, UpsertPlace and the
// CHECKs of migration 00003. They commit, so every test starts with an empty table.

var pool *pgxpool.Pool

func TestMain(m *testing.M) { os.Exit(runMain(m)) }

func runMain(m *testing.M) int {
	ctx := context.Background()
	d, err := dbtest.Start(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "importer tests:", err)
		return 1
	}
	defer d.Close()
	if pool, err = pgxpool.New(ctx, d.URL); err != nil {
		fmt.Fprintln(os.Stderr, "importer tests: pool:", err)
		return 1
	}
	defer pool.Close()
	return m.Run()
}

func reset(t *testing.T) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), "DELETE FROM places"); err != nil {
		t.Fatal(err)
	}
}

func doRun(t *testing.T, ls []string) (Report, error) {
	t.Helper()
	return Run(context.Background(), lines(ls...), PGStore{Pool: pool}, testOpts())
}

// dbRow is a row of places, without ingested_at (rewritten by every run) and with its id.
type dbRow struct {
	ID       int64
	Key, Rec string
	Name     string
	Lon, Lat float64
	Category string
	Label    string
	Sources  string
	Updated  string // RFC 3339 UTC, "" for NULL
}

func readRows(t *testing.T, where string) []dbRow {
	t.Helper()
	rs, err := pool.Query(context.Background(), `SELECT id, source_key, source_record_id, name, ST_X(geom), ST_Y(geom),
		category_slug, source_label, sources::text, COALESCE(to_char(external_updated_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '')
		FROM places WHERE source_key IS NOT NULL AND `+where+` ORDER BY source_record_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	var out []dbRow
	for rs.Next() {
		var r dbRow
		if err := rs.Scan(&r.ID, &r.Key, &r.Rec, &r.Name, &r.Lon, &r.Lat, &r.Category, &r.Label, &r.Sources, &r.Updated); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	if err := rs.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func count(t *testing.T, where string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM places WHERE "+where).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// six accepted records, one per category, each at its own point, plus the rejected kinds.
func roundTripLines() (accepted, rejected []string) {
	at := func(n int, label string, hier []string, name string, conf float64) string {
		return with(n, func(m map[string]any) {
			m["label"], m["hierarchy"], m["name"], m["confidence"] = label, hier, name, conf
			m["lon"], m["lat"] = -8.50+float64(n)*0.01, 41.40+float64(n)*0.02 // lon and lat differ and are not interchangeable
		})
	}
	accepted = []string{
		at(1, "restaurant", []string{"food_and_drink"}, "Casa Um", 0.8),
		at(2, "coffee_shop", []string{"food_and_drink", "cafe", "coffee_shop"}, "Cafe Dois", 0.9),
		// an unmapped primary label: the category comes from the parent (nature), with the nature threshold
		at(3, "some_new_trail", []string{"geographic_entities", "some_new_trail"}, "Trilho Tres", 0.5),
		at(4, "museum", nil, "Museu Quatro", 0.9),
		at(5, "hotel", []string{"lodging", "hotel"}, "Hotel Cinco", 0.9),
		at(6, "gym", nil, "Ginasio Seis", 0.9),
	}
	rejected = []string{
		with(7, func(m map[string]any) { m["label"], m["hierarchy"] = "bed_and_breakfast", []string{"lodging"} }),
		with(8, func(m map[string]any) { m["label"], m["hierarchy"] = "guest_house", []string{"lodging"} }),
		with(9, func(m map[string]any) { m["name"] = "[dev] Fake" }),
		with(10, func(m map[string]any) { m["phone"] = "x" }),
		with(11, func(m map[string]any) { m["confidence"] = 0.1 }),
		with(12, func(m map[string]any) {
			m["sources"] = []map[string]string{{"dataset": "dataset_z", "id": "rec_12", "license": "CC0-1.0"}}
		}),
	}
	return accepted, rejected
}

// T3: Validate -> UpsertPlace on a real database. Every stored field is checked.
func TestRoundTrip(t *testing.T) {
	reset(t)
	accepted, rejected := roundTripLines()
	rep, err := doRun(t, append(append([]string{}, accepted...), rejected...))
	if err != nil {
		t.Fatal(err)
	}
	if rep.Lines != 12 || rep.Accepted != 6 || rep.Rejected != 6 || rep.Inserted != 6 || rep.Updated != 0 || rep.DBErrors != 0 {
		t.Fatalf("report = %+v", rep)
	}
	if rep.ExitCode(nil) != ExitOK {
		t.Errorf("exit code = %d, want %d", rep.ExitCode(nil), ExitOK)
	}
	for reason, want := range map[string]int{"unlisted_stay_label": 1, "private_lodging": 1, "dev_name": 1, "unknown_field": 1, "low_confidence": 1, "source_key_mismatch": 1} {
		if rep.Reasons[reason] != want {
			t.Errorf("reason %s = %d, want %d", reason, rep.Reasons[reason], want)
		}
	}

	rows := readRows(t, "true")
	want := []struct {
		name, category, label string
	}{
		{"Casa Um", "eat", "restaurant"}, {"Cafe Dois", "cafe", "coffee_shop"}, {"Trilho Tres", "nature", "some_new_trail"},
		{"Museu Quatro", "culture", "museum"}, {"Hotel Cinco", "stay", "hotel"}, {"Ginasio Seis", "do", "gym"},
	}
	if len(rows) != len(want) {
		t.Fatalf("%d rows, want %d: %+v", len(rows), len(want), rows)
	}
	for i, w := range want {
		n := i + 1
		r := rows[i]
		wantLon, wantLat := -8.50+float64(n)*0.01, 41.40+float64(n)*0.02
		if r.Name != w.name || r.Category != w.category || r.Label != w.label || r.Key != "dataset_a" || r.Rec != fmt.Sprintf("rec_%d", n) {
			t.Errorf("row %d = %+v, want %+v", n, r, w)
		}
		if r.Lon != wantLon || r.Lat != wantLat { // ST_Point(lon, lat): x is the longitude
			t.Errorf("row %d at (%v, %v), want lon %v lat %v", n, r.Lon, r.Lat, wantLon, wantLat)
		}
		if r.Updated != "2026-11-01T10:00:00Z" {
			t.Errorf("row %d external_updated_at = %q", n, r.Updated)
		}
		var src []places.SourceEntry
		if err := json.Unmarshal([]byte(r.Sources), &src); err != nil || len(src) != 1 || src[0] != (places.SourceEntry{Dataset: "dataset_a", ID: r.Rec, License: "CC0-1.0"}) {
			t.Errorf("row %d sources = %s (%v)", n, r.Sources, err)
		}
	}
	if n := count(t, "ingested_at IS NOT NULL AND source_key IS NOT NULL"); n != 6 {
		t.Errorf("rows with ingested_at = %d, want 6", n)
	}
	// the point is where the longitude says: a search around the first record finds it
	if n := count(t, "ST_DWithin(geom::geography, ST_Point(-8.49, 41.42, 4326)::geography, 100)"); n != 1 {
		t.Errorf("rows within 100 m of (lon -8.49, lat 41.42) = %d, want 1", n)
	}
	// nothing that was rejected got in, whatever the reason
	if n := count(t, "name = '[dev] Fake' OR source_label IN ('guest_house', 'bed_and_breakfast')"); n != 0 {
		t.Errorf("%d rejected rows in the table", n)
	}
}

// Importing the same file twice gives the same rows (same ids, same values) and the same counts.
func TestImportIsIdempotent(t *testing.T) {
	reset(t)
	accepted, rejected := roundTripLines()
	all := append(append([]string{}, accepted...), rejected...)
	first, err := doRun(t, all)
	if err != nil {
		t.Fatal(err)
	}
	before := readRows(t, "true")

	second, err := doRun(t, all)
	if err != nil {
		t.Fatal(err)
	}
	after := readRows(t, "true")

	if fmt.Sprint(before) != fmt.Sprint(after) || count(t, "true") != 6 {
		t.Errorf("rows changed between runs:\n%+v\n%+v", before, after)
	}
	if second.Inserted != 0 || second.Updated != 6 || second.IgnoredOlder != 0 || second.Rejected != first.Rejected ||
		fmt.Sprint(second.Reasons) != fmt.Sprint(first.Reasons) || fmt.Sprint(second.Categories) != fmt.Sprint(first.Categories) {
		t.Errorf("second report = %+v, first = %+v", second, first)
	}
}

// The age guard: an older record is ignored (pgx.ErrNoRows is a count, not an error); a newer one
// updates; one with no date updates the fields and keeps the stored date.
func TestOlderRecordIsIgnored(t *testing.T) {
	reset(t)
	dated := func(date, name string) string {
		return with(1, func(m map[string]any) {
			m["external_updated_at"], m["name"] = date, name
			if date == "" {
				delete(m, "external_updated_at")
			}
		})
	}
	if _, err := doRun(t, []string{dated("2026-11-01T10:00:00Z", "Original")}); err != nil {
		t.Fatal(err)
	}

	rep, err := doRun(t, []string{dated("2026-10-01T10:00:00Z", "Older")})
	if err != nil || rep.IgnoredOlder != 1 || rep.Inserted+rep.Updated+rep.DBErrors != 0 || rep.ExitCode(err) != ExitOK {
		t.Fatalf("older: err %v, report %+v", err, rep)
	}
	if r := readRows(t, "true"); len(r) != 1 || r[0].Name != "Original" || r[0].Updated != "2026-11-01T10:00:00Z" {
		t.Errorf("rows after the older record = %+v", r)
	}

	rep, err = doRun(t, []string{dated("2026-12-01T10:00:00Z", "Newer")})
	if err != nil || rep.Updated != 1 {
		t.Fatalf("newer: err %v, report %+v", err, rep)
	}
	rep, err = doRun(t, []string{dated("", "No date")})
	if err != nil || rep.Updated != 1 {
		t.Fatalf("no date: err %v, report %+v", err, rep)
	}
	if r := readRows(t, "true"); len(r) != 1 || r[0].Name != "No date" || r[0].Updated != "2026-12-01T10:00:00Z" {
		t.Errorf("rows after the undated record = %+v (the stored date must stay)", r)
	}

	// the same through the one-by-one path: a bad row in the batch forces it
	if _, err := pool.Exec(context.Background(), "ALTER TABLE places ADD CONSTRAINT zz_test_no_bad CHECK (name <> 'Zz Bad Row')"); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = pool.Exec(context.Background(), "ALTER TABLE places DROP CONSTRAINT zz_test_no_bad") }()
	bad := with(2, func(m map[string]any) { m["name"] = "Zz Bad Row" })
	rep, err = doRun(t, []string{dated("2026-01-01T10:00:00Z", "Older again"), bad})
	if err != nil || rep.IgnoredOlder != 1 || rep.DBErrors != 1 {
		t.Errorf("one by one: err %v, report %+v", err, rep)
	}
}

// The [dev] rows of the seed are never changed and a record cannot take their name.
func TestDevRowsAreNeverTouched(t *testing.T) {
	reset(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `INSERT INTO places (name, geom, category_slug) VALUES
		('[dev] one', ST_Point(-8.42, 41.55, 4326), 'eat'), ('[dev] two', ST_Point(-8.43, 41.56, 4326), 'do')`); err != nil {
		t.Fatal(err)
	}
	snapshot := func() string {
		var s string
		err := pool.QueryRow(ctx, `SELECT string_agg(id || name || ST_AsText(geom) || category_slug || coalesce(source_key, 'null'), '|' ORDER BY id)
			FROM places WHERE name LIKE '[dev] %'`).Scan(&s)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	before := snapshot()

	accepted, _ := roundTripLines()
	rep, err := doRun(t, append(accepted, with(20, func(m map[string]any) { m["name"] = "[dev] one" }), with(21, func(m map[string]any) { m["name"] = " [dev]  two" })))
	if err != nil || rep.Reasons["dev_name"] != 2 || rep.Inserted != 6 {
		t.Fatalf("err %v, report %+v", err, rep)
	}
	if after := snapshot(); after != before || count(t, "name LIKE '[dev] %'") != 2 || count(t, "name LIKE '[dev]%' AND source_key IS NOT NULL") != 0 {
		t.Errorf("the [dev] rows changed:\n%s\n%s", before, after)
	}
}

// T3: everything Validate accepts, the database accepts. The values sit exactly on the limits.
func TestEverythingValidateAcceptsTheDatabaseAccepts(t *testing.T) {
	reset(t)
	key128 := strings.Repeat("k", 128)
	id128 := strings.Repeat("i", 128)
	eight := make([]map[string]string, 8)
	for i := range eight {
		eight[i] = map[string]string{"dataset": "dataset_a", "id": fmt.Sprintf("x/%d+y", i), "license": "GPL-2.0+"}
	}
	box := places.DefaultBox()
	cases := []struct {
		name string
		line string
	}{
		{"128-character key, record id and sources values", with(1, func(m map[string]any) {
			m["source_key"], m["source_record_id"] = key128, id128
			m["sources"] = []map[string]string{{"dataset": key128, "id": strings.Repeat("/", 128), "license": strings.Repeat("+", 128)}}
		})},
		{"8 sources", with(2, func(m map[string]any) {
			m["sources"] = append([]map[string]string{{"dataset": "dataset_a", "id": "rec_2", "license": "CC0-1.0"}}, eight[:7]...)
		})},
		{"name of 200 characters of 4 bytes (800 bytes)", with(3, func(m map[string]any) { m["name"] = strings.Repeat("\U00020000", places.MaxNameRunes) })},
		{"name of 200 accented letters", with(4, func(m map[string]any) { m["name"] = strings.Repeat(string(rune(0xe9)), places.MaxNameRunes) })},
		{"south-west corner of the box", with(5, func(m map[string]any) { m["lon"], m["lat"] = box.MinLon, box.MinLat })},
		{"north-east corner of the box", with(6, func(m map[string]any) { m["lon"], m["lat"] = box.MaxLon, box.MaxLat })},
		{"label of 64 characters, mapped through its parent", with(7, func(m map[string]any) {
			m["label"], m["hierarchy"] = strings.Repeat("l", 64), []string{"food_and_drink"}
		})},
		{"1900-01-01", with(8, func(m map[string]any) { m["external_updated_at"] = "1900-01-01T00:00:00Z" })},
		{"5 minutes ahead of the clock", with(9, func(m map[string]any) { m["external_updated_at"] = testNow.Add(5 * time.Minute).Format(time.RFC3339) })},
		{"a date with an offset", with(10, func(m map[string]any) { m["external_updated_at"] = "2026-11-01T10:00:00+05:30" })},
		{"no date", with(11, func(m map[string]any) { delete(m, "external_updated_at") })},
		{"16 hierarchy levels", with(12, func(m map[string]any) {
			m["hierarchy"] = append(strings.Fields(strings.Repeat("food_and_drink ", 15)), "coffee_shop")
		})},
		{"every allowed symbol in the key and the id", with(13, func(m map[string]any) {
			m["source_key"], m["source_record_id"] = "A.b_c:d-1", "Z9._:-"
			m["sources"] = []map[string]string{{"dataset": "A.b_c:d-1", "id": "n/1:v2+x", "license": "CDLA-Permissive-2.0"}}
		})},
	}
	var ls []string
	for _, c := range cases {
		ls = append(ls, c.line)
	}

	rep, err := doRun(t, ls)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Rejected != 0 || rep.DBErrors != 0 || rep.Inserted != len(cases) {
		t.Fatalf("report = %+v (rejected: %v, kinds: %v)", rep, rep.Reasons, rep.DBErrorKinds)
	}
	// one by one too: no batch can mask a record that only the database refuses
	reset(t)
	for i, c := range cases {
		rep, err := doRun(t, []string{c.line})
		if err != nil || rep.Inserted != 1 || rep.DBErrors != 0 {
			t.Errorf("%s (case %d): err %v, report %+v", c.name, i, err, rep)
		}
	}
	long := readRows(t, "source_key = '"+key128+"'")
	if len(long) != 1 || long[0].Rec != id128 || !strings.Contains(long[0].Sources, key128) {
		t.Errorf("the 128-character row = %+v", long)
	}
	if n := count(t, "jsonb_array_length(sources) = 8"); n != 1 {
		t.Errorf("rows with 8 sources = %d, want 1", n)
	}
	if n := count(t, "char_length(name) = 200"); n != 2 {
		t.Errorf("rows with a 200-character name = %d, want 2", n)
	}
}

// One refused row must not hide the others or stop the run, and nothing of that row may reach the
// report: the database error carries the whole failing row in its Detail.
func TestABadRowIsIsolatedAndNeverPrinted(t *testing.T) {
	reset(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, "ALTER TABLE places ADD CONSTRAINT zz_test_no_bad CHECK (name <> 'zz-sentinel-name')"); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = pool.Exec(ctx, "ALTER TABLE places DROP CONSTRAINT zz_test_no_bad") }()

	var ls []string
	for i := 1; i <= 1201; i++ {
		n := i
		ls = append(ls, with(n, func(m map[string]any) {
			if n == 700 { // in the second batch
				m["name"], m["lon"], m["lat"] = "zz-sentinel-name", -8.123456789, 41.512345678
			}
		}))
	}
	rep, err := doRun(t, ls)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Inserted != 1200 || rep.DBErrors != 1 || rep.Accepted != 1201 || rep.ExitCode(err) != ExitPartial {
		t.Fatalf("report = %+v", rep)
	}
	if want := map[string]int{"23514 zz_test_no_bad": 1}; !equalCounts(rep.DBErrorKinds, want) {
		t.Errorf("kinds = %v, want %v", rep.DBErrorKinds, want)
	}
	if count(t, "source_key IS NOT NULL") != 1200 || count(t, "source_record_id = 'rec_700'") != 0 || count(t, "source_record_id = 'rec_701'") != 1 {
		t.Error("the rows around the bad one are not as expected")
	}
	var out bytes.Buffer
	rep.Write(&out)
	fmt.Fprintf(&out, "%+v", rep)
	for _, s := range []string{"zz-sentinel", "8.1234", "41.5123", "rec_700", "Failing row", "violates"} {
		if strings.Contains(out.String(), s) {
			t.Errorf("the output holds %q", s)
		}
	}
}

func TestACancelledRunWritesNothing(t *testing.T) {
	reset(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	accepted, _ := roundTripLines()
	rep, err := Run(ctx, lines(accepted...), PGStore{Pool: pool}, testOpts())
	if !errors.Is(err, ErrCanceled) || rep.ExitCode(err) != ExitFailure || count(t, "true") != 0 {
		t.Errorf("err %v, rows %d", err, count(t, "true"))
	}
}

// A database that stops answering is not "a bad row": the run stops with a fixed error.
func TestAClosedPoolStopsTheRun(t *testing.T) {
	reset(t)
	cfg := pool.Config()
	closed, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	closed.Close()
	accepted, _ := roundTripLines()
	rep, err := Run(context.Background(), lines(accepted...), PGStore{Pool: closed}, testOpts())
	if !errors.Is(err, ErrDatabase) || rep.DBErrors != 0 || rep.ExitCode(err) != ExitFailure {
		t.Errorf("err %v, report %+v", err, rep)
	}
}
