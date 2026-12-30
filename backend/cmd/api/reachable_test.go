package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const reachablePath = "/reachable"

// reachBody is a valid request. Its numbers (and what the fake answers with, and the rounded
// start) say where the user is, so none of them may show up in a log line or a response.
const reachBody = `{"lat":41.60917,"lon":-8.31777,"mode":"car"}`

var reachLeaks = []string{"41.609", "8.317"}

// startLat is the latitude of reachBody after rounding, the one the engine must receive.
const startLat, startLon = 41.6092, -8.3178

// metresPerDegree of latitude with the Earth radius of haversineM.
const metresPerDegree = 111195.08

func jsonH(s string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(s))
	}
}

// locateAt answers /locate with a road metres north of the rounded start.
func locateAt(metres float64) http.HandlerFunc {
	return jsonH(fmt.Sprintf(`[{"edges":[{"correlated_lat":%.7f,"correlated_lon":%v}]}]`, startLat+metres/metresPerDegree, startLon))
}

// isoJSON is an isochrone answer with one feature per contour, in the order given. The first is a
// MultiPolygon and the rest Polygons: the API answers MultiPolygons in both cases.
func isoJSON(contours ...int) string {
	ring := `[[-8.5123456,41.5123456],[-8.4123456,41.5123456],[-8.4123456,41.4123456],[-8.5123456,41.5123456]]`
	var fs []string
	for i, c := range contours {
		geom := fmt.Sprintf(`{"type":"Polygon","coordinates":[%s]}`, ring)
		if i == 0 {
			geom = fmt.Sprintf(`{"type":"MultiPolygon","coordinates":[[%s]]}`, ring)
		}
		fs = append(fs, fmt.Sprintf(`{"type":"Feature","properties":{"contour":%d},"geometry":%s}`, c, geom))
	}
	return `{"type":"FeatureCollection","features":[` + strings.Join(fs, ",") + `]}`
}

// fakeValhalla is a Valhalla that records what it receives. The tests never need real tiles.
type fakeValhalla struct {
	srv *httptest.Server

	mu                 sync.Mutex
	locateIn, isoIn    []string
	locateN, isochrone atomic.Int32
}

