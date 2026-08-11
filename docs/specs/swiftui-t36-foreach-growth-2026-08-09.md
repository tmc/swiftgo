# T36 — keyed ForEach growth through Host.Replace

## Verdict

**PROVED for `App.ForEach`'s keyed `Int` range shape.**

The public `App.ForEach` now constructs
`ForEach<[Int], Int, AnyView>` with `id: \\.self`. It preserves the existing
Go closure table and `AnyView` child construction, while changing the SwiftUI
data source from a constant range to an array of distinct `Int` values.

The hand-built `\\.self` pattern and its resolved KeyPath are cached once per
`App`, rather than allocated for every immediate-mode rebuild. The KeyPath is
released when `Run` tears down the App. The 64-byte pattern has image-like
lifetime because `swift_getKeyPath` can retain it in its process cache, matching
the permanent storage a compiled Swift key-path pattern would have.

`TestForEachFullCompositionOracle` constructs the counter-shaped tree: four
ordinary children followed by `App.ForEach`, inside `VStack`, `AnyView`, and a
persistent `Host`. It replaces a one-child root with a two-child root and uses
the accessibility tree to require both `foreach-child-0` and
`foreach-child-1`. The static `Host.Replace` growth control runs first.

`TestForEachFullCompositionMutation` changes the second child to
`wrong-child`. The child process fails with its own
`swiftgo v2 ForEach full-composition wrong-child mutation active` marker.

`TestForEachShrinkOracle` replaces two keyed children with one, then one with
zero. A static two-to-one replacement runs first as the accessibility-control
for absence. The oracle requires the retained child to remain, each removed
child to disappear, and the process to return normally. Its wrong-count
mutation leaves child one present and fails with its own
`swiftgo v2 ForEach shrink mutation active` marker. The old abort is therefore
scoped to the unused constant-range initializer, not the public keyed shape.

## The original failure

The first implementation used SwiftUI's `ForEach(0..<n)` range initializer.
A fresh two-child tree rendered both children, but replacement from one child
to two retained only the first. Replacing static children grew correctly. A
two-to-one range replacement later aborted on a subsequent run-loop/accessibility
update; that abort is recorded as an unsafe boundary observation, not as an
oracle or a mutation.

The range initializer is a constant-content SwiftUI view. It is not the
dynamic keyed collection form required for replacement growth. The failure was
therefore its documented semantic boundary, not evidence that type erasure
discarded the second child.

## Measured, not needed, carrier work

Before the range semantics were identified, the probe built and replaced a
concrete `TupleView<(AnyView, ForEach<[Int], Int, AnyView>)>` inside both a
concrete `VStack` and a generic `NSHostingView<Root>`. Those paths constructed
and rendered, but they did not change the old range result. They remain
probe-only measurements: they establish that neither the inner container nor
the host erasure was the cause, and they do not redesign the public Host API.

The same work measured a Go reentry copy carrier. The `VStack` initializer
closure captures its `x8` destination in a C trampoline, reenters Go, and uses
the already-measured `Type.Copy` path. The canary observes exactly one callback
and a nontrivial PNG. It intentionally has no mutation: faithful changes alter
copy-versus-transfer ownership and caused a double destroy/crash rather than a
reportable alternative result. The observed ownership rule is that the copy
path destroys its source once; a transfer path must not. This sanctioned
stepping-stone deviation does not support the public claim; the T36
full-composition mutation does.

## Scope

This result proves current `Int` range growth under the public, erased root
topology. T29 separately covers the measured `\.self` reorder fixture. It does
not expose an input collection or key function: its keys are always the
distinct indexes `0..<count`. A caller cannot express a reorder, so changing
which content closure result occupies an index is a content replacement, not
keyed reordering. This deliberately designs duplicate and arbitrary keys out
of the public API. The counter demo's final human observation of multiple
visible rows and Reset is tracked by T35.
