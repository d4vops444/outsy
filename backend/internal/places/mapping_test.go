package places

import (
	"slices"
	"testing"
)

func TestCategories(t *testing.T) {
	t.Parallel()
	got := Categories()
	want := []Category{"eat", "cafe", "nature", "culture", "stay", "do"}
	if !slices.Equal(got, want) {
		t.Fatalf("Categories() = %v, want %v", got, want)
	}
	got[0] = "hacked"
	if Categories()[0] != Eat {
		t.Error("Categories() returned the internal slice, not a copy")
	}
	for _, c := range want {
		if !c.Valid() {
			t.Errorf("%q not valid", c)
		}
	}
	for _, c := range []Category{Other, "", "EAT", "food"} {
		if c.Valid() {
			t.Errorf("%q must not be valid", c)
		}
	}
}

func TestMinConfidence(t *testing.T) {
	t.Parallel()
	for _, c := range Categories() {
		want := 0.7
		if c == Nature {
			want = 0.5
		}
		if got := MinConfidence(c); got != want {
			t.Errorf("MinConfidence(%s) = %v, want %v", c, got, want)
		}
	}
}

// The embedded data is parsed when the package starts; this checks what that parse accepts.
func TestCategoryMapData(t *testing.T) {
	t.Parallel()
	if len(categoryMap) < 50 {
		t.Fatalf("only %d entries: is the file truncated?", len(categoryMap))
	}
	used := map[Category]bool{}
	for label, cat := range categoryMap {
		if !validLabel(label) {
			t.Errorf("invalid label %q", label)
		}
		if !cat.Valid() && cat != Other && cat != unlistedStay {
			t.Errorf("label %q maps to %q, which is not a category", label, cat)
		}
		if isPrivateLodging(label) {
			t.Errorf("private-lodging label %q is in the mapping", label)
		}
		used[cat] = true
	}
	for _, c := range Categories() {
		if !used[c] {
			t.Errorf("no label maps to %q", c)
		}
	}
	for _, label := range PrivateLodgingLabels() {
		if _, ok := categoryMap[label]; ok {
			t.Errorf("%q must not be in the mapping", label)
		}
	}
}

// The stay allowlist is a decision (T1 of review 0057), so its exact content is pinned here: adding
// a label means changing this list on purpose, in a diff somebody reads. Labels the plan (question
// 12) says may be private homes are not on it.
func TestStayAllowlist(t *testing.T) {
	t.Parallel()
	var stay, unlisted []string
	for label, cat := range categoryMap {
		switch cat {
		case Stay:
			stay = append(stay, label)
		case unlistedStay:
			unlisted = append(unlisted, label)
		}
	}
	slices.Sort(stay)
	if want := []string{"campground", "hostel", "hotel", "motel", "resort"}; !slices.Equal(stay, want) {
		t.Errorf("stay allowlist = %v, want %v", stay, want)
	}
	if want := []string{"lodging"}; !slices.Equal(unlisted, want) {
		t.Errorf("unlisted_stay labels = %v, want %v", unlisted, want)
	}
	for _, label := range []string{"bed_and_breakfast", "cottage", "cabin", "lodge"} {
		if cat := categoryMap[label]; cat == Stay {
			t.Errorf("%q is on the stay allowlist: the owner may be a private person", label)
		}
	}
}

func TestParseMapping(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, data string
		wantErr    bool
	}{
		{"ok with comments and blanks", "# c\n\nbar cafe # trailing\npark nature\n", false},
		{"empty", "", false},
		{"duplicate label", "bar cafe\nbar eat\n", true},
		{"unknown category", "bar drinks\n", true},
		{"uppercase category", "bar Cafe\n", true},
		{"uppercase label", "Bar cafe\n", true},
		{"label with hyphen", "bar-x cafe\n", true},
		{"one field", "bar\n", true},
		{"three fields", "bar cafe eat\n", true},
		{"private lodging label", "guest_house stay\n", true},
		{"private lodging label as other", "private_lodging other\n", true},
		{"private lodging label as unlisted_stay", "guest_house unlisted_stay\n", true},
		{"unlisted_stay is a valid value", "lodging unlisted_stay\n", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := parseMapping(tc.data)
			if (err != nil) != tc.wantErr {
				t.Errorf("err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func TestCategoryOf(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		path []string // most specific first
		want Category
	}{
		{"restaurant falls back to food_and_drink", []string{"restaurant", "food_and_drink"}, Eat},
		{"coffee shop", []string{"coffee_shop", "cafe", "food_and_drink"}, Cafe},
		{"bakery is a cafe", []string{"bakery", "food_and_drink"}, Cafe},
		{"bar is a cafe", []string{"bar", "alcoholic_beverage_venue", "food_and_drink"}, Cafe},
		{"pub, cocktail bar, wine bar and lounge are cafes", []string{"cocktail_bar", "bar", "food_and_drink"}, Cafe},
		{"gastropub stays eat", []string{"gastropub", "pub", "bar", "alcoholic_beverage_venue", "food_and_drink"}, Eat},
		{"tapas bar stays eat", []string{"tapas_bar", "bar", "food_and_drink"}, Eat},
		{"winery is do", []string{"winery", "alcoholic_beverage_venue", "food_and_drink"}, Do},
		{"brewery is do", []string{"brewery", "alcoholic_beverage_venue", "food_and_drink"}, Do},
		{"gym is do", []string{"gym"}, Do},
		{"spa is do", []string{"spa"}, Do},
		{"candy store is other, not eat", []string{"candy_store", "food_and_drink"}, Other},
		{"delicatessen is other", []string{"delicatessen", "food_and_drink"}, Other},
		{"park is nature", []string{"park", "geographic_entities"}, Nature},
		{"playground is other even inside a park", []string{"playground", "park"}, Other},
		{"museum is culture", []string{"museum"}, Culture},
		{"hotel is stay", []string{"hotel", "lodging"}, Stay},
		{"hotel alone is stay", []string{"hotel"}, Stay},
		{"an unknown kind under hotel is stay", []string{"boutique_hotel", "hotel", "lodging"}, Stay},
		{"hostel, motel, resort and campground are stay", []string{"campground", "lodging"}, Stay},
		{"bed and breakfast is not on the allowlist", []string{"bed_and_breakfast", "lodging"}, unlistedStay},
		{"cottage is not on the allowlist", []string{"cottage", "lodging"}, unlistedStay},
		{"cabin is not on the allowlist", []string{"cabin", "lodging"}, unlistedStay},
		{"lodge is not on the allowlist", []string{"lodge", "lodging"}, unlistedStay},
		{"lodging alone is not on the allowlist", []string{"lodging"}, unlistedStay},
		{"the nature parent beats an unmapped primary label", []string{"some_new_trail", "geographic_entities"}, Nature},
		{"first match wins: specific beats general", []string{"winery", "food_and_drink"}, Do},
		{"unknown label falls to the parent", []string{"something_new", "museum"}, Culture},
		{"nothing mapped", []string{"something_new", "unknown_root"}, Other},
		{"empty path", nil, Other},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := categoryOf(tc.path); got != tc.want {
				t.Errorf("categoryOf(%v) = %q, want %q", tc.path, got, tc.want)
			}
		})
	}
}
