package places

import (
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/d4vops444/outsy/backend/internal/db"
	"github.com/jackc/pgx/v5/pgtype"
)

var fixedNow = time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

func fptr(f float64) *float64 { return &f }

// okCandidate is a record that passes: a coffee shop inside the Braga box. Invented values only.
func okCandidate() Candidate {
	return Candidate{
		SourceKey:       "dataset_a",
		SourceRecordID:  "rec_1",
		Name:            "Cafe Central",
		Lon:             -8.42,
		Lat:             41.55,
		PrimaryLabel:    "coffee_shop",
		Hierarchy:       []string{"food_and_drink", "cafe", "coffee_shop"},
		Confidence:      fptr(0.9),
		OperatingStatus: StatusOpen,
		Sources:         []SourceEntry{{Dataset: "dataset_a", ID: "rec_1", License: "CC0-1.0"}},
	}
}

func opts() Options { return Options{Now: func() time.Time { return fixedNow }} }

func TestValidateAccepts(t *testing.T) {
	t.Parallel()
	updated := time.Date(2026, 11, 1, 10, 0, 0, 0, time.FixedZone("x", 3600))
	c := okCandidate()
	c.Name = "  Cafe\u0301   Central\n"
	c.ExternalUpdatedAt = &updated
	c.Website = "HTTPS://Example.com/menu#top"

	p, r := Validate(c, opts())
	if r != ReasonNone {
		t.Fatalf("reason = %v, want accepted", r)
	}
	want := Place{
		Name: "Caf\u00e9 Central", Lon: -8.42, Lat: 41.55, Category: Cafe,
		SourceKey: "dataset_a", SourceRecordID: "rec_1", SourceLabel: "coffee_shop",
		Sources:           []byte(`[{"dataset":"dataset_a","id":"rec_1","license":"CC0-1.0"}]`),
		ExternalUpdatedAt: ptr(updated.UTC()),
		WebsiteURL:        "https://example.com/menu",
	}
	if !reflect.DeepEqual(p, want) {
		t.Fatalf("place = %+v\nwant    %+v", p, want)
	}
	if p.ExternalUpdatedAt.Location() != time.UTC {
		t.Error("external updated time is not UTC")
	}
}

func ptr[T any](v T) *T { return &v }

