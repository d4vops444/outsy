package main

import (
	"errors"
	"log/slog"
	"net"
	"net/url"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
)

// defaultStatementTimeout is used when DATABASE_URL does not set a statement_timeout.
const defaultStatementTimeout = "5s"

// config is everything the API reads from the environment.
type config struct {
	Addr      string
	LogLevel  slog.Level
	LogFormat string // "text" or "json"

	ValhallaURL string // "" when routing is not configured

	// Not exported on purpose: it holds the database password, and encoding/json (so
	// slog's JSON handler too) follows pointers in exported fields but skips these.
	pool *pgxpool.Config
}

// loadConfig reads the API configuration through getenv so tests can pass a
// map instead of touching the real process environment. Empty values count as
// unset; every invalid variable is reported at once.
func loadConfig(getenv func(string) string) (config, error) {
	cfg := config{Addr: "127.0.0.1:8080", LogLevel: slog.LevelInfo, LogFormat: "text"}
	var errs []error

	if v := getenv("API_ADDR"); v != "" {
		_, port, err := net.SplitHostPort(v)
		if err != nil {
			errs = append(errs, errors.New("API_ADDR must be host:port"))
		} else if n, err := strconv.Atoi(port); err != nil || n < 0 || n > 65535 {
			errs = append(errs, errors.New("API_ADDR port must be a number from 0 to 65535"))
		} else {
			cfg.Addr = v
		}
	}

	if v := getenv("LOG_LEVEL"); v != "" {
		var lvl slog.Level
		if err := lvl.UnmarshalText([]byte(v)); err != nil {
			errs = append(errs, errors.New("LOG_LEVEL must be debug, info, warn or error"))
		} else {
			cfg.LogLevel = lvl
		}
	}

	if v := getenv("LOG_FORMAT"); v != "" {
		if v != "text" && v != "json" {
			errs = append(errs, errors.New("LOG_FORMAT must be text or json"))
		} else {
			cfg.LogFormat = v
		}
	}

	// Fixed messages: the URL holds the password, so neither it nor the pgx error is repeated.
	if v := getenv("DATABASE_URL"); v == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	} else if pc, err := pgxpool.ParseConfig(v); err != nil {
		errs = append(errs, errors.New("DATABASE_URL must be a valid PostgreSQL connection string"))
	} else {
		// Safety net for every query of the API; the handlers have a shorter deadline of
		// their own. Here and not in shared code: a migration may take longer.
		if _, ok := pc.ConnConfig.RuntimeParams["statement_timeout"]; !ok {
			pc.ConnConfig.RuntimeParams["statement_timeout"] = defaultStatementTimeout
		}
		cfg.pool = pc
	}

	// Optional: without it /reachable answers 503 and the rest of the API works. Only the address of
	// Valhalla on the internal network: no credentials, path, query or fragment. The value is not repeated.
	if v := getenv("VALHALLA_URL"); v != "" {
		u, err := url.Parse(v)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil ||
			(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
			errs = append(errs, errors.New("VALHALLA_URL must be http(s)://host[:port] with no credentials, path or query"))
		} else {
			cfg.ValhallaURL = u.Scheme + "://" + u.Host // not v: "http://host?" and "http://host/#" pass the checks above
		}
	}

	if len(errs) > 0 {
		return config{}, errors.Join(errs...)
	}
	return cfg, nil
}
