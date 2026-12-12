//go:build integration

package main

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/d4vops444/outsy/backend/internal/db"
	"github.com/d4vops444/outsy/backend/internal/dbtest"
)

var dbURL string

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

// runTests is separate from TestMain so the deferred cleanup runs before os.Exit.
func runTests(m *testing.M) int {
	d, err := dbtest.Start(context.Background())
	if err != nil {
		fmt.Fprintln(os.Stderr, "api tests:", err)
		return 1
	}
	defer d.Close()
	dbURL = d.URL
	return m.Run()
}

// readyz calls GET /readyz on a pool for the given URL and returns the response and the log.
func readyz(t *testing.T, url string) (*http.Response, string, string) {
	t.Helper()
	cfg, err := loadConfig(envFrom(map[string]string{"DATABASE_URL": url}))
	if err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg.pool)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	rr := httptest.NewRecorder()
	routes(logger, pool, db.New(pool)).ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	return rr.Result(), rr.Body.String(), logs.String()
}

func TestReadyzWithDatabase(t *testing.T) {
	res, body, _ := readyz(t, dbURL)

	if res.StatusCode != http.StatusOK || body != `{"status":"ok"}` {
		t.Errorf("GET /readyz = %d %q, want 200 {\"status\":\"ok\"}", res.StatusCode, body)
	}
}

// A wrong password must give a fixed 503, and the password must reach neither the
// response nor the log (the log keeps the reason, so a bad password can be diagnosed).
func TestReadyzWrongPassword(t *testing.T) {
	const wrong = "wrong-probe-pw"
	u, err := url.Parse(dbURL)
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword(u.User.Username(), wrong)

	res, body, logs := readyz(t, u.String())

	if res.StatusCode != http.StatusServiceUnavailable || body != `{"status":"unavailable"}` {
		t.Errorf("GET /readyz = %d %q, want 503 {\"status\":\"unavailable\"}", res.StatusCode, body)
	}
	if !strings.Contains(logs, "level=WARN") || !strings.Contains(logs, "password authentication failed") {
		t.Errorf("log lacks the WARN line with the reason: %s", logs)
	}
	if strings.Contains(logs, wrong) || strings.Contains(body, wrong) {
		t.Error("the password reached the log or the response")
	}
}
