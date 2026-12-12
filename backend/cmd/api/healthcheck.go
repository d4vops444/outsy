package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"
)

// healthcheckTimeout stays below the 3 s timeout of the compose healthcheck, so the
// process exits by itself and says why instead of being killed by Docker.
const healthcheckTimeout = 2 * time.Second

// healthcheck is the client side of "api -healthcheck": it asks this same process's
// server for GET /healthz on the loopback and succeeds only on a direct 200. The path
// is fixed on purpose: the binary must not become a generic HTTP client inside the
// container. It never opens the database pool. The errors end up in
// `docker inspect` (State.Health.Log), so they carry the status or the network error
// and nothing from the config (loadConfig errors are fixed messages).
func healthcheck(ctx context.Context, getenv func(string) string) error {
	cfg, err := loadConfig(getenv)
	if err != nil {
		return err
	}
	url, err := healthURL(cfg.Addr)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, healthcheckTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := newHealthClient().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthz answered %d", resp.StatusCode)
	}
	return nil
}

// healthURL turns the listen address into the URL of the check. The error is a fixed
// message: net.SplitHostPort would echo the address into `docker inspect`.
func healthURL(addr string) (string, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "", errors.New("health address is not host:port")
	}
	switch host { // a wildcard address cannot be dialled: the same process listens on the loopback too
	case "", "0.0.0.0", "::":
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port) + "/healthz", nil
}

// newHealthClient never follows a redirect (only a direct 200 counts) and never uses a
// proxy (Go skips it for the loopback anyway; this removes the doubt).
func newHealthClient() *http.Client {
	return &http.Client{
		Transport:     &http.Transport{Proxy: nil},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
