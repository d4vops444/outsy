package main

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// statusServer answers every request with status and counts them.
func statusServer(t *testing.T, status int) (addr string, hits *atomic.Int32) {
	t.Helper()
	hits = new(atomic.Int32)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	return srv.Listener.Addr().String(), hits
}

// hangingServer accepts requests and never answers them, until the client gives up.
func hangingServer(t *testing.T) (addr string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	t.Cleanup(srv.Close)
	return srv.Listener.Addr().String()
}

// closedAddr is an address on which nothing listens.
func closedAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	return addr
}

func addrEnv(addr string) func(string) string {
	return envFrom(withDB(map[string]string{"API_ADDR": addr}))
}

func TestHealthcheckStatus(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		status  int
		wantErr bool
	}{
		{"200 is healthy", http.StatusOK, false},
		{"204 is not a 200", http.StatusNoContent, true},
		{"404", http.StatusNotFound, true},
		{"500", http.StatusInternalServerError, true},
		{"503", http.StatusServiceUnavailable, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			addr, _ := statusServer(t, tt.status)

			err := healthcheck(context.Background(), addrEnv(addr))

			if (err != nil) != tt.wantErr {
				t.Errorf("healthcheck() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestHealthcheckSendsGetHealthz(t *testing.T) {
	t.Parallel()
	type seen struct{ method, path, query string }
	got := make(chan seen, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got <- seen{r.Method, r.URL.Path, r.URL.RawQuery}
	}))
	defer srv.Close()

	if err := healthcheck(context.Background(), addrEnv(srv.Listener.Addr().String())); err != nil {
		t.Fatalf("healthcheck() = %v, want nil", err)
	}

	want, have := seen{http.MethodGet, "/healthz", ""}, <-got
	if have != want {
		t.Errorf("request = %+v, want %+v", have, want)
	}
}

// Only a direct 200 counts: a redirect is never followed, so the binary cannot be
// pointed at another address by whatever answers on the port.
func TestHealthcheckDoesNotFollowRedirects(t *testing.T) {
	t.Parallel()
	target, targetHits := statusServer(t, http.StatusOK)
	redirector := httptest.NewServer(http.RedirectHandler("http://"+target+"/healthz", http.StatusMovedPermanently))
	defer redirector.Close()

	err := healthcheck(context.Background(), addrEnv(redirector.Listener.Addr().String()))

	if err == nil {
		t.Error("healthcheck() = nil, want an error for a 301")
	}
	if n := targetHits.Load(); n != 0 {
		t.Errorf("the redirect target got %d requests, want 0", n)
	}
}

func TestHealthcheckNothingListening(t *testing.T) {
	t.Parallel()
	if err := healthcheck(context.Background(), addrEnv(closedAddr(t))); err == nil {
		t.Error("healthcheck() = nil, want a connection error")
	}
}

func TestHealthcheckHonoursTheContext(t *testing.T) {
	t.Parallel()
	addr := hangingServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	start := time.Now()
	err := healthcheck(ctx, addrEnv(addr))

	if err == nil {
		t.Error("healthcheck() = nil, want a timeout error")
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("took %v, want about 100ms", d)
	}
}

// With no deadline from the caller, the check still gives up after 2 s: that is
// below the 3 s timeout of the compose healthcheck, so the process says why it failed.
func TestHealthcheckHasItsOwnTimeout(t *testing.T) {
	t.Parallel()
	addr := hangingServer(t)

	start := time.Now()
	err := healthcheck(context.Background(), addrEnv(addr))

	if err == nil {
		t.Error("healthcheck() = nil, want a timeout error")
	}
	if d := time.Since(start); d < time.Second || d >= 3*time.Second {
		t.Errorf("took %v, want about 2s", d)
	}
}

// Inside a container the API listens on a wildcard address, which a client cannot dial:
// the check goes to the loopback on the same port. The test looks at the URL itself,
// because on Linux a dial to a wildcard address reaches the loopback anyway.
func TestHealthURL(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		addr    string
		want    string
		wantErr bool
	}{
		{"0.0.0.0 becomes the loopback", "0.0.0.0:8080", "http://127.0.0.1:8080/healthz", false},
		{"empty host becomes the loopback", ":8080", "http://127.0.0.1:8080/healthz", false},
		{"ipv6 wildcard becomes the loopback", "[::]:8080", "http://127.0.0.1:8080/healthz", false},
		{"ipv6 loopback as is", "[::1]:8080", "http://[::1]:8080/healthz", false},
		{"ipv4 loopback as is", "127.0.0.1:9000", "http://127.0.0.1:9000/healthz", false},
		{"named host as is", "localhost:8080", "http://localhost:8080/healthz", false},
		{"no port", "127.0.0.1", "", true},
		{"empty", "", "", true},
		{"garbage", "not an address", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := healthURL(tt.addr)

			if (err != nil) != tt.wantErr {
				t.Fatalf("healthURL(%q) error = %v, wantErr %v", tt.addr, err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("healthURL(%q) = %q, want %q", tt.addr, got, tt.want)
			}
			if err != nil && tt.addr != "" && strings.Contains(err.Error(), tt.addr) {
				t.Errorf("error repeats the address: %v", err)
			}
		})
	}
}

