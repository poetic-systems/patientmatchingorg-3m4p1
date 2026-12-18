package patientmatchingorg3m4p1_test

import (
	"testing"

	"github.com/PortobelloAuth/go-opm-core/pkg/match"
	"github.com/PortobelloAuth/go-opm-core/pkg/match/matcher/plaintextmatcher"
	"github.com/poetic-systems/patientmatchingorg-3m4p1"
)

func TestCategory2HouseholdThenIndividual(t *testing.T) {
	mr, err := patientmatchingorg3m4p1.NewCategory2()
	if err != nil {
		t.Fatalf("NewCategory2: %s", err)
	}

	// Debug: check what stages and rules were created
	stages := mr.Stages()
	t.Logf("Created %d stages", len(stages))
	for _, s := range stages {
		t.Logf("Stage: %s, Requires: %v", s.Name, s.Requires)
		rules, err := mr.GetRulesForStage(s.Name)
		if err != nil {
			t.Logf("  Error getting rules: %s", err)
			continue
		}
		t.Logf("  Has %d rules", len(rules))
		for i, r := range rules {
			if i < 3 { // Only show first 3 rules
				t.Logf("    Rule %d: %s", i, r.Rule.Label)
			}
		}
	}

	matcher, err := plaintextmatcher.New(mr)
	if err != nil {
		t.Fatalf("plaintextmatcher.New: %s", err)
	}

	// Test case 1: Exact match on H-01 (SSN Last 4 + Phone) and I-01 (First Name + DOB)
	left := map[string]string{
		"given":     "Maria",
		"family":    "Smith",
		"birthDate": "1980-02-29",
		"ssnLast4":  "4821",
		"phone":     "2127361234",
	}
	right := map[string]string{
		"given":     "Maria",
		"family":    "Smith",
		"birthDate": "1980-02-29",
		"ssnLast4":  "4821",
		"phone":     "2127361234",
	}

	result := compareRaw(t, matcher, left, right)
	t.Logf("Test 1 result: matched=%t potential=%t", result.Matched, result.Potential)
	t.Logf("  Stages map: %v", result.Stages)
	t.Logf("  Rules map keys: ")
	for k := range result.Rules {
		t.Logf("    %s = %t", k, result.Rules[k])
	}

	if !result.Matched {
		t.Errorf("Expected match for exact H-01 + I-01, got matched=%t stages=%v rules=%v", result.Matched, result.Stages, result.Rules)
	}
	if !result.Stages["household"] {
		t.Errorf("Expected household stage to match")
	}
	if !result.Stages["individual"] {
		t.Errorf("Expected individual stage to match")
	}

	// Test case 2: Fuzzy first name (Maria/Marie) with exact DOB
	left["given"] = "Maria"
	right["given"] = "Marie"
	result = compareRaw(t, matcher, left, right)
	if !result.Matched {
		t.Errorf("Expected match for fuzzy given name (DL1), got matched=%t stages=%v", result.Matched, result.Stages)
	}

	// Test case 3: Fuzzy DOB (+1 day) with exact first name
	left["given"] = "Maria"
	right["given"] = "Maria"
	left["birthDate"] = "1980-02-29"
	right["birthDate"] = "1980-03-01"
	result = compareRaw(t, matcher, left, right)
	if !result.Matched {
		t.Errorf("Expected match for fuzzy DOB (+1 day), got matched=%t stages=%v", result.Matched, result.Stages)
	}

	// Test case 4: Two fuzzy fields should not match (fuzzy given + fuzzy DOB)
	left["given"] = "Maria"
	right["given"] = "Marie"
	left["birthDate"] = "1980-02-29"
	right["birthDate"] = "1980-03-01"
	result = compareRaw(t, matcher, left, right)
	if result.Matched {
		t.Errorf("Expected no match for two fuzzy fields, got matched=%t stages=%v", result.Matched, result.Stages)
	}

	// Test case 5: Different person in same household (different given + DOB)
	left["given"] = "Maria"
	right["given"] = "James"
	left["birthDate"] = "1980-02-29"
	right["birthDate"] = "1975-06-15"
	result = compareRaw(t, matcher, left, right)
	if result.Matched {
		t.Errorf("Expected no match for different person in same household, got matched=%t stages=%v", result.Matched, result.Stages)
	}
	if !result.Stages["household"] {
		t.Errorf("Expected household stage to match (same SSN + phone)")
	}
	if result.Stages["individual"] {
		t.Errorf("Expected individual stage to not match (different person)")
	}
}

func TestCategory2HouseholdOnly(t *testing.T) {
	mr, err := patientmatchingorg3m4p1.NewCategory2()
	if err != nil {
		t.Fatalf("NewCategory2: %s", err)
	}

	matcher, err := plaintextmatcher.New(mr)
	if err != nil {
		t.Fatalf("plaintextmatcher.New: %s", err)
	}

	// Household match without individual fields should be potential, not matched
	left := map[string]string{
		"ssnLast4": "4821",
		"phone":    "2127361234",
	}
	right := map[string]string{
		"ssnLast4": "4821",
		"phone":    "2127361234",
	}

	result := compareRaw(t, matcher, left, right)
	if result.Matched {
		t.Errorf("Expected no person match for household-only, got matched=%t stages=%v", result.Matched, result.Stages)
	}
	if !result.Potential {
		t.Errorf("Expected potential=true for household-only match")
	}
	if !result.Stages["household"] {
		t.Errorf("Expected household stage to match")
	}
}

func compareRaw(t *testing.T, matcher match.Matcher, left, right map[string]string) *match.MatchResult {
	t.Helper()
	comp, hashErr, err := matcher.HashDemographics(&match.Demographics{Raw: right})
	if err != nil {
		t.Fatalf("HashDemographics: %s", err)
	}
	if hashErr != nil {
		t.Fatalf("normalization/hashing errors: %v", hashErr)
	}
	result, err := match.Match(&match.Demographics{Raw: left}, comp)
	if err != nil {
		t.Fatalf("Match: %s", err)
	}
	return result
}
