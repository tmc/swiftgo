# C2b — the context's copy and destroy hooks, and cancellation relative to Close

Status: implemented-dirty (2026-08-16, branch `main-pi-session`). Not
committed. Repaired after review: the `go vet` figure was a false measurement
and is corrected and re-measured below, the four undisclosed diagnostics in
`escapingcontext_darwin_arm64_test.go` are enumerated in the
changed-expectations table, and the two holes the review disclosed — the
ungated `swift_deallocObject` obligation and the missing refusal in
`Escaping.Context` — are gated here rather than deferred to C2c.

Slice: C2a lends an escaping closure with a reference-counted context and
proves the callee retains it. It does not answer the other half. When Swift
*copies* the closure, what happens to the context? When Swift lets go of the
last reference, does the Go side ever learn? And what does Close mean while a
callee still holds the thing being closed?

Built on C2a (`b36f2005c4c4f9278cf566582289c47b9ca8f203`). C2a's measurements
are not re-derived: the thick closure is two words, the invocation function is
entered with the context in x20, and the callee retains the context.

## What is refused, by name

- **Foreign-thread callbacks.** Nothing here is invoked or released from a
  thread the Go runtime has not seen. Every retain, release and destroy in
  this slice happens inside a Swift call this process made from a goroutine.
  A callee that releases a context from its own thread would reach
  `destroyContext` on that thread, and that is not measured here. **C2c.**
- **Generated `Binding` controls.** No SwiftUI control lends an escaping
  closure in this slice, and the generator still refuses an escaping
  function-type parameter. **C2c.**
- **Escaping closures in generated bindings.** Unchanged. **C2c.**
- **Shapes other than `() -> Int`.** Unchanged from C2a.
- **A callee that over-releases the context.** Still outside the contract,
  and now it is worse in one specific way, disclosed below under *What the
  destroy hook does not cover*.
- **Weak and unowned references to the context.** No gate here takes one, and
  the destroy hook is the strong-count hook only.

## The answer C2a could not give

C2a's context was `swift_allocBox($sSiN)`. A box is a real heap object with a
real destructor, and that destructor belongs to `libswiftCore`: when the last
reference goes the runtime frees the box and **nothing in Go is told**. Every
question this slice asks — did the copy balance, is the context still alive
when a revoked invocation arrives, is it safe to exit — needs the Go side to
know, and with a box it cannot.

So the context is no longer a box. It is a heap object whose *metadata this
package owns*, and the destroy function in that metadata's header is a Go
func.

[PROVED] The metadata is copied, not invented.
`TestContextMetadataDiffersFromABoxOnlyInDestroy` allocates a real `Box<Int>`,
reads the metadata pointer out of its first word, and compares this package's
metadata to it word for word over the ten words the clone spans — four before
the metadata pointer and six after. Exactly one word may differ, at offset
−16, and that is the destroy function. From the run:

```
metadata -32: box 0x00000001f8c5ad70 ours 0x00000001f8c5ad70
metadata -24: box 0x0000000000000000 ours 0x0000000000000000
metadata -16: box 0x000000019cb6922c ours 0x00000001008454d8   <- destroy
metadata  -8: box 0x0000000000000000 ours 0x0000000000000000
metadata  +0: box 0x0000000000000500 ours 0x0000000000000500   <- kind
metadata  +8: box 0x0000000000000010 ours 0x0000000000000010
metadata +16: box 0x00000001f8c55858 ours 0x00000001f8c55858
metadata +24..+40: zero, both
```

Addresses in that table are of this run only and do not reproduce; what
reproduces, and what the gate asserts, is that the set of differing offsets is
exactly `[-16]`. The kind word (`0x500`) and the value-witness word (null) are
`libswiftCore`'s own values for a box, carried over rather than chosen — a
null value-witness table is what a box metadata actually has, so this package
is not shipping a degenerate one.

The clone lives in `malloc` memory, not Go memory: the Swift runtime stores
the metadata pointer inside every object made from it, and a Go pointer handed
to Swift is neither pinned nor legal.

## Which runtime entry points are actually called

Measured, not read off the ABI.

**The copy is `swift_retain`, and there is no copy hook.** [PROVED] The probe
declaration is

```swift
@inline(never)
public func c2bCopyAToB() { slotB = slotA }
```

