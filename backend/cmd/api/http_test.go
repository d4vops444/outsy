package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/d4vops444/outsy/backend/internal/db"
)

func TestRoutes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		method     string
		target     string
		wantStatus int
		wantHeader map[string]string
		wantBody   string // checked only when non-empty
	}{
		{"healthz", http.MethodGet, "/healthz", http.StatusOK, map[string]string{"Content-Type": "application/json"}, `{"status":"ok"}`},
		{"healthz head", http.MethodHead, "/healthz", http.StatusOK, nil, ""},
		{"healthz post", http.MethodPost, "/healthz", http.StatusMethodNotAllowed, map[string]string{"Allow": "GET, HEAD"}, ""},
		{"unknown path", http.MethodGet, "/nope", http.StatusNotFound, nil, ""},
		{"readyz without database", http.MethodGet, "/readyz", http.StatusServiceUnavailable, map[string]string{"Content-Type": "application/json"}, `{"status":"unavailable"}`},
		{"readyz head", http.MethodHead, "/readyz", http.StatusServiceUnavailable, nil, ""},
		{"readyz post", http.MethodPost, "/readyz", http.StatusMethodNotAllowed, map[string]string{"Allow": "GET, HEAD"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rr := httptest.NewRecorder()
			testRoutes(t).ServeHTTP(rr, httptest.NewRequest(tt.method, tt.target, nil))

			if rr.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rr.Code, tt.wantStatus)
			}
			for k, v := range tt.wantHeader {
				if got := rr.Header().Get(k); got != v {
					t.Errorf("header %s = %q, want %q", k, got, v)
				}
			}
			if tt.wantBody != "" && rr.Body.String() != tt.wantBody {
				t.Errorf("body = %q, want %q", rr.Body.String(), tt.wantBody)
			}
		})
	}
}

// testRoutes builds the routes over a pool aimed at a port nothing listens on, so
// /readyz answers 503 at once and the other routes do not need a database.
func testRoutes(t *testing.T) http.Handler {
	t.Helper()
	pool := unreachablePool(t)
	return routes(slog.New(slog.DiscardHandler), pool, db.New(pool))
}

func unreachablePool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	cfg, err := loadConfig(envFrom(withDB(nil)))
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

// The 503 body is fixed: nothing about the database may reach the client, and the
// reason goes to the server log.
func TestReadyzUnavailable(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	logger := loggerWithoutTime(&buf)
	rr := httptest.NewRecorder()

	pool := unreachablePool(t)
	newHandler(logger, routes(logger, pool, db.New(pool))).ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/readyz", nil))

	res := rr.Result()
	if res.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503", res.StatusCode)
	}
	if got := rr.Body.String(); got != `{"status":"unavailable"}` {
		t.Errorf("body = %q, want the fixed unavailable body", got)
	}
	for k, v := range map[string]string{
		"Content-Type":           "application/json",
		"X-Content-Type-Options": "nosniff",
		"Cache-Control":          "no-store",
		"Referrer-Policy":        "no-referrer",
	} {
		if got := res.Header.Get(k); got != v {
			t.Errorf("header %s = %q, want %q", k, got, v)
		}
	}
	if lines := logLines(t, buf.String()); len(lines["readiness check failed"]) != 1 {
		t.Errorf("want one \"readiness check failed\" log line, got: %s", buf.String())
	}
}

// The request log must carry the route pattern and never the path or query,
// which may hold personal data such as coordinates. /healthz is logged at debug
// only, so its case uses a debug logger: with an info logger the buffer would be
// empty and the test would pass without proving anything.
func TestLogRequestsPrivacy(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		level      slog.Level
		target     string
		wantRoute  string
		wantStatus int
	}{
		{"healthz at debug", slog.LevelDebug, "/healthz?lat=41.15&lon=-8.61", "GET /healthz", http.StatusOK},
		{"readyz at info", slog.LevelInfo, "/readyz?lat=41.15&lon=-8.61", "GET /readyz", http.StatusServiceUnavailable},
		{"unknown path", slog.LevelInfo, "/nope?lat=41.15&lon=-8.61", "", http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var buf bytes.Buffer
			logger := loggerWithoutTimeAt(&buf, tt.level)

			logRequests(logger, testRoutes(t)).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, tt.target, nil))

			line := buf.String()
			for _, leak := range []string{"41.15", "-8.61", "lat", "lon", "nope"} {
				if strings.Contains(line, leak) {
					t.Errorf("log line contains %q: %s", leak, line)
				}
			}
			var entry struct {
				Method string `json:"method"`
				Route  string `json:"route"`
				Status int    `json:"status"`
			}
			if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
				t.Fatalf("log line is not one JSON object: %v: %s", err, line)
			}
			if entry.Method != http.MethodGet || entry.Route != tt.wantRoute || entry.Status != tt.wantStatus {
				t.Errorf("log = %+v, want method=GET route=%q status=%d", entry, tt.wantRoute, tt.wantStatus)
			}
		})
	}
}

