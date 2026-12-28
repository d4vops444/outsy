package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/d4vops444/outsy/backend/internal/places/importer"
)

// Invented values only. The record is valid for the default box and clock.
const goodRecord = `{"source_key":"dataset_a","source_record_id":"rec_1","name":"zz-sentinel-name","lon":-8.42,"lat":41.55,` +
	`"label":"coffee_shop","hierarchy":["food_and_drink","cafe","coffee_shop"],"confidence":0.9,"operating_status":"open",` +
	`"sources":[{"dataset":"dataset_a","id":"rec_1","license":"CC0-1.0"}]}`

func writeFile(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "in.ndjson")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func runCmd(t *testing.T, env map[string]string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errb bytes.Buffer
	code = run(context.Background(), args, func(k string) string { return env[k] }, &out, &errb)
	return code, out.String(), errb.String()
}

func TestRunUsageErrors(t *testing.T) {
	t.Parallel()
	good := writeFile(t, goodRecord+"\n")
	tests := []struct {
		name string
		args []string
	}{
		{"no flags", nil},
		{"unknown flag", []string{"-nope"}},
		{"-file without a value", []string{"-file"}},
		{"extra argument", []string{"-file", good, "extra"}},
		{"zero max records", []string{"-file", good, "-dry-run", "-max-records", "0"}},
		{"negative file limit", []string{"-file", good, "-dry-run", "-max-file-mib", "-1"}},
		{"zero timeout", []string{"-file", good, "-dry-run", "-timeout", "0s"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if code, _, _ := runCmd(t, nil, tt.args...); code != importer.ExitUsage {
				t.Errorf("exit code = %d, want %d", code, importer.ExitUsage)
			}
		})
	}
}

func TestDryRunNeedsNoDatabaseAndPrintsCountsOnly(t *testing.T) {
	t.Parallel()
	t.Run("all accepted: exit 0", func(t *testing.T) {
		t.Parallel()
		code, out, errs := runCmd(t, nil, "-file", writeFile(t, goodRecord+"\n"), "-dry-run")
		if code != importer.ExitOK || errs != "" || !strings.Contains(out, "accepted:       1") || !strings.Contains(out, "dry-run") {
			t.Errorf("code %d\nstdout:\n%s\nstderr:\n%s", code, out, errs)
		}
		for _, secret := range []string{"zz-sentinel", "8.42", "41.55", "rec_1", "dataset_a"} {
			if strings.Contains(out, secret) {
				t.Errorf("stdout holds %q", secret)
			}
		}
	})
	t.Run("some rejected: still exit 0", func(t *testing.T) {
		t.Parallel()
		in := goodRecord + "\n" + strings.Replace(goodRecord, `"name"`, `"phone":"x","name"`, 1) + "\n"
		code, out, _ := runCmd(t, nil, "-file", writeFile(t, in), "-dry-run")
		if code != importer.ExitOK || !strings.Contains(out, "unknown_field") {
			t.Errorf("code %d\nstdout:\n%s", code, out)
		}
	})
	t.Run("too many records: exit 1, report still printed", func(t *testing.T) {
		t.Parallel()
		code, out, errs := runCmd(t, nil, "-file", writeFile(t, goodRecord+"\n"+goodRecord+"\n"), "-dry-run", "-max-records", "1")
		if code != importer.ExitFailure || !strings.Contains(out, "lines:          1") || !strings.Contains(errs, "more records") {
			t.Errorf("code %d\nstdout:\n%s\nstderr:\n%s", code, out, errs)
		}
	})
}

func TestRunFailures(t *testing.T) {
	t.Parallel()
	good := writeFile(t, goodRecord+"\n")
	const password = "probe-secret"
	tests := []struct {
		name    string
		args    []string
		env     map[string]string
		wantErr string
	}{
		{"missing file", []string{"-file", filepath.Join(t.TempDir(), "nope"), "-dry-run"}, nil, "input file"},
		{"a directory", []string{"-file", t.TempDir(), "-dry-run"}, nil, "not a regular file"},
		{"no DATABASE_URL", []string{"-file", good}, nil, "DATABASE_URL is required"},
		{"invalid URL", []string{"-file", good}, map[string]string{"DATABASE_URL": "postgres://outsy:" + password + "@db:notaport/outsy"}, "must be a valid"},
		{"database down", []string{"-file", good}, map[string]string{"DATABASE_URL": "postgres://outsy:" + password + "@127.0.0.1:1/outsy?connect_timeout=1"}, "cannot reach the database"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			code, out, errs := runCmd(t, tt.env, tt.args...)
			if code != importer.ExitFailure || !strings.Contains(errs, tt.wantErr) {
				t.Errorf("code %d, stderr %q, want exit 1 and %q", code, errs, tt.wantErr)
			}
			for _, leak := range []string{password, "notaport", "127.0.0.1", "outsy:"} {
				if strings.Contains(errs+out, leak) {
					t.Errorf("the output leaks %q:\n%s%s", leak, out, errs)
				}
			}
		})
	}
}

func TestRefusesAFileInsideAGitWorkingTree(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	if err := os.Mkdir(filepath.Join(repo, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(repo, "in.ndjson")
	if err := os.WriteFile(p, []byte(goodRecord+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, errs := runCmd(t, nil, "-file", p, "-dry-run")
	if code != importer.ExitFailure || !strings.Contains(errs, "git working tree") {
		t.Errorf("code %d, stderr %q", code, errs)
	}
}
