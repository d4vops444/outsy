package places

import (
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// BBox is a longitude/latitude box, edges included. Order: lon, lat (x, y), like ST_Point.
type BBox struct{ MinLon, MinLat, MaxLon, MaxLat float64 }

// bragaBox is the area of the first catalogue (the box of the #55 spike). Unexported, so no other
// package can change the default; DefaultBox returns a copy.
var bragaBox = BBox{MinLon: -8.79, MinLat: 41.28, MaxLon: -8.07, MaxLat: 41.80}

// DefaultBox is the Braga box that Validate uses when Options.Box is the zero value.
func DefaultBox() BBox { return bragaBox }

// Patterns shared with the database. TestSQLConstraintsMatchGo compares them with migration 00003,
// so the Go side and the CHECKs cannot drift apart.
const (
	labelPattern        = `^[a-z0-9_]+$`               // places_source_label_check
	sourcesValuePattern = `^[A-Za-z0-9._:/+-]{1,128}$` // places_sources_check: dataset, id, license
	keyPattern          = `^[A-Za-z0-9._:-]{1,128}$`   // source_key, source_record_id: no "/" or "+" (unlike sources); the DB only refuses ''
	maxLabelLen         = 64
	maxHierarchy        = 16
	maxSources          = 8 // places_sources_check: 1 to 8 entries
	// An external date more than this ahead of the clock is refused. The upsert never lets older data
	// replace newer, so a date in the future would freeze the row until the clock reaches it.
	maxFutureSkew = 5 * time.Minute
	// maxNameBytes bounds the RAW name before any work is done on it. A rune has at most 4 bytes, so
	// every name that fits in MaxNameRunes also fits here; the rest is white space and junk that
	// normalisation would drop, in a reasonable amount.
	maxNameBytes = 4 * MaxNameRunes
)

// minExternalUpdated is the oldest external date accepted (inclusive): anything older is a
// default or a corrupt value (the zero time included), not a real edit date.
var minExternalUpdated = time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)

var (
	labelRE        = regexp.MustCompile(labelPattern)
	sourcesValueRE = regexp.MustCompile(sourcesValuePattern)
	keyRE          = regexp.MustCompile(keyPattern)
)

func validLabel(s string) bool { return len(s) <= maxLabelLen && labelRE.MatchString(s) }

// Source operating status values. Only StatusOpen is importable.
const (
	StatusOpen              = "open"
	StatusPermanentlyClosed = "permanently_closed"
	StatusTemporarilyClosed = "temporarily_closed"
)

// SourceEntry is one attribution entry of the "sources" column: only these three fields.
type SourceEntry struct {
	Dataset string `json:"dataset"`
	ID      string `json:"id"`
	License string `json:"license"` // SPDX id
}

// Candidate is one source record, as the importer reads it, before any check.
type Candidate struct {
	SourceKey      string // one per dataset and version
	SourceRecordID string
	Name           string
	Lon, Lat       float64
	// PrimaryLabel is the source's own primary taxonomy label; it is stored as source_label.
	// Hierarchy is the rest of the path, from the most general to the most specific (the primary
	// label may repeat at its end). Both are checked, and the whole path is walked for the category.
	PrimaryLabel      string
	Hierarchy         []string
	Confidence        *float64 // nil: the source gave none
	OperatingStatus   string
	Website           string // optional
	Sources           []SourceEntry
	ExternalUpdatedAt *time.Time // nil: the source gave none
}

// Place is a validated, normalised record. The fields are the parameters of db.UpsertPlace
// (TestPlaceFitsUpsertPlaceParams keeps them aligned); Sources is the JSON for the sources column.
type Place struct {
	Name              string
	Lon, Lat          float64
	Category          Category
	SourceKey         string
	SourceRecordID    string
	SourceLabel       string
	Sources           []byte
	ExternalUpdatedAt *time.Time // UTC; nil when the source gave none
	// WebsiteURL is the normalised website, "" when absent or when it was dropped as invalid
	// (WebsiteDropped). It is also "" and dropped for a private-lodging record that got in through
	// Options.AllowPrivateLodging: the site of a private home is personal data. It is not stored
	// today (decision D6 of plan 56).
	WebsiteURL     string
	WebsiteDropped bool
}

