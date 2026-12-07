package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakePinger counts the pings it receives and answers with err.
type fakePinger struct {
	calls atomic.Int32
	err   error
	slow  time.Duration // makes concurrent callers overlap
}

func (f *fakePinger) Ping(context.Context) error {
	f.calls.Add(1)
	time.Sleep(f.slow)
	return f.err
}

func TestReadinessCachesThePing(t *testing.T) {
	t.Parallel()
	start := time.Now()

	tests := []struct {
		name      string
		pingErr   error
		advance   time.Duration // clock move before the second request
		wantPings int32
		wantCode  int
		wantWarns int
	}{
		{"ok inside the ttl is not pinged again", nil, 500 * time.Millisecond, 1, http.StatusOK, 0},
		{"ok after the ttl is pinged again", nil, 1100 * time.Millisecond, 2, http.StatusOK, 0},
		{"failure inside the ttl: one ping, one WARN, still 503", errors.New("db down"), 500 * time.Millisecond, 1, http.StatusServiceUnavailable, 1},
		{"failure after the ttl: pinged and logged again", errors.New("db down"), 1100 * time.Millisecond, 2, http.StatusServiceUnavailable, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var buf bytes.Buffer
			now := start // each case has its own clock
			p := &fakePinger{err: tt.pingErr}
			rd := &readiness{logger: loggerWithoutTime(&buf), db: p, ttl: readyCacheTTL, now: func() time.Time { return now }}

			for _, at := range []time.Duration{0, tt.advance} {
				now = start.Add(at)
				rr := httptest.NewRecorder()
				rd.handle(rr, httptest.NewRequest(http.MethodGet, "/readyz", nil))
				if rr.Code != tt.wantCode {
					t.Errorf("status = %d, want %d", rr.Code, tt.wantCode)
				}
			}
			if got := p.calls.Load(); got != tt.wantPings {
				t.Errorf("pings = %d, want %d", got, tt.wantPings)
			}
			if got := len(logLines(t, buf.String())["readiness check failed"]); got != tt.wantWarns {
				t.Errorf("WARN lines = %d, want %d: %s", got, tt.wantWarns, buf.String())
			}
		})
	}
}

// A burst of concurrent requests (run with -race) must cost one ping and one WARN.
func TestReadinessBurstIsOnePing(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	p := &fakePinger{err: errors.New("db down"), slow: 20 * time.Millisecond}
	rd := &readiness{logger: loggerWithoutTime(&buf), db: p, ttl: time.Minute, now: time.Now}

	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			rr := httptest.NewRecorder()
			rd.handle(rr, httptest.NewRequest(http.MethodGet, "/readyz", nil))
			if rr.Code != http.StatusServiceUnavailable {
				t.Errorf("status = %d, want 503", rr.Code)
			}
		})
	}
	wg.Wait()

	if got := p.calls.Load(); got != 1 {
		t.Errorf("pings = %d, want 1", got)
	}
	if got := len(logLines(t, buf.String())["readiness check failed"]); got != 1 {
		t.Errorf("WARN lines = %d, want 1", got)
	}
}