func TestValidateRejects(t *testing.T) {
	t.Parallel()
	long := func(n int) string { return strings.Repeat("a", n) }
	hier := func(n int) []string { return slicesRepeat("food_and_drink", n) }

	tests := []struct {
		name string
		mut  func(*Candidate)
		opts Options
		want Reason
	}{
		// bbox: edges included, one step outside rejected; lon, lat order
		{"bbox min lon edge", func(c *Candidate) { c.Lon = DefaultBox().MinLon }, opts(), ReasonNone},
		{"bbox max lon edge", func(c *Candidate) { c.Lon = DefaultBox().MaxLon }, opts(), ReasonNone},
		{"bbox min lat edge", func(c *Candidate) { c.Lat = DefaultBox().MinLat }, opts(), ReasonNone},
		{"bbox max lat edge", func(c *Candidate) { c.Lat = DefaultBox().MaxLat }, opts(), ReasonNone},
		{"below min lon", func(c *Candidate) { c.Lon = math.Nextafter(DefaultBox().MinLon, -180) }, opts(), ReasonOutsideBBox},
		{"above max lon", func(c *Candidate) { c.Lon = math.Nextafter(DefaultBox().MaxLon, 180) }, opts(), ReasonOutsideBBox},
		{"below min lat", func(c *Candidate) { c.Lat = math.Nextafter(DefaultBox().MinLat, -90) }, opts(), ReasonOutsideBBox},
		{"above max lat", func(c *Candidate) { c.Lat = math.Nextafter(DefaultBox().MaxLat, 90) }, opts(), ReasonOutsideBBox},
		{"lon and lat swapped", func(c *Candidate) { c.Lon, c.Lat = 41.55, -8.42 }, opts(), ReasonOutsideBBox},
		{"lon NaN", func(c *Candidate) { c.Lon = math.NaN() }, opts(), ReasonInvalidCoordinates},
		{"lat NaN", func(c *Candidate) { c.Lat = math.NaN() }, opts(), ReasonInvalidCoordinates},
		{"lon +Inf", func(c *Candidate) { c.Lon = math.Inf(1) }, opts(), ReasonInvalidCoordinates},
		{"lat -Inf", func(c *Candidate) { c.Lat = math.Inf(-1) }, opts(), ReasonInvalidCoordinates},
		{"lon above 180", func(c *Candidate) { c.Lon = 180.0001 }, opts(), ReasonInvalidCoordinates},
		{"lat above 90", func(c *Candidate) { c.Lat = 90.0001 }, opts(), ReasonInvalidCoordinates},
		{"lat below -90", func(c *Candidate) { c.Lat = -91 }, opts(), ReasonInvalidCoordinates},
		{"custom box", func(c *Candidate) { c.Lon, c.Lat = 2.35, 48.85 }, Options{Box: BBox{2, 48, 3, 49}, Now: opts().Now}, ReasonNone},
		{"custom box excludes Braga", func(c *Candidate) {}, Options{Box: BBox{2, 48, 3, 49}, Now: opts().Now}, ReasonOutsideBBox},

		// names
		{"empty name", func(c *Candidate) { c.Name = "" }, opts(), ReasonEmptyName},
		{"spaces only", func(c *Candidate) { c.Name = "   " }, opts(), ReasonEmptyName},
		{"tabs and newlines only", func(c *Candidate) { c.Name = "\t\n \r" }, opts(), ReasonEmptyName},
		{"no-break space only", func(c *Candidate) { c.Name = "\u00a0\u2003" }, opts(), ReasonEmptyName},
		{"control characters only", func(c *Candidate) { c.Name = "\x00\x1b\x7f" }, opts(), ReasonEmptyName},
		{"zero-width only", func(c *Candidate) { c.Name = "\u200b\u202e" }, opts(), ReasonEmptyName},
		{"invalid UTF-8", func(c *Candidate) { c.Name = "ab\xffcd" }, opts(), ReasonInvalidName},
		{"name at the cap", func(c *Candidate) { c.Name = strings.Repeat("\u00e9", MaxNameRunes) }, opts(), ReasonNone},
		{"name over the cap", func(c *Candidate) { c.Name = strings.Repeat("\u00e9", MaxNameRunes+1) }, opts(), ReasonNameTooLong},
		{"spaces do not count towards the cap", func(c *Candidate) { c.Name = "a" + strings.Repeat(" ", 500) + "b" }, opts(), ReasonNone},
		// raw byte cap (4 x the rune cap = 800), checked before anything is normalised
		{"200 four-byte letters (800 bytes) fit", func(c *Candidate) { c.Name = strings.Repeat("\U00020000", MaxNameRunes) }, opts(), ReasonNone},
		{"raw name of 800 bytes", func(c *Candidate) { c.Name = "a" + strings.Repeat(" ", maxNameBytes-1) }, opts(), ReasonNone},
		{"raw name of 801 bytes", func(c *Candidate) { c.Name = "a" + strings.Repeat(" ", maxNameBytes) }, opts(), ReasonNameTooLong},
		{"huge raw name", func(c *Candidate) { c.Name = strings.Repeat("a", 5_000_000) }, opts(), ReasonNameTooLong},
		{"huge raw name that is invalid UTF-8", func(c *Candidate) { c.Name = strings.Repeat("\xff", 5_000_000) }, opts(), ReasonNameTooLong},
		// a name needs a letter or a number once normalised
		{"Hangul filler only", func(c *Candidate) { c.Name = "\u3164" }, opts(), ReasonEmptyName},
		{"Hangul choseong filler only", func(c *Candidate) { c.Name = "\u115f\u1160" }, opts(), ReasonEmptyName},
		{"halfwidth Hangul filler only", func(c *Candidate) { c.Name = "\uffa0" }, opts(), ReasonEmptyName},
		{"blank braille only", func(c *Candidate) { c.Name = "\u2800\u2800" }, opts(), ReasonEmptyName},
		{"punctuation only", func(c *Candidate) { c.Name = "- . , !" }, opts(), ReasonEmptyName},
		{"symbols only", func(c *Candidate) { c.Name = "\u2615 \u00a9 +" }, opts(), ReasonEmptyName},
		{"combining mark only", func(c *Candidate) { c.Name = "\u0301" }, opts(), ReasonEmptyName},
		{"a letter among punctuation", func(c *Candidate) { c.Name = "- A -" }, opts(), ReasonNone},
		{"a digit is enough", func(c *Candidate) { c.Name = "7" }, opts(), ReasonNone},
		{"a number character is enough", func(c *Candidate) { c.Name = "\u00bd" }, opts(), ReasonNone},

		// confidence: >= minimum passes; nature has its own minimum
		{"eat at 0.7", func(c *Candidate) {
			c.PrimaryLabel, c.Hierarchy, c.Confidence = "restaurant", []string{"food_and_drink"}, fptr(0.7)
		}, opts(), ReasonNone},
		{"eat just below 0.7", func(c *Candidate) {
			c.PrimaryLabel, c.Hierarchy, c.Confidence = "restaurant", []string{"food_and_drink"}, fptr(math.Nextafter(0.7, 0))
		}, opts(), ReasonLowConfidence},
		{"cafe at 0.5", func(c *Candidate) { c.Confidence = fptr(0.5) }, opts(), ReasonLowConfidence},
		{"nature at 0.5", func(c *Candidate) { c.PrimaryLabel, c.Hierarchy, c.Confidence = "park", nil, fptr(0.5) }, opts(), ReasonNone},
		{"nature just below 0.5", func(c *Candidate) {
			c.PrimaryLabel, c.Hierarchy, c.Confidence = "park", nil, fptr(math.Nextafter(0.5, 0))
		}, opts(), ReasonLowConfidence},
		{"nature at 0", func(c *Candidate) { c.PrimaryLabel, c.Hierarchy, c.Confidence = "park", nil, fptr(0) }, opts(), ReasonLowConfidence},
		{"confidence 1", func(c *Candidate) { c.Confidence = fptr(1) }, opts(), ReasonNone},
		{"confidence above 1", func(c *Candidate) { c.Confidence = fptr(1.01) }, opts(), ReasonInvalidConfidence},
		{"confidence negative", func(c *Candidate) { c.Confidence = fptr(-0.1) }, opts(), ReasonInvalidConfidence},
		{"confidence NaN", func(c *Candidate) { c.Confidence = fptr(math.NaN()) }, opts(), ReasonInvalidConfidence},
		{"confidence missing", func(c *Candidate) { c.Confidence = nil }, opts(), ReasonMissingConfidence},

		// operating status: only open passes
		{"status empty", func(c *Candidate) { c.OperatingStatus = "" }, opts(), ReasonUnknownStatus},
		{"status other case", func(c *Candidate) { c.OperatingStatus = "OPEN" }, opts(), ReasonUnknownStatus},
		{"status unknown value", func(c *Candidate) { c.OperatingStatus = "closed" }, opts(), ReasonUnknownStatus},
		{"permanently closed", func(c *Candidate) { c.OperatingStatus = StatusPermanentlyClosed }, opts(), ReasonPermanentlyClosed},
		{"temporarily closed", func(c *Candidate) { c.OperatingStatus = StatusTemporarilyClosed }, opts(), ReasonTemporarilyClosed},

		// labels
		{"label uppercase", func(c *Candidate) { c.PrimaryLabel = "Coffee_Shop" }, opts(), ReasonInvalidLabel},
		{"label with pipe", func(c *Candidate) { c.PrimaryLabel = "cafe|bar" }, opts(), ReasonInvalidLabel},
		{"label with trailing newline", func(c *Candidate) { c.PrimaryLabel = "cafe\n" }, opts(), ReasonInvalidLabel},
		{"label with hyphen", func(c *Candidate) { c.PrimaryLabel = "coffee-shop" }, opts(), ReasonInvalidLabel},
		{"label empty", func(c *Candidate) { c.PrimaryLabel = "" }, opts(), ReasonInvalidLabel},
		{"label at 64 (valid, unmapped; the hierarchy still maps)", func(c *Candidate) { c.PrimaryLabel = long(64) }, opts(), ReasonNone},
		{"label at 65", func(c *Candidate) { c.PrimaryLabel = long(65) }, opts(), ReasonInvalidLabel},
		{"bad label in the hierarchy", func(c *Candidate) { c.Hierarchy = []string{"food_and_drink", "Cafe"} }, opts(), ReasonInvalidLabel},
		{"empty label in the hierarchy", func(c *Candidate) { c.Hierarchy = []string{""} }, opts(), ReasonInvalidLabel},
		{"hierarchy at the limit", func(c *Candidate) { c.Hierarchy = hier(maxHierarchy) }, opts(), ReasonNone},
		{"hierarchy over the limit", func(c *Candidate) { c.Hierarchy = hier(maxHierarchy + 1) }, opts(), ReasonInvalidLabel},
		{"uppercase excluded label is invalid, never accepted", func(c *Candidate) { c.PrimaryLabel = "Guest_House" }, opts(), ReasonInvalidLabel},

		// category
		{"unmapped path", func(c *Candidate) { c.PrimaryLabel, c.Hierarchy = "something_new", []string{"unknown_root"} }, opts(), ReasonUnmappedCategory},
		{"unmapped, no hierarchy", func(c *Candidate) { c.PrimaryLabel, c.Hierarchy = "something_new", nil }, opts(), ReasonUnmappedCategory},
		{"explicit other stops the walk", func(c *Candidate) {
			c.PrimaryLabel, c.Hierarchy = "candy_store", []string{"food_and_drink", "candy_store"}
		}, opts(), ReasonUnmappedCategory},

		// private lodging: the whole path, not only the primary label
		{"guest_house primary", func(c *Candidate) { c.PrimaryLabel, c.Hierarchy = "guest_house", []string{"lodging"} }, opts(), ReasonPrivateLodging},
		{"holiday_rental_home primary", func(c *Candidate) { c.PrimaryLabel, c.Hierarchy = "holiday_rental_home", []string{"lodging"} }, opts(), ReasonPrivateLodging},
		{"private_lodging primary", func(c *Candidate) { c.PrimaryLabel, c.Hierarchy = "private_lodging", []string{"lodging"} }, opts(), ReasonPrivateLodging},
		{"guest_house in the middle", func(c *Candidate) {
			c.PrimaryLabel, c.Hierarchy = "boutique_hotel", []string{"lodging", "guest_house", "boutique_hotel"}
		}, opts(), ReasonPrivateLodging},
		{"holiday_rental_home in the middle", func(c *Candidate) {
			c.PrimaryLabel, c.Hierarchy = "hotel", []string{"lodging", "holiday_rental_home", "hotel"}
		}, opts(), ReasonPrivateLodging},
		{"private_lodging at the top", func(c *Candidate) {
			c.PrimaryLabel, c.Hierarchy = "hotel", []string{"private_lodging", "lodging", "hotel"}
		}, opts(), ReasonPrivateLodging},
		{"private lodging also unmapped elsewhere still counts as private", func(c *Candidate) {
			c.PrimaryLabel, c.Hierarchy = "cottage", []string{"guest_house"}
		}, opts(), ReasonPrivateLodging},
		{"similar labels are not excluded, but under lodging they are unlisted", func(c *Candidate) { c.PrimaryLabel, c.Hierarchy = "guest_houses", []string{"lodging"} }, opts(), ReasonUnlistedStayLabel},
		{"similar label with an allowlisted parent is accepted", func(c *Candidate) {
			c.PrimaryLabel, c.Hierarchy = "guest_houses", []string{"lodging", "hotel"}
		}, opts(), ReasonNone},
		{"opt-in lets guest_house through", func(c *Candidate) { c.PrimaryLabel, c.Hierarchy = "guest_house", []string{"lodging"} }, Options{AllowPrivateLodging: true, Now: opts().Now}, ReasonNone},

		// stay allowlist (T1 of review 0057): only listed labels are a stay; every other label under
		// lodging is rejected with its own reason, so it can be counted
		{"hotel is a stay", func(c *Candidate) { c.PrimaryLabel, c.Hierarchy = "hotel", []string{"lodging", "hotel"} }, opts(), ReasonNone},
		{"hostel is a stay", func(c *Candidate) { c.PrimaryLabel, c.Hierarchy = "hostel", []string{"lodging"} }, opts(), ReasonNone},
		{"bed_and_breakfast is unlisted", func(c *Candidate) { c.PrimaryLabel, c.Hierarchy = "bed_and_breakfast", []string{"lodging"} }, opts(), ReasonUnlistedStayLabel},
		{"cottage is unlisted", func(c *Candidate) { c.PrimaryLabel, c.Hierarchy = "cottage", []string{"lodging", "cottage"} }, opts(), ReasonUnlistedStayLabel},
		{"cabin is unlisted", func(c *Candidate) { c.PrimaryLabel, c.Hierarchy = "cabin", []string{"lodging"} }, opts(), ReasonUnlistedStayLabel},
		{"lodge is unlisted", func(c *Candidate) { c.PrimaryLabel, c.Hierarchy = "lodge", []string{"lodging"} }, opts(), ReasonUnlistedStayLabel},
		{"lodging as the primary label is unlisted", func(c *Candidate) { c.PrimaryLabel, c.Hierarchy = "lodging", nil }, opts(), ReasonUnlistedStayLabel},
		{"an unmapped label with a mapped parent takes the parent's category", func(c *Candidate) {
			c.PrimaryLabel, c.Hierarchy, c.Confidence = "some_new_trail", []string{"geographic_entities", "some_new_trail"}, fptr(0.5)
		}, opts(), ReasonNone},

		// T5: source_key and sources[0].dataset name the same dataset
		{"key differs from the first dataset", func(c *Candidate) { c.Sources[0].Dataset = "dataset_b" }, opts(), ReasonSourceKeyMismatch},
		{"key differs only in case", func(c *Candidate) { c.Sources[0].Dataset = "Dataset_A" }, opts(), ReasonSourceKeyMismatch},
		{"only the first entry is compared", func(c *Candidate) {
			c.Sources = append(c.Sources, SourceEntry{Dataset: "dataset_b", ID: "x", License: "MIT"})
		}, opts(), ReasonNone},
		{"the matching dataset in the second entry is not enough", func(c *Candidate) {
			c.Sources = []SourceEntry{{Dataset: "dataset_b", ID: "x", License: "MIT"}, c.Sources[0]}
		}, opts(), ReasonSourceKeyMismatch},

		// source key and record id (B3 of review 0056)
		{"key empty", func(c *Candidate) { c.SourceKey = "" }, opts(), ReasonInvalidSourceKey},
		{"key one space", func(c *Candidate) { c.SourceKey = " " }, opts(), ReasonInvalidSourceKey},
		{"key spaces only", func(c *Candidate) { c.SourceKey = "     " }, opts(), ReasonInvalidSourceKey},
		{"key with inner space", func(c *Candidate) { c.SourceKey = "dataset a" }, opts(), ReasonInvalidSourceKey},
		{"key with newline", func(c *Candidate) { c.SourceKey = "dataset_a\n" }, opts(), ReasonInvalidSourceKey},
		{"key with pipe", func(c *Candidate) { c.SourceKey = "a|b" }, opts(), ReasonInvalidSourceKey},
		{"key non-ASCII", func(c *Candidate) { c.SourceKey = "datas\u00e9t" }, opts(), ReasonInvalidSourceKey},
		{"key 128", func(c *Candidate) { c.SourceKey = long(128); c.Sources[0].Dataset = c.SourceKey }, opts(), ReasonNone},
		{"key 129", func(c *Candidate) { c.SourceKey = long(129) }, opts(), ReasonInvalidSourceKey},
		{"key with every allowed symbol", func(c *Candidate) { c.SourceKey = "A.b_c:d-1"; c.Sources[0].Dataset = c.SourceKey }, opts(), ReasonNone},
		{"record id empty", func(c *Candidate) { c.SourceRecordID = "" }, opts(), ReasonInvalidSourceRecordID},
		{"record id spaces only", func(c *Candidate) { c.SourceRecordID = "  " }, opts(), ReasonInvalidSourceRecordID},
		{"record id with a serialised record", func(c *Candidate) { c.SourceRecordID = `{"phone":"x"}` }, opts(), ReasonInvalidSourceRecordID},
		{"record id 129", func(c *Candidate) { c.SourceRecordID = long(129) }, opts(), ReasonInvalidSourceRecordID},
		{"record id 128", func(c *Candidate) { c.SourceRecordID = long(128) }, opts(), ReasonNone},
		// "/" and "+" are allowed in sources, never in the key or the record id
		{"key with slash", func(c *Candidate) { c.SourceKey = "a/b" }, opts(), ReasonInvalidSourceKey},
		{"key with plus", func(c *Candidate) { c.SourceKey = "a+b" }, opts(), ReasonInvalidSourceKey},
		{"record id with slash", func(c *Candidate) { c.SourceRecordID = "a/b" }, opts(), ReasonInvalidSourceRecordID},
		{"record id with plus", func(c *Candidate) { c.SourceRecordID = "a+b" }, opts(), ReasonInvalidSourceRecordID},
		{"sources keep the slash and the plus", func(c *Candidate) {
			c.Sources[0].ID = "a/b"
			c.Sources = append(c.Sources, SourceEntry{Dataset: "a+b", ID: "x/y", License: "GPL-2.0+"})
		}, opts(), ReasonNone},

		// sources: 1 to 8 entries, three keys, 1 to 128 characters of [A-Za-z0-9._:/+-]
		{"sources nil", func(c *Candidate) { c.Sources = nil }, opts(), ReasonInvalidSources},
		{"sources empty", func(c *Candidate) { c.Sources = []SourceEntry{} }, opts(), ReasonInvalidSources},
		{"sources 8", func(c *Candidate) { c.Sources = slicesRepeat(okCandidate().Sources[0], 8) }, opts(), ReasonNone},
		{"sources 9", func(c *Candidate) { c.Sources = slicesRepeat(okCandidate().Sources[0], 9) }, opts(), ReasonInvalidSources},
		{"sources empty dataset", func(c *Candidate) { c.Sources[0].Dataset = "" }, opts(), ReasonInvalidSources},
		{"sources empty id", func(c *Candidate) { c.Sources[0].ID = "" }, opts(), ReasonInvalidSources},
		{"sources empty license", func(c *Candidate) { c.Sources[0].License = "" }, opts(), ReasonInvalidSources},
		{"sources id 128", func(c *Candidate) { c.Sources[0].ID = long(128) }, opts(), ReasonNone},
		{"sources id 129", func(c *Candidate) { c.Sources[0].ID = long(129) }, opts(), ReasonInvalidSources},
		{"sources dataset 129", func(c *Candidate) { c.Sources[0].Dataset = long(129) }, opts(), ReasonInvalidSources},
		{"sources license 129", func(c *Candidate) { c.Sources[0].License = long(129) }, opts(), ReasonInvalidSources},
		{"sources real-looking values", func(c *Candidate) { c.Sources[0].ID, c.Sources[0].License = "node/123:v2", "GPL-2.0+" }, opts(), ReasonNone},
		{"sources id with space", func(c *Candidate) { c.Sources[0].ID = "a b" }, opts(), ReasonInvalidSources},
		{"sources id with brace", func(c *Candidate) { c.Sources[0].ID = "{x}" }, opts(), ReasonInvalidSources},
		{"sources id with quote", func(c *Candidate) { c.Sources[0].ID = `a"b` }, opts(), ReasonInvalidSources},
		{"sources id with comma", func(c *Candidate) { c.Sources[0].ID = "a,b" }, opts(), ReasonInvalidSources},
		{"sources id with newline", func(c *Candidate) { c.Sources[0].ID = "a\n" }, opts(), ReasonInvalidSources},
		{"sources license with space", func(c *Candidate) { c.Sources[0].License = "GPL 2.0" }, opts(), ReasonInvalidSources},
		{"sources second entry bad", func(c *Candidate) {
			c.Sources = append(c.Sources, SourceEntry{Dataset: "dataset_b", ID: "x y", License: "MIT"})
		}, opts(), ReasonInvalidSources},
		// external updated time: from 1900-01-01 UTC (inclusive) to now + 5 minutes (inclusive). A date
		// in the future would freeze the row (the upsert never lets older data win).
		{"updated in the past", func(c *Candidate) { c.ExternalUpdatedAt = ptr(fixedNow.AddDate(-3, 0, 0)) }, opts(), ReasonNone},
		{"updated just ahead of the clock", func(c *Candidate) { c.ExternalUpdatedAt = ptr(fixedNow.Add(time.Minute)) }, opts(), ReasonNone},
		{"updated exactly 5 minutes ahead", func(c *Candidate) { c.ExternalUpdatedAt = ptr(fixedNow.Add(maxFutureSkew)) }, opts(), ReasonNone},
		{"updated 5 minutes and 1 ns ahead", func(c *Candidate) { c.ExternalUpdatedAt = ptr(fixedNow.Add(maxFutureSkew + time.Nanosecond)) }, opts(), ReasonInvalidUpdatedAt},
		{"updated 1 hour ahead", func(c *Candidate) { c.ExternalUpdatedAt = ptr(fixedNow.Add(time.Hour)) }, opts(), ReasonInvalidUpdatedAt},
		{"updated exactly 1900-01-01 UTC", func(c *Candidate) { c.ExternalUpdatedAt = ptr(time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)) }, opts(), ReasonNone},
		{"updated 1 ns before 1900-01-01 UTC", func(c *Candidate) {
			c.ExternalUpdatedAt = ptr(time.Date(1899, 12, 31, 23, 59, 59, 999999999, time.UTC))
		}, opts(), ReasonInvalidUpdatedAt},
		{"updated 1900-01-01 in a zone ahead of UTC is before the bound", func(c *Candidate) {
			c.ExternalUpdatedAt = ptr(time.Date(1900, 1, 1, 0, 0, 0, 0, time.FixedZone("x", 3600)))
		}, opts(), ReasonInvalidUpdatedAt},
		{"updated zero time", func(c *Candidate) { c.ExternalUpdatedAt = ptr(time.Time{}) }, opts(), ReasonInvalidUpdatedAt},
		{"updated Unix epoch", func(c *Candidate) { c.ExternalUpdatedAt = ptr(time.Unix(0, 0)) }, opts(), ReasonNone},
		{"updated nil", func(c *Candidate) { c.ExternalUpdatedAt = nil }, opts(), ReasonNone},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := okCandidate()
			tc.mut(&c)
			p, got := Validate(c, tc.opts)
			if got != tc.want {
				t.Fatalf("reason = %v, want %v", got, tc.want)
			}
			if got != ReasonNone && !reflect.DeepEqual(p, Place{}) {
				t.Errorf("a rejected record returned a non-zero place: %+v", p)
			}
		})
	}
}

