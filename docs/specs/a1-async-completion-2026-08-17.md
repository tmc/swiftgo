# A1 — async completion delivered to Go

Roadmap slice A1 of `generic-interop-roadmap-2026-08-14.md`: execute one
non-actor async fixture from Go and deliver success and error completions
without a custom Swift adapter or a global-executor takeover.

Evidence tags are **[PROVED]**, **[READ]** and **[INFERRED]**. Every claim
carries the command and the host. A timing or pass-count claim carries a range
and a named condition and is never tagged [PROVED].

## 0. Host and scope

DEV, and only DEV. macOS 26.6.1, arm64 (plain arm64, not arm64e), `swiftc`
6.3.3 (`swiftlang-6.3.3.1.3 clang-2100.1.1.101`), target
`arm64-apple-macosx26.0`, `go1.26.3 darwin/arm64`. Commands:
`sw_vers -productVersion`, `swiftc --version`, `go version`, `uname -m`.
[PROVED]

H27 (`tmc2@10.0.76.103`) was probed at the start and at the end of the session
with `timeout 15 ssh -o BatchMode=yes -o ConnectTimeout=8 tmc2@10.0.76.103
'sw_vers -productVersion'`. Both times: `ssh: connect to host 10.0.76.103 port
22: Operation timed out`, rc=255. **No CoreAI gate was run, none passed, and
none is claimed.** Nothing in this slice was cross-compiled to or executed on
H27. The `~/tmp/f1` and `~/tmp/swiftgo-f0-teeth` cleanup that F1 records as
owed on that host is still owed. [PROVED that it is unreachable; every
CoreAI-facing question is UNRESOLVED, not passed]

## 1. What landed

A Swift async function is called from Go, runs to completion on a thread the
Go program did not create, and its result — or its thrown error — is delivered
back into Go. No Swift source of this project's is on the call path and no
adapter was compiled: only `dlsym`, the exported async function pointer, five
public Swift concurrency entry points (`swift_task_create`,
`swift_task_enqueueGlobal`, `swift_task_alloc`, `swift_task_dealloc`,
`swift_task_cancel`), the repository's existing trampoline, and two new
funclets written in Go assembly. The process's global executor is not taken
over and no hook is installed.

    go test -count=1 -run TestA1Async ./swiftcall/          # DEV, ok
    go test -count=1 -run 'TestGenerateFixture$' ./swiftgen/ # DEV, ok

[PROVED]

### 1.1 The two funclets