func newFakeValhalla(t *testing.T, locate, iso http.HandlerFunc) *fakeValhalla {
	t.Helper()
	if locate == nil {
		locate = locateAt(14)
	}
	if iso == nil {
		iso = jsonH(isoJSON(60, 15, 30))
	}
	f := &fakeValhalla{}
	record := func(into *[]string, n *atomic.Int32, h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var b bytes.Buffer
			_, _ = b.ReadFrom(r.Body)
			f.mu.Lock()
			*into = append(*into, b.String())
			f.mu.Unlock()
			n.Add(1)
			h(w, r)
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /locate", record(&f.locateIn, &f.locateN, locate))
	mux.HandleFunc("POST /isochrone", record(&f.isoIn, &f.isochrone, iso))
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func reachReq(body string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, reachablePath, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	return r
}

// serveReach sends r through the real middleware and routes over rt.
func serveReach(h http.Handler, buf *bytes.Buffer, r *http.Request) searchResult {
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, r)
	return searchResult{res: rr.Result(), body: rr.Body.String(), log: buf.String()}
}

func reachHandler(rt router) (http.Handler, *bytes.Buffer) {
	var buf bytes.Buffer
	logger := privacyLogger(&buf)
	return newHandler(logger, routesWithRouting(logger, noPing{}, &fakeSearcher{}, rt)), &buf
}

func reach(rt router, r *http.Request) searchResult {
	h, buf := reachHandler(rt)
	return serveReach(h, buf, r)
}

// checkReach asserts what holds for every answer: nothing of the start in the body or the
// log, and one access line for this route.
func checkReach(t *testing.T, got searchResult) {
	t.Helper()
	for _, leak := range reachLeaks {
		if strings.Contains(got.body, leak) {
			t.Errorf("body contains %q: %.200s", leak, got.body)
		}
		if strings.Contains(got.log, leak) {
			t.Errorf("log contains %q: %s", leak, got.log)
		}
	}
	lines := logLines(t, got.log)
	if len(lines["request"]) != 1 || lines["request"][0]["route"] != "POST /reachable" {
		t.Errorf("want one access line for POST /reachable: %s", got.log)
	}
	if got.res.Header.Get("Cache-Control") != "no-store" || got.res.Header.Get("Content-Type") != "application/json" {
		t.Errorf("headers = %v", got.res.Header)
	}
}

func checkReachError(t *testing.T, got searchResult, status int, code string) {
	t.Helper()
	if got.res.StatusCode != status {
		t.Errorf("status = %d, want %d (body %.200s)", got.res.StatusCode, status, got.body)
	}
	if want := fmt.Sprintf(`{"code":%q,"message":%q}`, code, errorMessages[code]); got.body != want {
		t.Errorf("body = %s, want %s", got.body, want)
	}
	checkReach(t, got)
}

func TestReachableOK(t *testing.T) {
	t.Parallel()
	for mode, costing := range map[string]string{"car": "auto", "walk": "pedestrian"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			f := newFakeValhalla(t, nil, nil)
			got := reach(newValhallaClient(f.srv.URL), reachReq(fmt.Sprintf(`{"lat":41.60917,"lon":-8.31777,"mode":%q}`, mode)))

			if got.res.StatusCode != http.StatusOK {
				t.Fatalf("status = %d: %.200s", got.res.StatusCode, got.body)
			}
			checkReach(t, got)
			var out struct {
				Areas []struct {
					Minutes  int `json:"minutes"`
					Geometry struct {
						Type        string          `json:"type"`
						Coordinates json.RawMessage `json:"coordinates"`
					} `json:"geometry"`
				} `json:"areas"`
			}
			if err := json.Unmarshal([]byte(got.body), &out); err != nil || len(out.Areas) != 3 {
				t.Fatalf("body = %.300s (%v)", got.body, err)
			}
			for i, want := range []int{15, 30, 60} { // sorted, whatever the order of the engine
				a := out.Areas[i]
				if a.Minutes != want || a.Geometry.Type != "MultiPolygon" {
					t.Errorf("area %d = %d %s, want %d MultiPolygon", i, a.Minutes, a.Geometry.Type, want)
				}
				// A Polygon is wrapped, and the coordinates have 5 decimals.
				if want := `[[[[-8.51235,41.51235],[-8.41235,41.51235],[-8.41235,41.41235],[-8.51235,41.51235]]]]`; string(a.Geometry.Coordinates) != want {
					t.Errorf("coordinates = %s, want %s", a.Geometry.Coordinates, want)
				}
			}

			// What the engine received: the rounded point, once, and only the three contours.
			if len(f.locateIn) != 1 || len(f.isoIn) != 1 {
				t.Fatalf("calls = %d locate, %d isochrone, want 1 and 1", len(f.locateIn), len(f.isoIn))
			}
			wantLoc := fmt.Sprintf(`"locations":[{"lat":%v,"lon":%v}],"costing":%q`, startLat, startLon, costing)
			if !strings.Contains(f.locateIn[0], wantLoc) {
				t.Errorf("locate got %s, want it to contain %s", f.locateIn[0], wantLoc)
			}
			wantIso := wantLoc + `,"contours":[{"time":15},{"time":30},{"time":60}],"polygons":true,"generalize":100`
			if !strings.Contains(f.isoIn[0], wantIso) {
				t.Errorf("isochrone got %s, want it to contain %s", f.isoIn[0], wantIso)
			}
		})
	}
}

