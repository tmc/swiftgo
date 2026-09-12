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
(`swiftmainloop/actor_darwin_arm64_test.go:91`) gates both directions: the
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
(`actor_darwin_arm64_test.go:121`)]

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
(`swiftmainloop/mainactor_darwin_arm64_test.go:53`) pins the CALLER to a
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
(`swiftmainloop/shutdown_darwin_arm64_test.go:27`) and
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
`packageUsesMainActor` (`swiftgen/swiftgen.go@734e9797b7f7:1153`) decides, and when it is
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

---

## Amendment, 2026-08-25 — three recorded defects, on branch `fin/a2-residue`

An adversarial review of A2 confirmed the `swiftmainloop` gates bite and left
three defects unfixed. This amendment fixes them and states what it measured.
Nothing above is edited; every superseded line is named by a number re-derived
with `grep -n` against this file at commit `ebbe131`.

### A. Every file:line citation was re-derived, not spot-checked

All **18** numeric citations in the body above were re-derived with `grep -n`
against `ebbe131`, plus the **2** in the A2 amendment at the end of
`section5-gate-ledger-2026-08-25.md`. **20 citation instances checked, 4
wrong** — 3 distinct citations, one of which (`swiftgen/async.go:296`) appears
in both documents — leaving **16 correct**. All three distinct errors are in §7. Finding the cited text nearby is not verification; each was located by
matching the declaration `grep -n` prints.