// Options of Validate. The zero value is the default: Braga box, private lodging excluded, real clock.
type Options struct {
	Box BBox // zero value: BragaBox
	// AllowPrivateLodging is the opt-in of ADR 0008. It is OFF by default and only lifts this
	// validator's check. The database CHECK (places_no_private_lodging) looks at the PRIMARY label
	// only (source_label): with the opt-in, a record that has one of the three labels only in its
	// hierarchy passes both Go and the database, and one with it as primary label is still refused
	// by the database. A real opt-in needs a new migration and an update of the ADR with the legal
	// basis. A private-lodging record accepted this way never carries a WebsiteURL (WebsiteDropped).
	AllowPrivateLodging bool
	Now                 func() time.Time // zero value: time.Now
}

// Reason says why a record was rejected. It is a counter key: it never holds a value of the
// record (no name, id, coordinate or label), so it is safe to log and to put in metrics.
type Reason int

const (
	ReasonNone Reason = iota // accepted
	ReasonInvalidLabel
	ReasonPrivateLodging
	ReasonUnmappedCategory
	ReasonPermanentlyClosed
	ReasonTemporarilyClosed
	ReasonUnknownStatus
	ReasonMissingConfidence
	ReasonInvalidConfidence
	ReasonLowConfidence
	ReasonInvalidCoordinates
	ReasonOutsideBBox
	ReasonInvalidName
	ReasonEmptyName
	ReasonNameTooLong
	ReasonInvalidSourceKey
	ReasonInvalidSourceRecordID
	ReasonInvalidSources
	ReasonInvalidUpdatedAt
	ReasonUnlistedStayLabel // under "lodging" but not an allowlisted stay label (decision T1)
	ReasonSourceKeyMismatch // source_key differs from sources[0].dataset (decision T5)
	reasonCount
)

var reasonNames = [reasonCount]string{
	"accepted", "invalid_label", "private_lodging", "unmapped_category", "permanently_closed",
	"temporarily_closed", "unknown_status", "missing_confidence", "invalid_confidence", "low_confidence",
	"invalid_coordinates", "outside_bbox", "invalid_name", "empty_name", "name_too_long",
	"invalid_source_key", "invalid_source_record_id", "invalid_sources", "invalid_updated_at",
	"unlisted_stay_label", "source_key_mismatch",
}

// String is the stable snake_case name, for counters and logs ("unknown" outside the range).
func (r Reason) String() string {
	if r < 0 || r >= reasonCount {
		return "unknown"
	}
	return reasonNames[r]
}

// Rejections lists every rejection reason (not ReasonNone), to start a counter per reason.
func Rejections() []Reason {
	rs := make([]Reason, 0, reasonCount-1)
	for r := ReasonNone + 1; r < reasonCount; r++ {
		rs = append(rs, r)
	}
	return rs
}