`objdump -d --disassemble-symbols='_$s11c2aescaping11c2bCopyAToByyF'` shows the
copy delegating to the outlined copy of `Optional<() -> Int>`, and that
outlined function is where the reference is taken. Cited by symbol and
pattern, because the install-name length moves `__TEXT` between builds:

```
_$s11c2aescaping11c2bCopyAToByyF:
    bl   <_$sSiIegd_SgWOy>        <- outlined copy of the Optional closure

_$sSiIegd_SgWOy:                  <- the outlined copy
    cbz  x0, <return>             <- nil Optional: nothing to retain
    ldr  x0, [sp, #0x8]           <- the context word of the closure
    bl   <__stubs entry>          <- and the entry point is:

_$sSiIegd_SgWOe:                  <- the outlined consume, for the old value
    cbz  x0, <return>
    ldr  x0, [sp, #0x8]
    bl   <__stubs entry>
```

The two stub entries are named by `otool -Iv`'s indirect-symbol table for
`__TEXT,__stubs`, which is the oracle rather than the disassembler's
best-effort label (`objdump` prints every stub as `_swift_retain+<offset>`,
which is wrong for three of the four):

```
$ otool -Iv libc2b.dylib          # addresses elided: they do not reproduce
Indirect symbols for (__TEXT,__stubs) 4 entries
address            index name
...148    40 _swift_beginAccess
...154    41 _swift_endAccess
...160    42 _swift_release      <- the one _$sSiIegd_SgWOe calls
...16c    43 _swift_retain       <- the one _$sSiIegd_SgWOy calls
```

So: copying a closure calls **`swift_retain`** on the context word; dropping
one calls **`swift_release`**. There is no third entry point, and the metadata
header this package writes has no slot for one — a copy has nothing per-object
to call. That is the finding, and it is why this slice's copy gate is a
balance gate and not a hook gate.

**The destroy is the metadata's destroy function, and it reaches Go.**
[PROVED] `TestEscapingDestroyHookFires` is the anti-vacuity gate. It asserts
nothing about what the hook does — only that the runtime calls it, exactly
once, at the release that takes the strong count to zero, and that nothing
called it before. Its Rule 3 row is the strongest one in the ledger: restoring
C2a's plain `swift_allocBox` context leaves the object correct in every other
way and the gate goes **RED**, because no hook reaches Go at all.

The hook is called synchronously, inside the Swift call that performed the
last release: `TestEscapingContextOutlivesCloseUntilSwiftDestroysIt` reads the
destroy count immediately before and after `c2aClearA()` and requires it to
advance by exactly one across that call.

## The retain/release balance across copy and destroy

[PROVED] `TestEscapingCopyRetainsTheContext` walks the whole life of one
context and reads `swift_retainCount` of the exact object at every step:

| step | strong count | destroys |
| --- | --- | --- |
| lent | 1 | 0 |
| installed in `slotA` | 2 | 0 |
| `c2bCopyAToB()` — Swift copies it into `slotB` | 3 | 0 |
| `c2aClearA()` | 2 | 0 |
| `c2aClearB()` | 1 | 0 |
| `Escaping.Close` | — (freed) | 1 |

The copy is also proved to be a copy of *this* closure and not something else:
the copy in `slotB` is invoked and answers 7, the lent func's value.

The destroy count is asserted to be zero at every step before the last. A
context freed while this package still holds a reference is exactly the
use-after-free this slice exists to rule out, and it is a failure of this gate
rather than a crash somewhere later.

## Cancellation, and the Close rule

**The rule.** `Escaping.Close` with a context the callee still holds
**revokes and succeeds**. It does not fail, it does not block, and it does not
free the context.

This is G2h's rule at this shape rather than an amendment to it. G2h says a
value whose handle is closed is *refused rather than destroyed*, that Close on
such a value reports nothing, and that a caller who wants the Swift storage
freed closes its values first. An escaping closure is the case where the
caller cannot: nothing in this process can make a callee drop a closure it
stored in a module-level variable. So Close ends the closure — the Go func is
unreachable from that moment, and an invocation is `ErrRevoked` — and leaves
the storage to the callee. Blocking would deadlock a program whose callee
never lets go; failing would give the caller an error it has no way to act on.

What the caller gets instead is a report, which is the part G2h did not have
to provide because its values had no second owner: `Escaping.Destroyed` and
`EscapingContextsLive`. A program that must not exit with a callee still
holding one of its closures can now see that it would.