// A client-chosen method must not make the log line grow with it.
func TestLogRequestsMethod(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		method string
		want   string
	}{
		{"known", http.MethodPost, http.MethodPost},
		{"unknown", "PURGE", "other"},
		{"huge", strings.Repeat("A", 100_000), "other"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var buf bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&buf, nil))

			logRequests(logger, testRoutes(t)).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(tt.method, "/healthz", nil))

			var entry struct {
				Method string `json:"method"`
			}
			if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
				t.Fatalf("log line is not one JSON object: %v", err)
			}
			if entry.Method != tt.want {
				t.Errorf("method = %q, want %q", entry.Method, tt.want)
			}
			if buf.Len() > 1024 {
				t.Errorf("log line is %d bytes, want <= 1024", buf.Len())
			}
		})
	}
}

// The healthcheck calls /healthz every 5 s: its access line is debug, everything else
// stays info. Without the line, nobody sees a healthy API in the log, which is the point.
func TestHealthzLogLevel(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		level      slog.Level
		req        *http.Request
		pingErr    error
		wantLevel  string // "" means no request line at all
		wantRoute  string // checked only when non-empty
		wantStatus float64
	}{
		{"healthz at info", slog.LevelInfo, httptest.NewRequest(http.MethodGet, "/healthz", nil), nil, "", "", 0},
		{"healthz head at info", slog.LevelInfo, httptest.NewRequest(http.MethodHead, "/healthz", nil), nil, "", "", 0},
		{"healthz at debug", slog.LevelDebug, httptest.NewRequest(http.MethodGet, "/healthz", nil), nil, "DEBUG", "GET /healthz", 200},
		{"healthz head at debug", slog.LevelDebug, httptest.NewRequest(http.MethodHead, "/healthz", nil), nil, "DEBUG", "GET /healthz", 200},
		{"readyz ok", slog.LevelInfo, httptest.NewRequest(http.MethodGet, "/readyz", nil), nil, "INFO", "GET /readyz", 200},
		{"readyz unavailable", slog.LevelInfo, httptest.NewRequest(http.MethodGet, "/readyz", nil), errors.New("db down"), "INFO", "GET /readyz", 503},
		{"readyz at debug stays info", slog.LevelDebug, httptest.NewRequest(http.MethodGet, "/readyz", nil), nil, "INFO", "GET /readyz", 200},
		{"healthz wrong method", slog.LevelInfo, httptest.NewRequest(http.MethodPost, "/healthz", nil), nil, "INFO", "", 405},
		{"unknown path", slog.LevelInfo, httptest.NewRequest(http.MethodGet, "/nope", nil), nil, "INFO", "", 404},
		{"places search", slog.LevelInfo, post(validBody, "application/json"), nil, "INFO", "POST /places/search", 200},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var buf bytes.Buffer
			logger := loggerWithoutTimeAt(&buf, tt.level)

			newHandler(logger, routes(logger, &fakePinger{err: tt.pingErr}, &fakeSearcher{})).ServeHTTP(httptest.NewRecorder(), tt.req)

			lines := logLines(t, buf.String())["request"]
			if tt.wantLevel == "" {
				if len(lines) != 0 {
					t.Fatalf("got a request line, want none: %s", buf.String())
				}
				return
			}
			if len(lines) != 1 {
				t.Fatalf("got %d request lines, want 1: %s", len(lines), buf.String())
			}
			line := lines[0]
			if line["level"] != tt.wantLevel {
				t.Errorf("level = %v, want %s", line["level"], tt.wantLevel)
			}
			if tt.wantRoute != "" && line["route"] != tt.wantRoute {
				t.Errorf("route = %v, want %s", line["route"], tt.wantRoute)
			}
			if line["status"] != tt.wantStatus {
				t.Errorf("status = %v, want %v", line["status"], tt.wantStatus)
			}
			// The same fields as every other request line, and no new one.
			if len(line) != 6 { // time is dropped by the logger: level, msg, method, route, status, duration
				t.Errorf("line has %d fields, want 6: %v", len(line), line)
			}
		})
	}
}

