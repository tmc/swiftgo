# swiftgo × SwiftUI: the next deep work

> **Historical work spec.** This file records the SwiftUI experiment sequence.
> Use [`docs/specs/generic-interop-roadmap-2026-08-14.md`](specs/generic-interop-roadmap-2026-08-14.md) for current product
> status and remaining release gates.

Work spec. Written 2026-08-07 after E0–E6; §0 refreshed 2026-08-09 at `19441f6`
after T13–T25. Read `docs/NEXT.md` first for project doctrine,
`docs/swiftui-feasibility.md` for the experiment frame, and
`docs/ffi-memory-debugging.md` before instrumenting anything.

§0 is the state recorded by the 2026-08-09 refresh. The T1–T9 task sections
below are the original 08-07 spec, annotated where work at that time superseded
them. Neither section overrides the current roadmap linked above.

This document is ordered. T1 is worth more than T2–T6 combined; do not start
T3 before T1 has an answer, because a negative T1 changes what T3 is for.

---

## 0. State, stated honestly

Updated 2026-08-09 at `a037382`, after T13–T33 and the graph-assault arc.

### What ships

**20 operations in `swiftui.Supported`**, each with an operation-specific
oracle and a mutation that goes RED at its own assertion: `Text`, `VStack`,
`Button`, `ForEach`, `Binding`, `BoolBinding`, four `Host` operations (host,
replace, snapshot, show), ten semantic `View`
transforms (`Opacity`, `Offset`, `Bold`, `Italic`, `Scale`, `Rotate`, `Frame`,
`Padding`, `Shadow`, `Foreground`).

Unsupported operations are **absent, not stubbed**. The inventory is generated
from `internal/swiftuiprobe/testdata/v2/operations.json`; `go generate ./swiftui`
must produce no diff.

### What the gate arc settled

| result | evidence |
|---|---|
| root and nested *static* identity across replacement | T14, T18 |
| `Binding<Int>` through the exported `init(get:set:)` | T22 |
| `Binding<Bool>` through the same indirect carrier | T30 |
| `ForEach<Range<Int>, Int, AnyView>`, growth and shrink identity | T23 |
| two Buttons in one folded tree, routed independently | T21 |
| callback routing and root-replacement retirement | T17 |
| visible window, in-process `NSEvent` delivery | T13, T16 |
| ten modifiers with semantic bridge controls | T19 |
| consumer builds carry no artifact of ours | T20 |
| Go mutation rerenders a persistent host without replacement, with compiled observation artifacts | T31 |

`Binding`, `BoolBinding`, `ForEach`, `Button`, and the four Host operations
from this table reached the public API. T31 is **probe-level**: it removes the
reactivity ABI unknown, but its model descriptor, `Observable` conformance,
and key path are compiled fixture artifacts. A compiled observable box would
be a v2-doctrine exception, not an ABI unknown.

**T8's `ForEach` refusal was too broad and is now narrowed, not deleted.** The
`Range<Int>` initializer is exported and its content closure takes an ordinary
24-byte context — no compiler-generated reabstraction needed. The generic
collection-with-`id` initializer is exported too; its `KeyPath` construction
and indirect generic content closure remain unmeasured. A former T23
door-stays-shut check used a non-existent, unrelated `Button<Text>` mangled
name and passed vacuously; the checked-in witness now asserts that the actual
initializer resolves. Do not restate T8 as a flat refusal; restate it as the
shape it actually covers.

### Refusals that still hold

- **Go-defined type-level artifacts.** T31 proves direct registrar mutation
  once a compiled observable model supplies metadata, conformance, and key
  path. T32 refuses the AttributeGraph C route on arm64; T33 refuses the
  tested heap-record registration route. A Go-defined `@State`/`View` type is
  therefore a doctrine boundary, not an unmeasured graph ABI.
- **WindowServer-routed input.** `CGEventPostToPid` returns without dispatch;
  T16 names the process event-tap boundary. In-process `NSEvent` is not input.
- **A cgo-free call path** (T25). The probe ran against a written-in-advance
  kill criterion and died at runtime return-PC accounting during the Go
  assembly trampoline. The loader control passed first, so this is a call-path
  result, not a loader result. It does not prove every cgo-free design fails.
- **Reordering and user-keyed identity.** Unmeasured. Growth and shrink is not
  reorder.
- **Lower macOS / Swift-runtime range** (T24). Two SDKs, one 26.6.1 runtime.
  Source availability is a conservative upper bound, never a measured minimum.

### The instrument lesson