[PROVED] `TestEscapingCloseWithAnOutstandingContextSucceeds` runs Close on
another goroutine and fails if it has not returned within ten seconds; its
Rule 3 row inserts a wait loop into Close and the gate goes RED on that
deadline. The same gate holds that three Closes release once — the strong
count is still 1 afterwards — and that a fourth Close, *after* the context has
been destroyed, does not release freed memory.

**Safety is asserted, not assumed.** `TestEscapingContextOutlivesCloseUntilSwiftDestroysIt`
is the cancellation gate. An invocation reads the token out of the context
object, so if Close had freed it the read would be a use after free that
happens to work. The gate therefore requires the object to be provably alive
at the moment the revoked invocation arrives: not destroyed, still counted by
`EscapingContextsLive`, strong count exactly 1. Only then does it require the
invocation to answer zero, advance `EscapingRevoked`, report `ErrRevoked`, and
not reach the lent func. Then it requires the Go side to learn: `c2aClearA()`
fires the destroy hook and `Destroyed` becomes true.

Its Rule 3 row is the defect itself — a Close that releases twice frees the
context out from under the callee — and the gate goes RED on the
`Destroyed()` assertion, before any invocation, which is where a use after
free should be caught.

## What the destroy hook does not cover

The hook fires when the strong count reaches zero, whoever took it there. A
callee that over-releases therefore drives the count to zero early, the hook
runs, `Destroyed` becomes true, and this package's own later release is a
release of freed memory. C2a already refused an over-releasing callee; this
slice does not change that, and the destroy hook is not a defence against it.
What the hook is, is a truthful report of a runtime event under a callee that
obeys the contract.

`EscapingContextsLive` is a report and not a guard: nothing consults it, and
`Close` does not refuse on account of it.

## Changed expectations

[PROVED] Derived from the working diff against
`b36f2005c4c4f9278cf566582289c47b9ca8f203`. No checked-in expectation was
deleted; no test was removed; no test's assertion was weakened.

| Expectation | Before | After | Disclosed at |
| --- | --- | --- | --- |
| what the escaping context *is* | a `swift_allocBox($sSiN)` box | a `swift_allocObject` heap object over a **copy of that box's metadata**, with the destroy function in the header replaced by `destroyContext`. Everything C2a measured about it still holds: same size, same payload offset, retained and released by the same runtime entry points | `swiftclosure/escaping_darwin_arm64.go` (`cloneBoxMetadata`, `allocContext`), `swiftclosure/doc.go`, and this section. Gated by `TestContextMetadataDiffersFromABoxOnlyInDestroy`. |
| `allocBox` | a function of this package | renamed `allocContext` and reimplemented. No gate named it; it was never a checked-in expectation, and it is listed because the mechanism under six C2a gates changed | same file |
| the six C2a escaping gates | passed against a box context | pass unchanged against the new context, **and are GREEN when the box context is restored** — which is the point of listing them: none of them was ever covering the destroy path | Rule 3 ledger, the six expected-GREEN `PLAINBOX` rows |
| `TestEscapingSymbolsAreTheMangledOnes` | eight mangled symbols required | nine: `$s11c2aescaping11c2bCopyAToByyF` added. The eight are unchanged and still required | `swiftclosure/escaping_darwin_arm64_test.go`; the declaration is added, nothing in `testdata/escaping.swift` was changed or removed |
| `swiftclosure` package doc | the context is a heap box; Close revokes | the context is an object with this package's metadata; the destroy hook and the two reports are described; the Close-with-an-outstanding-context rule is stated | `swiftclosure/doc.go` |
| `go vet ./...` line count | **28**, re-measured here from a clean `git archive` of `b36f2005c4c4f9278cf566582289c47b9ca8f203` | **37**, measured on this tree | the note below |
| `swiftclosure/escapingcontext_darwin_arm64_test.go` vet lines | the file did not exist | **4** `possible misuse of unsafe.Pointer` lines, at `:36:20`, `:41:22`, `:42:23` and `:51:24` — all four in `TestContextMetadataDiffersFromABoxOnlyInDestroy`: the box's metadata-pointer read (`:36`), the box and clone word reads in the compare loop (`:41`, `:42`), and the destroy-word read (`:51`) | the note below |
| `Escaping.Context` | answered `e.box` always, including after the destroy hook had freed it | answers **0** once `Destroyed` is true, and `e.box` otherwise; a closed-but-live context is still answered, because refusing there would refuse a live object | `swiftclosure/escaping_darwin_arm64.go`, gated by `TestEscapingContextRefusedAfterDestroy` |
| `go test -count=1 -v ./swiftclosure/` | 34 PASS / 0 SKIP / 0 FAIL at C2a | **42 PASS / 0 SKIP / 0 FAIL** (40 before the two gates added in the repair) | *Gates and the null control* |

