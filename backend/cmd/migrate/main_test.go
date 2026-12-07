package main

import (
	"context"
	"io"
	"strings"
	"testing"
)

func envFrom(m map[string]string) func(string) string {
	return func(key string) string { return m[key] }
}

func TestRunRejectsBadInput(t *testing.T) {
	t.Parallel()
	const goodURL = "postgres://outsy@127.0.0.1:1/outsy?connect_timeout=1"

	tests := []struct {
		name    string
		args    []string
		env     map[string]string
		wantErr string
		never   string // must not appear in the error
	}{
		{"no command", nil, nil, "usage", ""},
		{"unknown command", []string{"sideways"}, map[string]string{"DATABASE_URL": goodURL}, "usage", ""},
		{"too many arguments", []string{"up", "down"}, map[string]string{"DATABASE_URL": goodURL}, "usage", ""},
		{"no DATABASE_URL", []string{"up"}, nil, "DATABASE_URL is required", ""},
		{
			"invalid URL does not echo the value",
			[]string{"up"},
			map[string]string{"DATABASE_URL": "postgres://outsy:probe-secret@db:notaport/outsy"},
			"DATABASE_URL must be a valid",
			"probe-secret",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := run(context.Background(), tt.args, envFrom(tt.env), io.Discard)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("run() error = %v, want it to contain %q", err, tt.wantErr)
			}
			if tt.never != "" && (strings.Contains(err.Error(), tt.never) || strings.Contains(err.Error(), "notaport")) {
				t.Errorf("error %q leaks the URL", err)
			}
		})
	}
}