**Line 190** reads ``…GlobalActorIsolation` (`swiftinterface/swiftinterface.go:3188`)``.
Superseded: `grep -n "func GlobalActorIsolation" swiftinterface/swiftinterface.go`
says **3299**.

**Line 191** reads ``…`MainActorIsolated` (`:3207`)``. Superseded:
`grep -n "func MainActorIsolated" swiftinterface/swiftinterface.go` says
**3318**.

**Line 198** cites `swiftgen/async.go:296` for "`asyncCommonRefusal` now refuses
`ScopeActor` by name". Superseded, and not only by an offset: commit `73ac52a`
removed that branch as unreachable, so at `ebbe131` there is **no `ScopeActor`
branch in `asyncCommonRefusal`**. Line 296 now sits inside the comment
recording the removal. What actually refuses an actor's instance method is the
top-level-function refusal, `swiftgen/async.go:227` — "not a top-level
function; an async member is bound by the member path … because a member
reached through the dispatch thunk pair Tj and TjTu declares only the thunk's
own frame". The residual isolation refusal in `asyncCommonRefusal` is at
`swiftgen/async.go:303`–`:305` and covers isolation not spelled by an
attribute. The A2 amendment in `section5-gate-ledger-2026-08-25.md` repeats
`swiftgen/async.go:296` and is superseded the same way.

The other 16 instances were correct: `actor_darwin_arm64_test.go` :91, :121, :142,
:174; `mainloop_darwin.go` :178, :191, :198, :206;
`mainactor_darwin_arm64_test.go` :53, :84; `shutdown_darwin_arm64_test.go`
:27, :58, :89; `internal/fixture/fixture.swift:3539`;
`swiftgen/swiftgen.go@734e9797b7f7:1153`; and the ledger's own line 301.

**The review reported a false citation of `swiftui/mainthread_darwin_arm64_test.go:59`
for a Go channel select loop. That citation is not in this record.** The claim
at lines 277–283 is made with no file:line at all. The offsets are otherwise as
the review described: at `ebbe131`, line 59 is blank, `func TestMain(m *testing.M)`
is **line 60**, and the `select` over `swiftuiMain` and the `m.Run` result is
**lines 64–70**. Read as the missing citation for that bullet.

### B. Cited commands, run verbatim as this record's future user

Every command this record cites was run on DEV at `ebbe131`. Two were broken.

**Line 240's ledger recipe is superseded.** It reads
``go run ./cmd/swiftgo ledger write -conformance <fresh conformance.json> -o …``.
`<fresh conformance.json>` is not a path and the record says nowhere how to
produce one; run without it, `GOWORK=off go run ./cmd/swiftgo ledger write`
prints `swiftgo: usage: swiftgo ledger write -conformance path -o ledger.json`
and exits 1, writing nothing. The recipe that works, both halves run here:

    rm -rf ~/tmp/a2res-gen && mkdir -p ~/tmp/a2res-gen
    SWIFTGO_GENERATED_OUT=$HOME/tmp/a2res-gen GOWORK=off \
      go test -count=1 -timeout 90m -run TestB0LedgerGate ./swiftgen/
    GOWORK=off go run ./cmd/swiftgo ledger write \
      -conformance $HOME/tmp/a2res-gen/conformance.json \
      -o swiftgen/testdata/swiftfixture.ledger.json

It printed `ledger swiftgen/testdata/swiftfixture.ledger.json: 728
declarations, 371 refused` and exited 0, and `git diff` on the frozen ledger was
EMPTY — the committed file is byte-identical to what this recipe regenerates.
That is the check the old line could not make: a recipe that exits 1 writing
nothing and a recipe that rewrites the file identically are indistinguishable
from a doc that never runs either. [PROVED]

**Line 235's counts are superseded** by the same run. It reads "total 687 →
726, refused 369". At `ebbe131` the frozen ledger is **728 declarations, 371
refused** — commit `2f1829e` moved it after the `swiftinterface`
body-suppression fix, for the reason its message gives. The 726/369 figure is
kept here rather than corrected in place because it is what was measured before
that fix.

**Line 60's disassembly does not reproduce, and the mechanism does.** The
command in §2 is elided with `…`; the runnable form is

    GOWORK=off go test -run TestA2LoopIsOnTheMainThread ./swiftmainloop/   # builds the fixture
    objdump -d --disassemble-symbols='_$s12swiftfixture8A2xActorC4stepyS2iYaFTj' \
      "$TMPDIR"/swiftgo-fixture-*/libswiftfixture.dylib

Note `8A2xActor`, not `9A2xActor`: with the wrong length prefix `objdump` prints
`failed to disassemble missing symbol` and still exits 0, which is a pass by
finding nothing. Run correctly it prints `ldr x8, [x20]` then `ldr x8, [x8,
**#0x60**]`, not `#0x80`; and `ldrsw x10, [x8]` with `ldr w8, [x8, #0x4]` rather
than the single `ldp w9, w0, [x8]` quoted at line 61. The `bl` to
`_swift_task_alloc` and the closing `br x1` are there as written. So §2's CLAIM
— the thunk reads the vtable slot, allocates the callee's frame itself, and tail
branches — is confirmed, and its literal listing is a different build's and is
superseded as a transcript. The prediction is kept above beside this refutation.

Correct and unchanged: §0's four version commands (`26.6.2`, `swiftc` 6.3.3
`swiftlang-6.3.3.1.3 clang-2100.1.1.101` target `arm64-apple-macosx26.0`,
`go1.27.0 darwin/arm64`, `arm64`); `nm -gU` on the fixture, which exports
`_$s12swiftfixture8A2xActorC4stepyS2iYaFTj`, its `TjTu` and its `Tq` and no
direct pair; §6's `go test … ./swiftmainloop/`; §10's `./swiftmainloop/` and
`./swiftgen/`.

### C. The bounded wait was not a bound. §4's liveness claim is repaired.

`swiftmainloop/mainloop_darwin.go`'s package doc claimed "every gate that drives
a main-actor call through it has a bounded wait rather than an unbounded one".
That was FALSE, and this record's §5 and §6 lean on it.

`waitCall` (`swiftmainloop/main_darwin_arm64_test.go:152` at `ebbe131`)
reported its `a2Wait` = 60 s deadline with `t.Fatalf`. Every main-actor gate
calls it from a WORKER goroutine, and `Fatalf` outside the test goroutine calls
`runtime.Goexit`, which kills the worker before it can send its result. The
receive at `mainactor_darwin_arm64_test.go:69` then blocks forever, so a
broken pump costs a hang to `go test -timeout` — 90 minutes under the mandated
budget — instead of a named failure at 60 s.

Measured, not argued. Mutation: the `CFRunLoopRunInMode` call in `Loop.Run` was
replaced by `time.Sleep(iterationSeconds)` returning `runTimedOut`, so the main
queue is never drained. Running only `TestA2MainActorRunsOnTheMainThread`:

| | wall clock | what `go test` said |
| --- | --- | --- |
| before, `Fatalf` | **180.3 s**, the whole `-timeout=180s` | `FAIL`, no test named; `panic: test timed out`, goroutine 7 blocked on `mainactor_darwin_arm64_test.go:69` |
| after, `Errorf` | **60.03 s** | `--- FAIL: TestA2MainActorRunsOnTheMainThread (60.03s)`, naming `$s12swiftfixture11a2xMainStepyS2iYaFTu` as the call that hung |