func TestReachableBadRequests(t *testing.T) {
	t.Parallel()
	const ct = "application/json"
	tests := []struct {
		name, contentType, body string
		status                  int
		code                    string
	}{
		{"no content type", "", reachBody, 415, "unsupported_media_type"},
		{"form content type", "text/plain", reachBody, 415, "unsupported_media_type"},
		{"not json", ct, `nope`, 400, "invalid_body"},
		{"empty", ct, ``, 400, "invalid_body"},
		{"null", ct, `null`, 400, "invalid_body"},
		{"the client does not choose the minutes", ct, `{"lat":41.6,"lon":-8.3,"mode":"car","minutes":[999]}`, 400, "invalid_body"},
		{"missing lat", ct, `{"lon":-8.3,"mode":"car"}`, 400, "invalid_body"},
		{"missing lon", ct, `{"lat":41.6,"mode":"car"}`, 400, "invalid_body"},
		{"missing mode", ct, `{"lat":41.6,"lon":-8.3}`, 400, "invalid_body"},
		{"mode is not a string", ct, `{"lat":41.6,"lon":-8.3,"mode":1}`, 400, "invalid_body"},
		{"lat is a string", ct, `{"lat":"41.6","lon":-8.3,"mode":"car"}`, 400, "invalid_body"},
		{"two objects", ct, reachBody + reachBody, 400, "invalid_body"},
		{"too large", ct, reachBody + strings.Repeat(" ", maxBodyBytes), 413, "body_too_large"},
		{"lat out of range", ct, `{"lat":91,"lon":-8.3,"mode":"car"}`, 422, "invalid_coordinates"},
		{"huge number", ct, `{"lat":1e400,"lon":-8.3,"mode":"car"}`, 400, "invalid_body"},
		{"outside the box: Lisbon", ct, `{"lat":38.72,"lon":-9.14,"mode":"car"}`, 422, "invalid_coordinates"},
		{"outside the box: lon and lat swapped", ct, `{"lat":-8.3,"lon":41.6,"mode":"car"}`, 422, "invalid_coordinates"},
		{"just outside the box after rounding", ct, `{"lat":40.74994,"lon":-8.3,"mode":"car"}`, 422, "invalid_coordinates"},
		{"unknown mode", ct, `{"lat":41.6,"lon":-8.3,"mode":"bike"}`, 422, "invalid_mode"},
		{"mode in capitals", ct, `{"lat":41.6,"lon":-8.3,"mode":"CAR"}`, 422, "invalid_mode"},
		{"empty mode", ct, `{"lat":41.6,"lon":-8.3,"mode":""}`, 422, "invalid_mode"},
		{"coordinates are checked before the mode", ct, `{"lat":38.7,"lon":-9.1,"mode":"bike"}`, 422, "invalid_coordinates"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFakeValhalla(t, nil, nil)
			r := httptest.NewRequest(http.MethodPost, reachablePath, strings.NewReader(tt.body))
			if tt.contentType != "" {
				r.Header.Set("Content-Type", tt.contentType)
			}

			got := reach(newValhallaClient(f.srv.URL), r)

			checkReachError(t, got, tt.status, tt.code)
			if f.locateN.Load() != 0 || f.isochrone.Load() != 0 {
				t.Error("the engine was called for a request that is not valid")
			}
		})
	}
}

// The start is rounded before the box is checked: 40.74996 is not in the box as sent, and is on its edge once rounded.
func TestReachableRoundsBeforeTheBox(t *testing.T) {
	t.Parallel()
	f := newFakeValhalla(t, jsonH(`[{"edges":[{"correlated_lat":40.7501,"correlated_lon":-8.3}]}]`), nil)
	got := reach(newValhallaClient(f.srv.URL), reachReq(`{"lat":40.74996,"lon":-8.3,"mode":"car"}`))
	if got.res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d: %.200s", got.res.StatusCode, got.body)
	}
	if !strings.Contains(f.locateIn[0], `"lat":40.75,`) {
		t.Errorf("locate got %s, want the rounded 40.75", f.locateIn[0])
	}
}

