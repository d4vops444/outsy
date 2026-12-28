// Package places holds the taxonomy of the place catalogue (six categories, the mapping from a
// source's own labels) and the pure validator that decides whether a source record may be
// imported. It has no database access, no I/O and no logging: it returns a normalised Place or a
// Reason, and a Reason never carries a value from the record.
package places

import "slices"

// Category is a place category. The slugs are the values of the CHECK
// places_category_slug_check in migration 00003 (a test compares the two).
type Category string

const (
	Eat     Category = "eat"     // Comer
	Cafe    Category = "cafe"    // Café
	Nature  Category = "nature"  // Natureza
	Culture Category = "culture" // Cultura
	Stay    Category = "stay"    // Ficar
	Do      Category = "do"      // Fazer
)

// Other is where a record lands when none of its labels is mapped. It is not one of the six, the
// database refuses it, and the validator never lets it through.
const Other Category = "other"

// unlistedStay is what "lodging" maps to when no more specific, allowlisted stay label is on the
// path (a bed and breakfast, a cabin, ...): the owner may be a private person, so the record is
// rejected and counted by label (ReasonUnlistedStayLabel). Like Other it is not one of the six.
const unlistedStay Category = "unlisted_stay"

var categories = [...]Category{Eat, Cafe, Nature, Culture, Stay, Do}

// Categories returns the six importable categories, in the order of the product (a copy).
func Categories() []Category { return slices.Clone(categories[:]) }

// Valid reports whether c is one of the six importable categories ("other" is not).
func (c Category) Valid() bool { return slices.Contains(categories[:], c) }

// Confidence thresholds. They come from the #55 spike (REPORT.md) and were confirmed by David:
// 0.7 in general, 0.5 for nature, whose sources are sparser. Change them here and nowhere else.
const (
	MinConfidenceDefault = 0.7
	MinConfidenceNature  = 0.5
)

// MinConfidence is the lowest confidence (inclusive) that a record of category c needs.
func MinConfidence(c Category) float64 {
	if c == Nature {
		return MinConfidenceNature
	}
	return MinConfidenceDefault
}