// Only a /healthz that answers 200 goes down to debug: a failing one is a sign of a
// problem and keeps its info line, a panic included.
func TestHealthzProblemsStayInfo(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		handler     http.HandlerFunc
		wantStatus  float64
		wantPanic   any
		wantAborted any
	}{
		{"500", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) }, 500, nil, nil},
		{"503", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }, 503, nil, nil},
		{"panic before writing", func(http.ResponseWriter, *http.Request) { panic("boom") }, 500, true, nil},
		{
			// Status 200 on the wire, but the response was cut: not a healthy check.
			"panic after the body", func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, "partial")
				panic("boom")
			}, 200, true, true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var buf bytes.Buffer
			mux := http.NewServeMux()
			mux.Handle("GET /healthz", tt.handler)

			serve(newHandler(loggerWithoutTimeAt(&buf, slog.LevelDebug), mux), httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/healthz", nil))

			lines := logLines(t, buf.String())["request"]
			if len(lines) != 1 {
				t.Fatalf("got %d request lines, want 1: %s", len(lines), buf.String())
			}
			for k, want := range map[string]any{"level": "INFO", "status": tt.wantStatus, "panic": tt.wantPanic, "aborted": tt.wantAborted} {
				if lines[0][k] != want {
					t.Errorf("%s = %v, want %v", k, lines[0][k], want)
				}
			}
		})
	}
}

func TestStatusRecorder(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		codes []int // WriteHeader calls, in order
		want  int
	}{
		{"implicit 200", nil, http.StatusOK},
		{"not found", []int{http.StatusNotFound}, http.StatusNotFound},
		{"first final status wins", []int{http.StatusInternalServerError, http.StatusOK}, http.StatusInternalServerError},
		{"early hints then ok", []int{http.StatusEarlyHints, http.StatusOK}, http.StatusOK},
		{"switching protocols is final", []int{http.StatusSwitchingProtocols}, http.StatusSwitchingProtocols},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rec := &statusRecorder{ResponseWriter: httptest.NewRecorder(), status: http.StatusOK}
			for _, c := range tt.codes {
				rec.WriteHeader(c)
			}
			if rec.status != tt.want {
				t.Errorf("status = %d, want %d", rec.status, tt.want)
			}
		})
	}
}

// loggerWithoutTime drops the timestamp: its seconds could contain "41.15" and make privacy tests flaky.
func loggerWithoutTime(w io.Writer) *slog.Logger {
	return loggerWithoutTimeAt(w, slog.LevelInfo)
}

func loggerWithoutTimeAt(w io.Writer, level slog.Level) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{
		Level: level,
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			if a.Key == slog.TimeKey {
				return slog.Attr{}
			}
			return a
		},
	}))
}

// serve runs h and returns the value it panicked with, or nil.
func serve(h http.Handler, w http.ResponseWriter, r *http.Request) (panicked any) {
	defer func() { panicked = recover() }()
	h.ServeHTTP(w, r)
	return nil
}

// logLines decodes the JSON log and groups the entries by message.
func logLines(t *testing.T, log string) map[string][]map[string]any {
	t.Helper()
	lines := map[string][]map[string]any{}
	for dec := json.NewDecoder(strings.NewReader(log)); dec.More(); {
		var entry map[string]any
		if err := dec.Decode(&entry); err != nil {
			t.Fatalf("log is not JSON: %v: %s", err, log)
		}
		msg, _ := entry["msg"].(string)
		lines[msg] = append(lines[msg], entry)
	}
	return lines
}