**On the vet count.** [PROVED] Both numbers are measurements, not arithmetic.
The baseline is `go vet ./... 2>&1 | wc -l` run in a clean tree extracted with
`git archive b36f2005c4c4f9278cf566582289c47b9ca8f203 | tar -x`: **28**. The
same command in this tree prints **37**, three times, stable. The delta is
therefore **+9**, and it is in two files, not one:

- `swiftclosure/escaping_darwin_arm64.go`: **2 → 7**. The five new lines are
  all the same shape — a conversion of an address the Swift runtime or
  `malloc` allocated — at the metadata clone, the metadata word reads, and the
  token read in `destroyContext`.
- `swiftclosure/escapingcontext_darwin_arm64_test.go`: **0 → 4**. A new file,
  so every line in it is new. All four are the same shape again: reading a
  word out of an address libswiftCore owns, to compare this package's metadata
  against a real box's.

An earlier draft of this document stated 33 and called it a measurement. It
was not: 33 is `go vet ./... | grep -vc _test.go`, the count with the test
file's four lines dropped, and 28 + 5 = 33 was arithmetic presented as a
reading. The numbers above replace it.

No ledger entry changed. `swiftgen/testdata/swiftfixture.ledger.json` is not in
this slice's diff and neither is any generated output. C2a's disclosed nit —
that the refusal reason for `swiftclosurexEscapingNative` now describes a
mechanism the repository has — still stands and is still C2c's to resolve.

## Gates and the null control

[PROVED] `go test -count=1 -v ./swiftclosure/`: **42 PASS, 0 SKIP, 0 FAIL**,
exit 0, re-measured on the tree as it now stands. That is the null control.
C2a's number at `b36f200` is 34; the eight new gates account for the
difference — the six below plus the two added in the repair. The document's
earlier 40 was the count before those two.

[PROVED] `git ls-files '*.go' | xargs gofmt -l | wc -l` prints `0`. Plain
`gofmt -l .` prints `1` on this machine and names
`swiftgen/testdata/gen1253487484/swiftfixture.go`, a git-ignored scratch
directory a `swiftgen` test run left behind; it is not tracked, not in this
slice, and was not created by it. `go build ./...` succeeds.
`go test -count=1 -timeout 40m ./...` exits **0**: 17 `ok` lines, 2
`no test files`, no `FAIL` and no `SKIP` in the output. The 0-skip claim for
`swiftclosure` itself is the `-v` run above.

Two honest qualifications on that run, both re-measured here and neither
caused by this slice:

- The `-timeout 40m` is load-bearing. With the default 10m, `swiftgen` panics
  mid-`TestB2vVectorMutationTeeth` and the suite is RED. That is the known
  release-gate topology problem, not a result of this slice: `swiftgen` alone
  took 517-616s on this machine.
- The first 40m run was RED anyway, at `TestB3aEnumMutationTeeth`'s null
  control: `balanced loop grew the heap by 587 blocks over 5000 cycles, want
  under 500` in the generated `TestHashedOwnershipBalance`. It is a heap-growth
  threshold under load, and this slice touches no `swiftgen` file. Re-running
  `-run TestB3aEnumMutationTeeth ./swiftgen/` alone passed on this tree (74s)
  and on the clean `b36f200` archive (79s), and the second full run passed.
  The green result above is therefore a second attempt, and the threshold is
  flaky on a loaded machine.

New gates in this slice:

