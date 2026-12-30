package main

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/d4vops444/outsy/backend/internal/db"
)

// withinBody is a valid search with "within". As in reachBody, its numbers say where the user is.
const withinBody = `{"lat":41.60917,"lon":-8.31777,"within":{"mode":"car","minutes":30}}`

// ringOf gives each contour its own ring, so a test can tell which area reached the query.
func ringOf(minutes int) string {
	d := float64(minutes) / 1000 // 0.015, 0.03, 0.06
	return fmt.Sprintf(`[[-8.5,41.5],[%v,41.5],[%v,%v],[-8.5,41.5]]`, -8.5+d, -8.5+d, 41.5+d)
}

// isoDistinct is an isochrone answer where every contour is a different polygon.
func isoDistinct() http.HandlerFunc {
	var fs []string
	for _, c := range []int{60, 15, 30} { // the engine's order is not the API's order
		fs = append(fs, fmt.Sprintf(`{"properties":{"contour":%d},"geometry":{"type":"Polygon","coordinates":[%s]}}`, c, ringOf(c)))
	}
	return jsonH(`{"features":[` + strings.Join(fs, ",") + `]}`)
}

// searchWith sends r through the real middleware and routes, with the given engine and searcher.
func searchWith(rt router, p placesSearcher, r *http.Request) searchResult {
	var buf bytes.Buffer
	logger := privacyLogger(&buf)
	rr := httptest.NewRecorder()
	newHandler(logger, routesWithRouting(logger, noPing{}, p, rt)).ServeHTTP(rr, r)
	return searchResult{res: rr.Result(), body: rr.Body.String(), log: buf.String()}
}

// checkWithin asserts what holds for every answer of a search with within: nothing of the request in the
// body or the log (and no polygon in the log), and one access line for this route.
func checkWithin(t *testing.T, got searchResult) {
	t.Helper()
	for _, leak := range append([]string{"MultiPolygon", "coordinates"}, reachLeaks...) {
		if strings.Contains(got.log, leak) {
			t.Errorf("log contains %q: %s", leak, got.log)
		}
	}
	for _, leak := range reachLeaks {
		if strings.Contains(got.body, leak) {
			t.Errorf("body contains %q: %.200s", leak, got.body)
		}
	}
	if got.res.Header.Get("Cache-Control") != "no-store" || got.res.Header.Get("Content-Type") != "application/json" {
		t.Errorf("headers = %v", got.res.Header)
	}
	if lines := logLines(t, got.log)["request"]; len(lines) != 1 || lines[0]["route"] != "POST /places/search" {
		t.Errorf("want one access line for POST /places/search: %s", got.log)
	}
}

func checkWithinError(t *testing.T, got searchResult, status int, code string) {
	t.Helper()
	if got.res.StatusCode != status {
		t.Errorf("status = %d, want %d (body %.200s)", got.res.StatusCode, status, got.body)
	}
	if want := fmt.Sprintf(`{"code":%q,"message":%q}`, code, errorMessages[code]); got.body != want {
		t.Errorf("body = %s, want %s", got.body, want)
	}
	checkWithin(t, got)
}