func TestNewHandlerPanics(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		handler       http.HandlerFunc
		wantStatus    float64 // logged status; JSON numbers decode as float64
		wantPanic     any     // "panic" attribute of the request line, nil if absent
		wantAborted   any     // "aborted" attribute of the request line, nil if absent
		wantPanicType string  // empty means no panic line
		wantRepanic   any
	}{
		{
			name:       "normal return",
			handler:    func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusCreated) },
			wantStatus: http.StatusCreated,
		},
		{
			name:          "panic before writing",
			handler:       func(http.ResponseWriter, *http.Request) { panic("boom") },
			wantStatus:    http.StatusInternalServerError,
			wantPanic:     true,
			wantPanicType: "string",
		},
		{
			// net/http panics on the code itself: nothing was sent, so a 500 is still possible.
			name:          "invalid status code",
			handler:       func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(42) },
			wantStatus:    http.StatusInternalServerError,
			wantPanic:     true,
			wantPanicType: "string",
		},
		{
			name: "panic after writing the header",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusAccepted)
				panic(errors.New("boom"))
			},
			wantStatus:    http.StatusAccepted,
			wantPanic:     true,
			wantAborted:   true,
			wantPanicType: "*errors.errorString",
			wantRepanic:   http.ErrAbortHandler,
		},
		{
			name: "panic after writing the body only",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, "partial")
				panic("boom")
			},
			wantStatus:    http.StatusOK,
			wantPanic:     true,
			wantAborted:   true,
			wantPanicType: "string",
			wantRepanic:   http.ErrAbortHandler,
		},
		{
			name:        "abort before writing",
			handler:     func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) },
			wantStatus:  0,
			wantPanic:   true,
			wantAborted: true,
			wantRepanic: http.ErrAbortHandler,
		},
		{
			name: "abort after writing",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusAccepted)
				panic(http.ErrAbortHandler)
			},
			wantStatus:  http.StatusAccepted,
			wantPanic:   true,
			wantAborted: true,
			wantRepanic: http.ErrAbortHandler,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var buf bytes.Buffer
			mux := http.NewServeMux()
			mux.Handle("GET /t", tt.handler)
			rr := httptest.NewRecorder()

			repanic := serve(newHandler(loggerWithoutTime(&buf), mux), rr, httptest.NewRequest(http.MethodGet, "/t", nil))

			if repanic != tt.wantRepanic {
				t.Errorf("re-panic = %v, want %v", repanic, tt.wantRepanic)
			}
			// The recorder cannot represent an aborted connection, so check the response only without one.
			if tt.wantRepanic == nil && rr.Result().StatusCode != int(tt.wantStatus) {
				t.Errorf("response status = %d, want %v", rr.Result().StatusCode, tt.wantStatus)
			}

			lines := logLines(t, buf.String())
			if len(lines["request"]) != 1 {
				t.Fatalf("got %d request lines, want 1: %s", len(lines["request"]), buf.String())
			}
			req := lines["request"][0]
			for key, want := range map[string]any{
				"method":  http.MethodGet,
				"route":   "GET /t",
				"status":  tt.wantStatus,
				"panic":   tt.wantPanic,
				"aborted": tt.wantAborted,
			} {
				if req[key] != want {
					t.Errorf("request %s = %v, want %v", key, req[key], want)
				}
			}
			if _, ok := req["duration"]; !ok {
				t.Error("request line has no duration")
			}

			if tt.wantPanicType == "" {
				if len(lines["panic"]) != 0 {
					t.Errorf("unexpected panic line: %s", buf.String())
				}
				return
			}
			if len(lines["panic"]) != 1 {
				t.Fatalf("got %d panic lines, want 1: %s", len(lines["panic"]), buf.String())
			}
			p := lines["panic"][0]
			if p["level"] != "ERROR" || p["route"] != "GET /t" || p["type"] != tt.wantPanicType {
				t.Errorf("panic line level=%v route=%v type=%v, want ERROR, GET /t, %s", p["level"], p["route"], p["type"], tt.wantPanicType)
			}
			if stack, _ := p["stack"].(string); stack == "" {
				t.Error("panic line has no stack")
			}
		})
	}
}

// Neither the client address nor the panic value may reach the log or the response.
// The stack is logged, so no function name here may contain a forbidden string.
func TestPanicPrivacy(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	mux := http.NewServeMux()
	mux.HandleFunc("GET /t", func(http.ResponseWriter, *http.Request) { panic("leak-41.15") })
	req := httptest.NewRequest(http.MethodGet, "/t", nil)
	req.RemoteAddr = "192.0.2.1:1234"
	rr := httptest.NewRecorder()

	newHandler(loggerWithoutTime(&buf), mux).ServeHTTP(rr, req)

	for _, forbidden := range []string{"192.0.2.1", "41.15", "leak"} {
		if strings.Contains(buf.String(), forbidden) {
			t.Errorf("log contains %q: %s", forbidden, buf.String())
		}
		if strings.Contains(rr.Body.String(), forbidden) {
			t.Errorf("response body contains %q: %s", forbidden, rr.Body.String())
		}
	}
}

// The arguments must be used and the call not inlined, or the traceback has no values to leak.
//
//go:noinline
func panicWithArgs(lat float64, userID int64) {
	panic(fmt.Sprint(lat, userID))
}

