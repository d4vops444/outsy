package main

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

// syncBuffer lets the test read logs while run's goroutines write them.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// These tests are not parallel: they open real ports and share process signals.

func TestRunInvalidConfig(t *testing.T) {
	// Guards against a hang if run ever served despite invalid config.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var out syncBuffer

	err := run(ctx, envFrom(withDB(map[string]string{"API_ADDR": "127.0.0.1:0", "LOG_LEVEL": "loud"})), &out)

	if err == nil || !strings.Contains(err.Error(), "LOG_LEVEL") {
		t.Fatalf("run() error = %v, want an error about LOG_LEVEL", err)
	}
	if strings.Contains(out.String(), "api listening") {
		t.Errorf("run opened a port with invalid config: %s", out.String())
	}
}

func TestRunWithoutDatabaseURL(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var out syncBuffer

	err := run(ctx, envFrom(map[string]string{"API_ADDR": "127.0.0.1:0"}), &out)

	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("run() error = %v, want an error about DATABASE_URL", err)
	}
	if strings.Contains(out.String(), "api listening") {
		t.Errorf("run opened a port without DATABASE_URL: %s", out.String())
	}
}

func TestRunServesAndShutsDownOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var out syncBuffer
	done := make(chan error, 1)
	go func() { done <- run(ctx, envFrom(withDB(map[string]string{"API_ADDR": "127.0.0.1:0"})), &out) }()

	addr := waitForAddr(t, &out, done)
	resp, err := http.Get("http://" + addr + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(body) != `{"status":"ok"}` {
		t.Errorf("GET /healthz = %d %q, want 200 {\"status\":\"ok\"}", resp.StatusCode, body)
	}
	// Proves the real server is wired through newHandler.
	if got := resp.Header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("GET /healthz Cache-Control = %q, want %q", got, "no-store")
	}

	// The API starts without a database (the pool connects on demand); readiness says so.
	resp, err = http.Get("http://" + addr + "/readyz")
	if err != nil {
		t.Fatalf("GET /readyz: %v", err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable || string(body) != `{"status":"unavailable"}` {
		t.Errorf("GET /readyz = %d %q, want 503 {\"status\":\"unavailable\"}", resp.StatusCode, body)
	}

	// Proves main.go wires the search to the pool: with the database unreachable it is
	// a 500 in the error format, not a 404.
	resp, err = http.Post("http://"+addr+"/places/search", "application/json", strings.NewReader(`{"lat":41.5503,"lon":-8.4270,"radius_m":5000}`))
	if err != nil {
		t.Fatalf("POST /places/search: %v", err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if want := `{"code":"internal","message":"Internal error."}`; resp.StatusCode != http.StatusInternalServerError || string(body) != want {
		t.Errorf("POST /places/search = %d %q, want 500 %s", resp.StatusCode, body, want)
	}
	if got := resp.Header.Get("Content-Type"); got != "application/json" {
		t.Errorf("POST /places/search Content-Type = %q, want application/json", got)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("run() error = %v, want nil after cancel", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("run did not return within 2s of cancel")
	}
	for _, msg := range []string{"shutting down", "stopped"} {
		if !strings.Contains(out.String(), msg) {
			t.Errorf("logs missing %q: %s", msg, out.String())
		}
	}
	// After the shutdown, when the log is complete. Not "41.55" or "8.427": a timestamp
	// such as "...:41.553" would be a false alarm.
	for _, leak := range []string{"41.5503", "-8.427"} {
		if strings.Contains(out.String(), leak) {
			t.Errorf("logs contain %q: %s", leak, out.String())
		}
	}
}

func TestRunPortInUse(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	// Guards against a hang if API_ADDR were ignored and run served elsewhere.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	err = run(ctx, envFrom(withDB(map[string]string{"API_ADDR": ln.Addr().String()})), io.Discard)

	// Naming the busy address proves run tried API_ADDR, not some other port.
	if err == nil || !strings.Contains(err.Error(), ln.Addr().String()) {
		t.Fatalf("run() error = %v, want a listen error naming %s", err, ln.Addr())
	}
}

var addrRe = regexp.MustCompile(`msg="api listening" addr=(\S+)`)

// waitForAddr polls the text logs for the real listening address.
func waitForAddr(t *testing.T, out *syncBuffer, done <-chan error) string {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if m := addrRe.FindStringSubmatch(out.String()); m != nil {
			return m[1]
		}
		select {
		case err := <-done:
			t.Fatalf("run returned early: %v", err)
		case <-time.After(10 * time.Millisecond):
		}
	}
	t.Fatalf("api did not log its address within 2s: %s", out.String())
	return ""
}
