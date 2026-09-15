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

The bare spelling matters. The census records `hash`, not `hash(into:)`, and
`encode`, not `encode(to:)`. An exclusion list written in the source spelling
silently matches neither and leaves 16 boilerplate rows in the denominator --
which is how this slice was first reported as 84 of 185. It is 82 of 169. The
test fatals when the exclusion matches zero rows, so that spelling error cannot
recur silently.

## What the gate holds

`TestURLFamilyCensus` fatals on an empty population, fatals if the boilerplate
exclusion matches nothing, fatals if every counterfactual row binds (which
would mean the lift is not reaching the downstream gates), pins acceptance by
identity rather than by count, and pins each extension-shape row to the
downstream reason it carries. Calibrated by planting each of a count drift, an
accepted-identity swap, an extension-shape reason change, and a predicate that
selects nothing; all four are red.

No generator behaviour changed, so the accepted count did not move and the
pins an acceptance change would disturb were not touched.
