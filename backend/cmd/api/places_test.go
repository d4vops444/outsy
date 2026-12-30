package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/d4vops444/outsy/backend/internal/db"
	"github.com/d4vops444/outsy/backend/internal/places"
)

const (
	searchPath = "/places/search"

	// validBody is a valid request. Each of its numbers says where the user is, so none
	// of them may show up in a log line or a response (see leaks).
	validBody = `{"lat":41.5503,"lon":-8.4270,"radius_m":4321}`
)

// leaks come from validBody (and 1e400, which makes encoding/json build an error
// message with the number in it).
var leaks = []string{"41.55", "8.427", "4321", "1e400"}

// The fixed messages of the contract, one per code, written out here on purpose: a
// change to one of them has to change a test too.
var errorMessages = map[string]string{
	"invalid_body":           "The request body is not valid.",
	"body_too_large":         "The request body is too large.",
	"unsupported_media_type": "The request must have Content-Type application/json.",
	"invalid_coordinates":    "The coordinates are out of range.",
	"invalid_radius":         "The radius is out of range.",
	"invalid_limit":          "The limit is out of range.",
	"invalid_mode":           "The mode must be car or walk.",
	"invalid_minutes":        "The minutes must be 15, 30 or 60.",
	"no_road_nearby":         "There is no road near this point.",
	"routing_unavailable":    "Routes are not available right now.",
	"internal":               "Internal error.",
}

// fakeSearcher records what the handler passes to PlacesNear and answers with rows or err.
type fakeSearcher struct {
	rows []db.PlacesWithinRadiusRow
	err  error

	calls             int
	lon, lat, radiusM float64
	limit             int32
	ctx               context.Context

	// The last search with "within".
	areaCalls        int
	area             string
	areaLon, areaLat float64
	areaRadius       *float64
	areaLimit        int32
}

func (f *fakeSearcher) PlacesNear(ctx context.Context, lon, lat, radiusM float64, limit int32) ([]db.PlacesWithinRadiusRow, error) {
	f.calls++
	f.ctx, f.lon, f.lat, f.radiusM, f.limit = ctx, lon, lat, radiusM, limit
	return f.rows, f.err
}

// PlacesInArea records what the handler passes for a search with "within".
func (f *fakeSearcher) PlacesInArea(ctx context.Context, areaGeoJSON string, lon, lat float64, radiusM *float64, limit int32) ([]db.PlacesWithinRadiusRow, error) {
	f.areaCalls++
	f.area, f.areaLon, f.areaLat, f.areaRadius, f.areaLimit = areaGeoJSON, lon, lat, radiusM, limit
	return f.rows, f.err
}

// noPing is a ready pinger for tests that never touch /readyz.
type noPing struct{}

func (noPing) Ping(context.Context) error { return nil }

// failOnRead is a body the handler must not read.
type failOnRead struct{ t *testing.T }

func (f failOnRead) Read([]byte) (int, error) {
	f.t.Error("the handler read the body")
	return 0, io.EOF
}
func (failOnRead) Close() error { return nil }

// searchResult is what a test looks at after one request.
type searchResult struct {
	res  *http.Response
	body string
	log  string
}

// privacyLogger drops the time and the duration. The duration is logged in nanoseconds,
// so it could by chance contain "4321" and make a privacy test flaky.
func privacyLogger(w io.Writer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			if a.Key == slog.TimeKey || a.Key == "duration" {
				return slog.Attr{}
			}
			return a
		},
	}))
}

func post(body, contentType string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, searchPath, strings.NewReader(body))
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
	}
	return r
}

// search sends r through the real middleware and routes, over the given searcher.
func search(p placesSearcher, r *http.Request) searchResult {
	var buf bytes.Buffer
	logger := privacyLogger(&buf)
	rr := httptest.NewRecorder()
	newHandler(logger, routes(logger, noPing{}, p)).ServeHTTP(rr, r)
	return searchResult{res: rr.Result(), body: rr.Body.String(), log: buf.String()}
}

