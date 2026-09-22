# swiftgo: runtime ownership contract

2026-09-21. Session FCF3C337. DRAFT -- for review, not yet implemented.
REVISED after review: §4's reachability direction was corrected and §5's
use-after-free claim withdrawn. The borrow scan is scoped to its recognized
pattern. Failure disposition in §7 and V11 remains open pending analysis of
the actual destruction failure paths; unpin-and-quarantine is not adopted.

The artifact requested by `swiftgo-consumer-api-review-2026-09-21.md`. It
specifies the ownership model that decisions 2 and 8 resolve into, and is meant
to drive implementation and focused verification.

Companions: `swiftgo-consumer-api-decisions-2026-09-21.md` (decisions),
`swiftgo-consumer-api-open-questions-2026-09-21.md` (review index),
`swiftgo-consumer-api-guidance-2026-09-21.md` and
`swiftgo-consumer-api-review-2026-09-21.md` (two review rounds).

Tags: *measured* = re-derived from source this session. *inferred* = reasoned
from source, not run. *specified* = a decision this document is making.

---

## 0. What this fixes

*Measured.* `URL.value` is a pointer, so `u2 := *u` aliases one `ManagedValue`.
After `u.Close()`, `u.value` is nil but `u2.value` still points at the destroyed
value, whose `ptr` is nil. `u2.check()` tests only `v.value == nil` and passes,
so the call reaches Swift with a **null receiver address** -- an invalid foreign
call, with a possible crash. `check` validates the wrapper's pointer and never
the pointee's state, so it is blind to this by construction.

The severity of that call is not established; source inspection gives the
invalid address only. That is sufficient reason to fix it (per review) and the
crash demonstration is deferred (see §7).

---

## 1. Placement

*Specified.* Lifetime ownership is a **runtime responsibility, implemented
once** in `swiftruntime`. The generator does not emit an owner type per Swift
type.

Two placements express the same architecture and the choice between them is an
implementation detail, deliberately left open here:

- a common owner type wrapping `ManagedValue`; or
- `ManagedValue` refactored to reference separate destruction state.

CORRECTION to `swiftgo-consumer-api-open-questions-2026-09-21.md` §Q1. That
document claimed one working cleanup target/argument combination. The claim
silently assumed today's `ManagedValue` field layout. It is an implementation
detail and may change, so option B there is not a permanent rejection of
cleanup. What survives is the constraint in §4, not the conclusion drawn from it.

---

## 2. States

*Specified.* A wrapper is in exactly one state.

| state | meaning | calls into Swift | Close |
| --- | --- | --- | --- |
| `invalid` | nil wrapper, or zero value never constructed | rejected | no-op, nil error |
| `live` | storage initialized, owned by this lifetime | permitted | destroys, -> `closed` |
| `consumed` | ownership transferred out (consuming call) | rejected | no-op, nil error |
| `closed` | lifetime ended; successful release completed, or failure disposition pending under §7 | rejected | no-op, nil error |

Rules:

- Every non-`live` state is rejected **before** entering Swift. This is the whole
  point of the contract.
- `consumed` and `closed` are separate internal states. They **need not** be
  separate public closed states; per review, add a public distinction only where
  it governs a transition or a diagnostic. Use-after-transfer and
  use-after-close are different programmer errors, so a distinguishing
  *diagnostic* qualifies under that rule and is the expected use.
- `Destroy` and `Discard` both end the caller's right to the storage, and run
  different release actions: `Discard` does not run the destroy witness
  (*measured*, `swiftruntime/managed.go:195`).

**When transfer produces `consumed`** (*measured*). `Discard` serves two
distinct roles today and the contract separates them:

| trigger | what was owned | state | release action |
| --- | --- | --- | --- |
| a consuming transfer -- today, `TakeClassReference` (`managed.go:129`), which reads the class reference out and calls `mv.Discard()` | a live Swift value, ownership now held by the recipient | `consumed` | unpin, no witness |
| abandoning storage that was never initialized -- e.g. `readQueryItems` calling `value.Discard()` after a failed `InitializeCopy` | nothing | `closed` | unpin, no witness |
| successful `Destroy` | a live Swift value, released here | `closed` | witness, then unpin |

Failed destruction also invalidates the public lifetime. Its internal storage
disposition remains open under §7; `closed` does not prove native release.

Same release action for the first two, different meaning. The distinction is
diagnostic: use-after-transfer and use-after-close are different programmer
errors and get different messages. A consuming transfer must also disable any
later destruction of the transferred value -- that is what `consumed` encodes.

---

## 3. Aliasing

*Specified.*