func slicesRepeat[T any](v T, n int) []T {
	s := make([]T, n)
	for i := range s {
		s[i] = v
	}
	return s
}

// With the opt-in the database CHECK still looks at the primary label only, so a private-lodging
// label that sits only in the hierarchy passes both Go and the database. The website of a
// private-lodging record is dropped (personal data), the one of any other record is kept.
func TestValidateOptInPrivateLodging(t *testing.T) {
	t.Parallel()
	on := Options{AllowPrivateLodging: true, Now: opts().Now}
	tests := []struct {
		name        string
		primary     string
		hierarchy   []string
		website     string
		wantURL     string
		wantDropped bool
		private     bool // has one of the three labels on its path
	}{
		{"private primary, website dropped", "guest_house", []string{"lodging"}, "https://example.com/", "", true, true},
		{"private only in the hierarchy, website dropped", "hotel", []string{"lodging", "holiday_rental_home", "hotel"}, "https://example.com/", "", true, true},
		{"private, no website", "private_lodging", []string{"lodging"}, "", "", false, true},
		{"private, invalid website", "guest_house", []string{"lodging"}, "http://example.com", "", true, true},
		{"not private, website kept", "hotel", []string{"lodging", "hotel"}, "https://example.com/", "https://example.com/", false, false},
	}
	for _, tc := range tests {
		c := okCandidate()
		c.PrimaryLabel, c.Hierarchy, c.Website = tc.primary, tc.hierarchy, tc.website
		p, r := Validate(c, on)
		if r != ReasonNone {
			t.Fatalf("%s: reason %v", tc.name, r)
		}
		if p.SourceLabel != tc.primary || p.Category != Stay || p.WebsiteURL != tc.wantURL || p.WebsiteDropped != tc.wantDropped {
			t.Errorf("%s: label %q category %q url %q dropped %v", tc.name, p.SourceLabel, p.Category, p.WebsiteURL, p.WebsiteDropped)
		}
		// without the opt-in, only the private records are refused
		want := ReasonNone
		if tc.private {
			want = ReasonPrivateLodging
		}
		if _, r := Validate(c, opts()); r != want {
			t.Errorf("%s: without the opt-in got %v, want %v", tc.name, r, want)
		}
	}
}

