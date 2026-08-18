# swiftgo — async and actors

Status: draft. Companion to the main specification.
Target: macOS arm64 measured; amd64 unmeasured.

## 1. Position

Async and actor-isolated declarations are out of scope for a first release.
This document records what is actually known, so the boundary is a measured
refusal rather than an omission, and so a later attempt starts from evidence.

Two facts fix the shape of the problem.

The Swift task context is passed in a fourth dedicated register, x22 on arm64.
This is measured. It is beyond the self and error registers the specification
describes.

A fixture suite reached async and actor declarations only through compiled
blocking adapters that awaited internally. Under the project's premise those
adapters are unavailable.

## 2. Why the register is not enough

Supplying the task register would let a call be made. It would not make the
call correct, because an async function does not run to completion on the
caller's stack.

A Swift async function is a coroutine. Calling it requires a task with its own
context and priority; an executor where suspended work resumes, either the
global concurrent one or an actor's serial one; continuation state, since the
callee may return before completing; and a caller that can suspend.

The last is the real obstacle. Even with the register correct, there is no
meaningful Go caller for a function that suspends. The natural mapping is a
blocking call that waits for completion, which requires driving an executor
from a Go thread.

## 3. Actors

Actor-isolated methods add a second requirement: the call must occur on the
actor's serial executor, not merely with a task context. Entering an actor from
outside means hopping to its executor and waiting.

Beyond the mechanism, correctness questions a binding must answer and currently
cannot: main-actor isolation, where the executor is the main thread's run loop;
global actors other than the main one; reentrancy, since an actor method may
suspend and admit another call before returning; and concurrent calls from
several goroutines into one actor.

## 4. What a later attempt must prove

In order. Each is a gate; none should be skipped because the previous one
looked promising.

A1, task creation from a non-Swift thread. Allocate a Swift task from Go and
observe that it exists. If no callable entry point supports this without
compiled Swift, async is needs-swift-shim and the effort stops here with a
recorded answer.

The recorded answer is that it does not stop here. An async function was
called and its result observed from hand-written C and arm64 assembly, with no
Swift on the call path: only `dlsym`, the exported `Tu` async function pointer,
and public runtime entry points. So async is not needs-swift-shim, and the
question A1 exists to settle is settled.

That was proved in C, not in Go, and it is the beginning of the work rather
than the end of it. Three things stand between it and a binding: delivering a
result back to Go needs a completion mechanism, and the task allocator's stack
discipline was not right in the probe. A third was listed here — that the Go
scheduler migrates goroutines between threads while the current task lives in
thread-local storage — and it has since been measured away; see section 7,
question 4. The register story is smaller than this document assumed: there is
exactly one extra register, x22, and no task or executor register. The current
task comes from `swift_task_getCurrent`, which reads pthread key 103.

A2, blocking completion. Drive an async function to completion from a Go thread
and read its result, without an adapter. Differentially verify against the same
call from Swift. Still open, but not for the reason this document long
assumed. Thread migration is not the obstacle — see section 7, question 4. The
obstacle is that a suspending callee returns nothing to its caller and delivers
its result on a thread Go did not create, so A2 needs a way to be signalled
from such a thread. Under the default executor that is the callback tier's
problem, which makes A2 dependent on it.

That qualification is load-bearing: it holds under the default executor, and
the executor is replaceable. `swift_task_enqueueGlobal` is a hooked entry point
whose hook variable is exported, and a process that installs the hook receives
every globally enqueued job and may run each with `swift_job_run` on a thread of
its choosing. Measured in C: a task parked on a continuation, resumed by an
unrelated pthread, ran every line of its body — before and after the suspension
— on the one pinned thread, with the resuming thread only enqueuing. The same
held across `Task.sleep`. See `executor-donation-2026-08-07.md`.

So A2 has two possible shapes, and they are not the same size. Under the
default executor it needs the callback tier. Under a hook it needs no callback
at all, and instead needs swiftgo to become the process's global executor —
serializing every other Swift consumer in the process behind our drain loop,
with no arbitration between two would-be owners. That is a scheduler-ownership
decision, not a binding decision, and this document does not take it.

