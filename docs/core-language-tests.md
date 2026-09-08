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

## Generated async composition

The tagged `swiftgen.TestGeneratedAsyncComposition` reuses the private-actor
fixture above, parses its compiler-emitted interface and generates bindings for
all three free async functions. A fresh consumer calls only the generated
`Suspended`, `Ready` and `Resume` methods. It verifies the same actor-yield ordering,
two input-dependent results, single continuation consumption and balanced registry.
Failure cleanup resumes and joins the worker before closing the generated handle;
cancelling a context alone cannot resume a checked continuation.

```sh
go test -tags=swiftgenmutation ./swiftgen -run '^TestGeneratedAsyncComposition$' -count=1 -timeout=5m -v
```

The driver runs sequential children with cgo disabled and enabled. Each child
repeats the two-case consumer twice. Positive and full-work `input + 0` variants
must pass; an `input + 1` mutation of temporary generated argument forwarding must
fail only the unchanged result assertions. A separate injected failure before
resume requires cleanup to join the worker and restore the registry. The driver
rejects missing cases, skips, build failures, crashes, timeouts and unexpected
diagnostics. Expected negative children fail; the containing test passes only
when their failures match those requirements.

This isolated module exposed a missing `swiftruntime` import: even nonthrowing
scalar async bindings emit `OpenConcurrency`. The generator now includes that
import, with a separate generated-package compile regression. No admission rule
changed, and generated output is never repaired by hand. The generated scalar
differential is omitted from this consumer because one isolated call cannot drive
the three-call handshake; the explicit gate supplies its assertions.

These tests use the stock paired core/concurrency runtimes and existing fixture
compiler prerequisites. They qualify generated free-async composition, not direct
actor-member APIs or native concurrency coverage. No runtime rebuild is needed.

## Closure calls from native threads

The foreign-thread fixture now uses Darwin `pthread_create` and `pthread_join`
with a 512 KiB stack. It no longer uses Foundation Thread or DispatchSemaphore.
The worker consumes its retained work context; creation failure releases that
retain on the caller. The caller reads the result only after successful join.
A separate observer exposes the pthread error code to the tests.

Existing tests verify callback thread identity, revocation on a foreign thread
and destruction after the foreign thread drops the last reference. The fixture's
Mach-O dependency check rejects a direct Foundation dependency. Its build follows
the repository's strict failure/skip policy.

```sh
go test ./swiftclosure -run '^Test(Foreign.*|Escaping(DeliversOnAForeignThread|ForeignThreadAfterCloseIsRevoked|DestroyHookFiresOnAForeignThread))$' -count=2
```

The full-work null passed. Shifting the result after the callback failed an
ordinary assertion; an injected pthread-create failure reported EAGAIN separately.
Neither a crashed thread nor a skipped callback earned semantic credit.

Matching custom fixtures also passed core-profile collection with a zero-hit
startup control. This slice added no stable region identities beyond the previous
campaign and non-threaded closure baseline. Its new evidence concerns a native
thread boundary and removal of a framework dependency. libSystem thread code is
outside the instrumented core denominator.

## Shared String-array mutation

`swiftarray.TestStringArraySharedAppend` passes owned `[String]` storage as inout
through the Swift calling convention. A native append must separate shared array
storage, preserve the original alias, and retain the appended heap String after
the caller releases it. Empty and nonempty cases compare exact contents, including
embedded NUL and multibyte text. The original remains readable after destruction
of the result; copied Go text remains valid after both arrays are released.

```sh
go test ./swiftarray -run '^TestStringArraySharedAppend$' -count=2 -v
```

The full-append null passed. Appending altered String contents failed an ordinary
assertion. Repeated matching custom-core runs added 20 `Array.cpp` code-region
identities beyond the union of the prior campaign and local scalar-array baseline;
the startup control remained zero. These are runtime element-copy paths, not
caller-specialized Swift source coverage or a proof of leak freedom.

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

## Representative coverage and limits

The combined stock-runtime replay passed 49 top-level tests across `swiftstring`,
`swiftarray`, `swiftruntime`, `swiftcall`, `swiftexistential` and `swiftclosure`,
with no skips on Darwin/arm64 under both cgo and no-cgo configurations. The final
replay used Go 1.25.0 and Apple Swift 6.3.3. The no-cgo run exposed a test helper
that searched for a Swift symbol before loading Swift; the conformance tests now
load their fixture explicitly. These are finite representative cases, not universal
Swift language qualification.

| Family | Tested boundary | Remaining limit |
| --- | --- | --- |
| Async | AsyncPlan result, thrown error, cancellation, indirect result ownership and the actor handshake above | Native concurrency coverage is unmeasured; no generated direct actor-member claim |
| Protocols and existentials | Distinct witness tables, mutating/throwing calls, inline/boxed payloads and copy/destroy ledgers | The whole existential suite has no separately measured native delta |
| Generics and associated types | Concrete generic conformance selection and associated Element metadata for optional Int and reference iterators | Generated associated-type returns remain refused |
| Iterators | Direct next witnesses, empty/nonempty sequences, nil elements, exhaustion and yielded-reference lifetimes | Caller-specialized iterator code is outside the core denominator |
| Errors and optionals | Success/error paths and nested optional copy/take/tag/lifetime checks | No nested-optional by-value register ABI claim |
| Closures | Nonescaping/escaping capture, revocation, copy/destruction and pthread delivery | libSystem and native scheduler behavior are not instrumented |
| Value semantics | String boundaries, nontrivial Array elements, ownership transfer and shared append | These checks do not prove absence of all String-storage leaks |

A separate consumer experiment used fuzztape to replay 24 fixed Array<String>
ownership histories twice. Build, copy and release operations checked the contents
of every remaining owner after each step; both replays produced identical operation
records. This is deterministic operation replay, not native scheduler control.
The scratch consumer and its local dependency replacements are not prerequisites
for the committed tests.

All coverage observations refer to the exact custom core build. Stock Apple test
results remain separate. No Foundation, URL or SwiftUI reach is included.
