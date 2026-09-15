# The URL extension-shape group is two rows, not forty

Status: the group is measured and closed. No binding is landed, and none
should be landed for the reason the group's own refusal sentence gives.

## What the group looked like

Forty URL-family census rows carry a refusal beginning
`unsupported-shape: member of extension`, split by clause as 19 `extension
target is missing or ambiguous`, 15 `extension has conformance`, 6 `nested
extension`, and by extended type as `URL.ParseStrategy` 16, `URL.FormatStyle`
10, `URL` 8, `URL.Template.Value` 5, `URL.Template` 1. Read as a mechanism,
that is the largest single blocker on Foundation.URL and it is worth forty
rows.

It is not a mechanism. It is a queue.

## The counterfactual

`TestURLFamilyCensus` in package swiftgen lifts the three clauses on exactly
the URL-family declarations that carry them -- selected on
[swiftinterface.Decl.ExtensionResolutionWhy], the field the resolver writes,
never on the composed sentence -- re-runs `Generator.Generate`, and records
what each row then says. The population is 41 declarations: the 40 census rows
plus `URL.ParseStrategy.ComponentParseStrategy<Component>`, which carries the
clause but reports a different reason and so is absent from the census forty.

Two of the 41 bind. The other 39 name a second blocker the extension shape was
standing in front of:

| rows | what refuses the row once the shape clause is lifted |
| ---: | --- |
| 10 | `member of extension URL.FormatStyle; no receiver wrapper is built for that type` |
| 7 | `member of extension URL.ParseStrategy; no receiver wrapper is built for that type` |
| 7 | `unmeasured: String parameter` (the `ComponentParseStrategy<String>` nominal argument) |
| 3 | NSURL and optional-NSURL parameter lowering |
| 2 | `any Swift.Decoder` parameter |
| 2 | `method of extension URL is ambiguous or unsupported` |
| 2 | `some Sequence<...>` parameter lowering |
| 2 | variadic-of-String Array lowering |
| 1 | `generic-runtime: conformance requirement Component : Swift.Decodable` |
| 1 | `failable-initializer` |
| 1 | `name is not spellable as a Go identifier` |
| 1 | `unsupported property type Swift.PlaygroundQuickLook` |

Seventeen of the 39 are receiver construction for two nested types, which is
the campaign's existing lever under another name. Seven more are a nominal
argument in a receiver call, which is the closed scalar table in
`swiftgen/bind_member.go`. Sizing the extension-shape group at forty rows
sizes those two blockers twice.

## The two rows that bind, and why neither is landed

Lifted one identity at a time against the whole Foundation module:

```text
--- lift Foundation.ext:URL.init(fileReferenceLiteralResourceName: Swift.String)
    accepted 767 -> 766
    LOST: Foundation.URL.writeBookmarkData:=Foundation.Data#false:to=Foundation.URL#false
    LOST: Foundation.URL.bookmarkData:withContentsOf=Foundation.URL#false->Foundation.Data
--- lift Foundation.ext:URL.Template.Value.init(stringLiteral: Swift.String)
    accepted 767 -> 768
```

Admitting the file-reference-literal initializer is a **net loss of one
accepted row**: one more URL initializer in the receiver group displaces two
static bookmark methods that bind today. A row count would have recorded this
as `40 -> 38 refused` and called it progress. It is a regression, and it is the
reason this group's value must be measured per identity and against the whole
module, not per clause. docs/specs/url-file-reference-literal-boundary-2026-09-13.md
already holds this identity for separate reasons, among them that a direct
call traps rather than returning when no bundle resource exists.

`URL.Template.Value.init(stringLiteral:)` is the one clean row in the group:
a whole-module `+1` with nothing displaced. It is still not landed. It is the
`ExpressibleByStringLiteral` witness, the same conformance boilerplate the
denominator below excludes, and it constructs exactly what the already-accepted
`URL.Template.Value.text(_:)` factory constructs. Binding it would add a
per-identity carve-out to the resolver in exchange for a second route to a
capability swiftgo already expresses, and would express no more of URL's API
than is expressed today.

