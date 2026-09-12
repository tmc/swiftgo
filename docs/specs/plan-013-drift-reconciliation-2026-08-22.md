# Plan 013 drift reconciliation, 2026-08-22

Plan 013 was written at `70bc4df`. This check was run at `c040e7e` before
Step 1. The bounded drift was 258 changed lines in `swiftgen/swiftgen.go` and
11 changed `swiftmangle` test files. Every cited offset was therefore treated
as stale and re-derived from its anchor text.

## Current-state excerpts

| Plan fact | Old citation | Live citation | Verdict |
| --- | --- | --- | --- |
| `encodeNominal` constructs an `stype` directly and starts with `newSymbol(nil)` | `swiftmangle.go:110-124` | `swiftmangle/swiftmangle.go:110-124` | Content matches; unchanged offset |
| Metadata accessor and metadata symbol take only module, type name, and kind | `swiftmangle.go:128,137` | `swiftmangle/swiftmangle.go:128,137` | Content matches; unchanged offsets |
| `Property` has no `TypeKinds`, and property mangling starts with `newSymbol(nil)` | `accessor.go:45-46,137` | `swiftmangle/accessor.go:37-55,137` | Content matches; type offset moved |
| `Init.TypeKinds` documents enclosing and parameter nominal kinds | `function.go:556-558` | `swiftmangle/function.go:550-560` | Content matches; moved |
| `newSymbol` consumes fully-qualified type spellings | `symbol.go:69-79` | `swiftmangle/symbol.go:69-79` | Content matches; unchanged offset |
| `nominalType` splits `Outer.Inner` | `symbol.go:503` | `swiftmangle/symbol.go:503` | Content matches; unchanged offset |
| `Generator.nominalKind` resolves nested nominal names | `swiftgen/swiftgen.go@bd238639010b:2110-2130` | `swiftgen/swiftgen.go@bd238639010b:2102-2122` | Content matches; moved |
| Receiver metadata and initializer manglers receive no kind map | `swiftgen/swiftgen.go@bd238639010b:2523,2533` | `swiftgen/swiftgen.go@bd238639010b:2515,2525` | Content matches; moved |
| Selected class initializer mangler receives no kind map | `swiftgen/swiftgen.go@bd238639010b:2876` | `swiftgen/swiftgen.go@bd238639010b:2868` | Content matches; moved |
| Property getter and setter manglers receive no kind map | `swiftgen/swiftgen.go@bd238639010b:2984,2996` | `swiftgen/swiftgen.go@bd238639010b:2976,2988` | Content matches; moved |
| Stored properties derive getter and setter from the same empty-accessor predicate | `swiftgen/swiftgen.go@bd238639010b:2972` | `swiftgen/swiftgen.go@bd238639010b:2964` | Exact expression matches; moved |
| Setter symbol resolution refuses the property before `HasSetter` is emitted | `swiftgen/swiftgen.go@bd238639010b:3003` | `swiftgen/swiftgen.go@bd238639010b:2995` | Exact guard matches; moved |

The selected-class receiver path also has a metadata-accessor call at
`swiftgen/swiftgen.go@bd238639010b:2864`. It was re-derived while checking the adjacent
initializer. It takes no kind map today. This is an existing live call site,
not a content change to one of the plan's quoted excerpts; Step 3 must account
for it rather than relying on the plan's old count of call sites.

## Step 0 control

`TestLifetimeSuitesAreEmittedForTheFixture` and
`TestFixtureSelectionIsTheExpectedOne` remain at
`swiftgen/emit_lifetime_darwin_test.go:60` and `:117`. The former pins suite
presence and the computed expectation `want 165`; the latter pins
`AccComputed.V` as computed and `AccCoro.Storage` as stored. The detector
described by Step 0 is present with the same discriminators.

## Decision

No Current-state excerpt differs in content. The plan's hard drift STOP does
not fire, so Step 1 may proceed under the owner's conditional authorization.
All implementation work must use the live citations above. The additional
selected-class metadata call is included in the kind-map plumbing because
leaving an adjacent live path without the same required input would create a
path-dependent mangler contract.

## Errata — 2026-09-11, swiftgen.go split

[CORRECTED] Citations above name line positions in `swiftgen/swiftgen.go`
that the 2026-09-11 split of that file moved into other files of the same
package. See `docs/specs/swiftgen-split-errata-2026-09-11.md` for the complete mapping
and the status of each cited line range. The original record is preserved
above.
