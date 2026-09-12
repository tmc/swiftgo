# Receiver property type sole counterfactual — 2026-08-22

## Result

[PROVED] The SwiftUI first-blocker census contains 567 rows whose verbatim
reason is `unsupported property type`. Lifting only the `Swift.Int` restriction
at `swiftgen/swiftgen.go@1b9e062d00ae:1515-1521` admits none:

```
population 567
gained       0
lost         0
changed      0
```

This is a measured decline, not an admission prediction. No receiver property
type was widened.

## Why the zero is real

The restriction is not on the receiver-construction path. `Generate` first
calls `receiverBindings`; `buildReceiverBinding` tries `propertyBinding` and
keeps only properties it can fully lower, mangle, and resolve. Only after that
construction has failed does `receiverRefusalKind` select `unsupported property
type` as the public reason. The cited site is therefore post-hoc refusal
labeling, not an admission gate.

The counterfactual switch changes only that label selection. Its accepted-index
comparison covers all 343 baseline accepted declarations and finds no gained,
lost, or symbol-changed row. Every refusal outside the 567-row target retains
its exact reason.

## Downstream blockers

The declaration-derived and generated histograms agree exactly:

| Next blocker | Rows |
| --- | ---: |
| `property accessor is unresolved or unsupported` | 562 |
| `accessor-coroutine: coroutine accessor _modify; the yield-once convention is unmeasured` | 5 |
| **Total** | **567** |

The five coroutine rows are frozen by identity:

- `SwiftUI.DatePickerStyleConfiguration.selection.getter,setter,_modify`
- `SwiftUI.DisclosureGroupStyleConfiguration.isExpanded.getter,setter,_modify`
- `SwiftUI.FileDocumentConfiguration.document.getter,setter,_modify`
- `SwiftUI.ReferenceFileDocumentConfiguration.document.getter,setter,_modify`
- `SwiftUI.ToggleStyleConfiguration.isOn.getter,setter,_modify`

The 562-row fallback is still coarse. It says only that `propertyBinding`
returned false; it does not identify whether the missing input was a Go type
lowering, extension mangling, accessor shape, symbol mangling, or symbol
resolution. Treating 562 as one implementation lever would repeat the error
this counterfactual caught.

## Controls

`TestReceiverPropertyTypeSoleCounterfactualMoves` proves the switch is live:

- the null control reports a non-Int property as `unsupported property type`;
- the lifted arm moves it to the accessor-resolution reason;
- an Int property is unchanged between arms; and
- a non-Int `_modify` property moves to its specific coroutine refusal.

The framework run retains the SwiftUI positive export and fabricated-symbol
negative controls from `b3SwiftUIGenerator`. It asserts the 5,495 / 343 / 5,152
baseline, the 567-row population, complete target accounting, exact non-target
reason isolation, and accepted-symbol equality.

## Commands

```sh
go test -count=1 -timeout 90m ./swiftgen \
  -run '^TestReceiverPropertyTypeSoleCounterfactual(Moves)?$' -v
go test -count=1 -timeout 90m ./swiftgen
```

The input generator revision was `4000c64`. The peer-owned
`internal/swiftuiprobe` files were not touched.

## Errata — 2026-09-11, swiftgen.go split

[CORRECTED] Citations above name line positions in `swiftgen/swiftgen.go`
that the 2026-09-11 split of that file moved into other files of the same
package. See `docs/specs/swiftgen-split-errata-2026-09-11.md` for the complete mapping
and the status of each cited line range. The original record is preserved
above.