func TestSearchWithinOK(t *testing.T) {
	t.Parallel()
	for _, minutes := range []int{15, 30, 60} {
		for _, mode := range []string{"car", "walk"} {
			t.Run(fmt.Sprintf("%s %d", mode, minutes), func(t *testing.T) {
				t.Parallel()
				f := newFakeValhalla(t, nil, isoDistinct())
				fake := &fakeSearcher{rows: []db.PlacesWithinRadiusRow{{ID: 7, Name: "Miradouro", Category: "nature", Lat: 41.61, Lon: -8.32, DistanceM: 123.6}}}
				body := fmt.Sprintf(`{"lat":41.60917,"lon":-8.31777,"within":{"mode":%q,"minutes":%d}}`, mode, minutes)

				got := searchWith(newValhallaClient(f.srv.URL), fake, post(body, "application/json"))

				if got.res.StatusCode != http.StatusOK {
					t.Fatalf("status = %d: %.200s", got.res.StatusCode, got.body)
				}
				checkWithin(t, got)
				if want := `{"places":[{"id":7,"name":"Miradouro","category":"nature","lat":41.61,"lon":-8.32,"distance_m":124}]}`; got.body != want {
					t.Errorf("body = %s, want %s", got.body, want)
				}
				// The query got the polygon of the minutes asked for, as a MultiPolygon, and the rounded point.
				wantArea := fmt.Sprintf(`{"type":"MultiPolygon","coordinates":[[%s]]}`, strings.ReplaceAll(ringOf(minutes), "\n", ""))
				if fake.areaCalls != 1 || fake.area != wantArea {
					t.Errorf("area = %s (x%d), want %s x1", fake.area, fake.areaCalls, wantArea)
				}
				if fake.areaLat != startLat || fake.areaLon != startLon {
					t.Errorf("point = (%v, %v), want the rounded (%v, %v)", fake.areaLat, fake.areaLon, startLat, startLon)
				}
				if fake.areaRadius != nil || fake.areaLimit != 0 || fake.calls != 0 {
					t.Errorf("radius = %v, limit = %d, PlacesNear calls = %d, want nil, 0 (the default) and 0", fake.areaRadius, fake.areaLimit, fake.calls)
				}
				if f.locateN.Load() != 1 || f.isochrone.Load() != 1 {
					t.Errorf("engine calls = %d locate, %d isochrone, want 1 and 1", f.locateN.Load(), f.isochrone.Load())
				}
			})
		}
	}
}

// With within, radius_m is optional and, when given, it is one more condition (the query gets it).
func TestSearchWithinRadiusAndLimit(t *testing.T) {
	t.Parallel()
	f := newFakeValhalla(t, nil, isoDistinct())
	fake := &fakeSearcher{}
	body := `{"lat":41.60917,"lon":-8.31777,"radius_m":3000,"limit":5,"within":{"mode":"walk","minutes":15}}`

	got := searchWith(newValhallaClient(f.srv.URL), fake, post(body, "application/json"))

	if got.res.StatusCode != http.StatusOK || got.body != `{"places":[]}` {
		t.Fatalf("status = %d, body = %s", got.res.StatusCode, got.body)
	}
	if fake.areaRadius == nil || *fake.areaRadius != 3000 || fake.areaLimit != 5 {
		t.Errorf("radius = %v, limit = %d, want 3000 and 5", fake.areaRadius, fake.areaLimit)
	}
}

