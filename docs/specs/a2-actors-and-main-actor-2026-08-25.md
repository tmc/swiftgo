# A2 — actors and the main actor

Roadmap slice A2 of `generic-interop-roadmap-2026-08-14.md` (section 6, row
"A2 actors and main actor"): run and generate an actor-isolated call and a
`@MainActor` call, and give main-actor work a main thread to run on, without
activating an application.

Evidence tags are **[PROVED]**, **[READ]** and **[INFERRED]**. Every claim
carries the command and the host. A timing or pass-count claim carries a range
and a named condition and is never tagged [PROVED].

Commits: `bb01bd2` (the runtime slice and `swiftmainloop`), `c8b38c2` (the
generation), on branch `finish/a2`.

## 0. Host and scope

DEV, and only DEV. macOS 26.6.2, arm64 (plain arm64, not arm64e), `swiftc`
6.3.3 (`swiftlang-6.3.3.1.3 clang-2100.1.1.101`), target
`arm64-apple-macosx26.0`, `go1.27.0 darwin/arm64`. Commands:
`sw_vers -productVersion`, `swiftc --version`, `go version`, `uname -m`.
[PROVED]

H27 was not probed and nothing here was cross-compiled to or run on it. No
CoreAI gate was run, none passed, and none is claimed.

## 1. Three isolations, not one

A1 refused isolation with one sentence: "actor-isolated async declaration;
entering a serial executor is unmeasured". A2 measured entering one and found
that the sentence covered three different shapes, which differ in what the
CALLER owes.

**Isolation spelled by an attribute** — `@MainActor`, or any custom
`@globalActor`. The declaration keeps the callable pair it would have had
without it: for a top-level function, the direct symbol and its `Tu`. The hop
to the actor's executor is emitted in the CALLEE's own prologue. The caller
passes nothing extra and reads nothing extra, and A1's binding machinery
already does everything required. [PROVED by running both, §3 and §4]

**Isolation from being written in an actor's body.** The declaration is a class
member, and under library evolution its direct symbol is not exported at all.
`nm -gU` on the fixture exports `…A2xActorC4stepyS2iYaFTj` and its `TjTu` and
no direct pair, and `TestA2ActorThunkContextSizeIsTheThunksOwn`
(`swiftmainloop/a2_actor_darwin_arm64_test.go:91`) gates both directions: the
`TjTu` entry equals `dlsym` of the thunk, and `dlsym` of the direct symbol
fails. [PROVED]

**The main actor specifically.** Its executor is libdispatch's main queue,
which runs only while the process's main thread drains it. This is the one
isolation whose binding needs something of the PROCESS, and §2 is that thing.

## 2. The dispatch thunk allocates the callee's frame

