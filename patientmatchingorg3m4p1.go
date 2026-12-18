// Package patientmatchingorg3m4p1 provides the patientmatching.org specification
// v3.4.1 matching rules as a go-opm-core RuleSet.
package patientmatchingorg3m4p1

import (
	"fmt"
	"strings"

	"github.com/PortobelloAuth/go-opm-core/pkg/demographicalts"
	"github.com/PortobelloAuth/go-opm-core/pkg/match/matchingrules"
	"github.com/PortobelloAuth/go-opm-core/pkg/normalization"
	"github.com/PortobelloAuth/go-opm-core/pkg/normalization/placeholder"
	"github.com/PortobelloAuth/go-opm-core/pkg/rules"

	_ "github.com/PortobelloAuth/go-opm-core/pkg/demographicalts/dameraulevenshtein"
	_ "github.com/PortobelloAuth/go-opm-core/pkg/demographicalts/dateofbirthalts"
)

// Version is the patientmatching.org specification version this module implements.
const Version = "3.4.1"

// Demographic keys. These are FHIR (R4 Patient / Coverage) names where FHIR
// has one; the identifier keys have no single FHIR element and are named here.
const (
	Given        = "given"        // Patient.name.given
	Family       = "family"       // Patient.name.family
	BirthDate    = "birthDate"    // Patient.birthDate
	Line         = "line"         // Patient.address.line (Street Line)
	Phone        = "phone"        // Patient.telecom where system = phone
	Email        = "email"        // Patient.telecom where system = email
	SSNLast4     = "ssnLast4"     // last 4 of the SSN identifier
	ITINLast4    = "itinLast4"    // last 4 of the ITIN identifier
	MBI          = "mbi"          // CMS-issued Medicare Beneficiary Identifier only
	LegalID      = "legalId"      // Legal ID, with issuing-authority namespace
	MemberID     = "memberId"     // Member ID, with payer namespace
	SubscriberID = "subscriberId" // Coverage.subscriberId, with payer namespace
	Identifier   = "identifier"   // Patient.identifier, namespace (system) bound
	ZIP          = "zip"          // Patient.address.postalCode
)

// normalizations lists, in order, how each demographic is normalized. A
// "placeholder-" name is one of this module's placeholder lists; the rest are
// registered go-opm-core normalizations. Placeholders are removed after the
// other normalizations. Names are also checked before them, because the name
// placeholders ("Test Patient", "Baby Boy", "N/A") contain the whitespace and
// punctuation that us-reduced_v0 removes.
var normalizations = map[string][]string{
	Given:        {"placeholder-names", "us-reduced_v0", "placeholder-names"},
	Family:       {"placeholder-names", "us-reduced_v0", "placeholder-names"},
	BirthDate:    {"dateofbirth", "placeholder-dateofbirth"},
	Line:         {"address", "placeholder-address"},
	Phone:        {"phonenumbere164", "placeholder-phonenumber"},
	Email:        {"whitespace", "lowercase", "placeholder-email"},
	SSNLast4:     {"digits", "placeholder-last4"},
	ITINLast4:    {"digits", "placeholder-last4"},
	MBI:          {"us-reduced_v0"},
	LegalID:      {"whitespace", "lowercase"},
	MemberID:     {"whitespace", "lowercase", "placeholder-subscriberid"},
	SubscriberID: {"whitespace", "lowercase", "placeholder-subscriberid"},
	Identifier:   {"whitespace", "lowercase"},
	ZIP:          {"digits"},
}

// category1 is Table 2, Category 1 (Direct Match Rules), specification
// section III.C. A trailing "*" marks a field that may be fuzzy. Rule 29 was
// removed in v3.4.1 and its ID is retired.
var category1 = []struct {
	id     string
	fields string
}{
	{"01", "given* family* birthDate* line*"},
	{"02", "given family* birthDate* phone"},
	{"03", "given* family* birthDate* email"},
	{"04", "given* family birthDate ssnLast4"},
	{"05", "given family* birthDate ssnLast4"},
	{"06", "given* family birthDate itinLast4"},
	{"07", "given family* birthDate itinLast4"},
	{"08", "given birthDate mbi"},
	{"09", "given birthDate legalId"},
	{"10", "family* birthDate* legalId"},
	{"11", "given birthDate phone"},
	{"12", "given birthDate email"},
	{"13", "given phone ssnLast4"},
	{"14", "given phone itinLast4"},
	{"15", "given email ssnLast4"},
	{"16", "given email itinLast4"},
	{"17", "phone mbi"},
	{"18", "phone legalId"},
	{"19", "email mbi"},
	{"20", "email legalId"},
	{"21", "legalId mbi"},
	{"22", "identifier"},
	{"23", "given birthDate memberId"},
	{"24", "family* birthDate* memberId"},
	{"25", "phone memberId"},
	{"26", "email memberId"},
	{"27", "given* family birthDate subscriberId"},
	{"28", "given family* birthDate subscriberId"},
	{"30", "family* birthDate phone"},
}

