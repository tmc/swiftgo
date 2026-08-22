# B3 framework sole-blocker measurement

Date: 2026-08-22. Host: Darwin arm64. SDK: the active `xcrun`
macOS SDK. Generator target: macOS 26.0.

## Verdict

**MEASURED AND DECLINED.** B3-shaped values are common in the SwiftUI
interface, but none of the B3 gates reached as a declaration's first blocker
admits a binding when lifted alone. No admission or lowering changed.

The M0 B3 count is not part of this measurement. M0 inventories exported Go
declarations in the sibling `tmc/swiftui` package; this measurement inventories
SwiftUI framework declarations accepted or refused by `swiftgen`. The two sets
have no identity join. The generator denominator is all 5,495 declarations in
the active SwiftUI interface.

## Baseline and family populations

The current unselected generator baseline is 343 accepted and 5,152 refused,
which reconciles exactly to 5,495 declarations. A family population contains a
callable declaration whose parameter or result has that outer B3 shape. A
declaration may belong to more than one family, so these rows are not summed.

| family | callable population | already accepted | direct-gate population | sole gain |
| --- | ---: | ---: | ---: | ---: |
| Optional | 514 | 0 | 0 | UNMEASURED (empty direct-gate population) |
| enum | 92 | 0 | 1 | 0 |
| String | 147 | 2 | 2 | 0 |
| Array | 114 | 0 | 10 | 0 |
| Dictionary | 1 | 0 | 0 | UNMEASURED (empty direct-gate population) |
| Set | 6 | 0 | 0 | UNMEASURED (empty direct-gate population) |
| variadic | 10 | 0 | 0 | UNMEASURED (empty direct-gate population) |

The distinction between `0` and `UNMEASURED` is deliberate. An empty
first-blocker population says that upstream gates prevent every declaration
from reaching the named B3 gate; it is not evidence that the capability has no
value after those gates move.

## Counterfactual conservation

Every non-empty counterfactual gained 0 accepted declarations, lost 0, and
changed 0 symbols among declarations accepted in both runs.

- Lifting the Array classifier gate moved ten declarations to named downstream
  blockers: two receiver ambiguities, two missing `DropInfo` receiver wrappers,
  one initializer ambiguity, one nested Dictionary whose `Any` value cannot be
  built, and four Array results whose enum element layout is unmeasured.
- Lifting the nested-String classifier gate moved two declarations to
  `initializer is ambiguous or unsupported`.
- Marking the one resilient enum as frozen moved it to its next real blocker:
  `_IdentifiedViewTree.proxy` carries a payload whose layout is unmeasured.

Thus the direct B3 gates conserve their target populations exactly and expose
a stack, not a binding. B3 machinery is not the binding constraint on current
SwiftUI framework acceptance.

## Controls and tooth

The framework run first resolves the known export
`$s7SwiftUI19HorizontalAlignmentV6centerACvgZ`, rejects a fabricated symbol,
and reconciles accepted plus refused to the parsed denominator.

`TestB3FrameworkSoleCounterfactualMoves` supplies three synthetic declarations
whose Array, String, and variadic classifier gates are deliberately closed.
The null control accepts none. Lifting each gate independently accepts exactly
that declaration and leaves the other two plus an unrelated unsupported-shape
negative refused. A counter hard-wired to zero cannot pass.

The tooth was observed RED before it passed. Its first Array selector also
matched the phrase `Array parameter` inside the variadic reason and failed:

```
TestB3FrameworkSoleCounterfactualMoves/Array_parameter:
    population = 2, want 1
```

The selector now excludes variadics explicitly. This is the same isolation
property the gate claims to measure, not an expectation edited to match the
output.

## Reproduction

This command names tests that exist and runs both the framework measurement and
its movement control:

```
go test -count=1 -timeout 90m ./swiftgen \
  -run '^TestB3FrameworkSoleCounterfactual($|Moves$)' -v
```

Observed: both tests and all six named subtests PASS; no test is skipped.

## Decision

No B3 admission change is licensed by framework yield. Optional, enum and
collection ownership remain capability work with their own semantic value,
but current accepted/refused coverage does not rank them ahead of the upstream
property, extension, receiver, initializer and generic gates exposed here.

`internal/swiftuiprobe` is owned by the concurrent T29 session and was not
modified or used by this measurement.
