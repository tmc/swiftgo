# SwiftUI first-blocker census — 2026-08-22

## Result

[PROVED] On this host and SDK, the SwiftUI framework interface contains 5,495
declarations. The generator accepts 343 and refuses 5,152. Every refused
declaration contributes exactly its one recorded first refusal. The 5,152 rows
map from 258 verbatim reason strings to 43 source-tied families with no
unclassified remainder:

```
343 accepted + 5,152 refused = 5,495 total
sum(43 first-blocker families) = 5,152
```

The ten largest families contain 4,258 rows, or 82.65% of all refusals. They
contain 3,235 mechanism-gap rows and 1,023 correctness-refusal rows. This is a
first-blocker census, not a sole-blocker counterfactual: none of those 3,235
rows is a predicted acceptance gain.

## Method and controls

`TestSwiftUIFirstBlockerCensus` parses the SDK's
`arm64e-apple-macos.swiftinterface`, classifies all declarations, and runs the
real `swiftgen.Generator`. It reads `Result.Refused`, whose `Reason` is the
first blocker by contract. The classifier maps dynamic names only when their
prefix and terminal mechanism match a live construction site; there is no
`other` family.

The controls are part of the test:

- the accounting assertion freezes 5,495 / 343 / 5,152;
- the SwiftUI image must resolve
  `$s7SwiftUI19HorizontalAlignmentV6centerACvgZ`;
- `$s999swiftgoB3FabricatedNegative` must not resolve;
- an invented refusal string must remain unclassified;
- all 43 frozen family counts must match and sum to 5,152; and
- `TestSwiftUIFirstBlockerCensusMoves` starts from a green null control, moves
  one row between two families, and requires only those two counts to change.

A family absent from this output is **UNMEASURED**, not zero. No absent family
is reported as a zero below.

## Ranked census

| Rank | First-blocker family | Rows | Share | Cumulative |
| ---: | --- | ---: | ---: | ---: |
| 1 | top-level kind is not a function | 1,449 | 28.13% | 28.13% |
| 2 | receiver property type lowering | 567 | 11.01% | 39.13% |
| 3 | extension target in foreign module | 468 | 9.08% | 48.21% |
| 4 | generic runtime witness table | 394 | 7.65% | 55.86% |
| 5 | emit-into-client linkage | 343 | 6.66% | 62.52% |
| 6 | actor isolation | 276 | 5.36% | 67.88% |
| 7 | generic receiver parent | 248 | 4.81% | 72.69% |
| 8 | receiver initializer selection | 195 | 3.78% | 76.48% |
| 9 | static member metatype | 187 | 3.63% | 80.10% |
| 10 | extension target missing or ambiguous | 131 | 2.54% | 82.65% |
| 11 | receiver method selection | 116 | 2.25% | 84.90% |
| 12 | frozen receiver | 94 | 1.82% | 86.72% |
| 13 | receiver property accessor selection | 81 | 1.57% | 88.30% |
| 14 | nested receiver value chain | 68 | 1.32% | 89.62% |
| 15 | static receiver property | 64 | 1.24% | 90.86% |
| 16 | macOS unavailable | 63 | 1.22% | 92.08% |
| 17 | receiver parent kind | 60 | 1.16% | 93.25% |
| 18 | inlinable symbol resolution | 54 | 1.05% | 94.29% |
| 19 | inout parameter storage | 50 | 0.97% | 95.26% |
| 20 | generic parameter metadata | 42 | 0.82% | 96.08% |
| 21 | extension with conformance | 41 | 0.80% | 96.88% |
| 22 | mutating self storage | 24 | 0.47% | 97.34% |
| 23 | protocol witness dispatch | 23 | 0.45% | 97.79% |
| 24 | extension with where clause | 21 | 0.41% | 98.19% |
| 25 | deinitializer | 14 | 0.27% | 98.47% |
| 26 | nested extension | 11 | 0.21% | 98.68% |
| 27 | unsupported scalar or vector type | 10 | 0.19% | 98.87% |
| 28 | extension receiver wrapper | 9 | 0.17% | 99.05% |
| 29 | subscript receiver | 9 | 0.17% | 99.22% |
| 30 | unmeasured standard type lowering | 8 | 0.16% | 99.38% |
| 31 | async call convention | 5 | 0.10% | 99.48% |
| 32 | throwing non-function | 5 | 0.10% | 99.57% |
| 33 | Swift callback | 3 | 0.06% | 99.63% |
| 34 | extension initializer mangling | 3 | 0.06% | 99.69% |
| 35 | non-final class metatype dispatch | 3 | 0.06% | 99.75% |
| 36 | receiver inheritance | 3 | 0.06% | 99.81% |
| 37 | throwing receiver | 3 | 0.06% | 99.86% |
| 38 | generic runtime layout constraint | 2 | 0.04% | 99.90% |
| 39 | generic runtime substitution map | 1 | 0.02% | 99.92% |
| 40 | parameter type lowering | 1 | 0.02% | 99.94% |
| 41 | receiver inout storage | 1 | 0.02% | 99.96% |
| 42 | result type lowering | 1 | 0.02% | 99.98% |
| 43 | unnamed declaration | 1 | 0.02% | 100.00% |

