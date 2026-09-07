# Core language feature tests

Language semantics and native implementation coverage are separate results.
A fixture that runs a language feature internally does not establish that Go
can express that feature across the Swift call boundary.

## Nested Optional values

`swiftruntime.TestNestedOptionalStates` constructs `Int??` and `Tracker??` with
`NewOptionalNone`, `NewOptionalSome` and `NewOptionalSomeTake`. A flat table covers
outer none, present inner none and present payload, under copy and take.
Swift observers read the pinned value storage through `UnsafePointer` and report
its state and scalar payload. This qualifies construction and value witnesses;
it does not qualify passing nested Optional values by value in registers.

The reference cases require no destruction before observation and exactly one
destruction after the final owner is released. Nil cases destroy no Tracker.
Taken source storage must be empty. Cleanup remains registered on failure paths,
while the releases that establish the lifetime assertions remain explicit.

```sh
go test ./swiftruntime -run '^TestNestedOptionalStates$' -count=1 -v
```

The test requires Darwin/arm64 and a Swift compiler. Fixture compilation uses the
repository's normal cache and strict failure/skip policy. A separate small Swift
fixture avoids changing the generated API admission corpus.

During development, a full-work null passed. A valid semantic negative changed
only the observation of inner none to outer none after the native call; it failed
ordinary assertions. Neither a crash nor a changed expected value earned credit.

Experimental collection against the core image identified in [core coverage](core-coverage.md)
used a matching custom-compiled fixture, an observation-only TestMain overlay,
zero-hit startup control and repeated fresh processes. It added 233 runtime/header
and 56 demangling code-region identities beyond the union of earlier String/Array
runs and a metadata baseline. It added no Swift-source regions. Those profiles
qualify that build only; the ordinary command above is a semantic replay and
collects no internal native coverage. The experimental overlay and raw profiles
are retained outside the repository.

## Associated types and iterator witnesses

`swiftruntime.TestIteratorAssociatedTypeAndNext` exercises `IndexingIterator`
with optional Int and tracked-reference elements, both empty and nonempty.
Go obtains each `IteratorProtocol` conformance, calls
`swift_getAssociatedTypeWitness`, verifies the returned Element metadata, and
calls the next witness with an indirect result and trailing metadata/table.
The Swift fixture initializes iterator storage and observes results; it does not
provide a next wrapper. The stock compiler's generic-call IR established the
calling convention before execution.

The expected sequence distinguishes an embedded nil from exhaustion and calls
next twice after exhaustion. Retained yielded references must remain readable
after iterator destruction, then trigger exactly two deinits when released.
These are representative handwritten runtime calls; generated associated-type
return admission remains unchanged.

```sh
go test ./swiftruntime -run '^TestIteratorAssociatedTypeAndNext$' -count=1 -v
```

The test exposed and now depends on the fix to `Runtime.Symbol`: images loaded
with `Runtime.Load` are local and must be searched by handle. The regression
`TestSymbolInLocalImage` checks that its symbol is absent from global lookup,
then resolves and executes it through the runtime.

The iterator full-work null passed; collapsing a yielded nil to exhaustion after
the witness call failed ordinary assertions. Repeated custom-core collection
added 112 runtime/header and 12 demangling regions beyond prior String/Array and
nested-Optional runs plus metadata baselines. It added no Swift-source regions:
caller-specialized iterator code is outside the measured core-image population.
The custom fixture, startup controls and TestMain overlay use the same collection
qualification as the Optional experiment.

## Async suspension and resumption

`swiftcall.TestAsyncActorHandshake` starts a free Swift async function through
`AsyncPlan`. A private actor stores its checked continuation. A separate async
ready call on that actor must report registration while the first call's Done
channel remains open. Executing ready on the same actor establishes that the
waiting actor operation yielded; observing a flag written before suspension
would not establish that ordering.

Go then makes an async resume call, checks the input-dependent result and requires
that a second resume consumes nothing. Two inputs exercise reuse; registry counts
return to their baseline with no new duplicate or orphan completions. Deadlines
bound failures; elapsed time is not the evidence of suspension.

```sh
go test ./swiftcall -run '^TestAsyncActorHandshake$' -count=2 -timeout=60s -v
```

A full-handshake null passed. A Swift mutant that discarded the input while
resuming the same continuation failed ordinary result assertions. No actual
checked continuation was resumed twice as a mutation control.

These runs use the stock core and concurrency runtime together. Native concurrency
coverage remains unmeasured: the custom core build alone does not instrument or
qualify a matching concurrency runtime. The test qualifies free async entry
bridging and actor-mediated coordination, not generated direct actor-member APIs.
Existing result/error/cancellation and indirect-result tests provide separate
representative coverage of those call shapes.

## Test readability

Use readable Swift operation names for table rows and diagnostics, with exact
mangled identities declared together for lookup. Full demangled signatures are
useful comments; simplified names cannot distinguish overloads. Keep direct entry
points, witness thunks and async function-pointer descriptors distinct.

Small helpers may resolve symbols, check errors and register fallback cleanup.
Tests should still show the call shape and the copy/take/release operations whose
ordering they assert. A cleanup helper must also dispose of uninitialized pinned
storage; checking only `Initialized()` leaks the pin on a setup failure.

The Optional test uses `testing.TB` in its native-call helper and a flat case
matrix. This is a local pattern, not a new universal calling abstraction. Runtime
symbol indexing by demangled name remains a possible separate feature requiring
per-image provenance, exact signatures and duplicate-match rejection.

## Remaining feature work

Selected existing stock-runtime tests for async result/error/cancellation delivery,
protocol witnesses, inline/boxed existentials and closure context lifetime have
passed in the expanded campaign. They do not yet qualify every representative
operation or instrument the concurrency runtime.

Next work must retain explicit evidence for nontrivial collection mutation. Generated
associated-type returns remain refused. That refusal does not establish that a
handwritten runtime ABI probe is impossible. No Foundation, URL or SwiftUI reach
is included in this campaign.