func TestValidateWebsite(t *testing.T) {
	t.Parallel()
	tests := []struct {
		website     string
		want        string
		wantDropped bool
	}{
		{"", "", false},
		{"https://example.com/a#x", "https://example.com/a", false},
		{"http://example.com", "", true},
		{"javascript:alert(1)", "", true},
	}
	for _, tc := range tests {
		c := okCandidate()
		c.Website = tc.website
		p, r := Validate(c, opts())
		if r != ReasonNone {
			t.Fatalf("%q: a bad website must not reject the record, got %v", tc.website, r)
		}
		if p.WebsiteURL != tc.want || p.WebsiteDropped != tc.wantDropped {
			t.Errorf("%q: url %q dropped %v", tc.website, p.WebsiteURL, p.WebsiteDropped)
		}
	}
}

func TestValidateDoesNotChangeTheCandidate(t *testing.T) {
	t.Parallel()
	c := okCandidate()
	c.Name = "  A  B "
	before := okCandidate()
	before.Name = "  A  B "
	Validate(c, opts())
	if !reflect.DeepEqual(c, before) {
		t.Error("Validate modified its input")
	}
}

func TestReasons(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	if got := ReasonNone.String(); got != "accepted" {
		t.Errorf("ReasonNone = %q", got)
	}
	rs := Rejections()
	if len(rs) != int(reasonCount)-1 {
		t.Fatalf("Rejections() has %d entries, want %d", len(rs), reasonCount-1)
	}
	for _, r := range rs {
		s := r.String()
		if s == "" || s == "unknown" || s == "accepted" || seen[s] {
			t.Errorf("reason %d has name %q (empty, duplicate or reserved)", r, s)
		}
		seen[s] = true
		if s != strings.ToLower(s) || strings.ContainsAny(s, " -") {
			t.Errorf("reason name %q is not snake_case", s)
		}
	}
	if Reason(-1).String() != "unknown" || reasonCount.String() != "unknown" {
		t.Error("out-of-range reasons must print as unknown")
	}
}

