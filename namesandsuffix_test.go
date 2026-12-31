package patientmatchingorg3m4p1_test

import (
	"maps"
	"testing"

	"github.com/poetic-systems/patientmatchingorg-3m4p1"
	"github.com/poetic-systems/poem-core/pkg/match"
	"github.com/poetic-systems/poem-core/pkg/match/matcher/plaintextmatcher"
	"github.com/poetic-systems/poem-core/pkg/match/matchingrules"
)

func category1Matcher(t *testing.T) match.Matcher {
	t.Helper()
	return category1MatcherWith(t)
}

func category1MatcherWith(t *testing.T) match.Matcher {
	t.Helper()
	all, err := patientmatchingorg3m4p1.New()
	if err != nil {
		t.Fatalf("New: %s", err)
	}
	var mr *matchingrules.MatchingRules
	for _, s := range all.Stages() {
		if s.Name == "category1" {
			mr, err = matchingrules.New([]matchingrules.Stage{s})
		}
	}
	if err != nil {
		t.Fatalf("matchingrules.New: %s", err)
	}
	m, err := plaintextmatcher.New(mr)
	if err != nil {
		t.Fatalf("plaintextmatcher.New: %s", err)
	}
	return m
}

func category2Matcher(t *testing.T) match.Matcher {
	t.Helper()
	mr, err := patientmatchingorg3m4p1.New()
	if err != nil {
		t.Fatalf("New: %s", err)
	}
	m, err := plaintextmatcher.New(mr)
	if err != nil {
		t.Fatalf("plaintextmatcher.New: %s", err)
	}
	return m
}

// rule 11: given birthDate phone (no fuzzy fields).
var rule11 = map[string]string{
	"given":     "William",
	"family":    "Okafor",
	"birthDate": "1975-06-14",
	"phone":     "2127361234",
}

func with(base map[string]string, kv ...string) map[string]string {
	out := maps.Clone(base)
	for i := 0; i+1 < len(kv); i += 2 {
		if kv[i+1] == "" {
			delete(out, kv[i])
			continue
		}
		out[kv[i]] = kv[i+1]
	}
	return out
}

func TestGenerationalSuffixCheck(t *testing.T) {
	for _, tc := range []struct {
		name        string
		left, right map[string]string
		want        bool
	}{
		{"same suffix, different spelling", with(rule11, "suffix", "Jr."), with(rule11, "suffix", "JR"), true},
		{"roman and ordinal agree", with(rule11, "suffix", "III"), with(rule11, "suffix", "iii"), true},
		{"suffix on one side only", with(rule11, "suffix", "Jr"), rule11, true},
		{"different suffixes veto", with(rule11, "suffix", "Jr"), with(rule11, "suffix", "Sr"), false},
		{"II vs III veto", with(rule11, "suffix", "II"), with(rule11, "suffix", "III"), false},
		{"non-generational suffix is ignored", with(rule11, "suffix", "MD"), with(rule11, "suffix", "Jr"), true},
	} {
		t.Run("category1/"+tc.name, func(t *testing.T) {
			got := compareRaw(t, category1Matcher(t), tc.left, tc.right)
			if got.Matched != tc.want {
				t.Errorf("Matched = %t, want %t; rules=%v constraints=%v", got.Matched, tc.want, trueKeys(got.Rules), got.Constraints)
			}
		})
	}
}

// A suffix is a constraint: it can veto a match, never make one. Before
// poem-core#61 was fixed, these all matched on the equal suffix alone.
func TestEqualSuffixAloneIsNotAMatch(t *testing.T) {
	m := category2Matcher(t)
	robert := map[string]string{"given": "Robert", "family": "Okafor", "birthDate": "1950-01-02", "phone": "2127361234", "line": "48 Willow Ave"}
	walter := map[string]string{"given": "Walter", "family": "Adeyemi", "birthDate": "1988-09-10", "phone": "3123461234", "line": "77 Oak Ave"}
	for _, tc := range []struct {
		name        string
		left, right map[string]string
		potential   bool
	}{
		{"strangers", robert, walter, false},
		{"nothing but a suffix", map[string]string{}, map[string]string{}, false},
		{"father and son, same household", robert, with(robert, "given", "James", "birthDate", "1975-06-14"), false},
		{"only the household is known", map[string]string{"phone": "2127361234", "line": "48 Willow Ave"}, map[string]string{"phone": "2127361234", "line": "48 Willow Ave"}, true},
	} {
		for _, suffix := range []string{"", "Jr", "III"} {
			t.Run(tc.name+"/"+suffix, func(t *testing.T) {
				got := compareRaw(t, m, with(tc.left, "suffix", suffix), with(tc.right, "suffix", suffix))
				if got.Matched || got.Potential != tc.potential {
					t.Errorf("Matched = %t, Potential = %t, want false, %t; stages=%v constraints=%v",
						got.Matched, got.Potential, tc.potential, got.Stages, got.Constraints)
				}
			})
		}
	}
}