The machine-readable counts are in
`docs/specs/swiftui-first-blockers-2026-08-22.json`.

## Top-ten classification

"Mechanism gap" means SwiftGo could close the gap, but the current refusal must
remain until the missing caller, ownership, metadata, or routing mechanism is
measured. "Correctness refusal" means there is no callable ABI entry for this
generator to bind, so admission should not be widened.

| Family | Producing site | Classification | Reason |
| --- | --- | --- | --- |
| top-level kind is not a function | `swiftgen/swiftgen.go@ca8bcbda0ef7:1740-1742` | **mixed: 769 mechanism / 680 correctness** | The source gate is one sentence over seven declaration kinds. The 600 initializers, 164 properties, and 5 subscripts have callable ABI accessors or constructors but no route through `bind`. The 636 structs, 28 enums, 15 classes, and 1 deinitializer are declarations, not call sites. |
| receiver property type lowering | `swiftgen/swiftgen.go@ca8bcbda0ef7:1515-1521` | **mechanism gap** | The receiver path accepts only a single `Swift.Int` result. The ABI does not impose that restriction; owned value lowering does. |
| extension target in foreign module | `swiftinterface/swiftinterface.go:1483-1485`, `:2708-2715` | **mechanism gap** | The symbol needs the extended nominal's module and kind. The local resolver deliberately has neither for a foreign target. Imported provenance and image routing can supply them; guessing cannot. |
| generic runtime witness table | `swiftinterface/swiftinterface.go:2623-2626`, `swiftinterface/generic.go:495-504` | **mechanism gap** | These declarations need a substitution map and a concrete conformance witness table. No caller currently acquires one. |
| emit-into-client linkage | `swiftinterface/swiftinterface.go:2584-2587` | **correctness refusal** | `@_alwaysEmitIntoClient` and back-deployed bodies are public non-ABI code emitted into a client. The framework exports no ABI symbol for `dlsym` to call. |
| actor isolation | `swiftinterface/swiftinterface.go:2606-2611` | **mechanism gap** | A foreign-thread caller needs an executor hop. Bypassing the refusal would violate isolation; an executor-aware caller could close it. |
| generic receiver parent | `swiftgen/swiftgen.go@ca8bcbda0ef7:1563-1568` | **mechanism gap** | Receiver construction lacks generic metadata, substitutions, witnesses, and owned storage for the instantiated parent. |
| receiver initializer selection | `swiftgen/swiftgen.go@ca8bcbda0ef7:1572-1580` | **mechanism gap** | The receiver was otherwise eligible, but no exact initializer overload and storage plan was selected. |
| static member metatype | `swiftinterface/swiftinterface.go:2837-2854` | **mechanism gap** | The static-method caller convention remains unmeasured here. The reason's claim that metadata is passed must not be treated as proved merely because the classifier says it. |
| extension target missing or ambiguous | `swiftinterface/swiftinterface.go:1499-1502`, `:2708-2715` | **mechanism gap** | The local resolver found other than one eligible local nominal. The one string does not distinguish zero matches from multiple matches, so it is too coarse to justify admission without a provenance census. |

