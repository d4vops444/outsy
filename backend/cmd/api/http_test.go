package main

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rr := httptest.NewRecorder()
			routes().ServeHTTP(rr, httptest.NewRequest(tt.method, tt.target, nil))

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

// The request log must carry the route pattern and never the path or query,
// which may hold personal data such as coordinates.
func TestLogRequestsPrivacy(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		target     string
		wantRoute  string
		wantStatus int
	}{
		{"matched route", "/healthz?lat=41.15&lon=-8.61", "GET /healthz", http.StatusOK},
		{"unknown path", "/nope?lat=41.15&lon=-8.61", "", http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var buf bytes.Buffer
			// Drop the timestamp: its seconds could contain "41.15" and make the test flaky.
			logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{
				ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
					if a.Key == slog.TimeKey {
						return slog.Attr{}
					}
					return a
				},
			}))

			logRequests(logger, routes()).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, tt.target, nil))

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

			logRequests(logger, routes()).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(tt.method, "/healthz", nil))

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
