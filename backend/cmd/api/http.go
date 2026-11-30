package main

import (
	"io"
	"log/slog"
	"net/http"
	"time"
)

func routes() http.Handler {
	mux := http.NewServeMux()
	// "GET" also serves HEAD and makes the mux answer other methods with 405 + Allow.
	mux.HandleFunc("GET /healthz", handleHealthz)
	return mux
}

// handleHealthz is liveness only: it must not touch the database or expose
// anything internal (version, commit, dependencies).
func handleHealthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, `{"status":"ok"}`)
}

// logRequests writes one line per request. It logs the matched route pattern,
// never r.URL: the path and query may carry coordinates, IDs or share tokens.
func logRequests(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		// r.Pattern is set by the ServeMux on this same *Request, so it is visible here after the call.
		logger.LogAttrs(r.Context(), slog.LevelInfo, "request",
			slog.String("method", logMethod(r.Method)),
			slog.String("route", r.Pattern),
			slog.Int("status", rec.status),
			slog.Duration("duration", time.Since(start)),
		)
	})
}

// logMethod keeps the log line bounded: r.Method is any token the client sends, up to MaxHeaderBytes.
func logMethod(m string) string {
	switch m {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch,
		http.MethodDelete, http.MethodConnect, http.MethodOptions, http.MethodTrace:
		return m
	}
	return "other"
}

// statusRecorder remembers the status code; 200 if the handler never calls WriteHeader.
type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (s *statusRecorder) WriteHeader(code int) {
	// 1xx other than 101 are informational (e.g. 103 Early Hints): the final status comes later, as in net/http.
	informational := code >= 100 && code <= 199 && code != http.StatusSwitchingProtocols
	if !s.wroteHeader && !informational {
		s.status = code
		s.wroteHeader = true
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	s.wroteHeader = true
	return s.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach Flush and SetWriteDeadline on the real writer.
func (s *statusRecorder) Unwrap() http.ResponseWriter {
	return s.ResponseWriter
}