A2 has since passed, and by a third shape neither of those. It needs no
callback tier and no hook: the caller writes its own resume funclet, and that
funclet delivers into Go from the Dispatch pool thread the runtime chose, with
nothing registered with the Go runtime — the same way swiftclosure's escaping
callbacks already arrive on foreign threads. The two paragraphs above are left
as they were written; the sentence that reads as "A2 is blocked on the callback
tier" is the one this correction replaces. See
`a1-async-completion-2026-08-17.md`.

A3, executor hop. Enter an actor's serial executor and invoke an isolated
method. Assert mutual exclusion by calling concurrently from several goroutines
and checking the actor's state stays consistent.

A4, main-actor isolation. As A3, where the executor is the main thread. This
interacts with Go's own runtime and thread management and may be the hardest
case.

A5, reentrancy. An actor method that suspends, with a second call admitted
meanwhile, producing the ordering Swift produces.

A6, cancellation. A cancelled task observed as cancelled on the Go side, with
no leaked continuation.

Until A1 and A2 pass, every async or actor-isolated declaration gets its
verdict and is not bound.

## 5. Interaction with callbacks

Completion-handler APIs looked like an escape hatch: a non-async function
taking a callback, which the callback work may be able to bind. They are not.
This has now been probed rather than assumed, and the answer is no.

The compiler emits a completion-handler entry point only for a declaration
marked `@objc` on an NSObject subclass, and the symbol it emits is local:

    0000000000000de8 t _$s11probeverify4ObjCC5fetchyS2iYaFTo

Lowercase `t`. `dlsym` cannot find it; it is reachable only through the
Objective-C runtime by selector. For an ordinary async declaration no such
thunk exists at all. The native async function, by contrast, is global, as is
its `Tu` async function pointer.

The printed interface does not mention the completion-handler form either, so
`Classify` has nothing to key on: it is invisible at the level swiftgo parses.
Across this SDK, 78 arm64e interfaces contain `async` and 17 mention
`completionHandler` anywhere, so the shape is not broadly available even where
it exists.

Reaching one would require `objc_msgSend` with a block argument, which means
synthesising an Objective-C block from Go — a capability swiftgo does not have
and which section 6 refuses. The native path needs none of that. The
completion-handler route is strictly harder and strictly narrower, and is not
worth pursuing.

A completion handler is escaping by nature, so everything in Callbacks about
registry retention, pool bounds, and recovering rather than panicking across
the boundary would apply to any future attempt.

## 6. Verdicts

    async              async declaration; no task or executor support
    actor-isolated     actor or global-actor isolated method

Separating the second from the first matters for the coverage report. They have
different unblock paths, and conflating them hides which one a framework
actually needs.

`async-completion` was declared for a path that does not exist. The thunk is
local, the interface does not print it, and reaching it would need an
Objective-C block synthesised from Go. Nothing could ever assign it, so it has
been deleted; this record is what explains why it went, rather than the
constant standing as work that looks pending.

## 7. Open questions

Answers below distinguish what resolved through `dlsym` after `dlopen` of
`libswiftCore.dylib` from what did not. A symbol that does not resolve is not a
design choice to be made later; it is a route that is closed.

1. Is there an executor entry point callable from a non-Swift thread, or does
   driving one require compiled Swift?
   **Status**: *Reachable, unbuilt, and there are more entry points than
   expected*. `swift_task_enqueue`, `swift_task_enqueueGlobal`,
   `swift_job_run`, `swift_task_create`, `swift_continuation_init`,
   `swift_continuation_await` and `swift_continuation_resume` all resolve. So
   do two that bear directly on question 4: `swift_task_immediate`, whose
   implementation runs a job inline on the calling thread when it is already
   on the right executor (`Actor.cpp:2635`), and
   `swift_task_donateThreadToGlobalExecutorUntil`, which is the shape a
   thread-locked Go caller would want.

   Donation has since been measured and it does not work on Darwin. The symbol
   resolves and is callable, but the shipping implementation traps at
   `ExecutorImpl.swift:48` with "Global executor does not support thread
   donation": the loop the doc comment describes is compiled only into the
   cooperative executor, and Darwin's default executor is not a
   `RunLoopExecutor`. The condition function is never polled once. What works
   instead is hooking `swift_task_enqueueGlobal` and draining with
   `swift_job_run`; see `executor-donation-2026-08-07.md` and question 4.
