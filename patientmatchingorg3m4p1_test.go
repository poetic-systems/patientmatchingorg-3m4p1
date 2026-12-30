package patientmatchingorg3m4p1

import (
	"encoding/json"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	goopmcore "github.com/poetic-systems/poem-core"
	"github.com/poetic-systems/poem-core/pkg/match"
	"github.com/poetic-systems/poem-core/pkg/match/matchingrules"
	"github.com/poetic-systems/poem-core/pkg/normalization"
	"github.com/poetic-systems/poem-core/pkg/rules"
)

// specKeys maps the field names used in Table 2 to demographic keys.
var specKeys = map[string]string{
	"First Name":    Given,
	"Last Name":     Family,
	"DOB":           BirthDate,
	"Street Line":   Line,
	"Phone Number":  Phone,
	"Email Address": Email,
	"SSN Last 4":    SSNLast4,
	"ITIN Last 4":   ITINLast4,
	"MBI":           MBI,
	"Legal ID":      LegalID,
	"Legal ID (w/issuing-authority namespace)":                                               LegalID,
	"Member ID (w/ Payer namespace)":                                                         MemberID,
	"Subscriber ID (w/ Payer namespace)":                                                     SubscriberID,
	"Namespace bound unique identifiers (e.g. EMPI, FHIR Patient Identifier, CSP UUID, etc)": Identifier,
}

// TestCategory1MatchesSpec checks the rule table against the machine-readable
// Table 2 published by the specification (testdata, from table-2-downloads).
func TestCategory1MatchesSpec(t *testing.T) {
	b, err := os.ReadFile("testdata/spec-v3-4-1-table-2-category-1.json")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Version string              `json:"specification_version"`
		Rows    []map[string]string `json:"rows"`
	}
	if err := json.Unmarshal(b, &spec); err != nil {
		t.Fatal(err)
	}
	if spec.Version != Version {
		t.Fatalf("spec table is version %s, module implements %s", spec.Version, Version)
	}
	if len(spec.Rows) != len(category1) {
		t.Fatalf("spec has %d Category 1 rules, table has %d", len(spec.Rows), len(category1))
	}
	for i, row := range spec.Rows {
		want := make([]string, 0)
		for _, f := range strings.Split(row["Approved field combination"], " + ") {
			name, fuzzy := strings.CutSuffix(strings.TrimSpace(f), "*")
			k, ok := specKeys[name]
			if !ok {
				t.Fatalf("rule %s: no key for spec field %q", row["ID"], name)
			}
			if fuzzy {
				k += "*"
			}
			want = append(want, k)
		}
		r := category1[i]
		if r.id != row["ID"] {
			t.Errorf("row %d: id %s, spec %s", i, r.id, row["ID"])
		}
		if got := strings.Fields(r.fields); !slices.Equal(got, want) {
			t.Errorf("rule %s: fields %v, spec %v", r.id, got, want)
		}
	}
}

// category1Stage returns the Category 1 stage of New.
func category1Stage(t *testing.T) matchingrules.Stage {
	t.Helper()
	mr, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range mr.Stages() {
		if s.Name == "category1" {
			return s
		}
	}
	t.Fatal("no category1 stage")
	return matchingrules.Stage{}
}

func TestNew(t *testing.T) {
	rs := category1Stage(t).Rules
	flat, err := rs.Flatten()
	if err != nil {
		t.Fatal(err)
	}
	byLabel := make(map[string]int, len(flat))
	for i, fr := range flat {
		if _, ok := byLabel[fr.Label]; ok {
			t.Errorf("duplicate label %q", fr.Label)
		}
		byLabel[fr.Label] = i
	}
	for _, row := range category1 {
		names := strings.Fields(row.fields)
		label := strings.Join(names, "-")
		idx, ok := byLabel[label]
		if !ok {
			t.Errorf("rule %s: missing original label %q", row.id, label)
			continue
		}
		orig := flat[idx]
		starred := starredKeys(names)
		if len(orig.Components) != len(names) {
			t.Fatalf("rule %s: %d components, want %d", row.id, len(orig.Components), len(names))
		}
		for j, c := range orig.Components {
			if want := strings.TrimSuffix(names[j], "*"); baseKey(c) != want {
				t.Errorf("rule %s: component %d key %q, want %q", row.id, j, c.Keys[0], want)
			}
			if c.Normalizations == nil || len(c.Normalizations.Seq) == 0 {
				t.Errorf("rule %s: %s has no normalizations", row.id, c.Keys[0])
			}
		}
		if len(starred) >= 2 {
			for _, c := range orig.Components {
				if c.Alternatives != nil {
					t.Errorf("rule %s: exact rule sets Alternatives on %s", row.id, c.Keys[0])
				}
			}
			for _, key := range starred {
				extraLabel := label + "|fuzzy:" + key
				extraIdx, ok := byLabel[extraLabel]
				if !ok {
					t.Errorf("rule %s: missing %q", row.id, extraLabel)
					continue
				}
				assertOneAlternative(t, extraLabel, flat[extraIdx].Components, key)
			}
			continue
		}
		if len(starred) == 1 {
			assertOneAlternative(t, label, orig.Components, starred[0])
			continue
		}
		for _, c := range orig.Components {
			if c.Alternatives != nil {
				t.Errorf("rule %s: unstarred rule sets Alternatives on %s", row.id, c.Keys[0])
			}
		}
	}
}

