# swiftgo: Concurrency — `async` and Actors

Status: Draft. Companion to [`spec.md`](spec.md); expands the `async` non-goal in §12.
Target: macOS arm64 (primary), amd64 (unmeasured).

---

## 1. Position

`async` and actor-isolated declarations are **out of scope for v1**. This document records what is actually known, so the boundary is a measured refusal rather than an omission, and so a later attempt starts from evidence.

Two facts fix the shape of the problem:

- **The Swift task context is passed in `x22`** on arm64. This is measured. It is a third dedicated register beyond the `x20`/`x21` pair in `spec.md` §2.
- A sibling project reached `async` and actor declarations **only** through Swift-compiled blocking adapters (`@_cdecl` wrappers that `await` internally). Under `spec.md` §1 those adapters are unavailable to swiftgo.

---

## 2. Why `x22` is not enough

Supplying `x22` would let a call be *made*. It would not make the call *correct*, because an `async` function does not run to completion on the caller's stack.

A Swift `async` function is a coroutine. Calling it requires:

| Requirement | What it means |
|---|---|
| A task | An allocated `Task` with its own context and priority |
| An executor | Somewhere for suspended work to resume — a global concurrent executor, or an actor's serial one |
| Continuation state | A resume function and an async frame; the callee may return before completing |
| A caller that can suspend | Go has no equivalent; a goroutine cannot become a Swift continuation |

The last row is the real obstacle. Even with the register correct, there is no meaningful Go caller for a function that suspends: the natural mapping is a blocking call that waits for completion, which requires driving an executor from a Go thread.

---

## 3. Actors

Actor-isolated methods add a second requirement: the call must occur **on the actor's serial executor**, not merely with a task context. Entering an actor from outside means hopping to its executor and waiting.

Beyond the mechanism, correctness questions that a binding must answer and currently cannot:

- `@MainActor` isolation, where the executor is the main thread's run loop.
- Global actors other than `MainActor`.
- Reentrancy — an actor method may suspend and admit another call before returning.
- Concurrent calls from multiple Go goroutines into one actor.

---

## 4. What a v2 attempt would need to prove

In order. Each is a gate; none should be skipped because the previous one looked promising.

**A1 — Task creation from a non-Swift thread.** Allocate a Swift `Task` from Go and observe it exists. If no callable entry point supports this without compiled Swift, `async` is `needs-swift-shim` ([`reachability.md`](reachability.md)) and the effort stops here with a recorded answer.

**A2 — Blocking completion.** Drive an `async` function to completion from a Go thread and read its result, without a Swift adapter. Differentially verify against the same call from Swift.

**A3 — Executor hop.** Enter an actor's serial executor and invoke an isolated method. Assert mutual exclusion by calling concurrently from several goroutines and checking the actor's state is consistent.

**A4 — `@MainActor`.** Same, where the executor is the main thread. This interacts with Go's own runtime and thread management and may be the hardest case.

**A5 — Reentrancy.** An actor method that suspends, with a second call admitted meanwhile, producing the ordering Swift produces.

**A6 — Cancellation.** A cancelled task observed as cancelled on the Go side, with no leaked continuation.

Until A1 and A2 pass, every `async` or actor-isolated declaration gets the `async` verdict and is not bound.

---

## 5. Interaction with callbacks

Completion-handler APIs look like an escape hatch — a non-`async` function taking a callback, which [`callbacks.md`](callbacks.md) may be able to bind. Two cautions:

1. Many completion handlers on modern Apple APIs are the **compiler-generated** counterpart of an `async` declaration. Whether a callable symbol exists for the completion-handler form is a `dlsym` question, and it must be probed rather than assumed.
2. A completion handler is `@escaping` by nature. Everything in `callbacks.md` §5 applies — registry retention, pool bounds, and the requirement that generated callback bodies recover rather than panic across the boundary.

Where a completion-handler symbol does resolve, it is an ordinary callback binding and does **not** require anything in this document. That is the most likely near-term route to APIs that are otherwise `async`-only, and it is worth measuring during P4.

---

## 6. Verdicts

| Verdict | Condition |
|---|---|
| `async` | `async` declaration; no task or executor support |
| `actor-isolated` | Actor-isolated or global-actor-isolated method |
| `async-completion` | A completion-handler counterpart resolves via `dlsym`; bind as a callback |

Splitting `actor-isolated` from `async` matters for the P4 report: they have different unblock paths, and conflating them hides which one a framework actually needs.

---

## 7. Open questions

1. Is there an executor entry point callable from a non-Swift thread, or does driving one require compiled Swift?
2. Does `x22` carry the task context for **all** `async` entry points, or only the direct form?
3. For an `async` declaration, does the compiler also emit a completion-handler symbol in the dylib, or is that form synthesized only for Objective-C interop?
4. Can a Go thread be made to look enough like a Swift executor thread to be safe, or does the runtime require thread-local state Go cannot supply?
5. How does actor reentrancy interact with a Go caller blocked waiting for completion — is deadlock possible, and is it detectable?

Question 3 is the highest-value one: an affirmative answer routes a large amount of modern Apple API through `callbacks.md` instead of this document.

---

## 8. Provenance

`x22` as the task-context register, and the blocking-adapter approach, derive from `tmc/ffi`, `examples/swiftadvanced` — `advanced_asyncValueBlocking` and `advanced_actorAddBlocking`, both `@_cdecl` wrappers using `await` internally. That README states the direct async entry "needs Swift task context in `x22` and is deliberately not called." `-enable-library-evolution`, darwin/arm64, 2026-08-05. See `spec.md` §13.