2. Does the task register carry the context for all async entry points, or only
   the direct form?
   **Status**: *Swift Concurrency ABI Spec / Unimplemented in swiftcall*. `x22` carries the `AsyncTask` context pointer for async function entry points under the Swift async ABI, but `swiftcall` assembly does not touch `x22`.
3. For an async declaration, does the compiler also emit a completion-handler
   symbol in the library, or is that form synthesized only for Objective-C
   interoperation?
   **Status**: *Swift Compiler Design*. Completion handlers are synthesized only for `@objc async` declarations. Pure Swift async declarations emit only async frame entry points.
4. Can a Go thread be made to look enough like a Swift executor thread to be
   safe, or does the runtime require thread-local state Go cannot supply?
   **Status**: *Answered, and the answer is that this was the wrong worry.*

   An earlier revision of this entry called the thread-local task a wall,
   because `_swift_task_setCurrent` does not resolve. That was wrong twice.

   The function exists — `stdlib/public/Concurrency/Actor.cpp:314`, declared
   in the internal `TaskPrivate.h` — and is simply not exported. But it is one
   line over `ActiveTask::swap`, and `ActiveTask` is a thread-local at
   `tls_key::concurrency_task`, which `Threading/Impl/Darwin.h` maps to
   `__PTK_FRAMEWORK_SWIFT_KEY3`, a statically reserved pthread key: 103.
   Measured from Swift calling into C, inside a task and outside one,
   `pthread_getspecific(103)` and `swift_task_getCurrent()` agree in both
   cases. `pthread_setspecific` is public. So the current task is readable and
   writable from Go without any Swift export.

   The second error was assuming a resuming thread needs to carry state at
   all. It does not. `swift_job_run` establishes the whole context itself:
   `ExecutorTrackingInfo::enterAndShadow` writes a stack-local tracker into
   the executor key and saves whatever was there, and
   `taskInvokeWithExclusionValue` does `ActiveTask::swap(task)` on entry,
   unconditionally replacing whatever the thread held. A pool thread that has
   never seen Swift is established the same way as one that has.

   What this leaves is a different problem, and a smaller one.
   `runtime.LockOSThread` protects the outbound leg, which is all it needs to
   protect. On suspension, `swift_task_switch` clears the current task and
   enqueues to libdispatch (`Actor.cpp:2619`), so the calling thread returns
   immediately with nothing and the result arrives later on a pool thread.
   Blocking completion is therefore a completion-signalling problem, not a
   thread-identity one: something must reach Go from a thread Go did not
   create. That is the callback tier, not this document.

   One invariant to carry forward if a task is ever driven from Go: after the
   funclet returns, the runtime asserts `ActiveTask::get() == nullptr`, on the
   grounds that a task clears itself before suspending. It is an assert, so a
   release build is silent when it does not hold.
5. How does actor reentrancy interact with a Go caller blocked waiting for
   completion — is deadlock possible, and is it detectable?
   **Status**: *Architecture Risk*. Blocking a Go goroutine on a channel waiting for an async Swift callback running on a single-threaded actor can deadlock.

Question 3 is the highest-value one. An affirmative answer routes a large
amount of modern Apple API through the callback work instead of this document.

## 8. Provenance

The task register and the blocking-adapter approach derive from fixtures built
with library evolution enabled on macOS arm64, 2026-08-05. Those fixtures await
only inside compiled adapters; no direct async entry was ever called. See the
main specification's provenance section.