// checkCommon asserts what holds for every response of the endpoint: the security
// headers, JSON, nothing of the request in the body or the log, one access line.
func checkCommon(t *testing.T, got searchResult) {
	t.Helper()
	for k, v := range map[string]string{
		"X-Content-Type-Options": "nosniff",
		"Cache-Control":          "no-store",
		"Referrer-Policy":        "no-referrer",
	} {
		if h := got.res.Header.Get(k); h != v {
			t.Errorf("header %s = %q, want %q", k, h, v)
		}
	}
	if ct := got.res.Header.Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	for _, leak := range leaks {
		if strings.Contains(got.body, leak) {
			t.Errorf("response body contains %q: %s", leak, got.body)
		}
		if strings.Contains(got.log, leak) {
			t.Errorf("log contains %q: %s", leak, got.log)
		}
	}
	lines := logLines(t, got.log)
	if len(lines["request"]) != 1 {
		t.Fatalf("got %d request lines, want 1: %s", len(lines["request"]), got.log)
	}
	req := lines["request"][0]
	if req["route"] != "POST /places/search" || req["method"] != http.MethodPost || req["status"] != float64(got.res.StatusCode) {
		t.Errorf("request line = %v, want route %q, method POST, status %d", req, "POST /places/search", got.res.StatusCode)
	}
}

// checkError asserts the status and the exact fixed body of an error.
func checkError(t *testing.T, got searchResult, status int, code string) {
	t.Helper()
	if got.res.StatusCode != status {
		t.Errorf("status = %d, want %d (body %s)", got.res.StatusCode, status, got.body)
	}
	if want := fmt.Sprintf(`{"code":%q,"message":%q}`, code, errorMessages[code]); got.body != want {
		t.Errorf("body = %s, want %s", got.body, want)
	}
	checkCommon(t, got)
}

func TestSearchPlacesBadRequests(t *testing.T) {
	t.Parallel()
	spaces := func(n int) string { return strings.Repeat(" ", n) }
	// A valid object padded with spaces to exactly n bytes.
	padded := func(n int) string { return validBody + spaces(n-len(validBody)) }

	tests := []struct {
		name        string
		contentType string
		body        string
		wantStatus  int
		wantCode    string
	}{
		// 413: more than 1 KiB, wherever the limit is hit.
		{"1025 bytes", "application/json", padded(1025), 413, "body_too_large"},
		{"2 KiB inside the object", "application/json", validBody[:len(validBody)-1] + spaces(2048) + "}", 413, "body_too_large"},
		{"2 KiB after the object", "application/json", validBody + spaces(2048), 413, "body_too_large"},

		// 400: the body does not have the right shape.
		{"empty", "application/json", ``, 400, "invalid_body"},
		{"only spaces", "application/json", `   `, 400, "invalid_body"},
		{"truncated", "application/json", `{`, 400, "invalid_body"},
		{"truncated after a value", "application/json", `{"lat":41.5503,"lon":-8.4270`, 400, "invalid_body"},
		{"two objects", "application/json", validBody + validBody, 400, "invalid_body"},
		{"garbage after the object", "application/json", validBody + ` x`, 400, "invalid_body"},
		{"array", "application/json", `[]`, 400, "invalid_body"},
		{"null", "application/json", `null`, 400, "invalid_body"},
		{"string", "application/json", `"41.5503"`, 400, "invalid_body"},
		{"unknown field", "application/json", `{"lat":41.5503,"lon":-8.4270,"radius_m":4321,"x":1}`, 400, "invalid_body"},
		{"lat missing", "application/json", `{"lon":-8.4270,"radius_m":4321}`, 400, "invalid_body"},
		{"lon missing", "application/json", `{"lat":41.5503,"radius_m":4321}`, 400, "invalid_body"},
		{"radius_m missing", "application/json", `{"lat":41.5503,"lon":-8.4270}`, 400, "invalid_body"},
		{"lat null", "application/json", `{"lat":null,"lon":-8.4270,"radius_m":4321}`, 400, "invalid_body"},
		{"lon null", "application/json", `{"lat":41.5503,"lon":null,"radius_m":4321}`, 400, "invalid_body"},
		{"radius_m null", "application/json", `{"lat":41.5503,"lon":-8.4270,"radius_m":null}`, 400, "invalid_body"},
		{"lat as text", "application/json", `{"lat":"41.5503","lon":-8.4270,"radius_m":4321}`, 400, "invalid_body"},
		{"radius_m as text", "application/json", `{"lat":41.5503,"lon":-8.4270,"radius_m":"4321"}`, 400, "invalid_body"},
		{"limit as text", "application/json", `{"lat":41.5503,"lon":-8.4270,"radius_m":4321,"limit":"5"}`, 400, "invalid_body"},
		{"radius_m fractional", "application/json", `{"lat":41.5503,"lon":-8.4270,"radius_m":4321.5}`, 400, "invalid_body"},
		{"radius_m beyond int32", "application/json", `{"lat":41.5503,"lon":-8.4270,"radius_m":3000000000}`, 400, "invalid_body"},
		{"limit beyond int32", "application/json", `{"lat":41.5503,"lon":-8.4270,"radius_m":4321,"limit":1e10}`, 400, "invalid_body"},
		{"lat beyond float64", "application/json", `{"lat":1e400,"lon":-8.4270,"radius_m":4321}`, 400, "invalid_body"},
		{"lon beyond float64", "application/json", `{"lat":41.5503,"lon":-1e400,"radius_m":4321}`, 400, "invalid_body"},
		{"NaN", "application/json", `{"lat":NaN,"lon":-8.4270,"radius_m":4321}`, 400, "invalid_body"},
		{"Infinity", "application/json", `{"lat":Infinity,"lon":-8.4270,"radius_m":4321}`, 400, "invalid_body"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fake := &fakeSearcher{}

			got := search(fake, post(tt.body, tt.contentType))

			checkError(t, got, tt.wantStatus, tt.wantCode)
			if fake.calls != 0 {
				t.Errorf("PlacesNear was called %d times, want 0", fake.calls)
			}
		})
	}
}

