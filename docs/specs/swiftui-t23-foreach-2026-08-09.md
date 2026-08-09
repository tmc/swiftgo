# T23 — ForEach over Range<Int>

## Verdict

**PROVED and graduated as `swiftui.App.ForEach(int64, func(int64) *View)`.**
The public constructor builds `ForEach<Range<Int>, Int, AnyView>`, and its
result composes as a child of `App.VStack`.

T8's export refusal was too broad. The Range initializer
`$s7SwiftUI7ForEachVAASnySiGRszSiRs_AA4ViewR0_rlE_7contentACyADSiq0_GAD_q0_SictcfC`
is exported. Its closure takes the index directly in `x0`, the context in
`x20`, and writes an owned `AnyView` through `x8`. The older `[Int]`-with-id
initializer remains absent; T23 keeps a door-stays-shut symbol witness for
that distinct shape.

## Context and identity

ForEach uses an ordinary 24-byte Swift heap closure context with its sole
capture at offset `16`. Reusing Binding's 48-byte `@isolated(any)` context
with a capture at `32` made plain Text appear to work but left stateful leaves
unreliable. The checked-in compiled-Swift control distinguishes a host-render
limitation from direct construction.

The probe changes the range through `1 -> 2 -> 1` while preserving the
ForEach's position in the binary-fold topology. A stable count marker makes
the parent root update observable without changing that position. Child zero
keeps its `@State` serial; a fresh host differs, and replacing the child with a
different concrete identity leaf goes RED.

## Mutations

Swapping content-table entries goes RED at the content equality assertion.
The identity-break leaf goes RED at the state-continuity assertion. The public
API mutation supplies wrong content and goes RED with `direct and bridge
ForEach differ`.

## Scope

This establishes range-count growth and shrink identity. Reordering and
user-keyed identity remain unmeasured, and the `[Int]`-id initializer remains
unexported on the measured runtime.

## Reproduction

```sh
go test -count=1 -tags=swiftuioracle -run '^TestT23' -v ./internal/swiftuiprobe
go test -count=1 -tags=swiftuioracle -run '^TestForEach' -v ./swiftui
```