func TestReachableNoRoadNearby(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		mode   string
		locate http.HandlerFunc
		wantOK bool
	}{
		{"no edges at all", "car", jsonH(`[{"edges":null}]`), false},
		{"empty edges", "walk", jsonH(`[{"edges":[]}]`), false},
		{"car 499 m", "car", locateAt(499), true},
		{"car 501 m", "car", locateAt(501), false},
		{"walk 199 m", "walk", locateAt(199), true},
		{"walk 201 m", "walk", locateAt(201), false},
		{"300 m is a road for a car", "car", locateAt(300), true},
		{"300 m is not a path for a walker", "walk", locateAt(300), false},
		// Measured with real tiles on a junction: Valhalla answers "nodes" AND "edges" (the edges have the
		// coordinates and distance 0), and a node has no correlated coordinates. Only the edges are read.
		{"a junction: a node next to the edges", "car", jsonH(fmt.Sprintf(
			`[{"edges":[{"correlated_lat":%.7f,"correlated_lon":%v}],"nodes":[{"node_id":{"id":1}}]}]`, startLat, startLon)), true},
		{"the nearest of two edges counts", "walk", jsonH(fmt.Sprintf(
			`[{"edges":[{"correlated_lat":%.7f,"correlated_lon":%v},{"correlated_lat":%.7f,"correlated_lon":%v}]}]`,
			startLat+900/metresPerDegree, startLon, startLat+50/metresPerDegree, startLon)), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFakeValhalla(t, tt.locate, nil)
			got := reach(newValhallaClient(f.srv.URL), reachReq(fmt.Sprintf(`{"lat":41.60917,"lon":-8.31777,"mode":%q}`, tt.mode)))
			if tt.wantOK {
				if got.res.StatusCode != http.StatusOK {
					t.Errorf("status = %d, want 200: %.200s", got.res.StatusCode, got.body)
				}
				checkReach(t, got)
				return
			}
			checkReachError(t, got, 422, "no_road_nearby")
			if f.isochrone.Load() != 0 {
				t.Error("the isochrone was asked for a point with no road")
			}
		})
	}
}