func TestSearchPlacesBodyLimitIsExact(t *testing.T) {
	t.Parallel()
	// 1024 bytes is the limit: it works, and one more does not (see TestSearchPlacesBadRequests).
	body := validBody + strings.Repeat(" ", 1024-len(validBody))
	fake := &fakeSearcher{}

	got := search(fake, post(body, "application/json"))

	if got.res.StatusCode != http.StatusOK || fake.calls != 1 {
		t.Errorf("a body of exactly 1024 bytes: status %d, calls %d, want 200 and 1", got.res.StatusCode, fake.calls)
	}
	checkCommon(t, got)
}

func TestSearchPlacesUnsupportedMediaType(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, contentType string }{
		{"missing", ""},
		{"text/plain", "text/plain"},
		{"form", "application/x-www-form-urlencoded"},
		{"multipart", "multipart/form-data; boundary=x"},
		{"another json type", "application/jsonx"},
		{"not a media type", "application/json;;;"},
		{"two types", "application/json, text/plain"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fake := &fakeSearcher{}
			r := post("", tt.contentType)
			r.Body = failOnRead{t} // the check comes before reading

			got := search(fake, r)

			checkError(t, got, http.StatusUnsupportedMediaType, "unsupported_media_type")
			if fake.calls != 0 {
				t.Errorf("PlacesNear was called %d times, want 0", fake.calls)
			}
		})
	}
}

func TestSearchPlacesAcceptsJSONContentTypes(t *testing.T) {
	t.Parallel()
	for _, ct := range []string{"application/json", "application/json; charset=utf-8", "Application/JSON", `application/json; charset="UTF-8"`} {
		t.Run(ct, func(t *testing.T) {
			t.Parallel()
			fake := &fakeSearcher{}

			got := search(fake, post(validBody, ct))

			if got.res.StatusCode != http.StatusOK || fake.calls != 1 {
				t.Errorf("status %d, calls %d, want 200 and 1", got.res.StatusCode, fake.calls)
			}
			checkCommon(t, got)
		})
	}
}

