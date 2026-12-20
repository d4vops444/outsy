//go:build integration

package places

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// This test needs no database, only migration 00003 on disk, so it lives with the integration
// tests: their Docker command mounts db/migrations next to backend/ and the plain unit command
// does not. Without the file it fails; it is never skipped.
func migration00003(t *testing.T) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	path := filepath.Join(filepath.Dir(file), "..", "..", "..", "db", "migrations", "00003_places_provenance.sql")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read migration 00003 (is db/migrations mounted?): %v", err)
	}
	return string(b)
}

// quotedList returns the 'a', 'b' items of the first group of re, sorted.
func quotedList(t *testing.T, sql, re string) []string {
	t.Helper()
	m := regexp.MustCompile(re).FindStringSubmatch(sql)
	if m == nil {
		t.Fatalf("pattern %q not found in the migration: was the CHECK rewritten?", re)
	}
	var items []string
	for _, part := range strings.Split(m[1], ",") {
		items = append(items, strings.Trim(strings.TrimSpace(part), "'"))
	}
	slices.Sort(items)
	return items
}

func TestSQLConstraintsMatchGo(t *testing.T) {
	sql := migration00003(t)

	var cats []string
	for _, c := range Categories() {
		cats = append(cats, string(c))
	}
	slices.Sort(cats)
	if got := quotedList(t, sql, `category_slug IN \(([^)]*)\)`); !slices.Equal(got, cats) {
		t.Errorf("categories: SQL %v, Go %v", got, cats)
	}

	private := PrivateLodgingLabels()
	slices.Sort(private)
	if got := quotedList(t, sql, `source_label NOT IN \(([^)]*)\)`); !slices.Equal(got, private) {
		t.Errorf("private-lodging labels: SQL %v, Go %v", got, private)
	}

	// Patterns and limits that the Go side repeats. The SQL holds the same text.
	for _, want := range []string{
		"'" + labelPattern + "'",
		`"` + sourcesValuePattern + `"`,
		fmt.Sprintf("jsonb_array_length(sources) BETWEEN 1 AND %d", maxSources),
	} {
		if !strings.Contains(sql, want) {
			t.Errorf("migration 00003 does not contain %q", want)
		}
	}
}