func TestReachableEngineFailures(t *testing.T) {
	t.Parallel()
	bigNoise := strings.Repeat(" ", maxValhallaBody+10) + "[]"
	feature := func(c, geom string) string {
		return fmt.Sprintf(`{"properties":{"contour":%s},"geometry":%s}`, c, geom)
	}
	poly := `{"type":"Polygon","coordinates":[[[-8.5,41.5],[-8.4,41.5],[-8.4,41.4],[-8.5,41.5]]]}`
	three := func(a, b, c string) string { return `{"features":[` + a + `,` + b + `,` + c + `]}` }
	// Valid, but with more points than the API accepts for the three areas together (and under the size limit).
	hugeRing := three(feature("15", `{"type":"Polygon","coordinates":[[`+strings.Repeat("[-8.5,41.5],", maxAreaPoints)+`[-8.5,41.5],[-8.5,41.5],[-8.5,41.5],[-8.5,41.5]]]}`), feature("30", poly), feature("60", poly))

	tests := []struct {
		name        string
		locate, iso http.HandlerFunc
		wantKind    string
	}{
		{"locate 500", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) }, nil, "status_500"},
		{"locate 400", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(400) }, nil, "status_400"},
		{"locate is not json", jsonH(`<html>`), nil, "bad_response"},
		{"locate answers an empty list", jsonH(`[]`), nil, "bad_response"},
		{"locate answers two entries", jsonH(`[{},{}]`), nil, "bad_response"},
		{"edge without coordinates", jsonH(`[{"edges":[{}]}]`), nil, "bad_response"},
		{"edge out of range", jsonH(`[{"edges":[{"correlated_lat":999,"correlated_lon":-8.3}]}]`), nil, "bad_response"},
		{"locate too large", jsonH(bigNoise), nil, "too_large"},
		{"locate redirects", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/isochrone", http.StatusFound) }, nil, "status_302"},
		{"isochrone 500", nil, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) }, "status_500"},
		{"isochrone 400", nil, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(400) }, "status_400"},
		{"isochrone is not json", nil, jsonH(`garbage`), "bad_response"},
		{"isochrone with no features", nil, jsonH(`{"features":[]}`), "bad_response"},
		{"isochrone with two contours", nil, jsonH(isoJSON(15, 30)), "bad_response"},
		{"isochrone with four contours", nil, jsonH(isoJSON(15, 30, 60, 90)), "bad_response"},
		{"isochrone with a repeated contour", nil, jsonH(isoJSON(15, 15, 60)), "bad_response"},
		{"isochrone with the wrong contours", nil, jsonH(isoJSON(10, 20, 30)), "bad_response"},
		{"isochrone without contour", nil, jsonH(three(feature("null", poly), feature("30", poly), feature("60", poly))), "bad_response"},
		{"isochrone with a fractional contour", nil, jsonH(three(feature("15.5", poly), feature("30", poly), feature("60", poly))), "bad_response"},
		{"isochrone with a point", nil, jsonH(three(feature("15", `{"type":"Point","coordinates":[-8.5,41.5]}`), feature("30", poly), feature("60", poly))), "bad_response"},
		{"isochrone with a ring of 3 points", nil, jsonH(three(feature("15", `{"type":"Polygon","coordinates":[[[-8.5,41.5],[-8.4,41.5],[-8.5,41.5]]]}`), feature("30", poly), feature("60", poly))), "bad_response"},
		{"isochrone with no rings", nil, jsonH(three(feature("15", `{"type":"Polygon","coordinates":[]}`), feature("30", poly), feature("60", poly))), "bad_response"},
		{"isochrone with a coordinate out of range", nil, jsonH(three(feature("15", `{"type":"Polygon","coordinates":[[[-8.5,41.5],[-8.4,91.5],[-8.4,41.4],[-8.5,41.5]]]}`), feature("30", poly), feature("60", poly))), "bad_response"},
		{"isochrone with a 3 number coordinate", nil, jsonH(three(feature("15", `{"type":"Polygon","coordinates":[[[-8.5,41.5,1],[-8.4,41.5],[-8.4,41.4],[-8.5,41.5]]]}`), feature("30", poly), feature("60", poly))), "bad_response"},
		{"isochrone with an open ring", nil, jsonH(three(feature("15", `{"type":"Polygon","coordinates":[[[-8.5,41.5],[-8.4,41.5],[-8.4,41.4],[-8.3,41.3]]]}`), feature("30", poly), feature("60", poly))), "bad_response"},
		{"isochrone with a null coordinate", nil, jsonH(three(feature("15", `{"type":"Polygon","coordinates":[[[-8.5,41.5],[null,null],[-8.4,41.4],[-8.5,41.5]]]}`), feature("30", poly), feature("60", poly))), "bad_response"},
		{"isochrone with too many points", nil, jsonH(hugeRing), "bad_response"},
		{"isochrone too large", nil, jsonH(bigNoise), "too_large"},
		{"isochrone redirects", nil, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/locate", http.StatusFound) }, "status_302"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFakeValhalla(t, tt.locate, tt.iso)
			got := reach(newValhallaClient(f.srv.URL), reachReq(reachBody))
			checkEngineDown(t, got, tt.wantKind)
		})
	}

	t.Run("nothing listens", func(t *testing.T) {
		t.Parallel()
		f := newFakeValhalla(t, nil, nil)
		f.srv.Close()
		checkEngineDown(t, reach(newValhallaClient(f.srv.URL), reachReq(reachBody)), "unreachable")
	})

	t.Run("the engine is too slow", func(t *testing.T) {
		t.Parallel()
		stuck := make(chan struct{})
		f := newFakeValhalla(t, func(http.ResponseWriter, *http.Request) { <-stuck }, nil)
		defer close(stuck)
		// The handler's own timeout (a parameter, 50 ms here; reachableTimeout in production), not one of the request.
		var buf bytes.Buffer
		logger := privacyLogger(&buf)
		mux := http.NewServeMux()
		mux.HandleFunc("POST /reachable", handleReachable(logger, newReachability(newValhallaClient(f.srv.URL), 50*time.Millisecond)))
		checkEngineDown(t, serveReach(newHandler(logger, mux), &buf, reachReq(reachBody)), "timeout")
	})

	t.Run("not configured", func(t *testing.T) {
		t.Parallel()
		// Still a 503 with the fixed body, but no WARN per request: it is the normal state without the routing profile.
		got := reach(nil, reachReq(reachBody))
		checkReachError(t, got, http.StatusServiceUnavailable, "routing_unavailable")
		if n := len(logLines(t, got.log)["routing unavailable"]); n != 0 {
			t.Errorf("got %d WARN lines for a routing that is not configured: %s", n, got.log)
		}
	})
}