// New returns the Category 1 rules of the patientmatching.org specification
// v3.4.1. Each Rule is labeled with its fields joined by "-", keeping the "*"
// fuzzy marker so that rules differing only in which field may be fuzzy (04
// and 05, for example) stay distinct. Labels name fields, not rule numbers.
func New() (*rules.RuleSet, error) {
	seqs := make(map[string]*normalization.NormalizationSequence, len(normalizations))
	for k, names := range normalizations {
		seq, err := newSequence(names)
		if err != nil {
			return nil, fmt.Errorf("normalizations for %s: %w", k, err)
		}
		seqs[k] = seq
	}

	// given, family, and line use distance-1 edits. birthDate uses ±1 calendar
	// day. Limit stays 0 so the non-exact alternatives are returned.
	nameAlt, err := demographicalts.New("dameraulevenshtein-1-5")
	if err != nil {
		return nil, err
	}
	dobAlt, err := demographicalts.New("dateofbirth")
	if err != nil {
		return nil, err
	}

	rs := &rules.RuleSet{Rules: make([]rules.Rule, 0, len(category1))}
	for _, r := range category1 {
		names := strings.Fields(r.fields)
		label := strings.Join(names, "-")
		starred := starredKeys(names)
		// componentmatcher matches every component through its alternatives at
		// once. One starred field can carry Alternatives on the rule itself.
		// Two or more starred fields stay exact on that rule, and each starred
		// field gets its own extra rule so a hit is fuzzy in only one field.
		if len(starred) <= 1 {
			fuzzyKey := ""
			if len(starred) == 1 {
				fuzzyKey = starred[0]
			}
			components, err := ruleComponents(r.id, names, seqs, fuzzyKey, nameAlt, dobAlt)
			if err != nil {
				return nil, err
			}
			rs.Rules = append(rs.Rules, rules.Rule{
				Label:      label,
				Components: components,
			})
			continue
		}
		exact, err := ruleComponents(r.id, names, seqs, "", nameAlt, dobAlt)
		if err != nil {
			return nil, err
		}
		rs.Rules = append(rs.Rules, rules.Rule{
			Label:      label,
			Components: exact,
		})
		for _, key := range starred {
			components, err := ruleComponents(r.id, names, seqs, key, nameAlt, dobAlt)
			if err != nil {
				return nil, err
			}
			rs.Rules = append(rs.Rules, rules.Rule{
				Label:      label + "|fuzzy:" + key,
				Components: components,
			})
		}
	}
	return rs, nil
}

func starredKeys(names []string) []string {
	starred := make([]string, 0)
	for _, n := range names {
		if strings.HasSuffix(n, "*") {
			starred = append(starred, strings.TrimSuffix(n, "*"))
		}
	}
	return starred
}

func ruleComponents(ruleID string, names []string, seqs map[string]*normalization.NormalizationSequence, fuzzyKey string, nameAlt, dobAlt demographicalts.DemographicAlternativesFn) ([]rules.RuleDemographic, error) {
	components := make([]rules.RuleDemographic, 0, len(names))
	for _, n := range names {
		k := strings.TrimSuffix(n, "*")
		seq, ok := seqs[k]
		if !ok {
			return nil, fmt.Errorf("rule %s: unknown demographic %s", ruleID, k)
		}
		var alt demographicalts.DemographicAlternativesFn
		if k == fuzzyKey {
			switch k {
			case Given, Family, Line:
				alt = nameAlt
			case BirthDate:
				alt = dobAlt
			default:
				return nil, fmt.Errorf("rule %s: no fuzzy alternative for %s", ruleID, k)
			}
		}
		components = append(components, rules.RuleDemographic{
			Label:          k,
			Keys:           []string{k},
			Normalizations: seq,
			Alternatives:   alt,
		})
	}
	return components, nil
}

func newSequence(names []string) (*normalization.NormalizationSequence, error) {
	seq := &normalization.NormalizationSequence{Seq: make([]normalization.Normalization, 0, len(names))}
	for _, n := range names {
		var norm normalization.Normalization
		var err error
		if list, ok := placeholderLists[n]; ok {
			norm = placeholder.New(n, list)
		} else {
			norm, err = normalization.New(n)
		}
		if err != nil {
			return nil, err
		}
		seq.Seq = append(seq.Seq, norm)
	}
	return seq, nil
}