// Validate checks and normalises one record. It returns the Place and ReasonNone, or a zero Place
// and the FIRST reason that failed, in this order: labels, private lodging, category (unmapped, or
// a lodging label that is not on the stay allowlist), status, confidence, coordinates, name,
// source key, record id, sources, source key equal to sources[0].dataset, updated time. A bad website never
// rejects the record (WebsiteDropped). It never logs and never panics on bad input.
func Validate(c Candidate, o Options) (Place, Reason) {
	path, ok := labelPath(c)
	if !ok {
		return Place{}, ReasonInvalidLabel
	}
	private := slices.ContainsFunc(path, isPrivateLodging)
	if private && !o.AllowPrivateLodging {
		return Place{}, ReasonPrivateLodging
	}
	cat := categoryOf(path)
	if private { // reachable only with the opt-in: a private home is a stay by definition
		cat = Stay
	}
	switch {
	case cat == unlistedStay:
		return Place{}, ReasonUnlistedStayLabel
	case !cat.Valid():
		return Place{}, ReasonUnmappedCategory
	}
	switch c.OperatingStatus {
	case StatusOpen:
	case StatusPermanentlyClosed:
		return Place{}, ReasonPermanentlyClosed
	case StatusTemporarilyClosed:
		return Place{}, ReasonTemporarilyClosed
	default:
		return Place{}, ReasonUnknownStatus
	}
	// A missing confidence is rejected: without it a junk record cannot be told from a good one,
	// and the thresholds are the quality gate of the spike (it counted "none" apart and left it out).
	switch conf := c.Confidence; {
	case conf == nil:
		return Place{}, ReasonMissingConfidence
	case math.IsNaN(*conf) || *conf < 0 || *conf > 1:
		return Place{}, ReasonInvalidConfidence
	case *conf < MinConfidence(cat):
		return Place{}, ReasonLowConfidence
	}
	if r := checkCoordinates(c.Lon, c.Lat, o.Box); r != ReasonNone {
		return Place{}, r
	}
	if len(c.Name) > maxNameBytes { // before anything walks the string
		return Place{}, ReasonNameTooLong
	}
	if !utf8.ValidString(c.Name) {
		return Place{}, ReasonInvalidName
	}
	name := normalizeName(c.Name)
	switch {
	case !strings.ContainsFunc(name, isLetterOrNumber): // empty, or only marks, punctuation or symbols
		return Place{}, ReasonEmptyName
	case utf8.RuneCountInString(name) > MaxNameRunes:
		return Place{}, ReasonNameTooLong
	}
	if !keyRE.MatchString(c.SourceKey) {
		return Place{}, ReasonInvalidSourceKey
	}
	if !keyRE.MatchString(c.SourceRecordID) {
		return Place{}, ReasonInvalidSourceRecordID
	}
	sources, ok := marshalSources(c.Sources)
	if !ok {
		return Place{}, ReasonInvalidSources
	}
	// T5: one source_key per dataset. The key is what separates two origins in the table, so the
	// first source entry must name the same dataset (the other entries are further attributions).
	if c.Sources[0].Dataset != c.SourceKey {
		return Place{}, ReasonSourceKeyMismatch
	}
	updated, ok := normalizeUpdated(c.ExternalUpdatedAt, o.Now)
	if !ok {
		return Place{}, ReasonInvalidUpdatedAt
	}
	p := Place{
		Name: name, Lon: c.Lon, Lat: c.Lat, Category: cat,
		SourceKey: c.SourceKey, SourceRecordID: c.SourceRecordID, SourceLabel: c.PrimaryLabel,
		Sources: sources, ExternalUpdatedAt: updated,
	}
	if c.Website != "" {
		if p.WebsiteURL, ok = NormalizeURL(c.Website); !ok || private {
			p.WebsiteURL, p.WebsiteDropped = "", true
		}
	}
	return p, ReasonNone
}

// labelPath checks every label and returns the path from the most specific to the most general:
// the primary label, then the hierarchy backwards.
func labelPath(c Candidate) ([]string, bool) {
	if !validLabel(c.PrimaryLabel) || len(c.Hierarchy) > maxHierarchy {
		return nil, false
	}
	path := []string{c.PrimaryLabel}
	for i := len(c.Hierarchy) - 1; i >= 0; i-- {
		if !validLabel(c.Hierarchy[i]) {
			return nil, false
		}
		path = append(path, c.Hierarchy[i])
	}
	return path, true
}

func checkCoordinates(lon, lat float64, box BBox) Reason {
	if math.IsNaN(lon) || math.IsInf(lon, 0) || math.IsNaN(lat) || math.IsInf(lat, 0) ||
		lon < -180 || lon > 180 || lat < -90 || lat > 90 {
		return ReasonInvalidCoordinates
	}
	if box == (BBox{}) {
		box = bragaBox
	}
	if lon < box.MinLon || lon > box.MaxLon || lat < box.MinLat || lat > box.MaxLat {
		return ReasonOutsideBBox
	}
	return ReasonNone
}

// marshalSources builds the JSON of the sources column from the three-field entries. The limits
// are those of places_sources_check: 1 to 8 entries, each value 1 to 128 characters of [A-Za-z0-9._:/+-].
func marshalSources(entries []SourceEntry) ([]byte, bool) {
	if len(entries) < 1 || len(entries) > maxSources {
		return nil, false
	}
	for _, e := range entries {
		for _, v := range [...]string{e.Dataset, e.ID, e.License} {
			if !sourcesValueRE.MatchString(v) {
				return nil, false
			}
		}
	}
	b, err := json.Marshal(entries)
	return b, err == nil
}

// normalizeUpdated returns the time in UTC. The date must be from minExternalUpdated (inclusive)
// to now + maxFutureSkew (inclusive); the zero time is below the lower bound.
func normalizeUpdated(t *time.Time, now func() time.Time) (*time.Time, bool) {
	if t == nil {
		return nil, true
	}
	if now == nil {
		now = time.Now
	}
	if t.Before(minExternalUpdated) || t.After(now().Add(maxFutureSkew)) {
		return nil, false
	}
	u := t.UTC()
	return &u, true
}
