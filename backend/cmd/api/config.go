package main

import "log/slog"

// config is everything the API reads from the environment.
type config struct {
	Addr      string
	LogLevel  slog.Level
	LogFormat string // "text" or "json"
}

// loadConfig reads the API configuration through getenv so tests can pass a
// map instead of touching the real process environment.
//
// TODO(human): implement per docs/plans/3-api-go-healthz.md, section 2:
//   - defaults: API_ADDR=127.0.0.1:8080, LOG_LEVEL=info, LOG_FORMAT=text;
//     an empty value counts as unset.
//   - API_ADDR must be host:port (net.SplitHostPort) with a numeric port from
//     0 to 65535; the host may be empty (":8080") and port 0 must be accepted.
//   - LOG_LEVEL: parse with slog.Level's UnmarshalText, no hand-written switch.
//   - LOG_FORMAT: only "text" or "json".
//   - collect every error with errors.Join; each message names the variable.
//
// The spec is config_test.go: go -C backend test ./cmd/api -run Config
func loadConfig(getenv func(string) string) (config, error) {
	return config{Addr: "127.0.0.1:8080", LogLevel: slog.LevelInfo, LogFormat: "text"}, nil
}
