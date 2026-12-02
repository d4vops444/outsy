package main

import (
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"runtime"
	"strings"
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

// newHandler is the only place that decides the middleware order. Nothing between
// recoverPanics and the mux may clone the *http.Request, or the logs lose r.Pattern.
func newHandler(logger *slog.Logger, mux http.Handler) http.Handler {
	return secureHeaders(recoverPanics(logger, logRequests(logger, mux)))
}

// secureHeaders adds the security headers to the responses.
//
//	X-Content-Type-Options: nosniff
//	Cache-Control: no-store
//	Referrer-Policy: no-referrer
func secureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")

		next.ServeHTTP(w, r)
	})
}

// recoverPanics turns a handler panic into a 500 and logs it without the panic
// value or the client address, both of which net/http would log by itself.
func recoverPanics(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w} // status 0: nothing set yet
		before := w.Header().Clone()              // what the outer middleware set
		defer func() {
			v := recover()
			if v == nil {
				return
			}
			if v != http.ErrAbortHandler {
				// Only the type of the value: its content may be personal data.
				logger.LogAttrs(r.Context(), slog.LevelError, "panic",
					slog.String("route", r.Pattern),
					slog.String("type", fmt.Sprintf("%T", v)),
					slog.String("stack", stackOf()),
				)
				if !rec.wroteHeader {
					// Drop what the handler set (cookies, caching, encoding): it does not belong on the 500.
					clear(rec.Header())
					maps.Copy(rec.Header(), before)
					http.Error(rec, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
					logAccess(logger, r, rec.status, start, slog.Bool("panic", true))
					return
				}
				// Too late for a 500: abort, so the client does not take a truncated response as complete.
				v = http.ErrAbortHandler
			}
			logAccess(logger, r, rec.status, start, slog.Bool("panic", true), slog.Bool("aborted", true))
			panic(v) // net/http closes the connection and logs nothing for ErrAbortHandler
		}()
		next.ServeHTTP(rec, r)
	})
}

// stackOf lists function, file and line only: debug.Stack also prints argument values.
// shortcut: keeps the 64 innermost frames, raise it if a deeper stack ever hides the cause.
func stackOf() string {
	pcs := make([]uintptr, 64)
	frames := runtime.CallersFrames(pcs[:runtime.Callers(2, pcs)]) // 2 skips Callers and stackOf
	var b strings.Builder
	for {
		f, more := frames.Next()
		fmt.Fprintf(&b, "%s %s:%d\n", f.Function, f.File, f.Line)
		if !more {
			return b.String()
		}
	}
}

// logRequests writes the access line of every request that returns normally.
func logRequests(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		// Not deferred on purpose: on a panic recoverPanics writes the line, as only it sees the panic value.
		logAccess(logger, r, rec.status, start)
	})
}

// logAccess writes the one line per request. It logs the matched route pattern,
// never r.URL: the path and query may carry coordinates, IDs or share tokens.
func logAccess(logger *slog.Logger, r *http.Request, status int, start time.Time, extra ...slog.Attr) {
	// r.Pattern is set by the ServeMux on this same *Request, so it is visible here after the call.
	logger.LogAttrs(r.Context(), slog.LevelInfo, "request", append([]slog.Attr{
		slog.String("method", logMethod(r.Method)),
		slog.String("route", r.Pattern),
		slog.Int("status", status),
		slog.Duration("duration", time.Since(start)),
	}, extra...)...)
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

// statusRecorder remembers the status code and whether the response has started.
// A Write without WriteHeader counts as 200; until then status keeps its initial value.
//
// shortcut: Flush and Hijack through http.ResponseController go straight to Unwrap
// and do not set wroteHeader, implement FlushError before the first streaming handler.
type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (s *statusRecorder) WriteHeader(code int) {
	// Delegate first: an invalid code panics in there and must not count as a started response.
	s.ResponseWriter.WriteHeader(code)
	// 1xx other than 101 are informational (e.g. 103 Early Hints): the final status comes later, as in net/http.
	informational := code >= 100 && code <= 199 && code != http.StatusSwitchingProtocols
	if !s.wroteHeader && !informational {
		s.status = code
		s.wroteHeader = true
	}
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	if !s.wroteHeader {
		s.status, s.wroteHeader = http.StatusOK, true
	}
	return s.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach Flush and SetWriteDeadline on the real writer.
func (s *statusRecorder) Unwrap() http.ResponseWriter {
	return s.ResponseWriter
}