// Without within nothing changes: PlacesNear, the point as sent (not rounded), no engine call, radius_m required.
// "within": null counts as absent.
func TestSearchWithoutWithinIsUnchanged(t *testing.T) {
	t.Parallel()
	for name, body := range map[string]string{
		"no field":       `{"lat":41.55031,"lon":-8.42701,"radius_m":5000}`,
		"within is null": `{"lat":41.55031,"lon":-8.42701,"radius_m":5000,"within":null}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFakeValhalla(t, nil, nil)
			fake := &fakeSearcher{}

			got := searchWith(newValhallaClient(f.srv.URL), fake, post(body, "application/json"))

			if got.res.StatusCode != http.StatusOK {
				t.Fatalf("status = %d: %s", got.res.StatusCode, got.body)
			}
			if fake.calls != 1 || fake.areaCalls != 0 || fake.lat != 41.55031 || fake.lon != -8.42701 || fake.radiusM != 5000 {
				t.Errorf("PlacesNear x%d at (%v, %v) radius %v, PlacesInArea x%d, want one PlacesNear at the point as sent", fake.calls, fake.lat, fake.lon, fake.radiusM, fake.areaCalls)
			}
			if f.locateN.Load() != 0 || f.isochrone.Load() != 0 {
				t.Error("the engine was called by a search without within")
			}
		})
	}
	t.Run("radius_m is still required", func(t *testing.T) {
		t.Parallel()
		checkWithinError(t, searchWith(nil, &fakeSearcher{}, post(`{"lat":41.5,"lon":-8.4}`, "application/json")), 400, "invalid_body")
	})
}

func TestSearchWithinRejects(t *testing.T) {
	t.Parallel()
	const ct = "application/json"
	w := func(extra string) string {
		return `{"lat":41.60917,"lon":-8.31777,` + extra + `}`
	}
	tests := []struct {
		name, body string
		status     int
		code       string
	}{
		{"mode missing", w(`"within":{"minutes":30}`), 400, "invalid_body"},
		{"minutes missing", w(`"within":{"mode":"car"}`), 400, "invalid_body"},
		{"within empty", w(`"within":{}`), 400, "invalid_body"},
		{"within is not an object", w(`"within":"car"`), 400, "invalid_body"},
		{"the client does not send a polygon", w(`"within":{"mode":"car","minutes":30,"polygon":{"type":"Polygon","coordinates":[]}}`), 400, "invalid_body"},
		{"minutes is a fraction", w(`"within":{"mode":"car","minutes":30.5}`), 400, "invalid_body"},
		{"minutes is a string", w(`"within":{"mode":"car","minutes":"30"}`), 400, "invalid_body"},
		{"minutes 20", w(`"within":{"mode":"car","minutes":20}`), 422, "invalid_minutes"},
		{"minutes 0", w(`"within":{"mode":"car","minutes":0}`), 422, "invalid_minutes"},
		{"minutes 90", w(`"within":{"mode":"car","minutes":90}`), 422, "invalid_minutes"},
		{"minutes negative", w(`"within":{"mode":"car","minutes":-15}`), 422, "invalid_minutes"},
		{"mode bike", w(`"within":{"mode":"bike","minutes":15}`), 422, "invalid_mode"},
		{"mode empty", w(`"within":{"mode":"","minutes":15}`), 422, "invalid_mode"},
		{"radius 0", w(`"radius_m":0,"within":{"mode":"car","minutes":15}`), 422, "invalid_radius"},
		{"radius too large", w(`"radius_m":100001,"within":{"mode":"car","minutes":15}`), 422, "invalid_radius"},
		{"limit 0", w(`"limit":0,"within":{"mode":"car","minutes":15}`), 422, "invalid_limit"},
		{"limit 51", w(`"limit":51,"within":{"mode":"car","minutes":15}`), 422, "invalid_limit"},
		{"limit 2147483647", w(`"limit":2147483647,"within":{"mode":"car","minutes":15}`), 422, "invalid_limit"},
		{"point outside the box", `{"lat":38.72,"lon":-9.14,"within":{"mode":"car","minutes":15}}`, 422, "invalid_coordinates"},
		{"coordinates before mode", `{"lat":38.72,"lon":-9.14,"within":{"mode":"bike","minutes":15}}`, 422, "invalid_coordinates"},
		{"mode before minutes", w(`"within":{"mode":"bike","minutes":20}`), 422, "invalid_mode"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFakeValhalla(t, nil, nil)
			fake := &fakeSearcher{}

			got := searchWith(newValhallaClient(f.srv.URL), fake, post(tt.body, ct))

			checkWithinError(t, got, tt.status, tt.code)
			if f.locateN.Load() != 0 || f.isochrone.Load() != 0 || fake.areaCalls != 0 || fake.calls != 0 {
				t.Error("the engine or the database was reached by a request that is not valid")
			}
		})
	}
}

func TestSearchWithinNoRoad(t *testing.T) {
	t.Parallel()
	f := newFakeValhalla(t, locateAt(900), nil) // 900 m is too far for a car (500 m)
	fake := &fakeSearcher{}

	got := searchWith(newValhallaClient(f.srv.URL), fake, post(withinBody, "application/json"))

	checkWithinError(t, got, 422, "no_road_nearby")
	if f.isochrone.Load() != 0 || fake.areaCalls != 0 {
		t.Error("the isochrone or the query ran for a point with no road")
	}
}

// Valhalla down, wrong or busy: 503 as in /reachable, and the query never runs. Without within the search
// keeps working in the same server.
func TestSearchWithinEngineDown(t *testing.T) {
	t.Parallel()
	t.Run("engine answers 500", func(t *testing.T) {
		t.Parallel()
		f := newFakeValhalla(t, nil, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) })
		fake := &fakeSearcher{}
		got := searchWith(newValhallaClient(f.srv.URL), fake, post(withinBody, "application/json"))
		checkWithinError(t, got, 503, "routing_unavailable")
		if got.res.Header.Get("Retry-After") == "" || fake.areaCalls != 0 {
			t.Errorf("Retry-After = %q, PlacesInArea calls = %d, want one and 0", got.res.Header.Get("Retry-After"), fake.areaCalls)
		}
		if w := logLines(t, got.log)["routing unavailable"]; len(w) != 1 || w[0]["kind"] != "status_500" || w[0]["route"] != "POST /places/search" {
			t.Errorf("want one WARN with route and kind: %s", got.log)
		}
	})
	t.Run("not configured", func(t *testing.T) {
		t.Parallel()
		fake := &fakeSearcher{}
		checkWithinError(t, searchWith(nil, fake, post(withinBody, "application/json")), 503, "routing_unavailable")
		if fake.areaCalls != 0 {
			t.Error("the query ran without an area")
		}
	})
	t.Run("a search without within works with the engine down", func(t *testing.T) {
		t.Parallel()
		f := newFakeValhalla(t, nil, nil)
		f.srv.Close()
		got := searchWith(newValhallaClient(f.srv.URL), &fakeSearcher{}, post(validBody, "application/json"))
		if got.res.StatusCode != http.StatusOK {
			t.Errorf("status = %d, want 200", got.res.StatusCode)
		}
	})
}

// A database failure is a 500 that logs the kind and nothing else: not the point, and not the polygon.
func TestSearchWithinDatabaseError(t *testing.T) {
	t.Parallel()
	f := newFakeValhalla(t, nil, isoDistinct())
	// A real driver error whose texts hold the point and the polygon, as a driver may fill them with the parameters.
	pgErr := &pgconn.PgError{Code: "08006", Message: "boom at 41.60917 -8.31777", Detail: ringOf(30), Where: "polygon " + ringOf(30)}
	for name, err := range map[string]error{"plain error": fmt.Errorf("boom at 41.60917 -8.31777 %s", ringOf(30)), "pg error": pgErr} {
		t.Run(name, func(t *testing.T) {
			fake := &fakeSearcher{err: err}

			got := searchWith(newValhallaClient(f.srv.URL), fake, post(withinBody, "application/json"))

			checkWithinError(t, got, 500, "internal")
			wantKind := "other"
			if err == pgErr {
				wantKind = "08006"
			}
			// Exactly level, msg, route and kind: nothing else may be added to the line.
			if l := logLines(t, got.log)["places search failed"]; len(l) != 1 || l[0]["kind"] != wantKind || l[0]["route"] != "POST /places/search" || len(l[0]) != 4 {
				t.Errorf("want one ERROR line with route and kind=%q and nothing else: %s", wantKind, got.log)
			}
		})
	}
}

// The slowest answer, a search with within, spends the timeout of Valhalla and then the one of the query
// before writing: together they have to fit in the WriteTimeout of the server, or the answer is cut.
func TestTimeoutBudget(t *testing.T) {
	t.Parallel()
	if total := reachableTimeout + searchTimeout; total >= serverWriteTimeout {
		t.Errorf("reachableTimeout + searchTimeout = %v, want less than the server WriteTimeout %v", total, serverWriteTimeout)
	}
}

// The slots are shared: while 4 /reachable requests compute, a search with within is turned away, and one
// without within is not.
func TestSearchWithinSharesTheSlotsWithReachable(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	f := newFakeValhalla(t, nil, func(w http.ResponseWriter, r *http.Request) {
		<-release
		jsonH(isoJSON(60, 15, 30))(w, r)
	})
	unblock := onceFunc(func() { close(release) })
	t.Cleanup(unblock)
	var buf bytes.Buffer
	logger := privacyLogger(&buf)
	h := newHandler(logger, routesWithRouting(logger, noPing{}, &fakeSearcher{}, newValhallaClient(f.srv.URL)))

	done := make(chan struct{}, maxReachableRequests)
	for range maxReachableRequests {
		go func() { serveReach(h, &bytes.Buffer{}, reachReq(reachBody)); done <- struct{}{} }()
	}
	waitFor(t, "the 4 requests to reach the engine", func() bool { return f.isochrone.Load() == maxReachableRequests })

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, post(withinBody, "application/json"))
	busy := searchResult{res: rr.Result(), body: rr.Body.String(), log: buf.String()}
	checkWithinError(t, busy, http.StatusServiceUnavailable, "routing_unavailable")
	if busy.res.Header.Get("Retry-After") == "" {
		t.Error("no Retry-After on the busy 503")
	}
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, post(validBody, "application/json"))
	if rr.Code != http.StatusOK {
		t.Errorf("search without within: status %d, want 200", rr.Code)
	}
	unblock()
	for range maxReachableRequests {
		<-done
	}
}