// checkEngineDown: 503 with the fixed body and Retry-After, one WARN line with the kind and nothing else.
func checkEngineDown(t *testing.T, got searchResult, wantKind string) {
	t.Helper()
	checkReachError(t, got, http.StatusServiceUnavailable, "routing_unavailable")
	if got.res.Header.Get("Retry-After") == "" {
		t.Error("no Retry-After on the 503")
	}
	warns := logLines(t, got.log)["routing unavailable"]
	if len(warns) != 1 || warns[0]["kind"] != wantKind || warns[0]["route"] != "POST /reachable" || len(warns[0]) != 4 {
		t.Errorf("want one WARN line with route, kind=%q and nothing else: %s", wantKind, got.log)
	}
}

// reachHandlerWithTimeout is the handler with its own timeout, over a Valhalla that never answers (it does not
// notice that the caller left, like the real one). It returns the handler, the log and a count of calls that started.
func reachHandlerWithTimeout(t *testing.T, timeout time.Duration) (http.Handler, *bytes.Buffer, *fakeValhalla) {
	t.Helper()
	stuck := make(chan struct{})
	f := newFakeValhalla(t, func(http.ResponseWriter, *http.Request) { <-stuck }, nil)
	t.Cleanup(func() { close(stuck) }) // runs before the cleanup of the fake server, which waits for its handlers
	var buf bytes.Buffer
	logger := privacyLogger(&buf)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /reachable", handleReachable(logger, newReachability(newValhallaClient(f.srv.URL), timeout)))
	return newHandler(logger, mux), &buf, f
}