// The limits themselves are checked by the real db.Queries.PlacesNear, which rejects
// before it uses the connection: so these tests need no database.
func TestSearchPlacesOutOfLimits(t *testing.T) {
	t.Parallel()
	pool := unreachablePool(t)
	tests := []struct {
		name     string
		body     string
		wantCode string
	}{
		{"lat above 90", `{"lat":91,"lon":-8.4270,"radius_m":4321}`, "invalid_coordinates"},
		{"lat below -90", `{"lat":-90.0001,"lon":-8.4270,"radius_m":4321}`, "invalid_coordinates"},
		{"lon below -180", `{"lat":41.5503,"lon":-180.5,"radius_m":4321}`, "invalid_coordinates"},
		{"lon above 180", `{"lat":41.5503,"lon":180.1,"radius_m":4321}`, "invalid_coordinates"},
		{"radius 0", `{"lat":41.5503,"lon":-8.4270,"radius_m":0}`, "invalid_radius"},
		{"radius negative", `{"lat":41.5503,"lon":-8.4270,"radius_m":-5}`, "invalid_radius"},
		{"radius above the maximum", `{"lat":41.5503,"lon":-8.4270,"radius_m":100001}`, "invalid_radius"},
		{"limit 0 is not the default", `{"lat":41.5503,"lon":-8.4270,"radius_m":4321,"limit":0}`, "invalid_limit"},
		{"limit negative", `{"lat":41.5503,"lon":-8.4270,"radius_m":4321,"limit":-1}`, "invalid_limit"},
		{"limit above the maximum", `{"lat":41.5503,"lon":-8.4270,"radius_m":4321,"limit":51}`, "invalid_limit"},
		// The order is deliberate: the handler rejects limit before PlacesNear checks the
		// coordinates, so with two errors the client gets invalid_limit.
		{"lat above 90 and limit 0", `{"lat":91,"lon":-8.4270,"radius_m":4321,"limit":0}`, "invalid_limit"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := search(db.New(pool), post(tt.body, "application/json"))

			checkError(t, got, http.StatusUnprocessableEntity, tt.wantCode)
		})
	}
}

// The handler must hand the arguments over in the order PlacesNear takes them: (lon, lat).
func TestSearchPlacesArguments(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		body      string
		wantLimit int32
	}{
		{"without limit it passes 0, which PlacesNear turns into the default", `{"lat":41.5503,"lon":-8.4270,"radius_m":5000}`, 0},
		{"limit 1", `{"lat":41.5503,"lon":-8.4270,"radius_m":5000,"limit":1}`, 1},
		{"limit 50", `{"lat":41.5503,"lon":-8.4270,"radius_m":5000,"limit":50}`, 50},
		{"limit null is the same as omitted", `{"lat":41.5503,"lon":-8.4270,"radius_m":5000,"limit":null}`, 0},
		{"fields in another order", `{"limit":7,"radius_m":5000,"lon":-8.4270,"lat":41.5503}`, 7},
		{"spaces and a new line at the end, as curl sends them", " {\"lat\": 41.5503,\n\"lon\": -8.4270, \"radius_m\": 5000}\n", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fake := &fakeSearcher{}

			got := search(fake, post(tt.body, "application/json"))

			if got.res.StatusCode != http.StatusOK {
				t.Fatalf("status = %d, want 200 (body %s)", got.res.StatusCode, got.body)
			}
			if fake.calls != 1 || fake.lon != -8.4270 || fake.lat != 41.5503 || fake.radiusM != 5000 || fake.limit != tt.wantLimit {
				t.Errorf("PlacesNear(lon=%v, lat=%v, radiusM=%v, limit=%d) x%d, want (-8.427, 41.5503, 5000, %d) x1",
					fake.lon, fake.lat, fake.radiusM, fake.limit, fake.calls, tt.wantLimit)
			}
		})
	}
}