`swiftcall/async_darwin_arm64.s` holds the whole non-Go half of the mechanism,
in the shape the compiler's own funclets have. Read out of `objdump -d
--disassemble-symbols` on the fixture's `a1xWrap` and `a1xYield` and then
written to match:

* `x22` carries the async context into and out of every funclet.
* `x0`–`x7` carry the ordinary arguments.
* `x20` carries the error of a throwing callee, on resume only.
* A funclet never returns. It restores SP, FP and LR to what it was entered
  with and tail branches, so the whole chain runs at one stack level and the
  eventual `RET` out of the runtime's completion function finds the link
  register it saved. `a1xYield`'s own entry ends `ldp x29, x30, [sp, #0x10]`
  before its `b`, which is the same discipline.

`asyncEntryTrampoline` is the task's entry point. It allocates the callee's
frame with `swift_task_alloc` at the size read from the callee's own async
function pointer, writes the two-word `{Parent, ResumeParent}` header, loads
the arguments and tail branches with the callee's context in `x22`.

`asyncResumeTrampoline` is the continuation. It reads `Parent` first, frees the
callee's frame with `swift_task_dealloc` — in the resume funclet, which is
where the compiler's own callers free it — delivers into Go, and tail branches
to the task's completion function.

Two Go-specific hazards are handled rather than assumed away. `R27` is the Go
assembler's temporary, so materialising the address of a Go global clobbers it;
each funclet saves and restores it before its tail branch, because the chain
returns into `libswift_Concurrency` and AAPCS64 makes `x19`–`x28` callee-saved.
This is the same clobber `swiftclosure`'s trampoline records, and the memory
note "Go asm trampolines clobber x27" is exactly it. `R30` is clobbered by the
`BL` each funclet makes and is restored for the same reason. [PROVED by the
suite running to completion, repeatedly, with no fault and no allocator abort]

### 1.2 The async function pointer

`swiftcall.ReadAsyncFunction` decodes the `…Tu` symbol: word 0 is a signed
32-bit self-relative pointer to the direct entry, word 1 is the expected
context size.

`TestA1AsyncFunctionPointerResolves` gates it against `dlsym` of the direct
symbol for all six of the fixture's async declarations, and requires at least
two distinct sizes among them, so that hardcoding one number cannot pass the
suite. Measured sizes on DEV: `a1xWrap` 16, `a1xYield` 48, `a1xVoid` 80,
`a1xThrows` 48, `a1xCancelPoll` 48, `a1xYieldThread` 80. The same declaration
built at `-O` and at `-Onone` gives two different numbers (recorded in the
prior art; not re-measured here). [PROVED]

### 1.3 Both halves of the suspension question

Whether an async callee needs a live `AsyncTask` is a property of its **body**
and is invisible in its declaration. The fixture carries both halves in one
module and one build:

    public func a1xWrap(_ x: Int) async -> Int { return x &+ 1 }
    public func a1xYield(_ x: Int) async -> Int { await Task.yield(); return x &* 3 &+ 1 }

`objdump -d --disassemble-symbols='_$s12swiftfixture7a1xWrapyS2iYaF'` on the
fixture dylib gives eleven instructions, no runtime call, and a 16-byte frame:
`sub sp, sp, #0x10` … `ldr x1, [x8, #0x8]` … `br x1`. `a1xYield`'s entry
allocates `Task.yield`'s frame, installs its own `TQ0_` and tail branches.
[PROVED]

Both complete through the same machinery and return the right answer:
`TestA1AsyncWrapCompletes` (41 → 42) and `TestA1AsyncYieldCompletes` (7 → 22).
A binding correct for one and not the other would pass a suite containing only
the other, which is why both are gates rather than one. [PROVED]

### 1.4 The throwing register is x20, not x21

This is a correction, not a reuse. B4 landed `x21` for a synchronous throw.
`TestA1AsyncThrowsBothPathsAndBalances` drives `a1xThrows` on both paths in one
test: the success path returns 41 for 8, and the thrown path reports a non-zero
error box which, released exactly once with `swift_errorRelease`, moves the
fixture's own `A1xBoxed.deinitCount` by exactly one. [PROVED]

`swiftcall.AsyncPlan.Throws` gates the read, because `x20` is defined only for
a callee declared `throws`; a non-throwing callee never writes it.
`TestA1AsyncNonThrowingCalleeLeavesX20Alone` runs a throwing call that actually
throws and then a non-throwing call, and requires the second to report no
error. [PROVED]

### 1.5 The completion arrives on a foreign thread

`TestA1AsyncCompletesOnAThreadTheCallerDidNotCreate` pins the caller's OS
thread with `runtime.LockOSThread`, runs `a1xYieldThread`, and then asks
**Swift** — through `a1xBodyRanOnThisThread`, which compares the recorded body
thread against `pthread_threadid_np` on the calling thread — whether the
resumed body ran here. It must answer no, and `a1xReadLastBodyThread` must be
non-zero so the question is not vacuous. The resume funclet is tail-branched to
by the body on the body's own thread, so this is the delivery thread.
[PROVED, on an idle DEV; see §5]

### 1.6 Concurrency and the cost of waiting

`TestA1AsyncConcurrentCallsAreIndependent` runs 64 calls at once from 64
goroutines with distinct arguments and requires every answer to be that
argument's. The per-call argument is threaded through the task's own initial
context and nothing is shared, which is what makes the check able to fail: a
shared-state bug collapses the values rather than the count. [PROVED]

`TestA1AsyncWaitDoesNotPinAThread` runs 256 concurrent calls. `Wait` parks a
goroutine on a channel; the delivering thread is one the Go scheduler never
sees, so many more calls than `GOMAXPROCS` can be in flight. The 30-second
budget in that test is a **liveness bound, not a timing claim**: on an
otherwise-idle DEV the 256 calls completed in well under a second, but that
number is a host-dependent observation and is not asserted. [PROVED as
liveness; the duration is host-dependent and is not a property of the code]

### 1.7 Generation

`swiftgen` generates the async binding. Four fixture declarations are bound —
`a1xWrap`, `a1xYield`, `a1xThrows`, `a1xCancelPoll` — each as

    func (lib *Handle) A1xYield(ctx context.Context, a int) (int, error)

which creates the task, allocates the callee's frame at a size read from the
image on every call, enqueues, blocks the calling goroutine, and returns the
completion. The generated differential compares each against Swift's own
answer, awaited in Swift:

    Swift: await { () async -> String in let r = await a1xYield(3); return "ok:\(r)" }()
    Go:    swiftVerifyA1xYield(3)

Six rows per binding, and for the throwing one the row schedule crosses the
throw predicate in both directions. [PROVED: `TestDifferential` in the
generated package]

`swiftmangle` gained the `Ya` marker, which it did not have.
`TestA1AsyncAgainstTheCompiler` gates it against `swiftc` + `nm -gU` on a
throwaway module, positively and negatively: the mangled symbol must be
exported, its `Tu` companion must be exported, and the **same declaration
mangled without the marker must not be** — which is what the missing field used
to produce, silently and with a nil error. [PROVED]

## 2. What is refused, by name

Admission is opt-in and narrow. `swiftinterface.Classify` still gives every
async declaration `VerdictAsync`, so nothing in the SDK-wide accounting moves;
a declaration reaches an async binding only by being named in
`Generator.AsyncFuncs`, and even then only if `bindAsync` accepts its shape.
Each refusal below names a measurement that was not made:

| Refused | Why |
| --- | --- |
| actor-isolated and `@MainActor` async declarations | entering a serial executor is unmeasured; A2 |
| any async member of a type, and any protocol requirement | the callable pair is `Tj`/`TjTu`, and the two async function pointers of one declaration declare **different** sizes — allocating from the wrong one under-allocates the frame by half |
| typed async throws | a third ABI: the caller allocates a second buffer sized from the error type's value witness table and `x20` becomes a 0/1 flag, so releasing it dereferences the literal 1 |
| a ninth argument | its outgoing stack slot was read from disassembly and never run |
| an async indirect result | travels in `x0`, not the `x8` swiftcall implements; read from both sides' disassembly and never run |
| any parameter or result that is not one integer word | unmeasured |
| an async `Void` result | there is nothing to compare against Swift, the same reason a synchronous `Void` result is refused |
| mid-flight cancellation | see §3 |
| a second Swift concurrency runtime in one process | the funclets bind one `swift_task_alloc`/`swift_task_dealloc` for the life of the process |

`TestA1AsyncRefusesUnmeasuredShapes` runs the plan-level refusals.

## 3. The race this slice found and removed

An earlier revision of the generator honoured `ctx` for its whole lifetime with
a watcher goroutine that called `swift_task_cancel` when the context became
cancelled. It produced an intermittent failure: `A1xCancelPoll` with an
**uncancelled** `context.Background()` answered −1. Observed once in a mutation
run's null control and not in three preceding runs of the same test, i.e. it is
exactly the class of defect that holds on an idle machine.

The mechanism is a use-after-free. The watcher can wake on `ctx.Done()` after
the binding has returned and after the task has completed and been reclaimed,
and `swift_task_cancel` then writes a cancellation bit into whatever the
runtime has put at that address next — plausibly the next task, which then
observes itself cancelled.

The fix is a refusal, not a lock. The generated binding honours `ctx` **only at
entry**: a context already cancelled when the binding is called cancels the
task before it is enqueued. That is also the only arrangement that makes a
callee's first `Task.isCancelled` read deterministic. `swiftcall.AsyncCall.Cancel`
additionally refuses a call that has already completed, which closes the window
it can see and, as its doc comment says, does not close the window between the
last check and the runtime's own completion — which is why the generated code
does not rely on it.

Mid-flight cancellation therefore does not land. It needs the lifetime of an
`AsyncTask` across its own completion, which is unmeasured.

## 4. Teeth

`swiftgen/async_teeth_darwin_test.go`, tagged `swiftgenmutation`, registered in
`swiftgen/mutationmanifest_test.go`. The runner is B4's: it takes a null
control first, requires the named gate to have passed unmutated, generates into
a fresh throwaway directory under `testdata` (never a `git checkout --`, and
never a mutation of a tracked file: the target is generated output, so a
scratch copy of the repository is unnecessary and nothing in the live tree is
written), re-reads the artifact off disk before believing a survivor, rejects
`[build failed]` and `--- SKIP`, requires `=== RUN <gate>`, and digests the
live tree before and after so a case that rewrote a tracked source is a failure
rather than damage that outlives the run.

    go test -count=1 -tags swiftgenmutation -timeout 60m -run TestA1AsyncMutationTeeth ./swiftgen/

| Case | Gate | How it was caught |
| --- | --- | --- |
| the async context size hardcoded instead of read from the callee's async function pointer | `TestDifferential` | fault — the Swift task allocator |
| the async entry called through the synchronous convention | `TestDifferential` | fault — `EXC_BAD_ACCESS` in the callee |
| the completion wake dropped | `TestDifferential` | **assertion**: the row answers `ok:0` where Swift says `ok:22` |
| the task enqueued twice, so the completion is delivered twice | `TestDifferential` | fault — `freed pointer was not the last allocation` |
| the cancelled call's registry entry never released | `TestA1AsyncShutdownLeavesNoEntry` | **assertion**: a countable live registry entry |

None is caught by a hang. That was a constraint on the design of the cases, not
an outcome: the completion wake is dropped by not waiting for it, which returns
a wrong number, rather than by never delivering it, which would only be
observable as a timeout. No tooth in this slice needs a bounded timeout, so
none has one.

The fourth case's gate is `TestDifferential` and not the completion counter,
and that is a measurement rather than a preference: run, the Swift runtime gets
there first and the process aborts while the differential is still running, so
naming the counter gate would name a test that never ran. That the
double-completion counter can move is established separately, and by running
it, in `swiftcall`'s `TestA1AsyncDoubleCompletionIsCounted`.

Two further negative controls run in the untagged suite, each in a child copy
of the test binary because both end the process, and each requiring the child
to print `CONTROL-OK` from a correct call first — a child that dies without
that is rejected:

* `TestA1AsyncUndersizedContextAborts` — died with `not the last allocation`.
* `TestA1AsyncSynchronousCallOfAnAsyncEntryFaults` — died with a signal.

## 5. Host dependence, stated rather than hidden

Three results in this slice are host-dependent and are not properties of the
code:

* The 30-second budget in `TestA1AsyncWaitDoesNotPinAThread` is a liveness
  bound. The observed duration on an idle DEV is far below it; a loaded host
  could plausibly approach it, and if it ever does the right response is to
  read the bound as a liveness failure, not to raise the number.
* `TestA1AsyncCompletesOnAThreadTheCallerDidNotCreate` asserts that the
  resumed body did **not** run on the caller's pinned thread. The default
  Dispatch executor never resumed on the caller's thread in any run here, and
  the prior art records 30/30 in C. It is not a guarantee the runtime documents.
  If a future executor ran the continuation inline on the enqueuing thread the
  assertion would go red while the binding stayed correct, and the test says so
  in its message.
* Which pool thread a completion lands on is not asserted anywhere, because it
  is not stable: the prior art measured the same thread in 6/10 runs and a
  different one in 4/10 for a timer-suspending callee.

The repetition that was actually run, so the numbers are not left implied:
`go test -count=1 -run TestA1Async ./swiftcall/` five times and
`go test -count=1 -run 'TestGenerateFixture$' ./swiftgen/` three times, all
green, while the tagged mutation suite was saturating the machine in another
process. That is eight consecutive passes on a deliberately loaded DEV. It is
not a proof of freedom from load sensitivity; it is the amount of repetition
this slice did, stated as such.

## 6. Release commands

Both, on DEV, on the tree that ships.

    go test -count=1 ./...
      rc=0. 22 packages ok, 0 failed, 0 skipped packages.

    go test -count=1 -tags swiftgenmutation -timeout 60m ./swiftgen/
      rc=0. ok github.com/tmc/swiftgo/swiftgen 1510.135s

That 1510s is not a benchmark and must not be read as one. `swiftgen/doc.go`
records 550–600 seconds across the hosts on record; this run added five
mutation cases and overlapped, for part of its duration, with the repeated
`swiftcall` and `swiftgen` runs of §5 on the same machine. It is deliberately
not used to update that range, because a figure taken under self-inflicted
load is not a figure about the suite. What it does establish is that the run
completes well inside the 60-minute timeout the release command sets.

H27 is unreachable, so **the CoreAI package tests were not cross-compiled and
not run there.** That is a skip, named with its host, not a pass. §0 has the
command and its output, taken at both ends of the session.

## 7. Changed expectations

Nothing was deleted. Each entry is a value that changed and why.

1. **`swiftgen/testdata/swiftfixture.ledger.json`**: total 629 → 647. A1 added
   eighteen declarations to `internal/fixture/fixture.swift` (six async
   functions, four synchronous readers, one class with its members, one stored
   var and its accessor). Regenerated with
   `go run ./cmd/swiftgo ledger write -conformance <fresh conformance.json> -o
   swiftgen/testdata/swiftfixture.ledger.json`. No existing declaration changed
   verdict.

2. **`TestGenerateFixture`, the bound-name list**: eight names added —
   `A1xWrap`, `A1xYield`, `A1xThrows`, `A1xCancelPoll` (the async bindings) and
   `A1xReadVoidCount`, `A1xBoxedDeinits`, `A1xReadLastBodyThread`,
   `A1xBodyRanOnThisThread` (the synchronous readers the async gates compare
   against). Eight matching accepted identities added.

3. **`TestGenerateFixtureRefusals`, five receiver-refusal counts**: each +1,
   for exactly the reason B4's `SwifterrorxBoxed` moved four of them.
   `A1xBoxed` is a class with a deinit, a static `deinitCount`, a stored `code`
   and a `description` property, and each adds one refusal of the kind its
   shape already produced. No rule changed and no declaration changed verdict.

4. **`swiftarray/representation_darwin_arm64_test.go`, `TestB3cFloatStride`**: the stride
   assertion changed from `t.Errorf` to `t.Fatalf`. Everything after it writes
   elements at that stride and hands the buffer to Swift, so a wrong stride is
   a corrupt Array and whether the corruption produces a wrong number or a
   segmentation fault is a property of the process's memory layout rather than
   of the mistake. It was an `Errorf` and passed; after A1 added a `purego`
   import to `swiftcall` the layout changed and `TestB3cMutationTeeth`'s
   "element stride assumed to be a word" case started dying before it could
   print `--- FAIL`, so the tooth reported "the failure is not this gate
   disagreeing". Confirmed against a pristine `git archive HEAD` copy: baseline
   passes 3/3, this tree failed 3/3, and the fixture alone does not cause it.
   Making the assertion fatal makes that tooth report an assertion with a
   number, which the brief prefers to a fault. Nothing was deleted and the
   unmutated run never reaches the `Fatalf`.

5. **`docs/specs/concurrency.md` §4, gates A1 and A2.** A1's own text already
   records that async is not `needs-swift-shim`. What changes now is A2: it
   said blocking completion "needs the callback tier" under the default
   executor. Measured here, it needs no callback tier and no hook — a
   hand-written resume funclet plus a `purego` callback delivers into Go from a
   Dispatch pool thread with nothing registered with the Go runtime, the same
   way `swiftclosure`'s escaping callbacks already arrive on foreign threads.
   The document's statement is not wrong about the shape of the problem; the
   sentence that reads as "A2 is blocked on the callback tier" is now false.
   The paragraph is left in place and this record is the correction.

6. **`swiftinterface.Decl` gained `IsAsync`, and `swiftinterface.ActorIsolated`
   is new.** No verdict moved. `Classify` checks the async effect before
   isolation, so an actor-isolated async declaration reports `VerdictAsync`,
   and a reader told only the verdict cannot tell it from a non-isolated one.
   A binding that admits async and must still refuse isolation needs the fact
   rather than the decision.

## 8. What this does not do

* **Nothing on H27, and therefore nothing on CoreAI.** `AIModel.init(contentsOf:
  options:) async throws` and `AIModel.specialize(…) async throws -> AIModel`
  were not called, not classified against a real CoreAI `.swiftinterface`, and
  their argument shapes were not measured. Both are `async throws`, so the
  `x20` result above is the register their bindings would turn on — measured
  here only on fixtures this session's own `swiftc` built, on one toolchain.
* **No actor, no `@MainActor`, no global actor.** Gates A3, A4 and A5 of
  `docs/specs/concurrency.md` are untouched. `swiftgen` refuses all of them by
  name.
* **No mid-flight cancellation.** §3.
* **No async member of a type.** The `Tj`/`TjTu` pair and its different frame
  size were read in the prior art and never run here.
* **No async indirect result, no ninth argument, no float or vector argument,
  no `self`, no generics, no `String` or aggregate across a suspension.**

  **Corrected by F2, on the same tree, and left as written above rather than
  edited.** Three of those refusals are lifted for the shapes F2 measured and
  ran: an async **indirect result** (in x0 as a leading argument, with the
  thrown path leaving the buffer untouched), a **static** async member of a
  struct, and an **instance** async member of a **final** class with `self` in
  x20 held at +1 across the completion. The `Tj`/`TjTu` refusal itself stands,
  and so do the ninth argument, floats and vectors, generics, and any aggregate
  across a suspension. See `f2-coreai-async-route-2026-08-17.md`.
* **arm64e is untouched.** Everything here is plain arm64 where ptrauth signing
  is a no-op. The `AsyncContextParent` (0xbda2) and `AsyncContextResume`
  (0xd707) discriminators and the async function pointer's own signing are
  unexercised, and a hand-built context is not known to survive on an arm64e
  slice.
* **`swift_task_create`'s `closureContext` is always nil**, and no future is
  created: the result is delivered by the resume funclet, not through a future
  fragment. Whether a non-nil closure context survives, and whether the runtime
  retains or releases it as a `HeapObject`, is untested.
* **The global executor is not owned.** No `swift_task_enqueueGlobal_hook` is
  installed and `swift_task_donateThreadToGlobalExecutorUntil` — which traps on
  Darwin — is not called. That was a roadmap constraint and it held.
* **Nothing is claimed about what `__TEXT,__swift_as_entry` and
  `__TEXT,__swift_as_ret` are for.** They are not read by anything here.
* **No `cmd/swiftgo` committed output includes an async binding.** The async
  admission is opt-in and the committed generated packages do not use it, so
  the drift gate's inputs are unchanged.