func TestNicknames(t *testing.T) {
	m := category1Matcher(t)
	for _, tc := range []struct {
		name        string
		left, right map[string]string
		want        bool
	}{
		{"nickname both ways", with(rule11, "given", "William"), with(rule11, "given", "Bill"), true},
		{"nickname reversed", with(rule11, "given", "Bill"), with(rule11, "given", "William"), true},
		{"nickname with different case", with(rule11, "given", "WILLIAM"), with(rule11, "given", "bill"), true},
		// rule 30 (family* birthDate phone) would match on family alone.
		{"unrelated name", with(rule11, "given", "William"), with(rule11, "given", "Peter", "family", "Adeyemi"), false},
		// Both list "bill" as a nickname; nickname-to-nickname is not a match.
		{"names sharing a nickname", with(rule11, "given", "William", "family", "Adeyemi"), with(rule11, "given", "Robert"), false},
		// A nickname is the hit's one non-exact field: no ±1 day on top of it.
		{"nickname plus fuzzy DOB", with(rule11, "given", "William"), with(rule11, "given", "Bill", "birthDate", "1975-06-15"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := compareRaw(t, m, tc.left, tc.right)
			if got.Matched != tc.want {
				t.Errorf("Matched = %t, want %t; rules=%v", got.Matched, tc.want, trueKeys(got.Rules))
			}
		})
	}
}

func TestAllKnownNames(t *testing.T) {
	m := category1Matcher(t)
	given1 := patientmatchingorg3m4p1.KnownNameKey(patientmatchingorg3m4p1.Given, 1)
	family1 := patientmatchingorg3m4p1.KnownNameKey(patientmatchingorg3m4p1.Family, 1)
	if given1 != "given.1" {
		t.Fatalf("KnownNameKey(given, 1) = %q", given1)
	}
	// rule 05: given family* birthDate ssnLast4
	base := map[string]string{"given": "Amara", "family": "Okafor", "birthDate": "1990-01-02", "ssnLast4": "4821"}
	for _, tc := range []struct {
		name        string
		left, right map[string]string
		want        bool
	}{
		{"maiden name on the left", with(base, "family", "Smith", family1, "Okafor"), base, true},
		{"maiden name on the right", base, with(base, "family", "Smith", family1, "Okafor"), true},
		// A second given is a middle name (Aaron, 2026-12-30), not a known first name.
		{"middle name is not a known first name", with(base, "given", "Ada", given1, "Amara"), with(base, "given", "Mara", given1, "Amara"), false},
		{"no shared name", with(base, "family", "Smith", family1, "Jones"), with(base, "family", "Brown"), false},
		// The specification sets no limit: a tenth known name still matches.
		{"tenth known name", with(base, "family", "Smith",
			patientmatchingorg3m4p1.KnownNameKey("family", 9), "Okafor"), base, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := compareRaw(t, m, tc.left, tc.right)
			if got.Matched != tc.want {
				t.Errorf("Matched = %t, want %t; rules=%v", got.Matched, tc.want, trueKeys(got.Rules))
			}
		})
	}
}

// TestAllKnownContactValues checks that line, phone, email and zip read the
// same numbered keys as names, so a record's second address or phone is not
// thrown away before matching.
func TestAllKnownContactValues(t *testing.T) {
	m := category1Matcher(t)
	key := patientmatchingorg3m4p1.KnownNameKey
	// rule 11: given birthDate phone
	byPhone := map[string]string{"given": "Amara", "birthDate": "1990-01-02", "phone": "2127361234"}
	// rule 12: given birthDate email
	byEmail := map[string]string{"given": "Amara", "birthDate": "1990-01-02", "email": "amara@example.org"}
	// rule 01: given* family* birthDate* line*
	byLine := map[string]string{"given": "Amara", "family": "Okafor", "birthDate": "1990-01-02", "line": "12 Oak St"}
	for _, tc := range []struct {
		name        string
		left, right map[string]string
		want        bool
	}{
		{"second phone on the left", with(byPhone, "phone", "3125550199", key("phone", 1), "2127361234"), byPhone, true},
		{"third email on the right", byEmail, with(byEmail, "email", "old@example.org", key("email", 2), "amara@example.org"), true},
		{"old address on the left", with(byLine, "line", "9 Elm Ave", key("line", 1), "12 Oak St"), byLine, true},
		{"no shared phone", with(byPhone, "phone", "3125550199", key("phone", 1), "7735550123"), byPhone, false},
		{"tenth phone", with(byPhone, "phone", "3125550199",
			key("phone", 9), "2127361234"), byPhone, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := compareRaw(t, m, tc.left, tc.right)
			if got.Matched != tc.want {
				t.Errorf("Matched = %t, want %t; rules=%v", got.Matched, tc.want, trueKeys(got.Rules))
			}
		})
	}
}

