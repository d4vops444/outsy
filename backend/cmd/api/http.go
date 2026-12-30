package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"time"
)

// readyTimeout bounds the database ping, so /readyz answers in about 2 s when Postgres hangs.
const readyTimeout = 2 * time.Second

// pinger is what /readyz needs from the database; *pgxpool.Pool satisfies it.
type pinger interface {
	Ping(ctx context.Context) error
}

// routes is the API without routing: /reachable answers 503 (VALHALLA_URL not set).
func routes(logger *slog.Logger, ready pinger, places placesSearcher) http.Handler {
	return routesWithRouting(logger, ready, places, nil)
}

func routesWithRouting(logger *slog.Logger, ready pinger, places placesSearcher, rt router) http.Handler {
	mux := http.NewServeMux()
	re := newReachability(rt, reachableTimeout) // one for both endpoints: the 4 slots are shared
	mux.HandleFunc("POST /reachable", handleReachable(logger, re))
	// "GET" also serves HEAD and makes the mux answer other methods with 405 + Allow.
	mux.HandleFunc("GET /healthz", handleHealthz)
	mux.HandleFunc("GET /readyz", handleReadyz(logger, ready))
	mux.HandleFunc("POST /places/search", handleSearchPlaces(logger, places, re))
	return mux
}

// readyCacheTTL is how long a ping result is reused: a flood of /readyz requests costs
// at most one ping, and one WARN line, per second.
const readyCacheTTL = time.Second

// handleReadyz is readiness: it pings the database. The body is always one of two
// fixed strings; the reason goes to the server log only (the pgx error carries the
// user, database and host, never the password).
func handleReadyz(logger *slog.Logger, db pinger) http.HandlerFunc {
	rd := &readiness{logger: logger, db: db, ttl: readyCacheTTL, now: time.Now}
	return rd.handle
}

// readiness remembers the last ping result for ttl. Callers that arrive meanwhile wait
// on the mutex (at most readyTimeout) and share the result instead of pinging again.
// Side effect: after the database dies, /readyz can still say ok for up to ttl.
type readiness struct {
	logger *slog.Logger
	db     pinger
	ttl    time.Duration
	now    func() time.Time // a field so tests can move the clock

	mu        sync.Mutex
	checkedAt time.Time
	err       error
}

func (rd *readiness) check(ctx context.Context) error {
	rd.mu.Lock()
	defer rd.mu.Unlock()
	if !rd.checkedAt.IsZero() && rd.now().Sub(rd.checkedAt) < rd.ttl {
		return rd.err
	}
	// Not tied to this request: if its client leaves, the shared result must not become "canceled".
	pingCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), readyTimeout)
	defer cancel()
	rd.err = rd.db.Ping(pingCtx)
	rd.checkedAt = rd.now()
	if rd.err != nil {
		rd.logger.LogAttrs(ctx, slog.LevelWarn, "readiness check failed", slog.String("error", rd.err.Error()))
	}
	return rd.err
}

func (rd *readiness) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if rd.check(r.Context()) != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = io.WriteString(w, `{"status":"unavailable"}`)
		return
	}
	_, _ = io.WriteString(w, `{"status":"ok"}`)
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
					writeError(rec, codeInternal)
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

// The error codes of the API (ADR 0005 and the Error schema in api/openapi.yaml).
const (
	codeInvalidBody          = "invalid_body"
	codeBodyTooLarge         = "body_too_large"
	codeUnsupportedMediaType = "unsupported_media_type"
	codeInvalidCoordinates   = "invalid_coordinates"
	codeInvalidRadius        = "invalid_radius"
	codeInvalidLimit         = "invalid_limit"
	codeInvalidMode          = "invalid_mode"
	codeInvalidMinutes       = "invalid_minutes"
	codeNoRoadNearby         = "no_road_nearby"
	codeRoutingUnavailable   = "routing_unavailable"
	codeInternal             = "internal"
)

// apiError is the body of every error: a code and one fixed sentence per code.
type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// errorInfo gives the status and the fixed message of a code. The message never carries
// anything from the request or from a library error: it may hold the user's location.
func errorInfo(code string) (status int, message string) {
	switch code {
	case codeInvalidBody:
		return http.StatusBadRequest, "The request body is not valid."
	case codeBodyTooLarge:
		return http.StatusRequestEntityTooLarge, "The request body is too large."
	case codeUnsupportedMediaType:
		return http.StatusUnsupportedMediaType, "The request must have Content-Type application/json."
	case codeInvalidCoordinates:
		return http.StatusUnprocessableEntity, "The coordinates are out of range."
	case codeInvalidRadius:
		return http.StatusUnprocessableEntity, "The radius is out of range."
	case codeInvalidLimit:
		return http.StatusUnprocessableEntity, "The limit is out of range."
	case codeInvalidMode:
		return http.StatusUnprocessableEntity, "The mode must be car or walk."
	case codeInvalidMinutes:
		return http.StatusUnprocessableEntity, "The minutes must be 15, 30 or 60."
	case codeNoRoadNearby:
		return http.StatusUnprocessableEntity, "There is no road near this point."
	case codeRoutingUnavailable:
		return http.StatusServiceUnavailable, "Routes are not available right now."
	}
	return http.StatusInternalServerError, "Internal error." // codeInternal, and any code added without a case
}

// writeError answers with the status of the code and the JSON error body.
func writeError(w http.ResponseWriter, code string) {
	status, message := errorInfo(code)
	if status == http.StatusInternalServerError {
		code = codeInternal // an unknown code never reaches the client
	}
	body, _ := json.Marshal(apiError{Code: code, Message: message}) // two strings: cannot fail
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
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
	// The Docker healthcheck hits /healthz every few seconds: a plain 200 is debug, so it
	// does not fill the log. A failure, a panic or an abort (extra) stays info.
	level := slog.LevelInfo
	if r.Pattern == "GET /healthz" && status == http.StatusOK && len(extra) == 0 {
		level = slog.LevelDebug
	}
	// r.Pattern is set by the ServeMux on this same *Request, so it is visible here after the call.
	logger.LogAttrs(r.Context(), level, "request", append([]slog.Attr{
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