func TestSearchPlacesResponse(t *testing.T) {
	t.Parallel()
	// Not the coordinates of validBody: the privacy check would see them in the response.
	two := []db.PlacesWithinRadiusRow{
		{ID: 12, Name: "Alpha", Category: "eat", Lat: 41.25, Lon: -8.75, DistanceM: 999.6},
		{ID: 7, Name: "Beta", Category: "do", Lat: 41.5, Lon: -8.5, DistanceM: 4500.4},
	}
	tests := []struct {
		name string
		rows []db.PlacesWithinRadiusRow
		want string
	}{
		{"nil is an empty array, not null", nil, `{"places":[]}`},
		{"empty slice", []db.PlacesWithinRadiusRow{}, `{"places":[]}`},
		{
			"fields, order and distance rounded to the metre", two,
			`{"places":[{"id":12,"name":"Alpha","category":"eat","lat":41.25,"lon":-8.75,"distance_m":1000},` +
				`{"id":7,"name":"Beta","category":"do","lat":41.5,"lon":-8.5,"distance_m":4500}]}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := search(&fakeSearcher{rows: tt.rows}, post(validBody, "application/json"))

			if got.res.StatusCode != http.StatusOK || got.body != tt.want {
				t.Errorf("response = %d %s, want 200 %s", got.res.StatusCode, got.body, tt.want)
			}
			checkCommon(t, got)
		})
	}
}

func TestSearchPlacesDatabaseErrors(t *testing.T) {
	t.Parallel()
	pgErr := func(code string) error {
		// The message is what a driver could one day put the parameters into.
		return fmt.Errorf("query: %w", &pgconn.PgError{Code: code, Message: "failed for 41.5503, -8.4270", Detail: "radius 4321"})
	}
	tests := []struct {
		name     string
		err      error
		wantKind string
	}{
		{"plain error", errors.New("boom 41.5503"), "other"},
		{"query cancelled by statement_timeout", pgErr("57014"), "57014"},
		{"another SQLSTATE", pgErr("08006"), "08006"},
		{"deadline of the handler", fmt.Errorf("query: %w", context.DeadlineExceeded), "timeout"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := search(&fakeSearcher{err: tt.err}, post(validBody, "application/json"))

			checkError(t, got, http.StatusInternalServerError, "internal")
			lines := logLines(t, got.log)
			if len(lines["places search failed"]) != 1 {
				t.Fatalf("got %d \"places search failed\" lines, want 1: %s", len(lines["places search failed"]), got.log)
			}
			// Exactly these keys: nothing else may carry a message, an argument or a count.
			entry := lines["places search failed"][0]
			if len(entry) != 4 || entry["level"] != "ERROR" || entry["route"] != "POST /places/search" || entry["kind"] != tt.wantKind {
				t.Errorf("error line = %v, want only level ERROR, route, kind %q and msg", entry, tt.wantKind)
			}
			for _, secret := range []string{"boom", "failed for", "radius"} {
				if strings.Contains(got.log, secret) || strings.Contains(got.body, secret) {
					t.Errorf("the error text %q reached the log or the response", secret)
				}
			}
		})
	}
}

// A client that went away is not a server failure: no ERROR line (the 500 goes nowhere).
func TestSearchPlacesClientGone(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	fake := &fakeSearcher{err: context.Canceled}

	got := search(fake, post(validBody, "application/json").WithContext(ctx))

	if lines := logLines(t, got.log); len(lines["places search failed"]) != 0 {
		t.Errorf("unexpected ERROR line for a cancelled request: %s", got.log)
	}
	checkError(t, got, http.StatusInternalServerError, "internal")
}

// The other half of the condition: a context.Canceled error while the request is still
// alive (say, the handler's own deadline machinery cancelled something) is a server
// problem and must log.
func TestSearchPlacesCanceledErrorWithLiveRequest(t *testing.T) {
	t.Parallel()
	fake := &fakeSearcher{err: fmt.Errorf("query: %w", context.Canceled)}

	got := search(fake, post(validBody, "application/json"))

	checkError(t, got, http.StatusInternalServerError, "internal")
	lines := logLines(t, got.log)
	if len(lines["places search failed"]) != 1 || lines["places search failed"][0]["kind"] != "other" {
		t.Errorf("want one ERROR line with kind other: %s", got.log)
	}
}

// Only context.Canceled on a cancelled request is silenced: a real database error still
// logs, even if the client has left by the time it is handled.
func TestSearchPlacesRealErrorAfterClientGone(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	fake := &fakeSearcher{err: &pgconn.PgError{Code: "08006"}}

	got := search(fake, post(validBody, "application/json").WithContext(ctx))

	lines := logLines(t, got.log)
	if len(lines["places search failed"]) != 1 || lines["places search failed"][0]["kind"] != "08006" {
		t.Errorf("want one ERROR line with kind 08006: %s", got.log)
	}
}

// Each known code is written as a JSON body with its fixed message, and only "internal" is
// a 500; an unknown code is answered as "internal". That the codes equal the enum of the
// contract is checked by TestErrorCodesMatchContract (integration tests only).
func TestWriteErrorCodes(t *testing.T) {
	t.Parallel()
	for code, message := range errorMessages {
		t.Run(code, func(t *testing.T) {
			t.Parallel()
			rr := httptest.NewRecorder()

			writeError(rr, code)

			wantBody := fmt.Sprintf(`{"code":%q,"message":%q}`, code, message)
			if (rr.Code == http.StatusInternalServerError) != (code == codeInternal) || rr.Body.String() != wantBody {
				t.Errorf("writeError(%q) = %d %s, want a status other than 500 (except internal) and %s", code, rr.Code, rr.Body, wantBody)
			}
		})
	}
	t.Run("unknown code", func(t *testing.T) {
		t.Parallel()
		rr := httptest.NewRecorder()

		writeError(rr, "no_such_code")

		if want := `{"code":"internal","message":"Internal error."}`; rr.Code != http.StatusInternalServerError || rr.Body.String() != want {
			t.Errorf("writeError(unknown) = %d %s, want 500 %s", rr.Code, rr.Body, want)
		}
	})
}

func TestSearchPlacesDeadline(t *testing.T) {
	t.Parallel()
	fake := &fakeSearcher{}
	start := time.Now()

	got := search(fake, post(validBody, "application/json"))

	end := time.Now()
	if got.res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", got.res.StatusCode)
	}
	deadline, ok := fake.ctx.Deadline()
	if !ok {
		t.Fatal("the context of the search has no deadline")
	}
	if deadline.Before(start.Add(searchTimeout)) || deadline.After(end.Add(searchTimeout)) {
		t.Errorf("deadline = %v, want searchTimeout (%v) after the request started", deadline, searchTimeout)
	}
	if fake.ctx.Err() == nil {
		t.Error("the context was not cancelled when the handler returned")
	}
}

func TestSearchPlacesMethod(t *testing.T) {
	t.Parallel()
	for _, m := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
		t.Run(m, func(t *testing.T) {
			t.Parallel()
			fake := &fakeSearcher{}
			r := httptest.NewRequest(m, searchPath+"?lat=41.5503&lon=-8.4270", nil)

			got := search(fake, r)

			if got.res.StatusCode != http.StatusMethodNotAllowed || got.res.Header.Get("Allow") != "POST" {
				t.Errorf("%s = %d Allow %q, want 405 Allow: POST", m, got.res.StatusCode, got.res.Header.Get("Allow"))
			}
			if fake.calls != 0 {
				t.Errorf("PlacesNear was called %d times, want 0", fake.calls)
			}
			for _, leak := range leaks {
				if strings.Contains(got.log, leak) {
					t.Errorf("log contains %q: %s", leak, got.log)
				}
			}
		})
	}
}

// Each of the six categories reaches the response as the slug the database holds.
func TestSearchPlacesCategories(t *testing.T) {
	t.Parallel()
	for _, c := range places.Categories() {
		t.Run(string(c), func(t *testing.T) {
			t.Parallel()
			rows := []db.PlacesWithinRadiusRow{{ID: 1, Name: "Alpha", Category: string(c), Lat: 41.25, Lon: -8.75, DistanceM: 10}}

			got := search(&fakeSearcher{rows: rows}, post(validBody, "application/json"))

			want := `{"places":[{"id":1,"name":"Alpha","category":"` + string(c) + `","lat":41.25,"lon":-8.75,"distance_m":10}]}`
			if got.res.StatusCode != http.StatusOK || got.body != want {
				t.Errorf("response = %d %s, want 200 %s", got.res.StatusCode, got.body, want)
			}
		})
	}
}
