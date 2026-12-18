package patientmatchingorg3m4p1_test

import (
	"maps"
	"testing"

	"github.com/PortobelloAuth/go-opm-core/pkg/match"
	"github.com/PortobelloAuth/go-opm-core/pkg/match/matcher/plaintextmatcher"
	"github.com/PortobelloAuth/go-opm-core/pkg/match/matchingrules"
	"github.com/poetic-systems/patientmatchingorg-3m4p1"
)

func category1Matcher(t *testing.T, opts ...patientmatchingorg3m4p1.Option) match.Matcher {
	t.Helper()
	rs, err := patientmatchingorg3m4p1.New(opts...)
	if err != nil {
		t.Fatalf("New: %s", err)
	}
	mr, err := matchingrules.New([]matchingrules.Stage{{Name: "category1", Rules: *rs}})
	if err != nil {
		t.Fatalf("matchingrules.New: %s", err)
	}
	m, err := plaintextmatcher.New(mr)
	if err != nil {
		t.Fatalf("plaintextmatcher.New: %s", err)
	}
	return m
}

func category2Matcher(t *testing.T, opts ...patientmatchingorg3m4p1.Option) match.Matcher {
	t.Helper()
	mr, err := patientmatchingorg3m4p1.NewCategory2(opts...)
	if err != nil {
		t.Fatalf("NewCategory2: %s", err)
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

// WithNicknameToNickname restores go-opm-core's and b.well's behavior: names
// that share a nickname match, and name-to-nickname still does.
func TestNicknameToNicknameOption(t *testing.T) {
	for _, tc := range []struct {
		name        string
		m           match.Matcher
		left, right map[string]string
		want        bool
	}{
		{"category 1, names sharing a nickname", category1Matcher(t, patientmatchingorg3m4p1.WithNicknameToNickname()),
			with(rule11, "given", "William", "family", "Adeyemi"), with(rule11, "given", "Robert"), true},
		{"category 1, nickname both ways", category1Matcher(t, patientmatchingorg3m4p1.WithNicknameToNickname()),
			with(rule11, "given", "William"), with(rule11, "given", "Bill"), true},
		{"category 1, unrelated name", category1Matcher(t, patientmatchingorg3m4p1.WithNicknameToNickname()),
			with(rule11, "given", "William"), with(rule11, "given", "Peter", "family", "Adeyemi"), false},
		{"category 2, names sharing a nickname", category2Matcher(t, patientmatchingorg3m4p1.WithNicknameToNickname()),
			map[string]string{"ssnLast4": "4821", "phone": "2127361234", "birthDate": "2012-03-04", "given": "William"},
			map[string]string{"ssnLast4": "4821", "phone": "2127361234", "birthDate": "2012-03-04", "given": "Robert"}, true},
		{"category 2 default, names sharing a nickname", category2Matcher(t),
			map[string]string{"ssnLast4": "4821", "phone": "2127361234", "birthDate": "2012-03-04", "given": "William"},
			map[string]string{"ssnLast4": "4821", "phone": "2127361234", "birthDate": "2012-03-04", "given": "Robert"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := compareRaw(t, tc.m, tc.left, tc.right)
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
		{"other given name on both sides", with(base, "given", "Ada", given1, "Amara"), with(base, "given", "Mara", given1, "Amara"), true},
		{"no shared name", with(base, "family", "Smith", family1, "Jones"), with(base, "family", "Brown"), false},
		// Index past MaxKnownNames is not read.
		{"beyond the cap", with(base, "family", "Smith",
			patientmatchingorg3m4p1.KnownNameKey("family", patientmatchingorg3m4p1.MaxKnownNames), "Okafor"), base, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := compareRaw(t, m, tc.left, tc.right)
			if got.Matched != tc.want {
				t.Errorf("Matched = %t, want %t; rules=%v", got.Matched, tc.want, trueKeys(got.Rules))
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
