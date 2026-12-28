package importer

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// Write prints the report. Counts, reason names, taxonomy labels, line numbers and database error
// kinds only: nothing from a record's name, coordinates or ids.
func (r Report) Write(w io.Writer) {
	mode := "write"
	if r.DryRun {
		mode = "dry-run (nothing was written)"
	}
	fmt.Fprintf(w, "mode:           %s\n", mode)
	fmt.Fprintf(w, "lines:          %d\n", r.Lines)
	fmt.Fprintf(w, "accepted:       %d\n", r.Accepted)
	fmt.Fprintf(w, "rejected:       %d\n", r.Rejected)
	fmt.Fprintf(w, "inserted:       %d\n", r.Inserted)
	fmt.Fprintf(w, "updated:        %d\n", r.Updated)
	fmt.Fprintf(w, "ignored_older:  %d\n", r.IgnoredOlder)
	fmt.Fprintf(w, "db_error:       %d\n", r.DBErrors)
	writeCounts(w, "rejected by reason (with the first line numbers)", r.Reasons, func(k string) string {
		lines := make([]string, len(r.ReasonLines[k]))
		for i, n := range r.ReasonLines[k] {
			lines[i] = strconv.Itoa(n)
		}
		return " (lines " + strings.Join(lines, ", ") + ")"
	})
	writeCounts(w, "accepted by category", r.Categories, nil)
	writeCounts(w, "rejected under lodging, label not on the stay allowlist", r.UnlistedStayLabels, nil)
	writeCounts(w, "rejected as private lodging (ADR 0008), by label", r.PrivateLodgingLabels, nil)
	writeCounts(w, "refused by the database (SQLSTATE and constraint)", r.DBErrorKinds, nil)
}

func writeCounts(w io.Writer, title string, m map[string]int, note func(string) string) {
	if len(m) == 0 {
		return
	}
	fmt.Fprintf(w, "%s:\n", title)
	for _, k := range slices.Sorted(maps.Keys(m)) {
		suffix := ""
		if note != nil {
			suffix = note(k)
		}
		fmt.Fprintf(w, "  %-34s %d%s\n", k, m[k], suffix)
	}
}