func TestCategory2KnownContactValues(t *testing.T) {
	m := category2Matcher(t)
	key := patientmatchingorg3m4p1.KnownNameKey
	// H-12 (phone postal) with I-01 (given* birthDate*). The birth dates are a
	// day apart so that rule 11 (given birthDate phone, exact) cannot match
	// first: only the household stage, through postal.1, can.
	person := map[string]string{"given": "Elizabeth", "birthDate": "2012-03-04", "phone": "2127361234", "postal": "60614"}
	moved := with(person, "birthDate", "2012-03-05", "postal", "10027")
	for _, tc := range []struct {
		name string
		left map[string]string
		want bool
	}{
		{"previous postal on the left", with(moved, key("postal", 1), "60614"), true},
		{"no shared zip", moved, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := compareRaw(t, m, tc.left, person)
			if got.Matched != tc.want {
				t.Errorf("Matched = %t, want %t; stages=%v rules=%v", got.Matched, tc.want, got.Stages, trueKeys(got.Rules))
			}
		})
	}
}

func TestCategory2NicknameAndSuffix(t *testing.T) {
	m := category2Matcher(t)
	household := map[string]string{"ssnLast4": "4821", "phone": "2127361234", "birthDate": "2012-03-04"}
	for _, tc := range []struct {
		name        string
		left, right map[string]string
		want        bool
	}{
		{"nickname identifies the individual", with(household, "given", "Elizabeth"), with(household, "given", "Beth"), true},
		{"father and son share name and household", with(household, "given", "James", "suffix", "Sr"), with(household, "given", "James", "suffix", "Jr"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := compareRaw(t, m, tc.left, tc.right)
			if got.Matched != tc.want {
				t.Errorf("Matched = %t, want %t; stages=%v rules=%v", got.Matched, tc.want, got.Stages, trueKeys(got.Rules))
			}
		})
	}
}

func trueKeys(m map[string]bool) []string {
	out := make([]string, 0)
	for k, v := range m {
		if v {
			out = append(out, k)
		}
	}
	return out
}

// TestKnownValuesUnbounded checks that known values have no fixed limit: a
// phone far past any earlier cap still matches.
func TestKnownValuesUnbounded(t *testing.T) {
	m := category1Matcher(t)
	key := patientmatchingorg3m4p1.KnownNameKey
	right := map[string]string{"given": "Amara", "birthDate": "1990-01-02", "phone": "2127361234"}
	left := with(right, "phone", "3125550199", key("phone", 100), "2127361234")
	if got := compareRaw(t, m, left, right); !got.Matched {
		t.Errorf("Matched = false; rules=%v", trueKeys(got.Rules))
	}
}

// H-12 (phone postal) and H-13 (email postal) compare five-digit ZIP Codes. The
// birth dates are a day apart and the family names differ, so only those rows
// can match.
func TestZIPComparesFiveDigits(t *testing.T) {
	m := category2Matcher(t)
	for contact, value := range map[string]string{"phone": "2127361234", "email": "jane.roe@mail.org"} {
		left := map[string]string{"given": "Elizabeth", "family": "Okafor", "birthDate": "2012-03-04", contact: value}
		right := with(left, "family", "Adeyemi", "birthDate", "2012-03-05")
		for _, tc := range []struct {
			left, right string
			want        bool
		}{
			{"07030", "07030", true},
			{"07030", "07030-1234", true},
			{"07030", "070301234", true},
			{"07030", "07030 1234", true},
			{"07030-1234", "07030-9999", true},
			{"07030", "07031", false},
			{"07030-1234", "07031-1234", false},
			// Not a ZIP+4: left alone rather than cut to five digits.
			{"70301", "70301234", false},
			// A lost leading zero is an open question for the specification.
			{"07030", "7030", false},
		} {
			t.Run(contact+"/"+tc.left+" vs "+tc.right, func(t *testing.T) {
				for _, p := range [][2]map[string]string{
					{with(left, "postal", tc.left), with(right, "postal", tc.right)},
					{with(right, "postal", tc.right), with(left, "postal", tc.left)},
				} {
					if got := compareRaw(t, m, p[0], p[1]); got.Matched != tc.want {
						t.Errorf("Matched = %t, want %t; rules=%v", got.Matched, tc.want, trueKeys(got.Rules))
					}
				}
			})
		}
	}
}