- All copies of a Go wrapper **alias one lifetime**. Copying a wrapper copies no
  Swift value and grants no second ownership claim.
- `Close` through any alias invalidates **all** aliases.
- Repeated `Close`, through the same alias or another, is safe and returns nil
  after the first.
- Collection of one alias must not release storage reachable through another.
  This is what forces the cleanup target to be the shared lifetime rather than
  the wrapper (§4).
- `noCopy` remains on generated wrappers as a vet aid. It is **not** part of this
  contract's safety: vet is a linter, and the contract must hold for a copy that
  vet did not see.

---

## 4. The cleanup target and argument graph

*Measured.* `runtime.AddCleanup` panics if the cleanup function closes over its
own target:

    mcleanup.go:167  panic("runtime.AddCleanup: cleanup function closes over ptr,
                            cleanup will never run")

*Specified.* Two constraints, which any placement in §1 must satisfy:

1. **The target is the shared lifetime**, not the wrapper. A per-wrapper target
   violates §3: collecting one alias would release storage another alias reaches.
2. **Nothing reachable from the cleanup argument or function may reach back to
   the target.** The argument carries the release state -- buffer, pinner,
   metadata, initialized state -- and neither it nor the closure may reference
   the shared owner.

CORRECTED. An earlier version of this section said "the target does not retain
[the release state]", which is backwards. The owner **does** retain its release
state; that direction is ordinary and harmless, because reachability from the
target to the argument does not keep the target alive. The forbidden direction
is the reverse: if the release state or the cleanup closure reaches the owner,
the owner is never collected and the cleanup never runs.

    wrappers  ->  shared owner  ->  release state
    cleanup argument ----------->  release state
    (no path from the argument or the function back to the shared owner)

Consequence: the release state and the object whose collection triggers release
are **two allocations**. Which type holds which is §1's open choice.

*Specified.* Explicit `Close` and the backstop **share one release path**. There
is no second implementation of destruction.

---

## 5. Liveness across foreign calls

*Measured, and the current state is a baseline to preserve rather than a defect
to fix.*

WITHDRAWN. An earlier version of this section claimed `Append` leaves its
`[]*URLQueryItem` argument unprotected and would become "a use-after-free the
moment cleanup exists". That is not supported by the source.
`makeQueryItems` (`foundation.gen.go:36338`) copies each element into an
independently owned array through the type's copy witness and then calls
`runtime.KeepAlive(items)`. The wrappers must survive the **copy**, not the
later `Execute`, and they do. `Append` holds the owned array past `Execute`
through its deferred release. The claim is withdrawn.

**The audit the review asks for, run.** It has to distinguish a **direct borrow**
-- a parameter whose own storage pointer reaches the foreign call -- from an
**independently owned copy**, where only the copy needs to outlive the call.
Scanning the generated package with `go/ast` for parameters matching
`<p>.value.Pointer()` inside a function that calls `.Execute(`:

    recognized direct-borrow sites: 12 (kept alive: 12, not: 0)

Calibrated against a known positive, because a zero here is this project's named
bug class: deleting a single `runtime.KeepAlive(a0)` in a scratch copy moves the
result to 11 kept / 1 not and names the site (`SetResourceValues(a0)`). The zero
is a measurement for this pattern, reported by the originating audit; this
review did not re-run the scan. It is not complete proof of borrowing safety.
Aliases, helper-mediated calls, other foreign-call forms, and whether KeepAlive
executes after the final use on every relevant control-flow path require
separate coverage. Finding both expressions in a function is not enough.

*Specified.* The required invariant; the scan above supplies bounded evidence
toward it:

- Every **direct borrow** keeps its parameter alive across the foreign call.
- Every **owned copy** keeps the source alive across the copy, and the copy
  itself alive until its own release.
- `KeepAlive` protects the shared lifetime through the final use, receiver and
  borrowed arguments alike.
- The code image and any metadata the destroy witness needs remain valid through
  destruction.

*Specified.* Preserve the recognized sites with a **gate** in the ownership
change: run the scan with its calibration over the generated packages, and
record its scope and exclusions. Supplement it with coverage of the cases above
and runtime liveness checks. There is no demonstrated repair in the Append
example. Missing KeepAlive may escape existing tests; the scan alone does not
establish that every emitter satisfies the invariant.

## 6. Concurrency boundary

*Specified.* This contract does **not** make concurrent use safe, and must not
be read as doing so.

- The existing prohibition on concurrent use of one value stands, including
  `Close` through another alias concurrent with a call.
- A mutex or atomic closed flag would not fix it: a method that passes the state
  check and then enters Swift can still race a concurrent `Close`. The check and
  the foreign call are not one atomic step.
- What the contract **does** guarantee is single-goroutine correctness in the
  presence of the collector: a cleanup must not fire during a live foreign call
  on any alias (§5).

Concurrency restrictions are documented at the wrapper level, aliases included.

---

## 7. Error disposition and diagnostics

*Specified.*

- `Close` returns its error, as today.
- Backstop failures report through a **shared runtime diagnostic path** that
  tests can observe. No per-framework reporting API is generated.
- A successful backstop release does not log on every collection.
- A **failed** destruction attempt is not silently retried. The value moves to
  `closed` and the failure is reported once. Whether native execution began must
  be established for each failure class, not assumed.

**Storage disposition after a failed destruction: OPEN.** Source inspection of
`ManagedValue.Destroy` (`managed.go:155`) confirms that it clears initialized
state, unpins, nulls ptr and drops buf even when `Type.Destroy` returns an error.
That establishes current storage handling, not a partially executed witness or
an outstanding native pointer into the buffer.

Current `Type.Destroy` (`swiftruntime.go:678`) returns errors for a missing VWT
or destroy entry **before invoking the witness**. It calls `swiftcall.Call`
without examining its results, then returns nil. The analysis must therefore
cover call-layer error handling as well as these pre-call failures. A returned
error representing partially completed destruction has not been established.

WITHDRAWN. The proposed unpin-and-quarantine policy was premature:

- Retaining the complete release state also retains the pinner. A reachable
  pinned quarantine does not inevitably cause a pinner-leak panic; the argument
  used to reject that option confused retained state with abandoned state.
- Reachability prevents reclamation but does not replace pinning's address-
  stability guarantee. If native code can retain the buffer address, unpinning
  requires its own justification even when Go retains the allocation.
- Retaining every failed allocation indefinitely is not bounded. Any bounded
  quarantine needs an explicit overflow policy consistent with its guarantees.

Before choosing storage disposition, classify each supported failure by whether
native execution began, whether release completed, and whether native code can
still reference the storage. Specify buffer/pinner retention, diagnostics, and
resource limits for each class. Do not introduce quarantine based on an assumed
partial-destruction failure. Cleanup admission remains blocked on this analysis
and the resulting V11 checks.

- Closed-value and unavailable-member failures are **matchable** (`errors.Is`
  against exported sentinels), and native error identity is retained where
  available. No caller-facing behaviour depends on localized text.

---

## 8. Verification plan

Cleanup is **not admitted** until each item below is demonstrated. A callback
counter alone does not prove native release.

| # | what must be shown |
| --- | --- |
| V1 | the Swift reference is released exactly once -- evidenced natively, not by counting cleanup invocations |
| V2 | explicit `Close` followed by GC does not double-release |
| V3 | uninitialized storage is handled |
| V4 | `consumed` storage is not released again by the backstop |
| V5 | a copied wrapper does not lose storage when another alias is collected |
| V6 | continued use is safe while GC runs |
| V7 | the cleanup retains buffer, pinner, metadata and initialized state **without** retaining its target |
| V8 | `KeepAlive` covers receiver and borrowed arguments through final use (§5) |
| V9 | any thread or executor constraint of the destroy witness is known and respected |
| V10 | a failed destruction reports once, through the shared path, and is not retried |
| V11 | OPEN: classify actual destruction and call-layer failures; choose and verify storage/pinning disposition for each class, including resource limits if retention is used |
| V12 | the §5 scan runs over the generated packages with its calibration and zero unkept recognized borrows; scope/exclusions are recorded and alias, helper, and control-flow cases receive separate coverage |

Governing contract: https://go.dev/src/runtime/mcleanup.go

**The regression tooth for §0**, independent of cleanup: closing one wrapper
causes a call through a copy to return `ErrClosed` **before** foreign execution.
That is the essential property; a crash demonstration is not a prerequisite.

*Deferred by decision.* A subprocess test containing the unsafe pre-fix baseline
may be added if that evidence is wanted. Sequenced after the fix, it records the
post-fix behaviour only; whether the baseline was exercised or merely inspected
is recorded honestly either way.

**Loader tests** exercise a fresh private loader instance. They do not reset a
production singleton between tests, and an internal constructor seam is
preserved for them.

---

## 9. What this contract does not cover

- Async / `AsyncSequence` lifetime, cancellation and context. A later contract.
- Image unloading. An exported handle does not imply unloading is safe or
  supported; path discovery, retry and unloading stay distinct concerns.
- Semantic adapters. Designed against admitted native operations once they exist.