func assertOneAlternative(t *testing.T, label string, components []rules.RuleDemographic, key string) {
	t.Helper()
	set := 0
	for _, c := range components {
		if c.Alternatives == nil {
			continue
		}
		set++
		if baseKey(c) != key {
			t.Errorf("%s: Alternatives on %s, want %s", label, c.Keys[0], key)
		}
	}
	if set != 1 {
		t.Errorf("%s: %d components with Alternatives, want 1", label, set)
	}
}

func TestNormalizations(t *testing.T) {
	rs := category1Stage(t).Rules
	seqs := make(map[string]*normalization.NormalizationSequence)
	for _, r := range rs.Rules {
		for _, c := range r.Components {
			seqs[baseKey(c)] = c.Normalizations
		}
	}
	tests := []struct {
		key, in, want string
	}{
		{Given, "José", "jose"},
		{Given, "Mary-Ann", "maryann"},
		{Family, "O'Brien ", "obrien"},
		{Given, "Unknown", ""},
		{Given, "X", ""},
		{Given, "Test Patient", ""},
		{Given, "N/A", ""},
		{Given, "Twin A", ""},
		{Family, " Unknown ", ""},
		{Family, "ZZZ", ""},
		{BirthDate, "1980-02-29", "1980-02-29"},
		{BirthDate, "03/04/2007", "2007-03-04"},
		{Phone, "(212) 736-5000", "+12127365000"},
		{Phone, "1-212-736-5000", "+12127365000"},
		{Phone, "202-555-0100", ""},
		{Email, " Jane.Roe@Mail.org", "jane.roe@mail.org"},
		{Email, "Test@Test.com", ""},
		{Email, "no-reply@clinic.org", ""},
		{SSNLast4, "1234", ""},
		{SSNLast4, "4821", "4821"},
		{SSNLast4, "-4821 ", "4821"},
		{ITINLast4, "0000", ""},
		{MBI, "1EG4-TE5-MK73", "1eg4te5mk73"},
		{SubscriberID, "PENDING", ""},
		{MemberID, "W123 456 789-01", "w123456789-01"},
	}
	for _, tc := range tests {
		got, err := seqs[tc.key].Apply(tc.in)
		if err != nil {
			t.Errorf("%s %q: %v", tc.key, tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("%s %q: got %q, want %q", tc.key, tc.in, got, tc.want)
		}
	}
}

// TestUnavailable checks values that fail normalization: Match treats the
// error as an unavailable field, so the rule cannot match on it.
func TestUnavailable(t *testing.T) {
	rs := category1Stage(t).Rules
	seqs := make(map[string]*normalization.NormalizationSequence)
	for _, r := range rs.Rules {
		for _, c := range r.Components {
			seqs[baseKey(c)] = c.Normalizations
		}
	}
	for _, tc := range []struct{ key, in string }{
		{BirthDate, "01/01/1900"},
		{BirthDate, "1900-01-01"},
		{BirthDate, "11/11/1111"},
		{BirthDate, "not a date"},
		{Phone, "555-555-5555"},
		{Phone, "12"},
	} {
		if got, err := seqs[tc.key].Apply(tc.in); err == nil {
			t.Errorf("%s %q: got %q, want an error", tc.key, tc.in, got)
		}
	}
}

// TestDOBPlaceholder checks that a placeholder date is removed after
// dateofbirth normalizes it to ISO 8601: it has no value, and no error.
func TestDOBPlaceholder(t *testing.T) {
	rs := category1Stage(t).Rules
	for _, r := range rs.Rules {
		for _, c := range r.Components {
			if c.Keys[0] != BirthDate {
				continue
			}
			for _, in := range []string{"01/01/2000", "20000101", "2000-01-01"} {
				if got, err := c.Normalizations.Apply(in); err != nil || got != "" {
					t.Errorf("%q: got %q, %v; want removed placeholder", in, got, err)
				}
			}
			return
		}
	}
}

func TestPlaintextMatch(t *testing.T) {
	rs := category1Stage(t).Rules
	a := map[string]string{
		Given: "José", Family: "O'Brien", BirthDate: "1980-02-29",
		Phone: "(212) 736-5000", Email: "Jane.Roe@Mail.org", SSNLast4: "4821",
	}
	with := func(kv ...string) map[string]string {
		m := maps.Clone(a)
		for i := 0; i < len(kv); i += 2 {
			if kv[i+1] == "" {
				delete(m, kv[i])
			} else {
				m[kv[i]] = kv[i+1]
			}
		}
		return m
	}
	smith := map[string]string{
		Given: "Mary", Family: "Smith", BirthDate: "1980-02-29", SSNLast4: "4821",
	}
	for _, tc := range []struct {
		name string
		left map[string]string
		b    map[string]string
		want bool
	}{
		{"same record", nil, a, true},
		{"formatting differs", nil, with(Given, "jose", Family, "OBrien", BirthDate, "02/29/1980", Phone, "1-212-736-5000", SSNLast4, "4821"), true},
		{"only given+DOB (no rule)", nil, map[string]string{Given: "José", BirthDate: "1980-02-29"}, false},
		{"given+DOB+phone (rule 11)", nil, map[string]string{Given: "jose", BirthDate: "1980-02-29", Phone: "212.736.5000"}, true},
		{"given+family+DOB+SSN, different DOB", nil, with(BirthDate, "1980-03-01", Phone, "", Email, ""), false},
		{"placeholder phone never matches", nil, map[string]string{Given: "José", BirthDate: "1980-02-29", Phone: "555-555-5555"}, false},
		{"placeholder on both sides", nil, map[string]string{Given: "Unknown", Phone: "202-555-0100"}, false},
		{"different person", nil, map[string]string{Given: "Ann", Family: "Lee", BirthDate: "1990-01-01", SSNLast4: "9999"}, false},
		{"family Smith versus Smyth", smith, map[string]string{Given: "Mary", Family: "Smyth", BirthDate: "1980-02-29", SSNLast4: "4821"}, true},
		{"family Smith versus Smyth and birthDate one day off", smith, map[string]string{Given: "Mary", Family: "Smyth", BirthDate: "1980-03-01", SSNLast4: "4821"}, false},
		{"rule 02 birthDate plus one day", map[string]string{Given: "Mary", Family: "Smith", BirthDate: "1980-02-29", Phone: "(212) 736-5000"}, map[string]string{Given: "Mary", Family: "Smith", BirthDate: "1980-03-01", Phone: "(212) 736-5000"}, true},
		{"rule 11 did not gain plus or minus one day", map[string]string{Given: "Mary", BirthDate: "1980-02-29", Phone: "(212) 736-5000"}, map[string]string{Given: "Mary", BirthDate: "1980-03-01", Phone: "(212) 736-5000"}, false},
		{"four letter given name edit", map[string]string{Given: "Anna", Family: "Smith", BirthDate: "1980-02-29", SSNLast4: "4821"}, map[string]string{Given: "Annb", Family: "Smith", BirthDate: "1980-02-29", SSNLast4: "4821"}, false},
		{"rule 01 street one digit off", map[string]string{Given: "Mary", Family: "Smith", BirthDate: "1980-02-29", Line: "500 Broadway Apt 4"}, map[string]string{Given: "Mary", Family: "Smith", BirthDate: "1980-02-29", Line: "500 Broadway Apt 5"}, true},
	} {
		left := tc.left
		if left == nil {
			left = a
		}
		mr, err := matchingrules.New([]matchingrules.Stage{{Name: "direct", Rules: rs}})
		if err != nil {
			t.Fatal(err)
		}
		got, err := goopmcore.PlaintextMatch(&match.Demographics{Raw: left}, &match.Demographics{Raw: tc.b}, mr)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if got != tc.want {
			t.Errorf("%s: matched %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestInstitutionalAddress checks that a known institutional address is
// removed as a placeholder when the city, region and postal code are in the
// context, and that an ordinary address is kept.
func TestInstitutionalAddress(t *testing.T) {
	rs := category1Stage(t).Rules
	var seq *normalization.NormalizationSequence
	for _, r := range rs.Rules {
		for _, c := range r.Components {
			if baseKey(c) == Line {
				seq = c.Normalizations
			}
		}
	}
	if seq == nil {
		t.Fatal("no address line sequence")
	}
	ctx := func(city, region, postal string) normalization.ContextFunc {
		m := map[string]string{
			normalization.AddressCityKey:   city,
			normalization.AddressRegionKey: region,
			normalization.AddressPostalKey: postal,
		}
		return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
	}
	for _, tc := range []struct {
		name, line string
		cfn        normalization.ContextFunc
		removed    bool
	}{
		{"institutional", "GLEN RAY RD. BOX A", ctx("ALDERSON", "WV", "24910"), true},
		{"ordinary address kept", "500 Broadway Apt 4", ctx("New York", "NY", "10012"), false},
	} {
		got, err := seq.WithContext(tc.cfn).Apply(tc.line)
		if tc.removed {
			if err != nil || got != "" {
				t.Errorf("%s: got %q, %v; want removed placeholder", tc.name, got, err)
			}
		} else if err != nil || got == "" {
			t.Errorf("%s: got %q, %v; want a kept address", tc.name, got, err)
		}
	}
}

// baseKey is a component's first raw key without a poem-core prefix marker:
// "phone*" reads phone, phone.1, phone.2 and so on.
func baseKey(c rules.RuleDemographic) string { return strings.TrimSuffix(c.Keys[0], "*") }
