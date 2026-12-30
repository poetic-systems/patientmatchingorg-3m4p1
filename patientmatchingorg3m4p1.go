// Package patientmatchingorg3m4p1 provides the patientmatching.org specification
// v3.4.1 matching rules as a poem-core RuleSet.
package patientmatchingorg3m4p1

import (
	"fmt"
	"strings"

	"github.com/poetic-systems/poem-core/pkg/demographicalts"
	"github.com/poetic-systems/poem-core/pkg/match/matchingrules"
	"github.com/poetic-systems/poem-core/pkg/normalization"
	"github.com/poetic-systems/poem-core/pkg/normalization/placeholder"
	"github.com/poetic-systems/poem-core/pkg/rules"

	_ "github.com/poetic-systems/poem-core/pkg/demographicalts/dameraulevenshtein"
	_ "github.com/poetic-systems/poem-core/pkg/demographicalts/dateofbirthalts"
	_ "github.com/poetic-systems/poem-core/pkg/demographicalts/nicknames"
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
	Suffix       = "suffix"       // Patient.name.suffix (generational only)
)

// DefaultMaxKnownValues is how many values of one kind New reads by default:
// names for all-known-names matching (§V.B), and also lines, phones, emails
// and zips, so that a record's other addresses and contact points are matched
// rather than dropped. The specification sets no limit ("Matching shall
// evaluate against all known values for a field"); this bound exists only
// because poem-core rules list their raw keys up front. It is far above any
// real record, and a key a record does not carry costs one map lookup, not a
// hash. Raise it with WithMaxKnownValues if a record can exceed it.
const DefaultMaxKnownValues = 64

// Option configures New.
type Option func(*config)

type config struct{ maxKnown int }

// WithMaxKnownValues sets how many values of one kind (given, family, line,
// phone, email, zip) the rules read: the first under the plain key, the rest
// under KnownNameKey(key, 1..n-1). Values past n are ignored. n < 1 is
// treated as 1.
func WithMaxKnownValues(n int) Option {
	return func(c *config) { c.maxKnown = max(n, 1) }
}

// KnownNameKey returns the raw demographic key of the i-th known value for key
// (Family, Line, Phone, Email or ZIP; not Given, whose later values are middle names). Index 0 is the key itself, so a
// record with one value needs nothing new: "family", "family.1", "family.2", and
// so on. The name predates the contact fields; it is kept so callers do not
// break.
//
// This key convention is provisional. It is shared with the translation
// layer (patientmatchingorg-3m4p1 #6): patientdemographics' ToMap
// emits these keys.
func KnownNameKey(key string, i int) string {
	if i == 0 {
		return key
	}
	return fmt.Sprintf("%s.%d", key, i)
}

// knownKeys lists every raw key a rule component reads for key: the first n
// numbered keys for a demographic that may hold several values, or key alone.
func knownKeys(key string, n int) []string {
	switch key {
	case Family, Line, Phone, Email, ZIP:
	default:
		return []string{key}
	}
	keys := make([]string, n)
	for i := range keys {
		keys[i] = KnownNameKey(key, i)
	}
	return keys
}

// normalizations lists, in order, how each demographic is normalized. A
// "placeholder-" name is one of this module's placeholder lists; the rest are
// registered poem-core normalizations. Placeholders are removed after the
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
	Suffix:       {"generationalsuffix"},
}

