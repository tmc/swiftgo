# Can a pinned thread receive its own async result?

Measurement report. macOS 26.6 (25G72), arm64, Apple Swift 6.3.2
(swiftlang-6.3.2.1.108). Swift checkout `swiftlang/swift @ 0b01a01b`. Repo
`swiftgo` @ 4902768. **No repo files were modified other than this one.**

Every claim is tagged **[PROVED]** (I ran it and observed the output),
**[READ]** (I read it in the Swift sources, cited file:line), or
**[INFERRED]** (reasoning, from the stated premise).

Probe sources live in `~/tmp/claude-tmp/exec-donate/`: `probe.c` + `subject.swift`
(donation), `probe2.c` + `subject2.swift` (yield), `probe3.c` + `subject3.swift`
(continuation resumed from a foreign thread), `probe4.c` + `subject4.swift`
(`Task.sleep`). Each `probe*.c` is plain C linked against a `swiftc`-built subject
dylib; nothing in the probes is Swift on the call path, only Swift as the *subject*
being driven.

---

## VERDICT (short)

**Thread donation as posed does not work: `swift_task_donateThreadToGlobalExecutorUntil`
is exported and callable, and it traps immediately on macOS with
`Fatal error: Global executor does not support thread donation`. [PROVED]**
**But the underlying goal — a pinned thread that runs its own task to completion across
suspensions and receives its own result — *is* achievable by a different mechanism I did
measure: installing `swift_task_enqueueGlobal_hook` and draining the intercepted jobs
with `swift_job_run` on the pinned thread. Every stage of a suspending task, including a
continuation resumed from an unrelated pthread and a `Task.sleep` timer expiry, ran on
the one pinned thread. [PROVED]**

So gate A2 does not need a callback mechanism *in principle*. It needs a scheduler
takeover, which is a much larger and more invasive commitment than a callback — see
§5 before treating this as good news.

---

## 1. What donation is, and why it traps

`swift_task_donateThreadToGlobalExecutorUntil` is declared at
`include/swift/Runtime/Concurrency.h:1115-1119` **[READ]**:

```text
/// Donate this thread to the global executor until either the
/// given condition returns true or we've run out of cooperative
/// tasks to run.
SWIFT_EXPORT_FROM(swift_Concurrency) SWIFT_CC(swift)
void swift_task_donateThreadToGlobalExecutorUntil(bool (*condition)(void*),
                                                  void *context);
```

The signature is two pointer arguments and `void` return. It is `SWIFT_CC(swift)`,
but with two integer-class arguments and no return value, no result, no `self`, and
no error, the Swift convention and the C convention agree on `x0`/`x1`; the extra
Swift registers (`x20` self, `x21` error) are unused. **[INFERRED, from the argument
shapes]** — and confirmed in practice, since my plain-C call reached the callee's own
`fatalError` rather than faulting on entry **[PROVED]**.

It is a hooked entry point (`include/swift/Runtime/ConcurrencyHooks.def:64`,
dispatch at `stdlib/public/Concurrency/ConcurrencyHooks.cpp:220-227`) **[READ]**,
so the shipping behavior comes from `…UntilImpl`, and there are two of those. The
C one, `stdlib/public/Concurrency/CooperativeGlobalExecutor.cpp:257-265`, is the
loop the doc comment describes **[READ]**:

```text
while (!condition(conditionContext)) {
  auto job = claimNextFromCooperativeGlobalQueue();
  if (!job) return;
  swift_job_run(job, swift_executor_generic());
}
```

That is exactly the shape we want — poll the condition, claim a job, run it *on this
thread*. But it is compiled only into the cooperative (single-threaded / embedded)
executor, not the Dispatch one. `DispatchGlobalExecutor.cpp` names
`…donateThreadToGlobalExecutorUntilImpl` in its header comment but does not define
it **[READ]**; the definition that ships on Darwin is the Swift one at
`stdlib/public/Concurrency/ExecutorImpl.swift:39-55` **[READ]**:

```text
if let runnableExecutor = Task.defaultExecutor as? RunLoopExecutor {
  try! runnableExecutor.runUntil { unsafe Bool(condition(context)) }
} else {
  fatalError("Global executor does not support thread donation")
}
```

On Darwin `Task.defaultExecutor` comes from
`PlatformExecutorDarwin.swift:27-33` and is `CFTaskExecutor` (or
`DispatchGlobalTaskExecutor` when CoreFoundation is absent) **[READ]**.
`CFTaskExecutor` is declared `final class CFTaskExecutor: DispatchGlobalTaskExecutor`
(`CFExecutor.swift:68`) and `DispatchGlobalTaskExecutor` is declared
`class DispatchGlobalTaskExecutor: TaskExecutor, SchedulingExecutor`
(`DispatchExecutor.swift:75-76`) **[READ]**. Neither conforms to `RunLoopExecutor`;
only `DispatchMainExecutor` (`DispatchExecutor.swift:28`) does, and that is the
*main* executor, not the default one. So the `else` branch is the live branch.