| Gate | What it holds |
| --- | --- |
| `TestContextMetadataDiffersFromABoxOnlyInDestroy` | the context metadata is a box's, copied, with exactly one word replaced |
| `TestEscapingDestroyHookFires` | the runtime calls this package's destroy hook, once, when the last reference goes — the anti-vacuity gate |
| `TestEscapingCopyRetainsTheContext` | a Swift copy retains the context, and the retain/release balance across copy, drop and destroy |
| `TestEscapingContextOutlivesCloseUntilSwiftDestroysIt` | cancellation: the context is provably alive when the revoked invocation arrives, and the Go side learns when the callee lets go |
| `TestEscapingCloseWithAnOutstandingContextSucceeds` | the Close rule: revoke and succeed, never block, release at most once |
| `TestEscapingContextsLiveCountsWhatCloseCannotEnd` | the accounting the Close rule promises |
| `TestEscapingDestroyReturnsTheContextToTheAllocator` | the destroy hook's stated obligation: it frees the object, because it replaced the function that would have |
| `TestEscapingContextRefusedAfterDestroy` | `Context` refuses once the context is destroyed, rather than answering freed memory |

**The two gates added in the repair.** Both close holes this document
previously left silent.

[PROVED] `TestEscapingDestroyReturnsTheContextToTheAllocator`.
`destroyContext`'s comment says "It must free the object, because it has
replaced the function that would have", and deleting its `swift_deallocObject`
call left every other gate in this slice GREEN: a leak is invisible to a hook
count, to a strong count and to `Destroyed`. It is not invisible to the
allocator. The gate lends and destroys 512 contexts in turn and counts the
distinct addresses: **1** in the working tree and **2** in the scratch copy
the mutation ran against, both with the call in place, against **512** with it
deleted. The threshold is 64. Each round's destroy follows an intervening round of the same
class, so this is address reuse across a sequence and not one recycled slot.
This is a leak gate and not a use-after-free gate; a use after free is what
`TestEscapingContextOutlivesCloseUntilSwiftDestroysIt` covers.

[PROVED] `TestEscapingContextRefusedAfterDestroy`. `Escaping.Context` had no
guard: after the destroy hook fired it answered the freed address, which the
previous gate shows is handed straight back out to the next context. G2h's
rule is that a closed thing is *refused, rather than destroyed*, and this was
the one place the exported surface departed from it. `Context` now answers 0
once `Destroyed` is true. The refusal is checked after an intervening lend,
so the state under test is the one that matters — the address may by then
belong to a different, live closure. A closed closure whose context a callee
still holds is *not* refused: the object is alive, and the same gate asserts
`Context` still answers it there.

## Rule 3 ledger

[PROVED] Run by `teeth_c2b.py` in the session scratchpad — C2a's driver with
this slice's rows appended — against an `rsync` copy of the tree. The working
tree is never mutated and `git checkout` is never used, because the tree is
dirty. Each row copies the source to a byte backup, mutates the copy in place,
runs `go test -count=1 -v -run '^<gate>$' ./swiftclosure/`, restores from the
backup and `filecmp`s byte for byte. A run whose output carries a build marker
(`[build failed]`, `[setup failed]`, `build constraints exclude`, `typecheck`,
`# github.com/tmc/swiftgo`, `asm:`, `undefined:`) is REJECTED and not counted;
a `--- SKIP` is REJECTED; a run in which `=== RUN <gate>` never appears is
REJECTED. RED means `=== RUN` then `--- FAIL`; rows marked *fault* started,
produced no build marker, and died. The null control is printed first:
**40 PASS / 0 SKIP / 0 FAIL**.

**All 37 rows landed as predicted: 27 of 27 RED rows RED, 10 of 10
expected-GREEN rows GREEN.** C2a's eighteen rows (15 RED, 3 GREEN) were re-run
in this tree rather than carried over, because the mechanism under six of them
changed; this slice adds 12 RED and 7 GREEN. Those 37 rows were run before the
repair; the two rows the repair adds are recorded separately below, with their
own null control, and were run against a tree that also carries them.

### The repair's two rows

[PROVED] Run against a `tar`-copied scratch tree in the session scratchpad, by
a driver with the same rejection rules: a run is credited only if
`=== RUN <gate>` appears, no build marker (`[build failed]`, `[setup failed]`,
`build constraints exclude`, `typecheck`, `# github.com/tmc/swiftgo`, `asm:`,
`undefined:`) appears, and no `--- SKIP` appears. The working tree was never
mutated. Null control on the scratch copy, unmutated: both gates `--- PASS`,
`ok github.com/tmc/swiftgo/swiftclosure`.