// A compile-time and run-time check that Place carries what db.UpsertPlace takes.
func TestPlaceFitsUpsertPlaceParams(t *testing.T) {
	t.Parallel()
	c := okCandidate()
	c.ExternalUpdatedAt = ptr(fixedNow)
	p, r := Validate(c, opts())
	if r != ReasonNone {
		t.Fatal(r)
	}
	params := db.UpsertPlaceParams{
		Name: p.Name, Lon: p.Lon, Lat: p.Lat, CategorySlug: string(p.Category),
		SourceKey: p.SourceKey, SourceRecordID: p.SourceRecordID, SourceLabel: p.SourceLabel,
		Sources:           p.Sources,
		ExternalUpdatedAt: pgtype.Timestamptz{Time: *p.ExternalUpdatedAt, Valid: true},
	}
	if params.CategorySlug != "cafe" || len(params.Sources) == 0 {
		t.Errorf("unexpected params: %+v", params)
	}
}

// The category comes from the whole path: an unmapped primary label takes the category of its
// nearest mapped parent, and source_label keeps the primary label of the source.
func TestValidateCategoryFromHierarchy(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		primary   string
		hierarchy []string
		want      Category
	}{
		{"nature parent", "some_new_trail", []string{"geographic_entities", "some_new_trail"}, Nature},
		{"food parent", "some_new_kitchen", []string{"food_and_drink"}, Eat},
		{"allowlisted stay parent", "boutique_hotel", []string{"lodging", "hotel", "boutique_hotel"}, Stay},
		{"the nearest mapped parent wins", "some_new_pub", []string{"food_and_drink", "bar", "some_new_pub"}, Cafe},
	}
	for _, tc := range tests {
		c := okCandidate()
		c.PrimaryLabel, c.Hierarchy, c.Confidence = tc.primary, tc.hierarchy, fptr(0.9)
		p, r := Validate(c, opts())
		if r != ReasonNone || p.Category != tc.want || p.SourceLabel != tc.primary {
			t.Errorf("%s: reason %v, category %q, label %q; want accepted, %q, %q", tc.name, r, p.Category, p.SourceLabel, tc.want, tc.primary)
		}
	}
}