**The measurement.** `probe.c` `dlopen`s
`/usr/lib/swift/libswift_Concurrency.dylib`, resolves the symbol, starts a Swift
`Task` that sleeps and then sets a flag, and donates the calling thread with that flag
as the condition:

```text
[c] main tid=58815860
[c] dlopen libswift_Concurrency = 0x36d815970
[c] dlsym donate=0x28e4f1fec hook=0x2a0e9a7e8 immediate=0x28e4eeab4
[c] donating thread tid=58815860 ...
_Concurrency/ExecutorImpl.swift:48: Fatal error: Global executor does not support thread donation
EXIT=133
```

**[PROVED]** The symbol resolves; the call is made; the process traps in the callee at
the exact source line predicted by the read. The condition function is never polled
even once — the trap happens before any queue is examined. Answering the sub-questions
directly: the "until" condition is a plain C-convention `bool (*)(void *)` polled at
the top of each loop iteration by the cooperative implementation **[READ]**, on Darwin
it is never polled at all **[PROVED]**, and the function does nothing whatsoever to
the thread's TLS on this platform because it does not survive its own first branch
**[PROVED]**.

`swift_task_donateThreadToGlobalExecutorUntil_hook` is exported as a writable variable
(`dlsym` returned `0x2a0e9a7e8`) **[PROVED]**, so the trap is overridable in
principle — but overriding it means supplying our own drain loop, which is what §3
does directly and more simply.

---

## 2. The rule this could have stopped at, and why I did not

Two conclusions today were wrong because a missing symbol was read as a missing
mechanism. The symmetric error here would be to read a `fatalError` as a closed door.
It is not: the trap says *this executor* does not support donation, and the executor
is a replaceable component. So the question becomes "can we be the executor?" — and
the answer is measurable rather than arguable.

---

## 3. The mechanism that does work: hook the enqueue, drain it ourselves

`swift_task_enqueueGlobal` is a hooked entry point
(`ConcurrencyHooks.def:35`) whose hook variable is exported **[READ]**. If we install
a hook, every job the runtime would have handed to Dispatch is handed to us instead,
and we can run each one with `swift_job_run` on whatever thread we like.
`swift_job_run` unconditionally establishes the executor tracking info and swaps in
the task as current on the running thread (`Actor.cpp:150`, `Actor.cpp:235`) — which
was already established background for this task, and is the reason this works at all.

`probe2.c` installs the hook, starts a `Task` that yields twice, and drains from
`main`'s thread:

```text
[c] main tid=58822014
[c] enqueueGlobal_hook var=0x2a0e9a7a0  swift_job_run=0x28e4ed620
[c] hook installed
[swift] start_yield_task on tid=58822014
[c] enqueueGlobal hook: job=0x10513d9e0 intercepted on tid=58822014
[c] swift_job_run(job=0x10513d9e0) on tid=58822014
[swift] body begin        tid=58822014
[swift] after 1st yield   tid=58822014
[c] job returned to tid=58822014
[c] enqueueGlobal hook: job=0x10513d9e0 intercepted on tid=58822022
[c] swift_job_run(job=0x10513d9e0) on tid=58822014
[swift] after 2nd yield   tid=58822014
[swift] done              tid=58822014
[c] drained 2 jobs on tid=58822014, done=1
```

**[PROVED]** The hook fires, the job pointer is stable across suspensions
(`0x10513d9e0` both times — the `AsyncTask` is re-enqueued, not reallocated), and
every line of Swift ran on tid `58822014`, the C `main` thread. Note the second
enqueue arrived *from* tid `58822022`, some other thread inside the runtime — the
enqueue site is not ours, but the run site is, and that is the part that matters.

`probe4.c` repeats it with `try? await Task.sleep(nanoseconds: 30_000_000)` in place
of the yields, i.e. a real timer suspension:

```text
[c] swift_job_run(job=0x104f91e10) on tid=58827582
[swift] body begin        tid=58827582
[c] enqueue hook: job=0x104f91e10 intercepted on tid=58827660
[c] swift_job_run(job=0x104f91e10) on tid=58827582
[swift] after 1st yield   tid=58827582
...
[c] drained 3 jobs on tid=58827582, done=1
```

**[PROVED]** The timer fires on a Dispatch thread (`58827660`) and that thread's only
act is to enqueue — through `swift_task_enqueueGlobal`, into our hook. The resumption
body runs on the pinned thread. Notably `swift_task_enqueueGlobalWithDelay` and
`…WithDeadline` are separate hooks **[READ]**, yet hooking only `enqueueGlobal` was
sufficient for `Task.sleep` **[PROVED]** — the delay path evidently rejoins the plain
global enqueue when the deadline expires. I did not read the code establishing *why*,
so treat "hooking `enqueueGlobal` alone is sufficient for all delayed work" as
unproven in general.