// A client that leaves is not a failure of the server: no WARN line. The call to Valhalla goes on until its
// timeout (it does not stop when the client leaves), so the answer is only written after it.
func TestReachableClientGone(t *testing.T) {
	t.Parallel()
	h, buf, _ := reachHandlerWithTimeout(t, 50*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	got := serveReach(h, buf, reachReq(reachBody).WithContext(ctx))

	if n := len(logLines(t, got.log)["routing unavailable"]); n != 0 {
		t.Errorf("got %d WARN lines for a canceled client: %s", n, got.log)
	}
}

// After a timeout the slots stay taken for as long again: Valhalla may still be computing, and the 4 slots are
// what limits its work. 4 requests time out at the same time, and a 5th, right after, is turned away.
func TestReachableSlotsStayTakenAfterATimeout(t *testing.T) {
	t.Parallel()
	const timeout = 300 * time.Millisecond
	h, _, f := reachHandlerWithTimeout(t, timeout)
	var wg sync.WaitGroup
	for range maxReachableRequests {
		wg.Add(1)
		go func() {
			defer wg.Done()
			serveReach(h, &bytes.Buffer{}, reachReq(reachBody))
		}()
	}
	wg.Wait() // all 4 have answered 503 (timeout)
	if f.locateN.Load() != maxReachableRequests {
		t.Fatalf("%d calls reached the engine, want %d", f.locateN.Load(), maxReachableRequests)
	}

	if got := serveReach(h, &bytes.Buffer{}, reachReq(reachBody)); got.res.StatusCode != http.StatusServiceUnavailable || f.locateN.Load() != maxReachableRequests {
		t.Errorf("5th request right after the timeouts: status %d, %d calls reached the engine, want 503 and %d", got.res.StatusCode, f.locateN.Load(), maxReachableRequests)
	}
	time.Sleep(timeout + 100*time.Millisecond) // the slots come back
	serveReach(h, &bytes.Buffer{}, reachReq(reachBody))
	if f.locateN.Load() != maxReachableRequests+1 {
		t.Errorf("after the wait the engine was called %d times, want %d", f.locateN.Load(), maxReachableRequests+1)
	}
}

func TestReachableBusy(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	f := newFakeValhalla(t, nil, func(w http.ResponseWriter, r *http.Request) {
		<-release
		jsonH(isoJSON(60, 15, 30))(w, r)
	})
	// Also on a t.Fatal: the cleanup of the fake server waits for the handlers that are stuck (it runs after this one).
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	t.Cleanup(unblock)
	h, buf := reachHandler(newValhallaClient(f.srv.URL))

	var wg sync.WaitGroup
	codes := make(chan int, maxReachableRequests)
	for range maxReachableRequests {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes <- serveReach(h, &bytes.Buffer{}, reachReq(reachBody)).res.StatusCode
		}()
	}
	for deadline := time.Now().Add(5 * time.Second); f.isochrone.Load() < maxReachableRequests; {
		if time.Now().After(deadline) {
			t.Fatal("the 4 requests did not reach the engine")
		}
		time.Sleep(5 * time.Millisecond)
	}

	got := serveReach(h, buf, reachReq(reachBody)) // the 5th, while 4 are running
	// A 503 with Retry-After, and no WARN: anyone can provoke "busy", so only the access line records it.
	checkReachError(t, got, http.StatusServiceUnavailable, "routing_unavailable")
	if got.res.Header.Get("Retry-After") == "" || len(logLines(t, got.log)["routing unavailable"]) != 0 {
		t.Errorf("busy: Retry-After=%q, log: %s", got.res.Header.Get("Retry-After"), got.log)
	}
	if f.locateN.Load() != maxReachableRequests {
		t.Errorf("the busy request reached the engine: %d locate calls", f.locateN.Load())
	}

	unblock()
	wg.Wait()
	close(codes)
	for c := range codes {
		if c != http.StatusOK {
			t.Errorf("a running request ended with %d, want 200", c)
		}
	}
	if again := serveReach(h, &bytes.Buffer{}, reachReq(reachBody)); again.res.StatusCode != http.StatusOK {
		t.Errorf("after the others finished: status %d, want 200", again.res.StatusCode)
	}
}

// A slot is given back on every way out: 4 failures in a row on a handler with 4 slots, then a success.
func TestReachableSlotsAreReleased(t *testing.T) {
	t.Parallel()
	var failing atomic.Bool
	failing.Store(true)
	f := newFakeValhalla(t, nil, func(w http.ResponseWriter, r *http.Request) {
		if failing.Load() {
			w.WriteHeader(500)
			return
		}
		jsonH(isoJSON(15, 30, 60))(w, r)
	})
	h, _ := reachHandler(newValhallaClient(f.srv.URL))
	for range 2 * maxReachableRequests {
		if got := serveReach(h, &bytes.Buffer{}, reachReq(reachBody)); got.res.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("status = %d, want 503", got.res.StatusCode)
		}
	}
	failing.Store(false)
	if got := serveReach(h, &bytes.Buffer{}, reachReq(reachBody)); got.res.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", got.res.StatusCode)
	}
}

// With the engine down, the rest of the API works and /reachable is the only thing that fails.
func TestReachableDownDoesNotAffectTheRest(t *testing.T) {
	t.Parallel()
	f := newFakeValhalla(t, nil, nil)
	f.srv.Close()
	h, buf := reachHandler(newValhallaClient(f.srv.URL))

	for _, tt := range []struct{ method, path, body string }{
		{"GET", "/healthz", ""},
		{"GET", "/readyz", ""},
		{"POST", "/places/search", validBody},
	} {
		r := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
		r.Header.Set("Content-Type", "application/json")
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, r)
		if rr.Code != http.StatusOK {
			t.Errorf("%s %s = %d with the engine down, want 200", tt.method, tt.path, rr.Code)
		}
	}
	if got := serveReach(h, buf, reachReq(reachBody)); got.res.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("/reachable = %d, want 503", got.res.StatusCode)
	}
}

