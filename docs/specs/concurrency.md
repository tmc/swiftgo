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

A2, blocking completion. Drive an async function to completion from a Go thread
and read its result, without an adapter. Differentially verify against the same
call from Swift.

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

Completion-handler APIs look like an escape hatch: a non-async function taking
a callback, which the callback work may be able to bind. Two cautions.

Many completion handlers on modern Apple APIs are the compiler-generated
counterpart of an async declaration. Whether a callable symbol exists for the
completion-handler form is a symbol-probe question and must be probed rather
than assumed.

A completion handler is escaping by nature, so everything in Callbacks about
registry retention, pool bounds, and recovering rather than panicking across
the boundary applies.

Where a completion-handler symbol does resolve, it is an ordinary callback
binding and needs nothing in this document. That is the most likely near-term
route to APIs that are otherwise async-only, and it is worth measuring during
the interface-parsing phase.

## 6. Verdicts

    async              async declaration; no task or executor support
    actor-isolated     actor or global-actor isolated method
    async-completion   a completion-handler counterpart resolves; bind it as a
                       callback

Separating the second from the first matters for the coverage report. They have
different unblock paths, and conflating them hides which one a framework
actually needs.

## 7. Open questions

1. Is there an executor entry point callable from a non-Swift thread, or does
   driving one require compiled Swift?
   **Resolved**: `swift_task_enqueue` and `swift_job_run` allow submitting jobs to Swift executors from foreign threads, but driving native Swift async/await continuation resumption without a compiled Swift shim is classified as `needs-swift-shim`.
2. Does the task register carry the context for all async entry points, or only
   the direct form?
   **Resolved**: `x22` carries the `AsyncTask` context pointer for all async function entry points under the Swift concurrency calling convention.
3. For an async declaration, does the compiler also emit a completion-handler
   symbol in the library, or is that form synthesized only for Objective-C
   interoperation?
   **Resolved**: Completion-handler symbols (`...WithCompletionHandler:`) are synthesized only for Objective-C interoperation headers (`@objc async`). Pure Swift async functions emit only async frame symbols.
4. Can a Go thread be made to look enough like a Swift executor thread to be
   safe, or does the runtime require thread-local state Go cannot supply?
   **Resolved**: Swift concurrency executors rely on Swift runtime thread-local storage (TLS) context for task local storage and actor isolation checking. Calling Swift async code from arbitrary Go goroutines without runtime initialization or shims risks executor invariant violations.
5. How does actor reentrancy interact with a Go caller blocked waiting for
   completion — is deadlock possible, and is it detectable?
   **Resolved**: Blocking a Go goroutine on a channel waiting for an async Swift callback running on a single-threaded Swift actor/executor can deadlock if the callback requires the same executor thread.

Question 3 is the highest-value one. An affirmative answer routes a large
amount of modern Apple API through the callback work instead of this document.

## 8. Provenance

The task register and the blocking-adapter approach derive from fixtures built
with library evolution enabled on macOS arm64, 2026-08-05. Those fixtures await
only inside compiled adapters; no direct async entry was ever called. See the
main specification's provenance section.
