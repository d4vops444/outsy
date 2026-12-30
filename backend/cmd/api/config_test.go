package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

// testDBURL points at a port nothing listens on: the pool never connects at startup,
// so the tests that only need a valid config can use it.
const testDBURL = "postgres://outsy@127.0.0.1:1/outsy?connect_timeout=1"

// envFrom turns a map into a getenv function; missing keys read as "".
func envFrom(m map[string]string) func(string) string {
	return func(key string) string { return m[key] }
}

// withDB returns a copy of env with a valid DATABASE_URL, unless the test sets one.
func withDB(env map[string]string) map[string]string {
	out := map[string]string{"DATABASE_URL": testDBURL}
	for k, v := range env {
		out[k] = v
	}
	return out
}

func TestLoadConfigValid(t *testing.T) {
	t.Parallel()
	defaults := config{Addr: "127.0.0.1:8080", LogLevel: slog.LevelInfo, LogFormat: "text"}

	tests := []struct {
		name string
		env  map[string]string
		want config
	}{
		{"only DATABASE_URL gives defaults", nil, defaults},
		{"empty values count as unset", map[string]string{"API_ADDR": "", "LOG_LEVEL": "", "LOG_FORMAT": ""}, defaults},
		{"all interfaces", map[string]string{"API_ADDR": ":8080"}, config{Addr: ":8080", LogLevel: slog.LevelInfo, LogFormat: "text"}},
		{"port 0 picks a free port", map[string]string{"API_ADDR": "127.0.0.1:0"}, config{Addr: "127.0.0.1:0", LogLevel: slog.LevelInfo, LogFormat: "text"}},
		{"highest port", map[string]string{"API_ADDR": "127.0.0.1:65535"}, config{Addr: "127.0.0.1:65535", LogLevel: slog.LevelInfo, LogFormat: "text"}},
		{"level upper case", map[string]string{"LOG_LEVEL": "DEBUG"}, config{Addr: "127.0.0.1:8080", LogLevel: slog.LevelDebug, LogFormat: "text"}},
		{"level warn", map[string]string{"LOG_LEVEL": "warn"}, config{Addr: "127.0.0.1:8080", LogLevel: slog.LevelWarn, LogFormat: "text"}},
		{"level error", map[string]string{"LOG_LEVEL": "error"}, config{Addr: "127.0.0.1:8080", LogLevel: slog.LevelError, LogFormat: "text"}},
		{"format json", map[string]string{"LOG_FORMAT": "json"}, config{Addr: "127.0.0.1:8080", LogLevel: slog.LevelInfo, LogFormat: "json"}},
		{"format text", map[string]string{"LOG_FORMAT": "text"}, defaults},
		{"keyword/value connection string", map[string]string{"DATABASE_URL": "host=db user=outsy dbname=outsy sslmode=disable"}, defaults},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := loadConfig(envFrom(withDB(tt.env)))
			if err != nil {
				t.Fatalf("loadConfig() error = %v, want nil", err)
			}
			// The pool config is a pointer, so compare the plain fields one by one.
			if got.Addr != tt.want.Addr || got.LogLevel != tt.want.LogLevel || got.LogFormat != tt.want.LogFormat {
				t.Errorf("loadConfig() = %+v, want %+v", got, tt.want)
			}
			if got.pool == nil {
				t.Error("loadConfig() left the pool config empty")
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
			_, err := loadConfig(envFrom(withDB(tt.env)))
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

func TestLoadConfigValhallaURL(t *testing.T) {
	t.Parallel()
	valid := map[string]string{
		"":                         "", // unset: routing is off
		"http://valhalla:8002":     "http://valhalla:8002",
		"http://valhalla:8002/":    "http://valhalla:8002",
		"http://valhalla:8002?":    "http://valhalla:8002",
		"https://routing.internal": "https://routing.internal",
		"http://127.0.0.1:18002":   "http://127.0.0.1:18002",
	}
	for in, want := range valid {
		cfg, err := loadConfig(envFrom(withDB(map[string]string{"VALHALLA_URL": in})))
		if err != nil || cfg.ValhallaURL != want {
			t.Errorf("VALHALLA_URL=%q: got %q, %v; want %q", in, cfg.ValhallaURL, err, want)
		}
	}
	for _, in := range []string{
		"valhalla:8002", "ftp://valhalla", "http://", "http://u:probe-secret@valhalla:8002",
		"http://valhalla:8002/isochrone", "http://valhalla:8002?x=1", "http://valhalla:8002#f", "http://[::1", "mailto:a@b",
	} {
		_, err := loadConfig(envFrom(withDB(map[string]string{"VALHALLA_URL": in})))
		if err == nil || !strings.Contains(err.Error(), "VALHALLA_URL") {
			t.Errorf("VALHALLA_URL=%q: error = %v, want one that names VALHALLA_URL", in, err)
		} else if strings.Contains(err.Error(), "probe-secret") {
			t.Errorf("error leaks the credentials: %v", err)
		}
	}
}

func TestLoadConfigDatabaseURL(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		env       map[string]string
		wantInErr []string
		notInErr  []string
	}{
		{"missing", nil, []string{"DATABASE_URL is required"}, nil},
		{"empty counts as missing", map[string]string{"DATABASE_URL": ""}, []string{"DATABASE_URL is required"}, nil},
		{
			"invalid port does not echo the value",
			map[string]string{"DATABASE_URL": "postgres://outsy:probe-secret@db:notaport/outsy"},
			[]string{"DATABASE_URL must be a valid"},
			[]string{"probe-secret", "notaport"},
		},
		{
			"not a connection string",
			map[string]string{"DATABASE_URL": "probe-secret"},
			[]string{"DATABASE_URL must be a valid"},
			[]string{"probe-secret"},
		},
		{
			"reported together with another error",
			map[string]string{"LOG_LEVEL": "loud"},
			[]string{"LOG_LEVEL", "DATABASE_URL is required"},
			nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := loadConfig(envFrom(tt.env)) // no withDB: DATABASE_URL is what is under test
			if err == nil {
				t.Fatal("loadConfig() error = nil, want an error")
			}
			for _, s := range tt.wantInErr {
				if !strings.Contains(err.Error(), s) {
					t.Errorf("error %q does not contain %q", err, s)
				}
			}
			for _, s := range tt.notInErr {
				if strings.Contains(err.Error(), s) {
					t.Errorf("error %q leaks %q", err, s)
				}
			}
		})
	}
}

// statement_timeout is the safety net of every API query (the handler deadline fires first).
// It is set here and never in code that cmd/migrate shares: a migration may take long.
func TestLoadConfigStatementTimeout(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		url  string
		want string
	}{
		{"default when the URL has none", testDBURL, "5s"},
		{"keyword/value string without one", "host=db user=outsy dbname=outsy", "5s"},
		{"the one in the URL wins", testDBURL + "&statement_timeout=1000", "1000"},
		{"the one in a keyword/value string wins", "host=db user=outsy dbname=outsy statement_timeout=250", "250"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cfg, err := loadConfig(envFrom(map[string]string{"DATABASE_URL": tt.url}))
			if err != nil {
				t.Fatal(err)
			}
			if got := cfg.pool.ConnConfig.RuntimeParams["statement_timeout"]; got != tt.want {
				t.Errorf("statement_timeout = %q, want %q", got, tt.want)
			}
		})
	}
}

// The password must not reach a log line through the config, however it is printed.
func TestConfigDoesNotLeakPassword(t *testing.T) {
	t.Parallel()
	cfg, err := loadConfig(envFrom(map[string]string{"DATABASE_URL": "postgres://outsy:probe-secret@db:5432/outsy"}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.pool.ConnConfig.Password != "probe-secret" {
		t.Fatal("test premise: the parsed pool config should hold the password")
	}

	asJSON, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var logged bytes.Buffer
	slog.New(slog.NewJSONHandler(&logged, nil)).Info("config", "config", cfg)
	slog.New(slog.NewTextHandler(&logged, nil)).Info("config", "config", cfg)

	for name, out := range map[string]string{
		"json.Marshal": string(asJSON),
		"slog":         logged.String(),
		"%+v":          fmt.Sprintf("%+v", cfg),
		"%v":           fmt.Sprintf("%v", cfg),
	} {
		if strings.Contains(out, "probe-secret") {
			t.Errorf("%s output contains the password: %s", name, out)
		}
	}
}