func TestReachableMethodNotAllowed(t *testing.T) {
	t.Parallel()
	h, buf := reachHandler(nil)
	got := serveReach(h, buf, httptest.NewRequest(http.MethodGet, reachablePath, nil))
	if got.res.StatusCode != http.StatusMethodNotAllowed || got.res.Header.Get("Allow") == "" {
		t.Errorf("GET /reachable = %d, Allow=%q, want 405 with Allow", got.res.StatusCode, got.res.Header.Get("Allow"))
	}
}

// The client must not use a proxy from the environment. Checked on the transport itself: a test with a proxy
// server would pass anyway, because ProxyFromEnvironment never proxies loopback addresses.
func TestValhallaClientHasNoProxy(t *testing.T) {
	t.Parallel()
	tr, ok := newValhallaClient("http://valhalla:8002").http.Transport.(*http.Transport)
	if !ok || tr.Proxy != nil {
		t.Errorf("transport = %T with Proxy set = %v, want *http.Transport with no Proxy", tr, ok && tr.Proxy != nil)
	}
}

// blockingWriter is a client that does not read: Write waits for the test. It says when the handler got there.
type blockingWriter struct {
	*httptest.ResponseRecorder
	writing chan<- struct{}
	release <-chan struct{}
}

func (b blockingWriter) Write(p []byte) (int, error) {
	b.writing <- struct{}{}
	<-b.release
	return b.ResponseRecorder.Write(p)
}

// The slot is given back when the computation ends, not when the answer has been written: 4 clients that are
// slow to read must not keep the 5th one out.
func TestReachableSlotIsFreeWhileTheAnswerIsWritten(t *testing.T) {
	t.Parallel()
	f := newFakeValhalla(t, nil, nil)
	h, _ := reachHandler(newValhallaClient(f.srv.URL))
	writing, release := make(chan struct{}, maxReachableRequests), make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	t.Cleanup(unblock)

	var wg sync.WaitGroup
	for range maxReachableRequests {
		wg.Add(1)
		go func() {
			defer wg.Done()
			h.ServeHTTP(blockingWriter{httptest.NewRecorder(), writing, release}, reachReq(reachBody))
		}()
	}
	for range maxReachableRequests {
		select {
		case <-writing:
		case <-time.After(5 * time.Second):
			t.Fatal("the 4 requests did not get to write their answer")
		}
	}

	// The same handler, so the same 4 slots.
	if got := serveReach(h, &bytes.Buffer{}, reachReq(reachBody)); got.res.StatusCode != http.StatusOK {
		t.Errorf("a 5th request, with 4 answers being written: status %d, want 200", got.res.StatusCode)
	}
	unblock()
	wg.Wait()
}

func TestHaversine(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name                   string
		lat1, lon1, lat2, lon2 float64
		want                   float64
	}{
		{"same point", 41.5, -8.4, 41.5, -8.4, 0},
		{"one degree of latitude", 41, -8, 42, -8, 111195},
		{"Braga to Porto, about 47.3 km", 41.5503, -8.4200, 41.1496, -8.6110, 47300},
	} {
		got := haversineM(tt.lat1, tt.lon1, tt.lat2, tt.lon2)
		if tol := tt.want*0.02 + 1; got < tt.want-tol || got > tt.want+tol {
			t.Errorf("%s: %.0f m, want about %.0f", tt.name, got, tt.want)
		}
	}
}

// onceFunc is sync.OnceFunc for the tests that need to unblock a fake from a cleanup and from the test body.
func onceFunc(f func()) func() {
	var once sync.Once
	return func() { once.Do(f) }
}

// waitFor polls cond for up to 5 seconds.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !cond(); {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}