A1 and F2 refused an actor's method on the stated grounds that "no symbol can
tell a caller the overridden body's size". That is true and it is not an
obstacle, because the caller never needs it. Read out of
`objdump -d --disassemble-symbols='_$s…A2xActorC4stepyS2iYaFTj'`:

    ldr x8, [x20]        ; the receiver's metadata
    ldr x8, [x8, #0x80]  ; the vtable slot: the real callee's async fn ptr
    ldp w9, w0, [x8]     ; its self-relative entry and its context size
    bl  swift_task_alloc ; the THUNK allocates the callee's frame
    str x0, [x22, #0x10] ; …stores it in its own context
    stp x22, x8, [x0]    ; …writes {parent, resume} into it
    br  x1               ; …and tail branches to the real callee

So the caller allocates the THUNK's context — 32 bytes, read from `TjTu`, and
logged by the gate on every run — writes the receiver in x20 and the argument
in x0, and branches. Nothing about the hop is the caller's business: it is
emitted past the thunk, in the real callee. [PROVED: the call returns the
actor's answer, `TestA2ActorCallReturnsTheActorsAnswer`
(`a2_actor_darwin_arm64_test.go:121`)]

The receiver is BORROWED for the whole call, as F2 measured for a final class,
and the caller's +1 must outlive the completion rather than the enqueue.

## 3. What the actor gates assert, and what they do not

`TestA2ActorConcurrentCallsDoNotOverlap` (`:142`) runs 32 concurrent
`A2xActor.step` calls from 32 goroutines and requires `a2xOverlaps == 0` and
`a2xCompleted == 32`. The completeness half is not decoration: a zero-overlap
result is vacuous if no body ran, so it is a `Fatalf` before the overlap is
read. [PROVED]

**A particular interleaving is not asserted, and that is a decision, not an
omission.** Swift does not define the order in which independently enqueued
jobs run, so a gate that pinned one order would be asserting a promise nobody
made. `a2xOrderLog` — an order-sensitive fold of the arguments in the order the
actor ran them — is LOGGED on every run and compared against nothing. Two runs
gave 7082540913639437630 and −3008611920732644962. What "preserve Swift
ordering" is read as here is the property Swift does promise: mutual exclusion
between suspension points, every call completing, and — §3.1 — reentry across
them.

### 3.1 Reentry is required, not tolerated

`TestA2ActorAdmitsReentry` (`:174`) requires `a2xReenters > 0`: at least one
call entered the actor while another was parked at a suspension point. This is
the gate that fails if a binding is MORE exclusive than Swift. A binding that
serialised whole calls would pass the overlap gate above and would deadlock any
body that awaited its own actor. The tooth in §6 is exactly that mutation and
it does drive the counter to zero.

## 4. Main-actor work runs on the main thread

`swiftmainloop` is a CFRunLoop on the main thread, woken by main-queue blocks.

* It is not `dispatch_main`, which never returns: a process that called it
  could not pass a shutdown gate.
* It is not an `NSApplication` run loop. Nothing here creates, activates or
  focuses an application, so a suite that drives main-actor work does not take
  the user's keyboard focus. The roadmap asked for this by name.
* It owns nothing global. No `swift_task_enqueueGlobal_hook` is installed, no
  executor is replaced, and `swift_task_donateThreadToGlobalExecutorUntil` is
  not called. The main-actor executor stays the runtime's own and reaches this
  loop through the main queue it already uses.

`Loop.Run` (`swiftmainloop/mainloop_darwin.go:206`) refuses to run off the main
thread rather than draining a run loop the main-actor executor does not enqueue
onto. `Loop.Do` (`:178`) enqueues onto the same main queue Swift uses.
`Loop.Stop` (`:191`) sets a flag AND delivers a wake block, because a flag
alone leaves the loop parked in `CFRunLoopRunInMode` with nothing to observe
it; `stopWithoutWake` (`:198`) exists only so the fourth tooth can measure that.

`TestA2MainActorRunsOnTheMainThread`
(`swiftmainloop/a2_mainactor_darwin_arm64_test.go:53`) pins the CALLER to a
worker thread, asserts that worker is not the main thread, drives
`a2xMainStep`, and then asks **Swift** whether the body ran on the main thread
— the body calls `pthread_main_np` on the thread it is running on and moves one
of two counters. A Go-side answer would be about the goroutine that waited.
[PROVED]

`TestA2MainActorStaysOnTheMainThreadAcrossASuspension` (`:84`) asks the same
question again AFTER a suspension, over 16 concurrent calls, and requires
`a2xMainRuns == 16`, `a2xOffMainRuns == 0`, `a2xMainResumedOnMain == 16`,
`a2xMainResumedOffMain == 0`. A hop that happened once and was then lost passes
the gate above and fails this one. [PROVED]

## 5. Cancellation and shutdown

A1 established that only a cancellation delivered BEFORE the enqueue is
deterministic, and A2 does not widen it. Both isolations are checked, because
the cancellation flag lives in the task and the hop happens after it: an
implementation that lost the flag across the hop would answer correctly for a
non-isolated callee and wrongly for these two.

`TestA2CancelBeforeEnqueueIsSeenByTheActor`
(`swiftmainloop/a2_shutdown_darwin_arm64_test.go:27`) and
`…ByTheMainActor` (`:58`) each drive the same callee on both polarities:
cancelled answers −1, uncancelled answers 7. A gate with one polarity would be
satisfied by a callee that always answered −1. [PROVED]

`TestA2ShutdownLeavesNoEntry` (`:89`) requires the sixteen calls it starts to
leave `swiftcall.AsyncCallsLive` where it found it, and requires
`AsyncDoubleCompletions` and `AsyncOrphanCompletions` to be zero — the two
failures that would otherwise be silent. The loop itself is stopped by
`TestMain` after the suite returns; a loop that could not be stopped would hang
the process at exit rather than fail a test, which is why the fourth tooth
exists. [PROVED]

## 6. Teeth

The roadmap names four. Each is RUN, in `swiftmainloop`, in the untagged
suite — not argued, and not left to a tagged mutation runner.

    go test -count=1 -timeout 90m ./swiftmainloop/

| Tooth | What it does | What it makes fail |
| --- | --- | --- |
| bypass actor enqueue | `TestA2ToothBypassActorEnqueue` drives 32 concurrent calls of `a2xUnisolatedStep` — `A2xActor.step`'s body with the isolation removed and nothing else changed, in the same module, through the same Go harness | `a2xOverlaps` = **31** of 32. Measured, not asserted as a number: the gate requires only that it is non-zero, because a counter that cannot fire makes every zero in §3 vacuous |
| prohibit valid reentry | `TestA2ToothProhibitValidReentry` holds one mutex across each call — the prohibition — over the same 32 `stepYield` calls | `a2xReenters` = 0, which is what `TestA2ActorAdmitsReentry` requires to be non-zero |
| run the main-actor call on a worker | `TestA2ToothMainActorCallOnAWorker` re-executes this test binary with `SWIFTGO_A2_MODE=nopump`, so its main thread never drains the main queue | the main-actor call does not complete in 5 s. The child prints `MAIN-ACTOR-CALL-DID-NOT-COMPLETE`; if it completes, it fails loudly instead |
| stop the pump without its wake event | `TestA2ToothStopWithoutWake` re-executes with `SWIFTGO_A2_MODE=stopnowake` and calls `stopWithoutWake` | `Loop.Run` does not return in 5 s. The child prints `RUN-DID-NOT-RETURN` |

Each child prints `CONTROL-OK` from a correct observation BEFORE it does the
wrong thing, and the parent rejects a child that did not: the `nopump` child
first shows that a block it enqueued does NOT run, and the `stopnowake` child
first shows that one DOES. A child that reported the expected absence for an
unrelated reason is not credited. [PROVED]

Two of these are bounds on an ABSENCE. 5 s is not a timing claim about the
code: a longer budget makes the control stronger and a shorter one weaker, and
the failure being bounded is the point, because a hang inside `go test` is a
timeout with no name attached.

## 7. Generation

`swiftgen` generates two isolations, both spelled by an attribute.

`swiftinterface.GlobalActorIsolation` (`swiftinterface/swiftinterface.go:3188`)
returns the actor's NAME, and `MainActorIsolated` (`:3207`) is derived from it.
The name rather than a boolean, because the main actor is the one that needs a
main thread and every other global actor needs nothing.

`asyncCommonRefusal` (`swiftgen/async.go`) now refuses `ScopeActor` by name —
"an actor's instance method is reached only through its dispatch thunk Tj/TjTu;
the call is run in swiftmainloop's A2 gates and the thunk pair is not generated
for anything" (`swiftgen/async.go:296`) — and admits attribute isolation.

Four fixture declarations are bound: `A2xJobStep` and `A2xJobYield`, isolated
to the custom global actor `A2xJobActor` (`internal/fixture/fixture.swift:3539`),
and `A2xMainStep` and `A2xMainYield`, isolated to the main actor. Six
differential rows per binding, each comparing the Go binding against Swift's
own awaited answer in the same process:

    Swift: await { () async -> String in let r = await a2xMainStep(3); return "ok:\(r)" }()
    Go:    swiftVerifyA2xMainStep(3)

[PROVED: `TestDifferential` in the generated package, run by
`TestGenerateFixture`]

**That those rows are live was measured, not assumed.** A copy of the generated
tree with `+ 1` added to `A2xMainStep`'s returned value fails with
`a2xMainStep/0: Go = ok:5, Swift = ok:4` and four more rows beside it. A
generated binding that was emitted and never called would have passed.
[PROVED]

### 7.1 The generated package pumps its own main thread

A package that binds a main-actor declaration needs the process's main thread.
`packageUsesMainActor` (`swiftgen/swiftgen.go:1153`) decides, and when it is
true the emitted `TestMain` locks the main thread, runs the suite on another
goroutine, and drains — and the package carries
`TestMainActorPumpIsRunning`, which fails with a sentence rather than hanging
if the pump is not there. A package with no main-actor binding emits none of
this, and both polarities are gated in `TestA2IsolationAdmission`.

No committed generated output contains an async binding, so the drift gate's
inputs are unchanged.

## 8. Changed expectations

Nothing was deleted. Each entry is a value that changed and why.

1. **`swiftgen/testdata/swiftfixture.ledger.json`**: total 687 → 726, refused
   369. A2 added 39 declarations to `internal/fixture/fixture.swift`: the actor
   `A2xActor` and its members, the global actor `A2xJobActor` and its `shared`
   and `Impl`, ten counters with their getters, eight readers, five isolated
   async functions, the unisolated control, and the two Swift-side verifiers.
   Regenerated with `go run ./cmd/swiftgo ledger write -conformance <fresh
   conformance.json> -o swiftgen/testdata/swiftfixture.ledger.json`. No
   existing declaration changed verdict.

2. **`TestA1AsyncAdmissionRefusesByName`, the row "a global-actor-isolated
   async declaration"**: refused → admitted. A1's refusal is recorded in place,
   with the reason it changed, rather than removed. The neighbouring row "an
   async member of an actor body" is unchanged and now carries the refusal's
   real reason.

3. **`TestLetNeverBindsAsSettable`**: 11/9/0 → 12/9/0, for `A2xJobActor.shared`
   — a `@globalActor` requires a `static let shared`. The refuted prediction
   (11/0/0, that no `let` would bind at all) is kept in the failure message
   alongside the pre-A2 count.

4. **`swiftgen/swiftgen_darwin_test.go`, `TestGenerateFixture`'s bound-name
   list**: ten names added — `A2xJobStep`, `A2xJobYield`, `A2xMainStep`,
   `A2xMainYield` and the six A2 readers the gates compare against. `A2xActor`'s
   own methods are deliberately absent and the list says so.

5. **`generate` gained two output dumps**, `SWIFTGO_GENERATED_OUT` and
   `SWIFTGO_CONFORMANCE_OUT`. Both copy an output after every gate has read its
   own; nothing any gate reads changes when they are set. The second is how the
   frozen ledger was regenerated from exactly the run that produced it.

## 9. What this does not do

* **No actor instance method is GENERATED.** It is run — §2, §3 — and the
  generator refuses it by name. Admitting it means admitting the `Tj`/`TjTu`
  pair for every non-final class member and every protocol requirement, and
  those were not run.
* **No specific actor ordering is claimed.** §3.
* **No mid-flight cancellation.** A1's §3 stands unchanged: only a cancellation
  delivered before the enqueue is deterministic.
* **Nothing is claimed about a custom executor.** `unownedExecutor` is exported
  by the fixture's actor and is never called; every hop here is to the
  runtime's own default serial executor or to the main queue.
* **The pump is not integrated with `swiftui`'s test-time channel pump.**
  `swiftui`'s `TestMain` runs a Go channel loop on the main thread, which does
  not drain the main queue at all; `swiftmainloop` is what does, and the two are
  not wired together. A `swiftui` process that made a main-actor call today
  would hang, and no gate in this slice says otherwise. That wiring is the part
  of the roadmap's "integrate main-thread execution with the existing SwiftUI
  pump" that is **not landed**.
* **No `@MainActor` member of a type, no isolated parameter, no
  `nonisolated(unsafe)` accounting, no `Sendable` checking of anything crossing
  the boundary.**
* **arm64e is untouched**, for A1's reason.
* **Nothing on H27, and therefore nothing on CoreAI.**

## 10. Release commands

On DEV, on the tree that ships (`c8b38c2`).

    GOWORK=off go test -count=1 -timeout 90m ./...
      Every package ok except swiftui, which fails identically on the
      unmodified base commit: TestS1PlannedSymbolsAreGenerated (four SwiftUI
      initialisers hand-written outside s1_callplans.gen.go) and the two S1
      gates, which need a sibling checkout at /Users/tmc/tmp/swiftui that this
      host does not have. Both were reproduced on main-pi-session before this
      branch existed. They are PRE-EXISTING and unrelated; this slice touches
      no file in swiftui.

    GOWORK=off go test -count=1 -timeout 90m ./swiftmainloop/   ok, 18.9s
    GOWORK=off go test -count=1 -timeout 90m ./swiftgen/        ok, 60.8s
