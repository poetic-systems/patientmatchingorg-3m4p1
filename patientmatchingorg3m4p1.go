// Package patientmatchingorg3m4p1 provides the patientmatching.org specification
// v3.4.1 matching rules as a go-opm-core RuleSet.
package patientmatchingorg3m4p1

import (
	"fmt"
	"strings"

	"github.com/PortobelloAuth/go-opm-core/pkg/demographicalts"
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
			Key:            k,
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
