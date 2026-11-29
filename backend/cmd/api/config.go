package main

import (
	"errors"
	"log/slog"
	"net"
	"strconv"
)

// config is everything the API reads from the environment.
type config struct {
	Addr      string
	LogLevel  slog.Level
	LogFormat string // "text" or "json"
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

	if len(errs) > 0 {
		return config{}, errors.Join(errs...)
	}
	return cfg, nil
}