Across both arcs, seven instrument defects were found. **Exactly one presented
as a failing test.** The rest were green suites that could not have gone red:
main-thread `Fatal` killing the event pump and reading as a timeout; T16
lacking a positive control; T17 checking cross-talk in one direction only; the
availability typecheck measuring `Text.bold()` instead of the shipped `View`
extension; the source fixture not proving that defaulted `scaleEffect` and
`frame` arguments reach the recorded symbols; the consumer mutation asserting a
stage label it had set itself; and a `Binding` round trip that stayed green
with Swift removed from the path entirely.

The consequence is a standing rule: for every checked-in mutation, the question
is not whether it passes but **whether it can fail for the reason it names.**
The instrument-audit table in
`docs/specs/swiftui-v2-final-audit-2026-08-09.md` is the durable record.

### Reachability is not API

**214 of 299 bridge wrappers (71.6%) are structurally reachable.**
That is 96 flat wrappers whose symbols were verified against
`SwiftUICore.tbd` with zero mismatches, plus 39 nested wrappers that are
*static* multi-child composition and are unlocked by T1's `TupleView` result
(the arity-two primitive plus folding), plus 56 conditional wrappers unlocked
by T7, and 23 dynamic wrappers unlocked by T9.

This is not an API promise. It is the reachability frontier, and every row
still needs a measured operation-specific ABI and semantic oracle before it
appears in a public package. Any count-sensitive render test must first prove
that the bridge distinguishes each count on a canvas sized for that test;
32x32 remains reserved for the existing one-Text modifier signatures.

T7's payload control matters for how the 56 are generated. At the erased
instantiation `_ConditionalContent<AnyView, AnyView>`, the discriminator byte
is inert: the same payload renders identically at 562 bytes under tag 0 and
tag 1. Both cases hold the same storage, so nothing observable distinguishes
them. Generated code therefore does not need to build a `_ConditionalContent`
at all — it evaluates the condition on the Go side and passes the selected
`AnyView`. T7 proves erased payload selection, *not* general `buildEither`
semantics, and the 56 are reachable for that weaker but simpler reason.

A previous revision also claimed 214 (~71%), but it got there incorrectly by
crediting every nested wrapper to a wide `TupleView`. The present 214 has a
different basis: a one-pair `TupleView<(AnyView, AnyView)>` plus T9 folding
covers static and dynamic child counts, while T7 covers erased conditional
selection. Measured over the live bridge, the nested wrappers divide three
ways:

| nested wrapper needs | count | mechanism | status |
|---|---:|---|---|
| static multi-child | 39 | arity-two `TupleView` fold | proved (T1, T9) |
| `if` / `else` / `switch` | 56 | erased `_ConditionalContent<AnyView,AnyView>` | proved; discriminator inert (T7) |
| `ForEach` / `.map` / `for` | 23 | arity-two `TupleView` fold | proved (T9) |

T1, T7, and T9 move the reachable figure from 32% to 71.6%. T9 shows that
producing a dynamic number of children does not require `ForEach` at all;
T23 later showed that the `Range<Int>` `ForEach` is directly constructible as
well, so these 23 now have two independent mechanisms.

37 flat wrappers name APIs Apple does not export — permanent refusals. 50 are
bridge plumbing with no SwiftUI call at all.

Reproduce the bucketing. Census the *committed* bridge — a dirty checkout
carries the probes' own oracle `@_cdecl` wrappers and inflates both the
denominator and the conditional bucket. The recipe is in
`internal/swiftuiprobe/testdata/census/README.md`; pointing the script at the
working tree directly is what produced the earlier 302/58 figures.

**Do not re-litigate.** These cost time and are settled:

- `@_cdecl` is not an escape from the no-shim rule.
- `clobberfree` cannot observe Swift objects (`runtime/mgcsweep.go:970`; Go
  spans only). Use `MallocScribble` / Guard Malloc.
- `GODEBUG=cgocheck=2` no longer exists; it is `GOEXPERIMENT=cgocheck2`.
- `-asan`/`-msan` are Linux-only. On darwin/arm64 `-race` is the only sanitizer.
- The four `ABISmoke` modifiers are correctly labelled. Do not promote them to
  semantic results without a non-pixel oracle.
- `WitnessTableFirstRequirementOffset` must NOT be added when working from `TL`.

**Standing doctrine.** Every task below lands only with a mutation that goes
RED. Verify the mutation is on disk before believing a survivor. Never
`git checkout --` to revert — copy to `~/tmp/claude-tmp/` and restore. Scratch
files go in `~/tmp/claude-tmp/`, never `/tmp`. Never `git add internal/nlmaudit`.

---

## T1 — Multi-child result builders (`TupleView`) — DONE

