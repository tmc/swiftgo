# T27 — Go-owned `@State` graph attachment

## Kill criterion

The target requires one persistent host whose rendered output changes after a
Go mutation, without replacing `rootView`. A changed image after root
replacement is not state invalidation; T13 already proves that different
mechanism.

## Verdict

**REFUSED for the current direct-view surface.** The installed SwiftUICore
interface exports `State<Int>.init(wrappedValue:)`, its wrapped-value
accessors, and `State._makeProperty`. That is not an attachment route by
itself. `_makeProperty` attaches a property only while SwiftUI evaluates a
compiled `View` type, through its `_DynamicPropertyBuffer`, `_GraphValue`, and
`_GraphInputs` arguments.

The direct surface constructs only erased `Text`, `Button`, `VStack`, and
`ForEach` values. None bears a `State` field, and no exported constructor turns
an already-built `State<Int>` or `Binding<Int>` into a view whose body reads
it. Calling `State.init` would therefore produce an unattached property
wrapper; calling `_makeProperty` would require synthesizing the compiler-owned
view field layout and graph-input values with no measured construction path.

The sibling bridge demonstrates the distinction rather than closing it:
`SUIStateCreateInt` and `SUITextFromState` work because they compile a
`BridgedIntText` type containing an `@Observable` class property. That compiled
type is a test witness, not a zero-own-artifact shipping path, and it cannot
consume `swiftui.Binding<Int>`.

## Routes tried

| route | result | wall |
| --- | --- | --- |
| exported `State` initializer and accessors | reachable | makes storage only; no direct view constructor consumes it |
| `State._makeProperty` | exported | requires compiler-owned field offset, `_DynamicPropertyBuffer`, `_GraphValue`, and `_GraphInputs` construction |
| sibling compiled state view | renders and invalidates | accepts the bridge's `BridgedIntState`, not a direct Go `Binding` or `State` |

## Scope

This refusal does not weaken the immediate-mode model: Go can retain its own
state, rebuild a direct tree, and call `Host.Replace`, which is separately
proved. It names the missing attachment mechanism so a future probe must
measure a compiled-view or graph-buffer construction path rather than treating
`State` symbol presence as evidence of reactivity.