// A traceback prints argument words in hex: a float64 there decodes back to the coordinate.
func TestPanicStackHasNoArguments(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	mux := http.NewServeMux()
	mux.HandleFunc("GET /t", func(http.ResponseWriter, *http.Request) { panicWithArgs(41.15, 12345) })

	newHandler(loggerWithoutTime(&buf), mux).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/t", nil))

	lines := logLines(t, buf.String())
	if len(lines["panic"]) != 1 {
		t.Fatalf("got %d panic lines, want 1: %s", len(lines["panic"]), buf.String())
	}
	stack, _ := lines["panic"][0]["stack"].(string)
	if !strings.Contains(stack, ".panicWithArgs ") || !strings.Contains(stack, "http_test.go:") {
		t.Errorf("stack lacks the panicking function or its file: %s", stack)
	}
	if strings.Contains(stack, "0x") {
		t.Errorf("stack contains hex values: %s", stack)
	}
}

// The 500 of a panic uses the error format of the API (ADR 0005): JSON, a fixed body.
func TestPanicResponseIsJSONError(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /t", func(http.ResponseWriter, *http.Request) { panic("leak-41.15") })
	rr := httptest.NewRecorder()

	newHandler(slog.New(slog.DiscardHandler), mux).ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/t", nil))

	res := rr.Result()
	if res.StatusCode != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", res.StatusCode)
	}
	if got := res.Header.Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	if want := `{"code":"internal","message":"Internal error."}`; rr.Body.String() != want {
		t.Errorf("body = %q, want %q", rr.Body.String(), want)
	}
}

// Headers the handler set before panicking must not travel with the 500.
func TestPanicDropsHandlerHeaders(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /t", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Set-Cookie", "session=abc")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set("Location", "/elsewhere")
		panic("boom")
	})
	rr := httptest.NewRecorder()

	newHandler(slog.New(slog.DiscardHandler), mux).ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/t", nil))

	res := rr.Result()
	if res.StatusCode != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", res.StatusCode)
	}
	for _, k := range []string{"Set-Cookie", "Content-Encoding", "Location"} {
		if got := res.Header.Values(k); len(got) != 0 {
			t.Errorf("header %s = %q, want none", k, got)
		}
	}
	for k, v := range map[string]string{
		"X-Content-Type-Options": "nosniff",
		"Cache-Control":          "no-store",
		"Referrer-Policy":        "no-referrer",
	} {
		if got := res.Header.Get(k); got != v {
			t.Errorf("header %s = %q, want %q", k, got, v)
		}
	}
}

// Only a real server shows what the client gets from an aborted response and what net/http logs.
func TestPanicAfterFlushOnRealServer(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /t", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "partial")
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Errorf("flush: %v", err)
		}
		panic("boom")
	})
	var errorLog syncBuffer
	srv := httptest.NewUnstartedServer(newHandler(slog.New(slog.DiscardHandler), mux))
	srv.Config.ErrorLog = log.New(&errorLog, "", 0)
	srv.Start()
	defer srv.Close()

	res, err := srv.Client().Get(srv.URL + "/t")
	if err == nil {
		_, err = io.ReadAll(res.Body)
		res.Body.Close()
	}
	if err == nil {
		t.Error("client got a complete response, want an error")
	}

	srv.Close() // waits for the connection, so anything net/http logs is already written
	if got := errorLog.String(); got != "" {
		t.Errorf("ErrorLog = %q, want empty", got)
	}
}

func TestSecureHeaders(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ok", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") })
	mux.HandleFunc("GET /boom", func(http.ResponseWriter, *http.Request) { panic("boom") })
	h := newHandler(slog.New(slog.DiscardHandler), mux)

	tests := []struct {
		name       string
		method     string
		target     string
		wantStatus int
	}{
		{"200", http.MethodGet, "/ok", http.StatusOK},
		{"404", http.MethodGet, "/nope", http.StatusNotFound},
		{"405", http.MethodPost, "/ok", http.StatusMethodNotAllowed},
		{"500", http.MethodGet, "/boom", http.StatusInternalServerError},
	}
	want := map[string]string{
		"X-Content-Type-Options": "nosniff",
		"Cache-Control":          "no-store",
		"Referrer-Policy":        "no-referrer",
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, httptest.NewRequest(tt.method, tt.target, nil))

			// Result() holds the headers as sent: one set after the response started does not count.
			res := rr.Result()
			if res.StatusCode != tt.wantStatus {
				t.Errorf("status = %d, want %d", res.StatusCode, tt.wantStatus)
			}
			for k, v := range want {
				if got := res.Header.Get(k); got != v {
					t.Errorf("header %s = %q, want %q", k, got, v)
				}
			}
		})
	}
}