**Landed 2026-08-07; arity oracle revalidated 2026-08-08.**
`TupleView<(AnyView, AnyView)>` resolves, builds and renders; the
swap-children mutation goes RED and verifies its own failure message. Wider
arities 3 and 10 also pass under the 256x256 arity oracle, but T9 supersedes
them for coverage: one arity-two primitive folds to arbitrary child counts.

It unlocked **39** static multi-child wrappers, not every nested wrapper —
see §0. T7 and T8 then determine the remaining conditional and dynamic cases.

The original task text follows, kept because its method is the template for
T7 and T8.

E5 proved a single-child `VStack<AnyView>`. That did not exercise
`@ViewBuilder` at all: with one child `buildBlock` is the identity function,
and Go supplied its output. Multi-child is a different type problem.

```text
1 child   → VStack<AnyView>                        proven
2 children → VStack<TupleView<(AnyView, AnyView)>>  unproven
```

### T1 question, precisely

Can Go construct `TupleView<(AnyView, AnyView)>` — obtain its metadata, build
an instance, obtain its `View` witness — and pass it as the content of a
`VStack`, matching the bridge's two-child render byte for byte?

It is plausible because Go erases every child to `AnyView`, so the tuple is
homogeneous and its mangled name should be expressible. Plausible is where E3
sat before it took four rounds.

### T1 steps

1. **Name the type.** Resolve metadata for `TupleView<(AnyView, AnyView)>` via
   `TypeByMangledName`. Getting the tuple mangling right is most of the work;
   confirm the mangled string against `swiftc` output for a compiled
   two-child `VStack`, not against a mangler's opinion.
2. **Confirm the conformance.** `TupleView<(AnyView, AnyView)>: View`.
3. **Build the value.** Find and call `TupleView.init(_ value: T)`, or
   construct the tuple in a value buffer and initialise directly — measure
   which, do not assume. Record the tuple's layout (size/stride/alignment)
   from the metadata rather than computing it.
4. **Pass it as content.** `VStack<TupleView<(AnyView,AnyView)>>.init` with a
   Go closure returning the tuple view.
5. **Oracle.** Byte-compare against `SUIVStack` with two children. Required
   controls, all three: differs from a one-child `VStack`, differs from plain
   `Text`, differs from the 178-byte blank canvas.
6. **Mutation.** Swap the two children's order and require RED. This is the
   discriminating mutation — a crash-based one (zero `AnyView`) proves only
   that the pointer is dereferenced, not that composition is correct.

### Kill criteria — state these before starting

- If `TupleView<(AnyView, AnyView)>` metadata cannot be resolved by mangled
  name **and** cannot be built via `swift_getGenericMetadata`, T1 fails.
- If it resolves but no callable initializer exists and direct buffer
  construction does not round-trip, T1 fails.

A clean failure here is a **good outcome**. Report a negative with the same
energy as a positive. Do not iterate past three genuine attempts without
reporting.

### Extension, only if the two-child case lands

Arity 3 and 10. `@ViewBuilder` has distinct `buildBlock` overloads per arity
and SwiftUI historically caps at 10. Find the cap by measurement and record
it — it is a real constraint on any generator.

---

## T2 — Close the E6 ownership claim

The completion summary claims E6 included "a failing no-retain negative
control." **It does not exist.** `e6_lifetime_darwin_test.go` contains exactly
two functions, no environment mutation, no subprocess RED. Both tests destroy
the Go handle, render, and assert only that nothing crashed — which freed
memory does correctly far too often to be evidence.

This is the smallest task here and it closes a false claim. Do it first if T1
stalls.

1. Add an env-gated no-retain path to the bridge box helper, and a
   `TestE6...Mutation` that re-execs and requires nonzero exit — the pattern
   already used four times in `e5_closure_darwin_test.go`.
2. Assert the child failed for the **right reason**, not merely nonzero exit.
   Check its output for the expected message. A subprocess that dies from a
   build error currently passes that harness.
3. Re-run under the correct instrument per `docs/ffi-memory-debugging.md`:
   `MallocScribble=1 MallocNanoZone=0`, then once under Guard Malloc
   (`DYLD_INSERT_LIBRARIES=/usr/lib/libgmalloc.dylib`) for a single test.
4. Correct the spec text that claims the control exists.

---

## T3 — Escaping event callbacks (`Button(action:)`) — ANSWERED by T10/T17/T21