`TestA2MainActorStaysOnTheMainThreadAcrossASuspension` goes red at 60.00 s under
the same mutant. [PROVED] The mutant was restored from a saved copy, not from
`git checkout`, and `GOWORK=off go test -count=1 -timeout 90m ./swiftmainloop/`
is `ok` in 12.0 s afterwards.

The fix reports the deadline with `Errorf` and returns a zero outcome. The same
change is made to the two helpers a worker calls before it — `runActor` and
`runMainActor` — and to `asyncFnOK`, a worker-safe `asyncFn`: any `Fatalf` on a
worker's path is the same defeat, and leaving one there would leave the doc
claim true only by luck. The 60 s remains a LIVENESS bound and not a timing
claim, exactly as §6 says of its 5 s.

The package doc is not merely made true: it now records that it was false, what
defeated it, and what the mutation measured, so the claim cannot be re-read as
having always held.

Commit: `38486e7`.

### D. §10's release run, re-run — the documented swiftui failure is gone

`GOWORK=off go test -count=1 -timeout 90m ./...` on `fin/a2-residue` at
`96d04e6`: **28 packages ok, 0 FAIL**, including `swiftui` (48.2 s) and
`internal/swiftuiprobe` (14.6 s). **Lines 295–301 are superseded**: they record
"Every package ok except swiftui", naming `TestS1PlannedSymbolsAreGenerated` and
two S1 gates needing a sibling checkout at `/Users/tmc/tmp/swiftui`. Neither
fires now. That is not this branch's doing — this branch touches no file in
`swiftui`; `ebbe131` ("swiftui: exclude the hand-owned symbol-contract pins from
the S1 sweep") landed between `c8b38c2`, the tree §10 measured, and here.
Recorded rather than deleted, because a documented failure that quietly
disappeared is worth a name.

Per-package timings differ from lines 303–304 and are not a claim either way:
`./swiftmainloop/` 12.0 s (was 18.9 s), `./swiftgen/` 113.1 s (was 60.8 s). Host
load is uncontrolled here.

---

## Amendment, 2026-08-25 — ten citations this slice's own fix rotted

Every citation corrected here was **verified correct at `ebbe131` and broken by
commit `38486e7`**, the bound fix recorded in section C above. The citing slice
edited the cited files. Re-derived with `grep -n` at `4e28570`.

The generalisation, which is why this is a banner and not a diff:

> A file:line citation verified at commit X is not verified at commit X+1 **if
> the citing slice itself edits the cited file.** This is the narrowest and most
> avoidable form of citation rot, and the one a careful author is most likely to
> produce — precisely BECAUSE they verified, and then stopped looking.

The rule that catches it needs no tool: after committing, re-derive every
citation into any file the commit touched. `38486e7` touched four files. Ten
citations pointed into three of them, and all ten moved.

### Superseded in the body

**Lines 118–123** (`mainloop_darwin.go`, all +9 — the package doc gained nine
lines above them):

| reads | is |
| --- | --- |
| `Loop.Run` `:206` | **215** |
| `Loop.Do` `:178` | **187** |
| `Loop.Stop` `:191` | **200** |
| `stopWithoutWake` `:198` | **207** |

**Lines 44, 72, 79, 97** (`actor_darwin_arm64_test.go`, all +10 — `runActor`
gained ten lines above them): `TestA2ActorThunkContextSizeIsTheThunksOwn` `:91`
→ **101**; `TestA2ActorCallReturnsTheActorsAnswer` `:121` → **131**;
`TestA2ActorConcurrentCallsDoNotOverlap` `:142` → **152**;
`TestA2ActorAdmitsReentry` `:174` → **184**.

**Lines 126 and 133** (`mainactor_darwin_arm64_test.go`, both +9 —
`runMainActor` gained nine lines above them):
`TestA2MainActorRunsOnTheMainThread` `:53` → **62**;
`TestA2MainActorStaysOnTheMainThreadAcrossASuspension` `:84` → **93**.

### Superseded in section A of the first amendment

**Lines 345–349**, the enumeration "The other 16 instances were correct", is
superseded for the ten above. Those citations WERE correct when that sentence
was written, at `ebbe131`; nine of them are not now. The three that stand
unmoved are `shutdown_darwin_arm64_test.go` :27, :58, :89 — that file is the
one A2 test file `38486e7` did not touch, which is the rule stated above, seen
from the other side.

Unchanged and re-verified, because `38486e7` edits none of these files:
`swiftinterface/swiftinterface.go` 3299 and 3318, `swiftgen/async.go` 227 and
303–305, `swiftgen/swiftgen.go@734e9797b7f7:1153`, `internal/fixture/fixture.swift:3539`, and
the gate ledger's line 301.

**Line 420 is NOT superseded.** It cites
`swiftmainloop/main_darwin_arm64_test.go:152` for `waitCall` and says
"at `ebbe131`" in the same parenthesis. `waitCall` is at **192** now; the
citation is correct as written because it is scoped to the commit it names —
that is what a commit-scoped citation is for. Likewise the `:69` inside the
`Fatalf` row of the table at line 434 is quoted from what `go test` actually
printed during the 180.3 s run; it is a transcript, not a pointer, and moving it
would falsify the record. (The live receive is now at line **78**.)

### What the linter found, and what it missed

`cmd/speclint` (landed at `8bcc627`) was run against this record:

    GOWORK=off go run ./cmd/speclint -strict -root /Users/tmc/tmp/swiftgo-fin-a2res

It named **three** lines. Ten had rotted. Adjudicated one by one:

1. **line 118, `mainloop_darwin.go:206` → 215.** A true hit, and the one that
   started this. Real rot, fixed above.
2. **line 190, `swiftinterface.go:3188` → 3299.** True of the body line, and
   already superseded by section A of the first amendment. The tool reads the
   body and cannot see an append-only correction further down the same file, so
   in an append-only corpus a corrected citation stays reported forever. Not a
   defect in the tool; a consequence of the convention.
3. **line 420, `swiftmainloop/main_darwin_arm64_test.go:152` → 192.** A FALSE POSITIVE of a
   kind not in the tool's stated caveats: the citation is explicitly scoped
   "at `ebbe131`" and is correct at that commit. The matcher resolves
   declarations against the working tree and has no notion of a commit-scoped
   citation.

It missed **nine of ten**, and the reason is structural, not a bug: seven of the
nine are bare `:NNN` continuations (`Loop.Do` `:178`, the `a2_actor` and
`a2_mainactor` tests) with no filename on the citation itself, which its matcher
cannot resolve. This record's own house style — cite the path once, then `:NNN`
for neighbours — is precisely the style the instrument is blind to.

So: the linter's silence covered nine live errors here, exactly as its author
warns. **It is a prompt, not a proof.** What actually found all ten was the
mechanical rule at the top of this banner, applied by hand to the four files
`38486e7` touched. Run both; trust the rule.

### Expected linter output for this record: four hits, none actionable

Re-run after the corrections above, `cmd/speclint -strict` names **four** lines
of this file, and **all four should be left alone**. Recorded here so nobody
"fixes" them:

| line | why it is reported | why it stands |
| --- | --- | --- |
| 118 | body cites `mainloop_darwin.go:206`, now 215 | superseded above; append-only means the body line stays as written |
| 190 | body cites `swiftinterface.go:3188`, now 3299 | superseded in section A of the first amendment |
| 420 | cites `swiftmainloop/main_darwin_arm64_test.go:152`, now 192 | scoped "at `ebbe131`" and correct at that commit |
| 529 | the row above quotes `:152` while explaining it | a citation of a citation — correcting it would erase the example |

An append-only corpus and a working-tree linter cannot agree by construction:
every correction leaves its own superseded line in place to be reported again
next run. The steady state for a corrected record is therefore a NON-EMPTY
linter report, and "speclint is quiet" is not the goal — a reader who treats a
hit list as a work list will keep re-correcting lines that are already correct
further down. Adjudicate against the amendments, not against the count.

## Errata — 2026-09-11, swiftgen.go split

[CORRECTED] Citations above name line positions in `swiftgen/swiftgen.go`
that the 2026-09-11 split of that file moved into other files of the same
package. See `docs/specs/swiftgen-split-errata-2026-09-11.md` for the complete mapping
and the status of each cited line range. The original record is preserved
above.
