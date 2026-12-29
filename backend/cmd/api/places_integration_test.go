//go:build integration

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/d4vops444/outsy/backend/internal/db"
	"github.com/d4vops444/outsy/backend/internal/dbtest"
)

// TestMain is in readyz_integration_test.go: a package can have only one.

// newPool opens a pool on the test database through loadConfig, as the API does.
func newPool(t *testing.T, databaseURL string) *pgxpool.Pool {
	t.Helper()
	cfg, err := loadConfig(envFrom(map[string]string{"DATABASE_URL": databaseURL}))
	if err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg.pool)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

type placesResponse struct {
	Places []struct {
		ID        int64   `json:"id"`
		Name      string  `json:"name"`
		Category  string  `json:"category"`
		Lat       float64 `json:"lat"`
		Lon       float64 `json:"lon"`
		DistanceM int     `json:"distance_m"`
	} `json:"places"`
}

func (r placesResponse) names() []string {
	out := make([]string, len(r.Places))
	for i, p := range r.Places {
		out[i] = p.Name
	}
	return out
}

// searchBody is a request around the centre of the fixtures, with extra JSON fields after the radius.
func searchBody(radiusM int, extra string) string {
	return fmt.Sprintf(`{"lat":%v,"lon":%v,"radius_m":%d%s}`, dbtest.CenterLat, dbtest.CenterLon, radiusM, extra)
}

// The handler goes over a transaction, so each case sees only the fixtures it inserts.
func TestSearchPlacesOverPostGIS(t *testing.T) {
	tests := []struct {
		name      string
		body      string
		wantNames []string
		// Bounds on distance_m of the first places, in metres.
		wantDistance [][2]int
	}{
		{"5 km", searchBody(5000, ""), []string{"1km-north", "4.5km-east"}, [][2]int{{990, 1010}, {4400, 4600}}},
		// Lisbon is out of reach; so is "swapped", which is what a lat/lon mix-up in the HTTP layer would find.
		{"100 km", searchBody(100000, ""), []string{"1km-north", "4.5km-east", "6km-north", "porto"}, nil},
		{"limit 1", searchBody(5000, `,"limit":1`), []string{"1km-north"}, [][2]int{{990, 1010}}},
		{"100 m", searchBody(100, ""), []string{}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool := newPool(t, dbURL)
			tx := dbtest.Tx(t, pool)
			dbtest.SeedPlaces(t, tx)
			rr := httptest.NewRecorder()

			routes(privacyLogger(&bytes.Buffer{}), pool, db.New(tx)).ServeHTTP(rr, post(tt.body, "application/json"))

			if rr.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200 (body %s)", rr.Code, rr.Body)
			}
			var got placesResponse
			if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got.names(), tt.wantNames) {
				t.Fatalf("places = %v, want %v", got.names(), tt.wantNames) // Fatal: got.Places[i] is indexed below
			}
			for i, b := range tt.wantDistance {
				if d := got.Places[i].DistanceM; d < b[0] || d > b[1] {
					t.Errorf("distance_m of %s = %d, want between %d and %d", got.Places[i].Name, d, b[0], b[1])
				}
			}
			if len(tt.wantNames) == 0 && rr.Body.String() != `{"places":[]}` {
				t.Errorf("body = %s, want {\"places\":[]}", rr.Body)
			}
		})
	}
}

// The limits are checked before a connection is used, so this works over the real pool.
func TestSearchPlacesOutOfLimitsOverPool(t *testing.T) {
	pool := newPool(t, dbURL)
	rr := httptest.NewRecorder()

	routes(privacyLogger(&bytes.Buffer{}), pool, db.New(pool)).ServeHTTP(rr,
		post(`{"lat":91,"lon":-8.4270,"radius_m":5000}`, "application/json"))

	if want := `{"code":"invalid_coordinates","message":"The coordinates are out of range."}`; rr.Code != http.StatusUnprocessableEntity || rr.Body.String() != want {
		t.Errorf("response = %d %s, want 422 %s", rr.Code, rr.Body, want)
	}
}

// loadConfig is what gives the API pool its statement_timeout.
func TestPoolHasStatementTimeout(t *testing.T) {
	pool := newPool(t, dbURL)

	var got string
	if err := pool.QueryRow(context.Background(), "SHOW statement_timeout").Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != "5s" {
		t.Errorf("SHOW statement_timeout = %q, want 5s", got)
	}
}

// A real driver error (here a wrong password: the pgx message names the user and the
// database) must end as a fixed 500 and a log line with the SQLSTATE only.
func TestSearchPlacesDatabaseErrorOverPostgres(t *testing.T) {
	const wrong = "wrong-probe-pw"
	u, err := url.Parse(dbURL)
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword(u.User.Username(), wrong)
	pool := newPool(t, u.String())
	var logs bytes.Buffer
	logger := privacyLogger(&logs)
	rr := httptest.NewRecorder()

	routes(logger, pool, db.New(pool)).ServeHTTP(rr, post(searchBody(5000, ""), "application/json"))

	if want := `{"code":"internal","message":"Internal error."}`; rr.Code != http.StatusInternalServerError || rr.Body.String() != want {
		t.Errorf("response = %d %s, want 500 %s", rr.Code, rr.Body, want)
	}
	lines := logLines(t, logs.String())
	if len(lines["places search failed"]) != 1 || lines["places search failed"][0]["kind"] != "28P01" {
		t.Errorf("want one \"places search failed\" line with kind 28P01, got: %s", logs.String())
	}
	for _, secret := range []string{wrong, "password", "outsy", "41.55", "8.427"} {
		if strings.Contains(logs.String(), secret) || strings.Contains(rr.Body.String(), secret) {
			t.Errorf("%q reached the log or the response", secret)
		}
	}
}
