# patientmatchingorg-3m4p1

The [patientmatching.org](https://patientmatching.org/) specification
**v3.4.1** matching rules as a
[poem-core](https://github.com/poetic-systems/poem-core) `*matchingrules.MatchingRules`.

The module is named for the specification version it implements: `3m4p1` is
major `3`, minor (`m`) `4`, patch (`p`) `1`. Each supported specification
version is its own module, so the module's own version is independent of the
specification's.

## Usage

```go
mr, err := patientmatchingorg3m4p1.New() // *matchingrules.MatchingRules
```

`New` returns three stages. `category1` holds the 29 Category 1 (Direct Match)
rules of Table 2, specification section III.C. `household` and `individual`
are the two-step Category 2 match (`individual` requires `household`). Rule 29 was removed in v3.4.1; its ID is retired. The rule table
is tested against the specification's machine-readable Table 2
(`testdata/spec-v3-4-1-table-2-category-1.json`, from
[Table 2 Downloads](https://patientmatching.org/docs/table-2-downloads)).

## Demographic keys

Rules use FHIR R4 names where FHIR has one. The translation from documents
to these keys lives outside this module: `ToMap()` in
[patient-demographics-parser](https://github.com/poetic-systems/patient-demographics-parser)
(FHIR and C-CDA) and
[tokendemographics](https://github.com/poetic-systems/tokendemographics)
(IAL2 tokens). See [Data fidelity](#data-fidelity) for what that translation
keeps and drops.

| Spec field | Key |
| --- | --- |
| First Name | `given` |
| Last Name | `family` |
| DOB | `birthDate` |
| Street Line | `line` |
| Phone Number | `phone` |
| Email Address | `email` |
| SSN Last 4 | `ssnLast4` |
| ITIN Last 4 | `itinLast4` |
| MBI | `mbi` |
| Legal ID (w/ issuing-authority namespace) | `legalId` |
| Member ID (w/ Payer namespace) | `memberId` |
| Subscriber ID (w/ Payer namespace) | `subscriberId` |
| Namespace bound unique identifiers | `identifier` |

Rule labels are the keys joined by `-`, with the specification's `*` kept on
fields that may be fuzzy, for example `given*-family-birthDate-ssnLast4` (rule
04). Labels name fields, not rule numbers, so a renumbering does not change
what goes on the wire, and rules that differ only in which field may be fuzzy
stay distinct. A row with more than one starred field keeps that exact label
and adds one extra rule per starred field, labeled with `|fuzzy:` and the key.

## Normalization

Each demographic gets poem-core normalizations, then this module's own
placeholder list (§V.D, `placeholders.go`; supplied through `placeholder.New`), so a placeholder value is reduced to the empty string.
Names are checked for placeholders before normalization as well, because the
name placeholders contain whitespace and punctuation.

## Not yet implemented

- **Fuzzy matching (§V.E) is wired for distance 1 and date of birth ±1 day.**
  `given`, `family`, and `line` use `dameraulevenshtein-1-5` (identity, then
  every one-edit alternative when the value is at least 5 characters).
  `birthDate` uses `dateofbirth` (identity, previous day, next day). A row
  with one starred field sets that function on the starred component. A row
  with more than one starred field keeps an exact rule and adds one extra
  rule per starred field, so a single hit is fuzzy in only one field.
- **Identifier namespaces.** `legalId`, `memberId`, `subscriberId` and
  `identifier` are expected to carry their namespace in the value; how it is
  encoded belongs to the translation layer.
- **Names (§V.B) are wired, with a provisional key convention.**
  - *Generational suffix:* `suffix` (Patient.name.suffix), normalized with
    `generationalsuffix`, is a RuleSet Constraint on Category 1 and on the
    Category 2 individual stage. Differing suffixes veto a match; a suffix on
    one side only does not.
  - *Nicknames:* every row with `given` gets a `<label>|nicknames:given`
    variant whose other fields are exact, so a nickname is that hit's one
    non-exact field. A nickname matches the other record's given name only,
    never one of its nicknames (core's `nicknames` alternative allows
    nickname-to-nickname, which matches William to Robert through "bill").
    §V.B does not specify the direction; name-to-nickname is this package's
    choice, the narrower of the two readings.
  - *All known names:* `given` and `family` also read `given.1` …
    `given.N` (`KnownNameKey`). There is no per-record limit in the
    specification; `DefaultMaxKnownValues` (64) only bounds the key list,
    because poem-core rules declare their raw keys up front. Change it with
    `New(WithMaxKnownValues(n))`. This key convention belongs to the
    translation layer and may change with it.
- **All known contact values.** `line`, `phone`, `email` and `zip` read the
  same numbered keys (`line.1`, `line.2`, …), so a record's previous address
  or second phone takes part in matching. The specification's Table 2 names
  one Street Line, Phone Number and Email Address; reading every known value
  is this package's choice, the same reading §V.B gives names.

## Data fidelity

**Open for discussion.** The aim is to match on as much of a record's data
as possible. Measured on the CMS HTE patient-matching test set (tag 0.0.6,
90,588 record sides across both labeled-pair files), this is what the path
from a FHIR Patient to the keys above currently loses:

| Loss | Where | Record sides affected |
| --- | --- | --- |
| Second address line (the unit, e.g. `1E`) dropped: `line` is `address.line[0]` only | parser `ToMap` | 65,217 (72%) |
| `name.suffix` not emitted, so the generational-suffix veto never fires | parser `ToMap` | 802 |
| Text-only names (`{"use": "nickname", "text": …}`) have no `given`, so they are not read | parser `ToMap` | 5,052 |
| Extra phones, emails, addresses and zips were emitted as `phone.1` etc. but not read by any rule | this module | fixed: now read (11,792 sides have more than one phone; 588 have more than one address) |
| A second given name in one `name` (a middle name) becomes another known first name, `given.1` | parser `ToMap` | 31,596; kept, but it can match a middle name to a first name |
| `gender` is not a Table 2 field | spec | all; not a loss under v3.4.1 |

Open questions:

Settled by review (Aaron, 2026-12-29):

- **Unit.** Project US@ puts the secondary designator and unit in the street
  line, so a unit on a second `address.line` after normalization is an
  extraction or normalization bug, not an open question. Urbanization is a
  separate issue.
- **Suffix and text-only names.** Parser additions: emit `suffix`, and split a
  text-only name into parts the way the specification, or failing that the
  reference implementation, does.
- **Limit on known values.** There is none in the specification; the former
  `MaxKnownNames = 4` cap was removed. `DefaultMaxKnownValues` is a bound on
  the key list, not a matching rule.

Still open:

1. **Middle names.** Should a second `given` be a known first name (today)
   or ignored as a middle name? Reading it finds more matches; it can also
   match "Mary Ann" to "Ann".
2. **Truly unbounded known values** needs prefix-key support in poem-core,
   whose rules list raw keys statically. A key a record lacks costs one map
   lookup, so the 64-key default is cheap for ordinary records.

## License

This project is licensed under the Apache License 2.0 - see the
[LICENSE](LICENSE.md) file for details.