**Answered, without synthesizing a reabstraction thunk.** Go builds the closure
context and `Button.init(action:label:)` invokes it; T17 proves two actions
route to distinct destinations and that a replaced root retires the old one,
T21 proves it for two Buttons in one folded tree. The destinations are C
thunks, which is why the kill criterion below was never reached: the thick
closure did not have to be reabstracted, only correctly laid out. There is
still **no public Go event API** — Go callback entry and an App-scoped registry
are separate work. Read `docs/specs/swiftui-t17-callback-routing-2026-08-08.md`
and `swiftui-t21-two-buttons-2026-08-09.md`.

The original task, preserved for its measurement plan:

Only start after T1 reports. Governs interactivity and the 11
`SUISet*Callback` wrappers.

E5's escaping proof used a fixture that **owned the reabstraction**: Go passed
a `@convention(c)` pointer and Swift built the thick closure. SwiftUI provides
no such fixture. `Button(action:)` takes an already-formed
`@escaping () -> Void`, so Go must construct the context object and the
reabstraction thunk itself.

1. Measure what a Swift thick closure value actually is: two words (function
   pointer + context), the context being a heap box with a metadata header.
   Read the layout from compiler output; do not infer it.
2. Determine how the box is released — which entry point, and when.
3. Build one from Go, hand it to `Button.init(action:label:)`, and invoke it
   through a render/tap path.
4. Mutation: wrong context pointer must produce a wrong observable effect, not
   a crash.

**Kill criterion:** if the reabstraction thunk cannot be synthesized without
compiling Swift, T3 fails and the callback wrappers stay. Say so plainly —
that is a legitimate boundary of the no-shim rule, not a defeat.

---

## T4 — `@State` and invalidation

**Untouched by every probe to date, and the largest product risk.** Every
experiment so far builds a view once and renders it once. A SwiftUI app that
cannot invalidate is a static image.

This is a research task, not a binding task. Before writing code, answer:

- What does `@State` lower to in a resilient build, and is any of it exported?
- Who owns the storage, and when is it allocated relative to `body`?
- What does a Go-side mutation have to do to make SwiftUI re-render?

Produce `docs/specs/state-invalidation-<date>.md` with a VERDICT and a "still
unmeasured" section. **Do not write probe code until that document exists.**
It is entirely possible the answer is that `@State` is not reachable without a
shim; that would be the single most important finding in this project and must
not be buried.

---

## T5 — Adopt foreign-heap instrumentation

Mechanical, do alongside anything else. See `docs/ffi-memory-debugging.md`.

- Default probe runs: `GOGC=1 GODEBUG=checkfinalizers=1,gccheckmark=1`
  combined with `MallocScribble=1 MallocNanoZone=0`.
- Add one `-race` run over the callback paths. **This is the highest-value
  untried instrument in the project** — Go functions are invoked from Swift
  and nothing has checked them for races.
- Record in the specs which instrument was used for which claim. A lifetime
  claim validated only under `clobberfree` is not validated.

---

## T6 — Turn the 96 into generated bindings

Only after T1 reports, and only if T1 is positive. Until then this builds a
generator for a moving target.

The census CSV is the input the generator has been missing:
`~/tmp/claude-tmp/swiftui-e4-census/swiftuicore-exports.csv`. Wire the 96
exported rows into `swiftgen` as a real declaration source, keeping the
existing rule that a mangled symbol is a candidate until it resolves against
the image. Extend `TestDifferentialCatchesAWrongBinding` with a SwiftUI-shaped
mutation; a tier whose harness cannot detect a wrong binding has not landed.

---

## T7 — Conditional content (`_ConditionalContent<A,B>`) — DONE

**PASS for the erased payload form.** See
`docs/specs/swiftui-t7-2026-08-07.md`. Its discriminator is inert when both
generic arguments are `AnyView`; Go selects the erased payload. This unlocks
56 nested wrappers and raises structural reachability to 191/299 (63.9%).

Any wrapper containing `if`, `else` or `switch` inside a `@ViewBuilder` block
lowers to `_ConditionalContent<TrueBody, FalseBody>` — `buildEither(first:)`
and `buildEither(second:)`. It is a distinct generic type from `TupleView` and
nothing about T1's result carries over except the method.

### T7 question, precisely

Can Go resolve `_ConditionalContent<AnyView, AnyView>` metadata, build an
instance holding either branch, obtain its `View` witness, and render it as a
`VStack` child matching the bridge byte for byte — for **both** branches?

Because Go erases both branches to `AnyView`, the type should be
`_ConditionalContent<AnyView, AnyView>` in every case, which is one metadata
lookup rather than a family. That is the reason to expect this to work.

### T7 steps