The largest pure mechanism family is property type lowering at 567 rows. The
largest family overall is not one lever: treating all 1,449 rows as accessor
work would overstate the callable population by 680. The two extension families
sum to 599 rows, but they are separate preconditions and must not be lifted by
one blanket exception.

## Commands and environment

```sh
go test -count=1 -timeout 90m ./swiftgen \
  -run '^TestSwiftUIFirstBlockerCensus(Moves)?$' -v
go test -count=1 -timeout 90m ./swiftgen
```

Measured on macOS 26.6.1 arm64 with SDK 26.5, Swift 6.3.3, and Go 1.25.0.
The generator minimum target was macOS 26.0. The measurement changed no
admission rule and generated no package output.

## Correction — 2026-08-22, top-ten classification

[CORRECTED] The original top-ten split classified all 187 static-member
metatype rows as a mechanism gap while saying in the same record that the
static-method caller convention is unmeasured. That is not enough evidence to
say the gap is closable. Those rows are **UNCLASSIFIED-PENDING-MEASUREMENT**.
The corrected, conserving split is:

```
3,048 mechanism + 1,023 correctness + 187 unclassified = 4,258 top-ten rows
```

The counts and rankings above are unchanged. The
`top_ten_classification` object in the sibling JSON artifact records the
original classification and is superseded by this correction; its census
counts remain valid.

[QUALIFIED] The 276 actor-isolation rows remain in the mechanism subtotal only
as a conditional capability: they become available yield if a future phase
licenses and proves an executor-hop mechanism. Executor hopping is outside the
current phase. Today the refusal remains mandatory for correctness and these
276 rows are not available admission yield.

## Correction — 2026-08-22, gates versus labels

[CORRECTED] The ranked census counts first-refusal **reason labels**. A label is
not necessarily the decision that prevented admission. Only a GATE below is a
candidate for a sole-blocker counterfactual at its producing site. A LABEL must
first be traced to and re-populated at its upstream decision site; its census
row count is not that site's population.

| Rank | Family | Kind | Producing site | Actual decision site when LABEL |
| ---: | --- | --- | --- | --- |
| 1 | top-level kind is not a function | **GATE** | `swiftgen/swiftgen.go@ca8bcbda0ef7:1749-1752` | — |
| 2 | receiver property type lowering | **LABEL** | `swiftgen/swiftgen.go@ca8bcbda0ef7:1521-1545` | `propertyBinding` accepts or rejects each accessor at `swiftgen/swiftgen.go@ca8bcbda0ef7:3091-3158`; `buildReceiverBinding` keeps only successful properties at `:2680-2685`; `Generate` asks for a label only after receiver acceptance failed at `:900-917`. |
| 3 | extension target in foreign module | **GATE** | provenance remains unresolved at `swiftinterface/swiftinterface.go:1483-1485`, and `Classify` refuses it at `:2708-2715` | — |
| 4 | generic runtime witness table | **GATE** | `swiftinterface/swiftinterface.go:2623-2626`; the requirement-kind reason is selected at `swiftinterface/generic.go:495-504` | — |
| 5 | emit-into-client linkage | **GATE** | `swiftinterface/swiftinterface.go:2584-2587` | — |
| 6 | actor isolation | **GATE** | `swiftinterface/swiftinterface.go:2608-2611` | — |
| 7 | generic receiver parent | **LABEL** | `swiftgen/swiftgen.go@ca8bcbda0ef7:1576-1577` | `receiverBindings` excludes a generic parent before creating its receiver group at `swiftgen/swiftgen.go@ca8bcbda0ef7:2375-2378`. |
| 8 | receiver initializer selection | **LABEL** | `swiftgen/swiftgen.go@ca8bcbda0ef7:1588-1589` | `buildReceiverBinding` requires one selected initializer and then lowers, mangles, and resolves it at `swiftgen/swiftgen.go@ca8bcbda0ef7:2643-2678`; `receiverDeclAccepted` credits only the selected signature at `:1619-1625`. |
| 9 | static member metatype | **GATE** | `swiftinterface/swiftinterface.go:2837-2854` | —; its convention remains UNCLASSIFIED-PENDING-MEASUREMENT. |
| 10 | extension target missing or ambiguous | **GATE** | the local resolver finds other than one candidate at `swiftinterface/swiftinterface.go:1499-1502`, and `Classify` refuses it at `:2708-2715` | — |