| Gate | Failure mode | Mutation | Result |
| --- | --- | --- | --- |
| `TestEscapingDestroyReturnsTheContextToTheAllocator` | **the leak**: the destroy hook reports and does not free | delete the `swift_deallocObject` call in `destroyContext` | RED — `512 contexts were allocated at 512 distinct addresses, want at most 64`, against 2 addresses unmutated on that copy |
| `TestEscapingContextRefusedAfterDestroy` | `Context` hands back a dangling pointer | drop the `if e.destroyed { return 0 }` guard, restoring `return e.box` | RED — `Context after the context was destroyed = 0x1053f6760, want 0` |

Under the first mutation every other escaping gate stayed GREEN, which is the
discrimination evidence for it: the leak was reachable only through the
allocator, which is why this gate counts addresses and nothing else does.

C2b's RED rows:

| Gate | Failure mode | Mutation | Result |
| --- | --- | --- | --- |
| `TestEscapingDestroyHookFires` | **the context has no hook at all** — C2a's mechanism | `allocContext` allocates a plain `swift_allocBox($sSiN)` box | RED |
| `TestEscapingDestroyHookFires` | the hook runs but does not count | delete `escapingDestroyed.Add(1)` | RED |
| `TestEscapingDestroyHookFires` | the hook runs but does not tell the closure | delete `e.destroyed = true` | RED |
| `TestEscapingCopyRetainsTheContext` | Swift's copy does not take a reference | `slotB = slotA` → `slotB = nil` in the probe | RED |
| `TestEscapingCopyRetainsTheContext` | the balance is broken: Close releases twice | duplicate the `swift_release` in `Close` | RED (fault) |
| `TestEscapingContextOutlivesCloseUntilSwiftDestroysIt` | **the use after free**: Close over-releases and frees a context the callee still holds | the same duplicate release | RED |
| `TestEscapingContextOutlivesCloseUntilSwiftDestroysIt` | an outstanding context stops being counted at Close | `Close` deletes the registry entry the destroy hook owns | RED |
| `TestEscapingCloseWithAnOutstandingContextSucceeds` | Close blocks until the callee lets go | append `for !e.Destroyed() {}` to `Close` | RED |
| `TestEscapingCloseWithAnOutstandingContextSucceeds` | Close is not idempotent and releases once per call | delete the `e.closed` guard | RED (fault) |
| `TestEscapingContextsLiveCountsWhatCloseCannotEnd` | the destroy hook does not drop the context | delete `delete(escapings.ctx, token)` | RED |
| `TestContextMetadataDiffersFromABoxOnlyInDestroy` | the destroy word is written at the wrong offset | `contextMetadata - 16` → `contextMetadata - 8` | RED |
| `TestContextMetadataDiffersFromABoxOnlyInDestroy` | the clone is not a copy: a field is invented | the clone loop overwrites the kind word with `0x400` | RED |

Rows that must stay GREEN and do. These are the discrimination evidence: with
the destroy hook removed entirely — C2a's exact mechanism restored — **every
C2a escaping gate still passes**. None of them was covering the context's
lifetime, which is precisely why this slice exists.

| Gate | Mutation | Result |
| --- | --- | --- |
| `TestEscapingCalleeRetainsTheContext` | plain box, no destroy hook | GREEN |
| `TestEscapingRetainBalance` | the same | GREEN |
| `TestEscapingClosureAfterCloseIsRevoked` | the same | GREEN |
| `TestEscapingLiveReturnsToZero` | the same | GREEN |
| `TestRevokedContextIsNotConfusedWithItsSuccessor` | the same | GREEN |
| `TestEscapingClosureSurvivesTheInstallingCall` | the same | GREEN |
| `TestContextMetadataDiffersFromABoxOnlyInDestroy` | the same | GREEN — the metadata is still built correctly, it is just never used. This gate covers the *shape* of the metadata and not that anything uses it; `TestEscapingDestroyHookFires` is what covers the latter. |
| `TestValueTrampolineKeepsCalleeSavedRegisters` | delete the escaping trampoline's R27 save | GREEN (carried from C2a, re-measured) |
| `TestCalleeSavedRegistersSurviveCallback` | the same | GREEN (carried from C2a, re-measured) |
| `TestReturnedOpaqueLoanZeroesTheResultBuffer` | C2a's value-loan recycling defect | GREEN (carried from C2a, re-measured; it is the tenth GREEN row and its meaning is C2a's, unchanged) |

## Not measured

Nothing here was measured about the frozen SwiftUI SDK at
`/Volumes/tmc/go/src/github.com/tmc/swiftgo/../swiftui`: this slice did not
read it and makes no claim about it.