---

## 4. The gate-A2 shape, measured directly

`probe3.c` is the case that actually answers the question. A `Task` parks itself on
`withUnsafeContinuation`; a *separate, unrelated pthread* — standing in for an I/O
completion — resumes that continuation; the pinned thread drains:

```text
[c] main tid=58826132
[c] run job=0x1050a5e10 on tid=58826132
[swift] body begin        tid=58826132
[swift] continuation parked tid=58826132
[c] job returned to tid=58826132
[c] resumer thread tid=58826140 resuming continuation
[swift] resume_saved called tid=58826140
[c] enqueue hook: job=0x1050a5e10 on tid=58826140
[c] resumer thread returned from resume on tid=58826140
[c] run job=0x1050a5e10 on tid=58826132
[swift] resumed v=42      tid=58826132
[c] drained 2 jobs on tid=58826132 done=1
```

**[PROVED]** The foreign thread's `resume(returning: 42)` did not run any Swift
continuation code — it enqueued and returned immediately. The value `42` was observed
by Swift code running on tid `58826132`, the pinned thread that started the work. A
`LockOSThread`-pinned Go thread in this position would block on its own queue and wake
with its own result, with no callback into Go at all. **[INFERRED, from the above plus
the already-established fact that `swift_job_run` establishes task context on whatever
thread runs it]** — the Go-side half is not measured here; this is C.

---

## 5. Why this is not automatically good news

The hook is **process-global**. Installing it does not give a thread its own private
executor; it makes that thread (or a pool we manage) the *only* global executor for the
entire process, for all Swift code in it, including any Swift the host application
brought along. Concretely:

- Everything Swift enqueues globally is serialized behind our drain loop. Any Swift
  library in the process that assumes the global concurrent executor has real
  parallelism now does not have it, unless we implement a multi-threaded drain — at
  which point we have written a scheduler and must get its priority, escalation, and
  fairness behavior right. **[INFERRED, from the hook being a single process-wide
  function pointer]**
- Nothing arbitrates two owners. A library that installs the hook and a host that
  installs the hook cannot coexist; last writer wins, and the loser's jobs vanish.
  **[INFERRED, same premise]**
- If the drain thread stops draining while jobs are queued — a Go goroutine parked, a
  panic unwinding past the loop, a `LockOSThread` thread exiting — the tasks are simply
  never run and nothing reports it. **[INFERRED]**
- The hook is `SWIFT_UNLIKELY`-checked on every enqueue **[READ]**, so it can be
  installed at any time, but jobs enqueued before installation are already gone to
  Dispatch and will never appear in our queue. **[INFERRED, from the dispatch site]**
- I measured a single task on a single thread with no contention, no priority
  variation, and no actor isolation. Actor-isolated work goes through
  `swift_task_enqueue` to a serial executor, not `enqueueGlobal`, and I did not measure
  it at all.

None of these makes the mechanism wrong. They make it a *scheduler-ownership* decision
rather than a *binding* decision, and it should be taken as one.

---

## 6. What I did not prove

- Anything about Go. No Go code was written or run; the pinned thread was a C `main`
  thread, not a `LockOSThread` M.
- Actor-isolated tasks, `@MainActor`, and custom serial executors — untouched.
- Multi-threaded draining, priority, and escalation.
- `swift_task_immediate`, which the brief named as the simpler fallback. I read its
  implementation (`Actor.cpp:2630-2650`) and it does `ActiveTask::swap` +
  `swift_job_run` + `_swift_task_setCurrent` inline on the caller **[READ]**, so it
  runs a task's *first* segment on the calling thread — but it says nothing about
  where a *resumption* lands, which is the whole question, and the hook probe answers
  that more completely. I did not run it.
- Whether hooking `enqueueGlobal` alone suffices for `enqueueGlobalWithDeadline` work
  in general (see §3).
- arm64e ptrauth on the hook function pointer.

## Implications for other specs

- `docs/specs/concurrency.md` — if it states or implies that a suspended task's
  resumption necessarily lands on a Dispatch pool thread and therefore requires a
  callback into Go, that is true *only under the default executor* and should be
  qualified. The parent session should decide the wording; I changed nothing.
- `docs/specs/async-probe-2026-08-07.md` §"What I did not prove" lists suspension
  survival as the biggest open risk. This report does not close that (it measures
  thread identity, not trampoline survival), but it removes "the result lands on a
  thread we do not control" from the list of reasons a blocking completion is
  impossible.
- No verdict was changed and no binding was added.