func TestHealthcheckInvalidConfig(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"bad log level", map[string]string{"LOG_LEVEL": "loud"}, "LOG_LEVEL"},
		{"bad address", map[string]string{"API_ADDR": "nope"}, "API_ADDR"},
		{"no database url", map[string]string{"DATABASE_URL": ""}, "DATABASE_URL"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			addr, hits := statusServer(t, http.StatusOK)
			env := map[string]string{"API_ADDR": addr}
			for k, v := range tt.env {
				env[k] = v
			}
			if _, ok := tt.env["DATABASE_URL"]; !ok {
				env = withDB(env)
			}

			err := healthcheck(context.Background(), envFrom(env))

			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("healthcheck() error = %v, want one about %s", err, tt.want)
			}
			if n := hits.Load(); n != 0 {
				t.Errorf("server got %d requests, want 0", n)
			}
		})
	}
}

// The error ends up in `docker inspect` (State.Health.Log), so it never carries the
// DATABASE_URL, whatever fails.
func TestHealthcheckErrorHasNoPassword(t *testing.T) {
	t.Parallel()
	const secretURL = "postgres://outsy:probe-secret@db:5432/outsy?sslmode=disable"
	unavailable, _ := statusServer(t, http.StatusServiceUnavailable)
	tests := []struct {
		name string
		env  map[string]string
	}{
		{"503", map[string]string{"API_ADDR": unavailable, "DATABASE_URL": secretURL}},
		{"nothing listening", map[string]string{"API_ADDR": closedAddr(t), "DATABASE_URL": secretURL}},
		{"invalid log level", map[string]string{"API_ADDR": unavailable, "DATABASE_URL": secretURL, "LOG_LEVEL": "loud"}},
		{"unparsable url", map[string]string{"API_ADDR": unavailable, "DATABASE_URL": "postgres://outsy:probe-secret@db:5432/outsy?sslmode=bogus"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := healthcheck(context.Background(), envFrom(tt.env))
			if err == nil {
				t.Fatal("healthcheck() = nil, want an error")
			}
			if strings.Contains(err.Error(), "probe-secret") {
				t.Errorf("error repeats the password: %v", err)
			}
		})
	}
}

// The Go client already skips the proxy for loopback addresses, so no request can prove
// this: look at the setting itself.
func TestHealthClientIgnoresProxyEnvironment(t *testing.T) {
	t.Parallel()
	tr, ok := newHealthClient().Transport.(*http.Transport)
	if !ok {
		t.Fatalf("transport is %T, want *http.Transport", newHealthClient().Transport)
	}
	if tr.Proxy != nil {
		t.Error("the health client has a Proxy function, want nil")
	}
}

// These tests are not parallel: execute may start the real server and its signal handling.

func TestExecuteUsageErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"unknown flag", []string{"-nope"}},
		{"unknown double dash flag", []string{"--nope"}},
		{"positional argument", []string{"serve"}},
		{"positional after flag", []string{"-healthcheck", "extra"}},
		{"positional before flag", []string{"extra", "-healthcheck"}},
		{"flag with a bad value", []string{"-healthcheck=maybe"}},
		{"help", []string{"-h"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Guards against a hang if execute served despite the bad arguments.
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			var stdout, stderr bytes.Buffer

			code := execute(ctx, tt.args, envFrom(withDB(map[string]string{"API_ADDR": "127.0.0.1:0"})), &stdout, &stderr)

			if code != 2 {
				t.Errorf("exit code = %d, want 2", code)
			}
			if strings.Contains(stdout.String(), "api listening") {
				t.Errorf("the server started: %s", stdout.String())
			}
			if stderr.Len() == 0 {
				t.Error("nothing was written to stderr")
			}
		})
	}
}

func TestExecuteHealthcheck(t *testing.T) {
	healthy, _ := statusServer(t, http.StatusOK)
	unavailable, _ := statusServer(t, http.StatusServiceUnavailable)
	tests := []struct {
		name       string
		addr       string
		wantCode   int
		wantStderr bool
	}{
		{"healthy", healthy, 0, false},
		{"unhealthy", unavailable, 1, true},
		{"nothing listening", closedAddr(t), 1, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			env := envFrom(withDB(map[string]string{"API_ADDR": tt.addr}))

			code := execute(context.Background(), []string{"-healthcheck"}, env, &stdout, &stderr)

			if code != tt.wantCode {
				t.Errorf("exit code = %d, want %d", code, tt.wantCode)
			}
			if stdout.Len() != 0 {
				t.Errorf("stdout = %q, want empty (the server must not start)", stdout.String())
			}
			// One short line: it lands in State.Health.Log.
			if tt.wantStderr && strings.Count(stderr.String(), "\n") != 1 {
				t.Errorf("stderr = %q, want exactly one line", stderr.String())
			}
			if !tt.wantStderr && stderr.Len() != 0 {
				t.Errorf("stderr = %q, want empty", stderr.String())
			}
		})
	}
}

func TestExecuteWithoutArgumentsRunsTheServer(t *testing.T) {
	// The context ends the server after it started: run shuts down gracefully and returns nil.
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	var stdout, stderr bytes.Buffer

	code := execute(ctx, nil, envFrom(withDB(map[string]string{"API_ADDR": "127.0.0.1:0"})), &stdout, &stderr)

	if code != 0 {
		t.Errorf("exit code = %d, want 0 (stderr: %s)", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "api listening") {
		t.Errorf("the server did not start: %s", stdout.String())
	}
}

func TestExecuteInvalidConfigExits1(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := execute(context.Background(), nil, envFrom(withDB(map[string]string{"LOG_LEVEL": "loud"})), &stdout, &stderr)

	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "LOG_LEVEL") {
		t.Errorf("stderr = %q, want an error about LOG_LEVEL", stderr.String())
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout = %q, want empty", stdout.String())
	}
}