// category2Household is Table 2-H (Household tier), specification section III.C.2.
// Each row pairs two household-level fields. Last Name may be added as non-scored
// corroboration but does not change the probability.
//
// All 14 rows are wired. Section III.C.4 names eight combined rules, but
// III.C.5 states "Any Household row may in principle be paired with any
// Individual row, subject to the gating conditions already noted in Table 2-I —
// implementers are not limited to combinations this proposal happens to name."
// I-01 carries no household-row gate, and every row clears the 2e-12 product
// bar paired with I-01; the weakest, H-11 (1e-8) with fuzzy I-01 (3e-6), is
// 3e-14.
var category2Household = []struct {
	id     string
	fields string
}{
	{"H-01", "ssnLast4 phone"},
	{"H-02", "ssnLast4 email"},
	{"H-03", "ssnLast4 line"},
	{"H-04", "itinLast4 phone"},
	{"H-05", "itinLast4 email"},
	{"H-06", "itinLast4 line"},
	{"H-07", "subscriberId phone"},
	{"H-08", "subscriberId email"},
	{"H-09", "subscriberId line"},
	{"H-10", "phone email"},
	{"H-11", "ssnLast4 subscriberId"},
	{"H-12", "phone zip"},
	{"H-13", "email zip"},
	{"H-14", "phone line"},
}

// NewCategory2 returns the Category 2 (Household + Individual) matching rules
// of the patientmatching.org specification v3.4.1, section III.C.2–C.5.
//
// Category 2 is a two-step process:
//  1. Household match (Table 2-H): narrow candidates to those sharing household-level fields
//  2. Individual match (Table 2-I): within that household, identify the individual by First Name + DOB
//
// The returned MatchingRules has two stages: "household" and "individual". The
// individual stage requires the household stage, so a person match needs both.
//
// Fuzzy matching: First Name may be Damerau-Levenshtein distance 1 when length ≥ 5;
// DOB may be ±1 calendar day. A hit is fuzzy in only one field. v3.4.1 §V.E
// states no per-combination cap, and its Table 2 never expressly allows more
// than one fuzzy field; CMS v3.2.2 §III.C capped it — "Unless Table 2
// expressly states otherwise, no more than one field in a qualifying
// combination may be satisfied by fuzzy comparison." This package takes that
// stricter reading: a conservative subset of the permissive match set.
func NewCategory2() (*matchingrules.MatchingRules, error) {
	seqs := make(map[string]*normalization.NormalizationSequence, len(normalizations))
	for k, names := range normalizations {
		seq, err := newSequence(names)
		if err != nil {
			return nil, fmt.Errorf("normalizations for %s: %w", k, err)
		}
		seqs[k] = seq
	}

	nameAlt, err := demographicalts.New("dameraulevenshtein-1-5")
	if err != nil {
		return nil, err
	}
	dobAlt, err := demographicalts.New("dateofbirth")
	if err != nil {
		return nil, err
	}

	// Build household stage rules from Table 2-H.
	householdRules := make([]rules.Rule, 0, len(category2Household))
	for _, h := range category2Household {
		names := strings.Fields(h.fields)
		label := strings.Join(names, "-")
		components, err := ruleComponents(h.id, names, seqs, "", nameAlt, dobAlt)
		if err != nil {
			return nil, err
		}
		householdRules = append(householdRules, rules.Rule{
			Label:      label,
			Components: components,
		})
	}

	// Build individual stage rules from Table 2-I row I-01.
	// I-01: First Name + DOB. Fuzzy in only one field per rule.
	// Rule 1: exact given + exact birthDate (baseline)
	// Rule 2: fuzzy given + exact birthDate (I-01|fuzzy:given)
	// Rule 3: exact given + fuzzy birthDate (I-01|fuzzy:birthDate)
	//
	// Caveat: §III.C.7 requires First Name to be compared exactly, not fuzzily,
	// whenever the household tier resolves to more than one candidate sharing an
	// identical DOB (Table 2-I's I-01 gating column says the same). That is a
	// resolution-time condition the rule set cannot express; downstream matching
	// must enforce it when selecting among household candidates.
	individualRules := []rules.Rule{
		{
			Label: "given-birthDate",
			Components: []rules.RuleDemographic{
				{Label: Given, Keys: []string{Given}, Normalizations: seqs[Given]},
				{Label: BirthDate, Keys: []string{BirthDate}, Normalizations: seqs[BirthDate]},
			},
		},
		{
			Label: "given-birthDate|fuzzy:given",
			Components: []rules.RuleDemographic{
				{Label: Given, Keys: []string{Given}, Normalizations: seqs[Given], Alternatives: nameAlt},
				{Label: BirthDate, Keys: []string{BirthDate}, Normalizations: seqs[BirthDate]},
			},
		},
		{
			Label: "given-birthDate|fuzzy:birthDate",
			Components: []rules.RuleDemographic{
				{Label: Given, Keys: []string{Given}, Normalizations: seqs[Given]},
				{Label: BirthDate, Keys: []string{BirthDate}, Normalizations: seqs[BirthDate], Alternatives: dobAlt},
			},
		},
	}

	return matchingrules.New([]matchingrules.Stage{
		{
			Name:  "household",
			Rules: rules.RuleSet{Rules: householdRules},
		},
		{
			Name:     "individual",
			Requires: []string{"household"},
			Rules:    rules.RuleSet{Rules: individualRules},
		},
	})
}