## The denominator

The campaign has been sizing URL levers against the whole SDK. The URL-scoped
numbers, derived by `TestURLFamilyCensus` from a live Foundation walk and
pinned in `swiftgen/testdata/url-family.json`:

- 220 declarations, 96 accepted, 124 refused
- 51 conformance-boilerplate rows excluded
- **82 of 169 real-API rows accepted**

The selection predicate is `urlFamilyDecl`: parent type `URL` or nested in
`URL`, or an identity under `Foundation.URL.` or `Foundation.ext:URL.`. The
boilerplate exclusion is `urlFamilyBoilerplate`: the bare names `==`, `hash`,
`hashValue`, `encode`, `description`, `debugDescription`, plus any initializer
whose identity carries `from: any Swift.Decoder`.

### How 16 rows went missing

This slice was first reported as 84 of 185. The 16-row gap has a measured
cause, and it is not the one first written here.

The first exclusion was a regular expression over the identity string, and it
carried the parser spelling correctly: `\.hash:into=` and `\.encode:to=` both
fired. What failed was the word boundary. `\.(==|...)\b` never matches,
because `=` is not a word character and `\b` after one requires a word
character next; `init\(from: any Swift\.Decoder\)\b` never matches for the
same reason after `)`. Measured against the 220 URL identities:

| entry | rows that exist | rows the `\b`-terminated pattern caught |
| --- | ---: | ---: |
| `==` | 10 | **0** |
| `hash:into=` | 10 | 10 |
| `encode:to=` | 6 | 6 |
| `hashValue` | 10 | 10 |
| `description` | 8 | 8 |
| `debugDescription` | 1 | 1 |
| `init(from: any Swift.Decoder)` | 6 | **0** |

10 + 6 = the 16 rows. The total came to 35, which is a plausible-looking
number, which is why it survived. An earlier revision of this spec blamed
bare-versus-source spelling instead; that diagnosis was wrong, and the
correction is recorded here rather than quietly dropped because a reader who
acts on it would learn to check name spellings and still write `\b` after an
operator.

Bare-versus-source spelling is nonetheless a live hazard for the predicate
this test actually uses, which matches `swiftinterface.Decl.Name` rather than
an identity: the parser records `hash`, not `hash(into:)`. Both hazards have
the same signature -- one entry of a multi-entry exclusion goes dead while the
others keep matching -- and that signature is what the guard below is built
for.

The corrected numbers are 82 of 169.

## What the gate holds

`TestURLFamilyCensus` fatals on an empty population, fatals if every
counterfactual row binds (which would mean the lift is not reaching the
downstream gates), pins acceptance by identity rather than by count, and pins
each extension-shape row to the downstream reason it carries.

The boilerplate guard is **per entry, not aggregate**. Every entry of the
exclusion must match at least one row, and the failure names the dead entry.
An aggregate "did the exclusion match anything" check is worthless against the
bug above: that bug left the exclusion matching 35 rows, so a `Boilerplate ==
0` test would have sailed straight past it. Each entry's own count is also
pinned in `boilerplate_by_entry`, so a partial miss is caught twice -- once by
the guard, which says which entry died, and once by the pin, which says by how
much.

Calibrated by planting, one at a time: a count drift, an accepted-identity
swap, an extension-shape reason change, a predicate that selects nothing, and
-- the bug this section is about -- each of the two entries that actually went
dead, killed individually while the other six kept matching. All are red, and
the last two name the dead entry:

```text
boilerplate exclusion entry "==" matched no row; it is spelled wrong or its
rows are gone, and the real-API denominator is inflated by however many it
should have matched
boilerplate exclusion is not intact; 6 of 7 entries matched
```

No generator behaviour changed, so the accepted count did not move and the
pins an acceptance change would disturb were not touched.
