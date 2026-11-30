package main

import (
	"log/slog"
	"strings"
	"testing"
)

// envFrom turns a map into a getenv function; missing keys read as "".
func envFrom(m map[string]string) func(string) string {
	return func(key string) string { return m[key] }
}

func TestLoadConfigValid(t *testing.T) {
	t.Parallel()
	defaults := config{Addr: "127.0.0.1:8080", LogLevel: slog.LevelInfo, LogFormat: "text"}

	tests := []struct {
		name string
		env  map[string]string
		want config
	}{
		{"no variables gives defaults", nil, defaults},
		{"empty values count as unset", map[string]string{"API_ADDR": "", "LOG_LEVEL": "", "LOG_FORMAT": ""}, defaults},
		{"all interfaces", map[string]string{"API_ADDR": ":8080"}, config{Addr: ":8080", LogLevel: slog.LevelInfo, LogFormat: "text"}},
		{"port 0 picks a free port", map[string]string{"API_ADDR": "127.0.0.1:0"}, config{Addr: "127.0.0.1:0", LogLevel: slog.LevelInfo, LogFormat: "text"}},
		{"highest port", map[string]string{"API_ADDR": "127.0.0.1:65535"}, config{Addr: "127.0.0.1:65535", LogLevel: slog.LevelInfo, LogFormat: "text"}},
		{"level upper case", map[string]string{"LOG_LEVEL": "DEBUG"}, config{Addr: "127.0.0.1:8080", LogLevel: slog.LevelDebug, LogFormat: "text"}},
		{"level warn", map[string]string{"LOG_LEVEL": "warn"}, config{Addr: "127.0.0.1:8080", LogLevel: slog.LevelWarn, LogFormat: "text"}},
		{"level error", map[string]string{"LOG_LEVEL": "error"}, config{Addr: "127.0.0.1:8080", LogLevel: slog.LevelError, LogFormat: "text"}},
		{"format json", map[string]string{"LOG_FORMAT": "json"}, config{Addr: "127.0.0.1:8080", LogLevel: slog.LevelInfo, LogFormat: "json"}},
		{"format text", map[string]string{"LOG_FORMAT": "text"}, defaults},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := loadConfig(envFrom(tt.env))
			if err != nil {
				t.Fatalf("loadConfig() error = %v, want nil", err)
			}
			if got != tt.want {
				t.Errorf("loadConfig() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestLoadConfigInvalid(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		env  map[string]string
		// Only the variable names are checked, so the wording of the messages is free.
		wantInErr []string
	}{
		{"addr without port", map[string]string{"API_ADDR": "localhost"}, []string{"API_ADDR"}},
		{"port too high", map[string]string{"API_ADDR": "127.0.0.1:99999"}, []string{"API_ADDR"}},
		{"port negative", map[string]string{"API_ADDR": ":-1"}, []string{"API_ADDR"}},
		{"port not a number", map[string]string{"API_ADDR": "127.0.0.1:abc"}, []string{"API_ADDR"}},
		{"unknown level", map[string]string{"LOG_LEVEL": "loud"}, []string{"LOG_LEVEL"}},
		{"unknown format", map[string]string{"LOG_FORMAT": "xml"}, []string{"LOG_FORMAT"}},
		{"two errors are both reported", map[string]string{"LOG_LEVEL": "loud", "LOG_FORMAT": "xml"}, []string{"LOG_LEVEL", "LOG_FORMAT"}},
		{"three errors are all reported", map[string]string{"API_ADDR": "abc", "LOG_LEVEL": "loud", "LOG_FORMAT": "xml"}, []string{"API_ADDR", "LOG_LEVEL", "LOG_FORMAT"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := loadConfig(envFrom(tt.env))
			if err == nil {
				t.Fatal("loadConfig() error = nil, want an error")
			}
			for _, name := range tt.wantInErr {
				if !strings.Contains(err.Error(), name) {
					t.Errorf("error %q does not mention %s", err, name)
				}
			}
		})
	}
}