1. Resolve `_ConditionalContent<AnyView, AnyView>` metadata. Confirm the
   mangled string against `swiftc` output for a compiled `if/else` view, not
   against a mangler's opinion. Note the leading underscore — check whether it
   is `SwiftUI` or `SwiftUICore` and whether the symbol is exported at all.
2. Confirm the `View` conformance.
3. Find the constructor. `buildEither(first:)`/`buildEither(second:)` are
   `@ViewBuilder` static methods and may be `@inlinable` with no exported
   symbol — **check before assuming a call is available.** If they are not
   exported, try constructing the value directly in a buffer: the type is
   effectively a tagged union of two `AnyView`s, but **measure the layout from
   the metadata, do not compute it.**
4. Render both branches as a `VStack` child.
5. **Oracle, and this is the part that must not be skimped.** The two branches
   must render *differently* — use `Text("first")` and `Text("second")`, never
   two views that look alike. Required assertions: true-branch matches the
   bridge's true branch; false-branch matches the bridge's false branch;
   **true-branch differs from false-branch**; neither is the 178-byte blank.
6. **Mutation.** Select the wrong branch and require RED, with a failure-message
   check like T1's. A crash-based mutation is not acceptable here — picking the
   wrong branch of a union will usually not crash, which is precisely the
   `spec.md` §3.2 hazard.

### Kill criteria

- If `_ConditionalContent` metadata cannot be resolved **and** cannot be built
  via `swift_getGenericMetadata`, T7 fails.
- If it resolves but no constructor is exported **and** direct buffer
  construction does not round-trip both branches, T7 fails.

A clean failure caps reachability at ~45% and is a good outcome. Report it.

---

## T8 — Dynamic children (`ForEach`) — REFUSED, later NARROWED by T23

**Superseded in part.** T8's refusal was correct about the initializer it
examined and too broad about `ForEach` as a whole. T23 (2026-08-09) proved the
`Range<Int>` initializer is exported and its content closure takes an ordinary
24-byte context — no compiler-generated reabstraction — and graduated
`swiftui.App.ForEach`. The generic collection-with-`id` initializer is also
exported, but constructing its `KeyPath` and indirect content closure remains
open. An earlier T23 negative witness was vacuous because it checked an
unrelated, non-existent `Button<Text>` symbol; the corrected test asserts the
actual initializer resolves. Read
`docs/specs/swiftui-t23-foreach-2026-08-09.md` before citing this section.

The original refusal, preserved because its reasoning is still correct for the
shape it covers:

**REFUSED under the no-shim rule.** See
`docs/specs/swiftui-t8-2026-08-07.md`. The representative initializer is not
exported and requires a compiler-generated generic reabstraction closure, the
same boundary T3 established. The 23 dynamic nested wrappers remain in the
bridge.

`ForEach` is where `TupleView` structurally cannot reach: the child count is
not known at compile time, so there is no fixed-arity tuple to build.
`ForEach<Data, ID, Content>` carries three generic parameters, and `Data` must
satisfy `RandomAccessCollection` while `ID` requires `Hashable`.

### The question

Can Go supply a collection Swift will iterate — most plausibly
`Array<AnyView>` or a range — together with the conformances `ForEach`
requires, and produce a rendered list matching the bridge?

`swiftarray` already builds Swift `Array`s that Swift itself validates, so the
collection half has groundwork. The conformance half does not.

### T8 steps

1. Determine `ForEach`'s exported initializers and which ones avoid a
   `@ViewBuilder` content closure over a generic element.
2. Establish whether the required `RandomAccessCollection` and `Hashable`
   conformances for the chosen `Data`/`ID` are retrievable via
   `swift_conformsToProtocol2`, or whether they are conditional (and therefore
   have no `WP` symbol — see `docs/NEXT.md` §5).
3. Build a two-element and a five-element list; render; compare against the
   bridge.
4. **Oracle:** the two lengths must render differently, and each must match
   its bridge counterpart. Element *order* must be checked — a reversed list is
   the discriminating mutation.

### Kill criterion

If the content closure requires a generic reabstraction Go cannot synthesize —
the same wall T3 hit — T8 fails for the same documented reason. Say so and
stop; two tasks failing on one cause is a finding, not two failures.

---

## Reporting protocol

Send a message when a task **reports**, not when it starts, and not to say it
is still running. A status line is not worth an interruption; a measured
number is.

For each task report: the number or the verdict, the command that produces it,
and the mutation that goes RED. If a claim is not backed by a committed
mutation, say so in the same sentence — the E6 overstatement is what this
clause exists to prevent.

Negative results are first-class. "T1 fails, here is the evidence" ends more
uncertainty than three more passing modifiers.
