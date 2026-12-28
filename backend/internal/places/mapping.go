package places

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"
)

//go:embed category_map.txt
var categoryMapData string

// privateLodgingLabels are the labels of homes of private people (personal data, ADR 0008).
// They must equal the list in places_no_private_lodging (migration 00003); a test compares both.
var privateLodgingLabels = [...]string{"guest_house", "holiday_rental_home", "private_lodging"}

// PrivateLodgingLabels returns the labels that keep a record out of the catalogue (a copy).
func PrivateLodgingLabels() []string { return slices.Clone(privateLodgingLabels[:]) }

// categoryMap is parsed once from the embedded file. The file is part of the build, not input:
// a malformed one panics at start-up (like regexp.MustCompile) and the tests catch it first.
var categoryMap = mustParseMapping(categoryMapData)

func mustParseMapping(data string) map[string]Category {
	m, err := parseMapping(data)
	if err != nil {
		panic("places: category_map.txt: " + err.Error())
	}
	return m
}

// parseMapping reads "<label> <category>" lines. "#" starts a comment. The category is one of the
// six, "other" or "unlisted_stay". It refuses a bad label, an unknown category, a duplicate label
// and any private-lodging label.
func parseMapping(data string) (map[string]Category, error) {
	m := map[string]Category{}
	for n, line := range strings.Split(data, "\n") {
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if len(f) != 2 {
			return nil, fmt.Errorf("line %d: want \"<label> <category>\"", n+1)
		}
		label, cat := f[0], Category(f[1])
		switch {
		case !validLabel(label):
			return nil, fmt.Errorf("line %d: invalid label", n+1)
		case !cat.Valid() && cat != Other && cat != unlistedStay:
			return nil, fmt.Errorf("line %d: unknown category", n+1)
		case isPrivateLodging(label):
			return nil, fmt.Errorf("line %d: private-lodging label in the mapping", n+1)
		}
		if _, dup := m[label]; dup {
			return nil, fmt.Errorf("line %d: duplicate label", n+1)
		}
		m[label] = cat
	}
	return m, nil
}

func isPrivateLodging(label string) bool { return slices.Contains(privateLodgingLabels[:], label) }

// categoryOf walks path (most specific label first) and returns the category of the first mapped
// label, or Other.
func categoryOf(path []string) Category {
	for _, label := range path {
		if c, ok := categoryMap[label]; ok {
			return c
		}
	}
	return Other
}