// category1 is Table 2, Category 1 (Direct Match Rules), specification
// section III.C. A trailing "*" marks a field that may be fuzzy. Rule 29 was
// removed in v3.4.1 and its ID is retired.
var category1 = []struct{ id, fields string }{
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

// New returns the patientmatching.org specification v3.4.1 matching rules as
// three stages: "category1" (Table 1, standalone), then "household" and
// "individual" (Category 2, section III.C.2–C.5; the individual stage requires
// the household stage, so a Category 2 person match needs both).
//
// Category 1: each Rule is labeled with its fields joined by "-", keeping the
// "*" fuzzy marker so that rules differing only in which field may be fuzzy
// (04 and 05, for example) stay distinct. Labels name fields, not rule numbers.
//
// Category 2 is a two-step process:
//  1. Household match (Table 2-H): narrow candidates to those sharing household-level fields
//  2. Individual match (Table 2-I): within that household, identify the individual by First Name + DOB
//
// Fuzzy matching: First Name may be Damerau-Levenshtein distance 1 when length ≥ 5;
// DOB may be ±1 calendar day. A Category 2 hit is fuzzy in only one field. v3.4.1 §V.E
// states no per-combination cap, and its Table 2 never expressly allows more
// than one fuzzy field; CMS v3.2.2 §III.C capped it — "Unless Table 2
// expressly states otherwise, no more than one field in a qualifying
// combination may be satisfied by fuzzy comparison." This package takes that
// stricter reading: a conservative subset of the permissive match set.
func New(opts ...Option) (*matchingrules.MatchingRules, error) {
	cfg := config{maxKnown: DefaultMaxKnownValues}
	for _, o := range opts {
		o(&cfg)
	}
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
	nickAlt, err := nicknamesToGiven()
	if err != nil {
		return nil, err
	}
	alts := fieldAlternatives{name: nameAlt, dob: dobAlt, nick: nickAlt, maxKnown: cfg.maxKnown}

	category1Rules, err := rowRules(category1, seqs, alts)
	if err != nil {
		return nil, err
	}

	// Household stage rules from Table 2-H.
	householdRules := make([]rules.Rule, 0, len(category2Household))
	for _, h := range category2Household {
		names := strings.Fields(h.fields)
		label := strings.Join(names, "-")
		components, err := ruleComponents(h.id, names, seqs, "", alts)
		if err != nil {
			return nil, err
		}
		householdRules = append(householdRules, rules.Rule{
			Label:      label,
			Components: components,
		})
	}

	// Individual stage, Table 2-I row I-01: First Name + DOB, either fuzzy,
	// built like a Category 1 row (one fuzzy field per hit, plus a nickname
	// variant). The suffix check applies here, where the person is identified.
	individual := []struct{ id, fields string }{{"I-01", "given* birthDate*"}}
	individualRules, err := rowRules(individual, seqs, alts)
	if err != nil {
		return nil, err
	}

	return matchingrules.New([]matchingrules.Stage{
		{
			Name: "category1",
			Rules: rules.RuleSet{
				Rules:       category1Rules,
				Constraints: []rules.Rule{suffixConstraint("category1", seqs)},
			},
		},
		{
			Name:  "household",
			Rules: rules.RuleSet{Rules: householdRules},
		},
		{
			Name:     "individual",
			Requires: []string{"household"},
			Rules: rules.RuleSet{
				Rules:       individualRules,
				Constraints: []rules.Rule{suffixConstraint("individual", seqs)},
			},
		},
	})
}

// rowRules turns specification rows into Rules. Each Rule is labeled with its
// fields joined by "-", keeping the "*" fuzzy marker. componentmatcher matches
// every component through its alternatives at once, so one starred field can
// carry Alternatives on the rule itself. Two or more starred fields stay exact
// on that rule, and each starred field gets its own extra rule labeled
// "<label>|fuzzy:<key>", so a hit is fuzzy in only one field. Rows with a
// given name also get a nickname variant (see nicknameRules).
func rowRules(rows []struct{ id, fields string }, seqs map[string]*normalization.NormalizationSequence, alts fieldAlternatives) ([]rules.Rule, error) {
	out := make([]rules.Rule, 0, len(rows))
	for _, r := range rows {
		names := strings.Fields(r.fields)
		label := strings.Join(names, "-")
		starred := starredKeys(names)
		if len(starred) <= 1 {
			fuzzyKey := ""
			if len(starred) == 1 {
				fuzzyKey = starred[0]
			}
			components, err := ruleComponents(r.id, names, seqs, fuzzyKey, alts)
			if err != nil {
				return nil, err
			}
			out = append(out, rules.Rule{Label: label, Components: components})
			continue
		}
		exact, err := ruleComponents(r.id, names, seqs, "", alts)
		if err != nil {
			return nil, err
		}
		out = append(out, rules.Rule{Label: label, Components: exact})
		for _, key := range starred {
			components, err := ruleComponents(r.id, names, seqs, key, alts)
			if err != nil {
				return nil, err
			}
			out = append(out, rules.Rule{Label: label + "|fuzzy:" + key, Components: components})
		}
	}
	nicks, err := nicknameRules(rows, seqs, alts)
	if err != nil {
		return nil, err
	}
	return append(out, nicks...), nil
}

// fieldAlternatives holds the alternatives functions a component may use.
type fieldAlternatives struct {
	name, dob, nick demographicalts.DemographicAlternativesFn
	maxKnown        int // see WithMaxKnownValues
}

// nickKey marks the nickname variant of a rule in ruleComponents. It is not a
// demographic key.
const nickKey = "nicknames:" + Given

// nicknameRules adds, for every row that has a given name, a variant labeled
// "<label>|nicknames:given" whose given name may match through a nickname
// (§V.B) and whose other fields are exact. A nickname counts as that hit's
// one non-exact field, so it never combines with an edit-distance or ±1 day
// alternative.
func nicknameRules(rows []struct{ id, fields string }, seqs map[string]*normalization.NormalizationSequence, alts fieldAlternatives) ([]rules.Rule, error) {
	out := make([]rules.Rule, 0)
	for _, r := range rows {
		names := strings.Fields(r.fields)
		hasGiven := false
		for _, n := range names {
			if strings.TrimSuffix(n, "*") == Given {
				hasGiven = true
			}
		}
		if !hasGiven {
			continue
		}
		components, err := ruleComponents(r.id, names, seqs, nickKey, alts)
		if err != nil {
			return nil, err
		}
		out = append(out, rules.Rule{
			Label:      strings.Join(names, "-") + "|" + nickKey,
			Components: components,
		})
	}
	return out, nil
}

// nicknamesToGiven wraps poem-core's "nicknames" alternatives so that a
// nickname may match only the other record's given name, never one of its
// nicknames. Core sets MayMatch to both labels, which lets two different names
// that share a nickname match each other: William and Robert both list
// "bill". Spec v3.4.1 §V.B does not say which direction a nickname match
// runs; this package chooses name-to-nickname as the narrower reading.
func nicknamesToGiven() (demographicalts.DemographicAlternativesFn, error) {
	core, err := demographicalts.New("nicknames")
	if err != nil {
		return nil, err
	}
	return func(dv, baselabel string, l int) []demographicalts.DemographicAlternative {
		alts := core(dv, baselabel, l)
		for i := range alts {
			if alts[i].Label != baselabel {
				alts[i].MayMatch = []string{baselabel}
			}
		}
		return alts
	}, nil
}

// suffixConstraint is the generational suffix check (§V.B). A Constraint
// vetoes a match only when both records have a suffix and they differ, so a
// record without one still matches. "Jr." and "JR" normalize to the same value.
// The rule Label is prefixed with the stage name: matchingrules requires
// labels to be unique across stages.
func suffixConstraint(stage string, seqs map[string]*normalization.NormalizationSequence) rules.Rule {
	return rules.Rule{
		Label: stage + "-" + Suffix,
		Components: []rules.RuleDemographic{{
			Label:          Suffix,
			Keys:           []string{Suffix},
			Normalizations: seqs[Suffix],
		}},
	}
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

func ruleComponents(ruleID string, names []string, seqs map[string]*normalization.NormalizationSequence, fuzzyKey string, alts fieldAlternatives) ([]rules.RuleDemographic, error) {
	components := make([]rules.RuleDemographic, 0, len(names))
	for _, n := range names {
		k := strings.TrimSuffix(n, "*")
		seq, ok := seqs[k]
		if !ok {
			return nil, fmt.Errorf("rule %s: unknown demographic %s", ruleID, k)
		}
		var alt demographicalts.DemographicAlternativesFn
		if fuzzyKey == nickKey && k == Given {
			alt = alts.nick
		} else if k == fuzzyKey {
			switch k {
			case Given, Family, Line:
				alt = alts.name
			case BirthDate:
				alt = alts.dob
			default:
				return nil, fmt.Errorf("rule %s: no fuzzy alternative for %s", ruleID, k)
			}
		}
		components = append(components, rules.RuleDemographic{
			Label:          k,
			Keys:           knownKeys(k, alts.maxKnown),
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