The receiver-property counterfactual confirms the distinction rather than
merely motivating it: lifting rank 2's 567-row label changes refusal names but
produces `0 gained / 0 lost / 0 changed`, because `propertyBinding` had already
made the admission decision. Its measured upstream decomposition is recorded
in `receiver-property-type-sole-2026-08-22.md`.

## Correction — 2026-08-22, protocol and generic provenance labels

[CORRECTED] This is a **labeling correction with zero acceptance effect**.
Accepted remains exactly 343, refused remains exactly 5,152, and the denominator
remains 5,495. A shrinking refusal family below is not binding progress.

The old 131-row `extension target missing or ambiguous` family combined three
different facts. Reading protocol declarations and normalizing generic nominal
base names reclassifies it as:

```
122  extension target is protocol
  8  extension target is generic
  1  extension target missing or ambiguous
131  total
```

For imported protocol targets, the previous reason said the owning module's
interface was not read. That was false when the interface had been supplied:
the parser had read it but `Nominals` deliberately emitted records only for
structs, classes, and enums. Protocol presence and visibility are now retained
as provenance, while admission remains closed because witness and conforming-
self dispatch are unmeasured. Generic local targets likewise now report their
declared genericity instead of presenting as absent.

The corrected ranking has 45 source-tied families and still conserves exactly:

| Rank | First-blocker family | Rows |
| ---: | --- | ---: |
| 1 | top-level kind is not a function | 1,449 |
| 2 | receiver property type lowering | 567 |
| 3 | extension target in foreign module | 468 |
| 4 | generic runtime witness table | 394 |
| 5 | emit-into-client linkage | 343 |
| 6 | actor isolation | 276 |
| 7 | generic receiver parent | 248 |
| 8 | receiver initializer selection | 195 |
| 9 | static member metatype | 187 |
| 10 | extension target is protocol | 122 |
| 11 | receiver method selection | 116 |
| 12 | frozen receiver | 94 |
| 13 | receiver property accessor selection | 81 |
| 14 | nested receiver value chain | 68 |
| 15 | static receiver property | 64 |
| 16 | macOS unavailable | 63 |
| 17 | receiver parent kind | 60 |
| 18 | inlinable symbol resolution | 54 |
| 19 | inout parameter storage | 50 |
| 20 | generic parameter metadata | 42 |
| 21 | extension with conformance | 41 |
| 22 | mutating self storage | 24 |
| 23 | protocol witness dispatch | 23 |
| 24 | extension with where clause | 21 |
| 25 | deinitializer | 14 |
| 26 | nested extension | 11 |
| 27 | unsupported scalar or vector type | 10 |
| 28 | extension receiver wrapper | 9 |
| 29 | subscript receiver | 9 |
| 30 | extension target is generic | 8 |
| 31 | unmeasured standard type lowering | 8 |
| 32 | async call convention | 5 |
| 33 | throwing non-function | 5 |
| 34 | Swift callback | 3 |
| 35 | extension initializer mangling | 3 |
| 36 | non-final class metatype dispatch | 3 |
| 37 | receiver inheritance | 3 |
| 38 | throwing receiver | 3 |
| 39 | generic runtime layout constraint | 2 |
| 40 | extension target missing or ambiguous | 1 |
| 41 | generic runtime substitution map | 1 |
| 42 | parameter type lowering | 1 |
| 43 | receiver inout storage | 1 |
| 44 | result type lowering | 1 |
| 45 | unnamed declaration | 1 |
|  | **Total refused** | **5,152** |

The original ranking and its 43-family vocabulary remain above as the dated
pre-correction result. The executable census freezes this corrected map; its
movement control still proves a reason can move without changing accounting.

## Errata — 2026-09-11, swiftgen.go split

[CORRECTED] Citations above name line positions in `swiftgen/swiftgen.go`
that the 2026-09-11 split of that file moved into other files of the same
package. See `docs/specs/swiftgen-split-errata-2026-09-11.md` for the complete mapping
and the status of each cited line range. The original record is preserved
above.
