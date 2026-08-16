# C2a — escaping closures: a generation-safe registry and a context that outlives the call

Slice: the case C1 refused by name. An escaping callee retains the closure's
context past the call it was given the closure in, so the context cannot be
the integer token C1a and C1b lend; it must be an object the Swift runtime can
retain and release. C2a lends one, keys a generation-safe registry off it, and
puts the whole thing inside the G2h handle contract.

This is the slice's second attempt. The first is preserved at
`wip/c2a-attempt1` (`f998141`) and was refuted for one defect: it made the
value-loan registry recycle slot indices, so the returned loan's zero value
was reachable only in the window between a `Return` and the very next `Lend`
of any shape, while the doc claimed the path was gated outright. Everything
else of that attempt survived scrutiny and is here unchanged. What changed is
under *The value registry, and what the first attempt got wrong*; every row of
the Rule 3 ledger below was re-measured in this attempt, none carried over.

Built on C1a (`08389c297fab4f08c13ce905f0b685429d06b018`) and C1b
(`414f5efada94ed80a660a1d029477b9ce098b038`). Neither of those measurements is
re-derived here: the thick-closure layout is two words, function pointer
first, context second, and the invocation function is entered with the context
in x20.

## What the refusal promised, and what is now delivered

The ledger's reason on `swiftfixture..swiftclosurexEscapingNative` reads

> callback-swift: escaping function-type parameter; the callee retains the
> context, which must be a reference-counted heap box

[READ: `swiftgen/testdata/swiftfixture.ledger.json`, and the same string in
`swiftgen/testdata/gen173263601/swiftfixture.go`.] The accepted behaviour in
this slice is exactly that sentence: the context *is* a reference-counted heap
box, and the retain is measured rather than assumed.

The ledger entry itself is unchanged and the declaration is still refused,
because this slice is the runtime layer only: `swiftgen` and `swiftinterface`
are untouched, and no generated binding lends an escaping closure. Widening
the generator is C2c. The residual nit is disclosed under *Changed
expectations*.

## What is refused, by name

- **Callbacks from foreign threads.** Nothing here is invoked from a thread
  the Go runtime has not seen; every gate calls back through a Swift call this
  process made. C2c.
- **Real generated `Binding` controls.** No SwiftUI control lends an escaping
  closure in this slice. C2c.
- **Escaping closures in generated bindings.** The classifier is unchanged:
  an escaping function-type parameter is still refused, with the reason quoted
  above. C2c.
- **Shapes other than `() -> Int`.** The escaping registry carries one shape.
  Value arguments and results across the escaping boundary compose C1b's
  register block with this slice's context, and are not in it.
- **A bound on the value registry's growth.** Value-loan tokens are never
  reused, so a returned loan keeps a map entry and its shape's zero closure
  for the life of the process. Nothing reclaims them and nothing in this slice
  bounds their number; see *The value registry, and what the first attempt got
  wrong* for why, and for what each one does and does not hold.
- **A callee that over-releases the context.** If Swift releases the box more
  times than it retained it, the box is freed while a closure still names it,
  and the address may then be handed to a later box. Invoking through a freed
  context is a use after free by the callee, outside the contract, and the
  generation check does not cover it: the token the invocation reads is the
  *new* box's. What the generation check does cover is the reachable case —
  a revoked context whose box is still alive because the callee still holds
  it.

## The context is a heap box, and the callee retains it

[PROVED] The probe is `swiftclosure/testdata/escaping.swift`, built the way a
resilient framework is built:

```
$ swiftc -language-mode 5 -emit-library -enable-library-evolution \
    -module-name c2aescaping -o libc2aescaping.dylib testdata/escaping.swift
$ nm -gU libc2aescaping.dylib | grep -E 'c2aInstall|c2aCall|c2aClear|c2aApply'
_$s11c2aescaping11c2aInstallAyySiycF
_$s11c2aescaping11c2aInstallByySiycF
_$s11c2aescaping16c2aApplyPairIntoyyAA03C2aD0VADXE_A2DztF
_$s11c2aescaping17c2aInstallAndCallyS2iycF
_$s11c2aescaping8c2aCallASiyF
_$s11c2aescaping8c2aCallBSiyF
_$s11c2aescaping9c2aClearAyyF
_$s11c2aescaping9c2aClearByyF
```

`objdump -d --disassemble-symbols='_$s11c2aescaping11c2aInstallAyySiycF'`
shows the retain, on the context word and not the function word. Cited by
pattern, because the install-name length moves `__TEXT` between builds:

```
str  x1, [sp, #0x18]        <- x1 is the context, spilled
...
ldr  x0, [sp, #0x18]        <- reloaded as the argument of
bl   <swift_retain stub>    <- the retain of the context
```

and the invocation side, in `_$s11c2aescaping8c2aCallASiyF`, is C1a's shape:

```
ldr  x9, [x8]        <- the function pointer
ldr  x20, [x8, #0x8] <- the context, into x20
blr  x8
```

[PROVED] The same fact re-measured from Go, without reading any disassembly,
by `TestEscapingCalleeRetainsTheContext`: `swift_retainCount` of the exact box
this package handed Swift is **1** before the install, **2** after it, and
**1** again after the callee drops the closure. That is what it retains, and
that it is this box and not something else.

## Where the box comes from

Nothing Go-allocated can be retained by the Swift runtime, and no Swift class
of this package's own exists to allocate. The box is `swift_allocBox` over
`Int`, from `libswiftCore` — a real heap object with a real destructor, and
its payload is one Int.

[PROVED] Measured, not assumed: `swift_allocBox($sSiN)` answers the object
pointer in x0 and the address of the payload in x1, and the distance between
them is **16** on this toolchain, with a strong count of **1**. The package
measures that distance once at initialisation and rejects any later
allocation whose distance differs, so the payload read in `invokeEscaping` is
never an assumption about a runtime layout.

The payload holds the closure's token: the registry slot index in the high
word and that slot's generation in the low word.

## Generation safety

`LendEscapingIntFunc` takes a slot from a free list, bumps its generation, and
writes `index<<32 | generation` into the box. `Close` revokes the slot,
retires the `*Escaping` so a late invocation has somewhere to report, returns
the index to the free list, and releases this package's reference to the box.

The confusion this exists to prevent is reachable, and the gate reaches it: the
callee still holds the first closure, so the first box is still alive with the
first token in it, while the slot has already been reissued to a second
closure. `TestRevokedContextIsNotConfusedWithItsSuccessor` requires the two
tokens to name the same slot — it skips loudly if they do not, because a run
without a reuse witnesses nothing — and then requires the stale invocation to
reach no Go func at all.

[PROVED] Reusing the index is deliberate and bounded: the free list means the
registry is the size of the peak number of live closures, not of the number
ever lent.

## The G2h handle contract

An escaping closure belongs to the handle whose binding lends it. `Close`
revokes it. An invocation after that answers zero, advances `EscapingRevoked`,
and reports `ErrRevoked` through `Escaping.Err` —

```go
var ErrRevoked = fmt.Errorf("escaping closure revoked: %w", swiftcall.ErrClosed)
```

so a caller that tests for a closed handle with `errors.Is(err,
swiftcall.ErrClosed)` finds one. It is a named error, not a crash and not
silence. `TestEscapingClosureAfterCloseIsRevoked` holds all three: the answer,
the count, and both `errors.Is` forms, plus that the lender's func did not run
again.

Panic containment is C1b's rule, unchanged and restated at this shape: a Go
panic under a Swift frame is a dead process, so `runEscaping` recovers, the
closure answers zero, and `Escaping.Err` reports.

## The third trampoline

`swiftclosure/trampoline_escaping_darwin_arm64.s` is a third trampoline: the
closure takes no arguments, so the only move in is x20 into the callback's
first argument register, and the Int comes back in x0. R27 is saved and
restored for the reason it is in the other two — the Go assembler
materialises `·escapingCallback` through R27, and `go tool objdump` of the
built test binary shows `ADRP <pc-relative>, R27` followed by
`MOVD 232(R27), R9` between the save and the call.

A third trampoline is a third obligation, and it has its own witness:
`TestEscapingTrampolineKeepsCalleeSavedRegisters` against
`swiftclosure/testdata/escapingpressure.swift`, built with `-O`.

[PROVED] The witness had to be *made* to witness. A first version of the
pressure probe kept the argument String's first word in x27 and only asked for
`utf8.count`, which reads that word and never the object pointer; deleting the
R27 save left the gate **GREEN**. The probe now takes two heap-backed Strings
and sums the bytes of both after each callback, so what lives in x27 across
the call is an object pointer that is then dereferenced. From `objdump -d
--disassemble-symbols=_$s11c2apressure17pEscapingPressureySiSS_SSS7itF`:

```
mov  x27, x1        <- the first String's object pointer
...
blr  x21            <- the callback
...
ubfx x9, x27, #56, #4   <- and it is read again afterwards
```

With that probe the mutation is RED (the child faults dereferencing the
clobbered pointer). This is the C1a precedent applied to this slice's own
trampoline: a test can pass because the interesting path never executed.

[PROVED] The three witnesses are independent: deleting this trampoline's R27
save leaves `TestValueTrampolineKeepsCalleeSavedRegisters` and
`TestCalleeSavedRegistersSurviveCallback` GREEN, so neither of them was ever
covering this code.

## Carried forward from C1b's disclosure (task #55)

Both ungated paths are now gated.

**The indirect result buffer on a revoked invocation.** C1b's `Return` deleted
the loan, so an invocation of a returned loan had no shape to ask for a zero
value and left an indirect result buffer holding whatever was on Swift's
stack. `Return` now drops the body -- the lent func and its captures become
collectable -- and keeps the entry and the shape's `zero` closure, so
`invokeValue` can always write the zero value.
`TestReturnedOpaqueLoanZeroesTheResultBuffer` observes the buffer through
`c2aApplyPairInto`, whose result the caller owns; with the zero removed the
buffer comes back holding stack addresses.

**`LendIntArrayFunc`'s zero value.** `TestFailedIntArrayLoanAnswersTheEmptyArray`
makes the lent func panic and requires Swift to receive the empty Array: the
callee appends 99 to whatever it got, so the answer is exactly `[99]`.

## The value registry, and what the first attempt got wrong

The first attempt gave value loans the escaping registry's shape: a slot table
with a free list and a generation per slot. That is wrong for this path, and
the refutation is exact. `Return` pushed the index onto the free list and
`lend` popped it LIFO, so one further `Lend` of any shape took the slot, the
returned token's generation stopped matching, `valueBody` answered nil, and
`invokeValue` took the *unchanged C1b branch*: `f.X = [8]uintptr{}` and no
`body.zero(f)`. The verifier's probe -- the slice's own gate with one extra
`LendOpaqueFunc` in between -- got two live pointers back in the caller-owned
result buffer where sentinels `0x1111`/`0x2222` had been. The fix held only in
the window before the next `Lend`.

[PROVED] The remedy taken is (a): **value-loan tokens are never recycled.**
`valueLoans.next` is a counter, `Return` sets `e.body = nil` and nothing else,
and no code path hands a token out twice. A returned loan's zero value is
therefore reachable for the life of the process, which is the claim as stated
rather than a narrowed one.

The cost is real and is not bounded away: one map entry and one `zero` closure
-- tens of bytes -- for every loan the process ever makes, never reclaimed.
What is bounded is what each one holds: `Return` drops the `*loanBody`, so the
lent func, everything it captured, and the `*Loan` itself become collectable
immediately, and what stays is the shape's zero value and nothing of the
lender's. What is *not* bounded is the count. Nothing reclaims an entry,
because reclaiming a token is exactly what would let a returned loan's context
word reach a later loan's Go func -- the defect above. A process that lends in
an unbounded loop grows this registry without limit; that is disclosed here
and in the package doc, and a lender that needs a bound must reuse a loan
rather than lend a new one per call. Generated bindings lend one loan per
call to a closure-taking function, so the growth is proportional to the number
of such calls.

Because tokens are not recycled, the value registry has no generation to
check: there is nothing for a generation to disambiguate. The escaping
registry keeps its generation, because an escaping slot *is* reused and the
first attempt's generation check there is witnessed (see the ledger).

[PROVED] `Loans` counts only live loans, not the tombstones, and that is now
its own gate: `TestLoansDoesNotCountReturnedLoans`.

## Changed expectations

[PROVED] Derived from the working diff against
`414f5efada94ed80a660a1d029477b9ce098b038`. Nothing was deleted: no checked-in
expectation was removed and no existing test's expected value was changed.

| Expectation | Before | After | Disclosed at |
| --- | --- | --- | --- |
| `swiftclosure` package doc — what is lent | "Only nonescaping closures are lent … An escaping closure is retained by the callee and is refused" | nonescaping closures are lent with a token, escaping closures with a reference-counted heap box; generated bindings still refuse one | `swiftclosure/doc.go`, rewritten in this slice |
| `Loan`'s context word | a counter, one per loan ever lent | unchanged: still a counter, still one per loan ever lent, still never reused | `swiftclosure/value_darwin_arm64.go`, `lend`. Stated because the first attempt changed it and this one does not. |
| `Loan.Return` | deleted the loan from the registry | keeps the entry and the shape's `zero` closure for the life of the process, and drops the body — the lent func, its captures and the `*Loan` | same file, `Return` and `loanEntry`. `TestReturnedValueLoanIsNotInvoked` is unchanged and still passes: the func still does not run and `Revoked` still advances. |
| an invocation of a returned value loan | answered zero words, and left an indirect result buffer untouched | answers zero words *and* writes the shape's zero value, including through an indirect result address, however long after the `Return` and however many loans were lent in between | same file, `invokeValue`; gated by `TestReturnedOpaqueLoanZeroesTheResultBuffer` and, for the window the first attempt could not cover, by `TestReturnedLoanStillZeroesAfterALaterLend` |
| the value registry's memory | one map entry per live loan; a returned loan's entry was freed | one map entry and one `zero` closure per loan ever lent, never reclaimed | *The value registry, and what the first attempt got wrong*, and `swiftclosure/doc.go`. This is a cost, not a fix: it is what makes the row above true unconditionally. |
| `Loans` | `len(valueLoans.m)` | the entries whose body is not nil | `swiftclosure/closure_darwin_arm64.go`. The reported value is unchanged — a returned loan was never live — and `TestLoansDoesNotCountReturnedLoans` is the new gate that says so. |
| `go vet ./...` line count | 26 | 28 | the two new lines are both `possible misuse of unsafe.Pointer` in `swiftclosure/escaping_darwin_arm64.go`, at the two conversions of a box address the Swift runtime allocated. Same shape as the four C1b disclosed. |

No ledger entry changed: `swiftgen/testdata/swiftfixture.ledger.json` is not in
this slice's diff, and neither is any generated output.

**Disclosed nit, not fixed here.** The ledger's refusal reason for
`swiftclosurexEscapingNative` now describes a mechanism this repository has.
The declaration is still correctly refused — the generator has no escaping
lowering — but the *reason string* will read as stale until C2c either widens
the generator or narrows the reason. Changing it now would be a ledger churn
for a slice that does not touch the generator, and it is left to C2c
deliberately.

## Gates and the null control

[PROVED] `go test -count=1 -v ./swiftclosure/`: **34 PASS, 0 SKIP, 0 FAIL**.
That is the null control, and it includes C1a's seven and C1b's thirteen. At
`414f5ef` the same command prints 20 PASS, measured in a throwaway worktree at
that commit.

[PROVED] `gofmt -l . | wc -l` prints `0`. `go build ./...` succeeds.
`go test -count=1 ./...` exits 0 with every package `ok`.

New gates in this slice:

| Gate | What it holds |
| --- | --- |
| `TestEscapingSymbolsAreTheMangledOnes` | the probe exports the eight mangled symbols the tests call |
| `TestEscapingCalleeRetainsTheContext` | the callee retains the context, measured, and it is this box |
| `TestEscapingRetainBalance` | the retain/release balance, unbalanced in either direction |
| `TestEscapingClosureSurvivesTheInstallingCall` | the closure is invoked from later calls and still dispatches |
| `TestEscapingClosureAfterCloseIsRevoked` | G2h: Close revokes, and the invocation is a named error |
| `TestRevokedContextIsNotConfusedWithItsSuccessor` | generation safety across a slot reuse |
| `TestEscapingLiveReturnsToZero` | lifetime accounting, and Close is idempotent |
| `TestEscapingPanicIsContained` | a panic does not unwind through Swift |
| `TestEscapingTrampolineKeepsCalleeSavedRegisters` | this trampoline's AAPCS64 obligation |
| `TestReturnedOpaqueLoanZeroesTheResultBuffer` | C1b's ungated indirect-result path |
| `TestFailedIntArrayLoanAnswersTheEmptyArray` | C1b's ungated Array zero value |
| `TestReturnedLoanStillZeroesAfterALaterLend` | the same path after an intervening `Lend` — the window the first attempt's gate could not reach |
| `TestReturnedValueLoanIsNotConfusedWithALaterLoan` | the value registry's reuse witness: a returned loan's context reaches no later loan's func |
| `TestLoansDoesNotCountReturnedLoans` | a returned loan's tombstone is not counted live |

## Rule 3 ledger: every gate, its failure mode, and the mutation that reddens it

[PROVED] Run by `teeth.py` in the session scratchpad, the driver C1b and C1a
used, against an `rsync` copy of the tree in the scratchpad — the working tree
is never mutated, and `git checkout` is never used, because the tree is dirty.
Each row copies the source to a byte backup, mutates the copy on disk in
place, runs `go test -count=1 -v -run '^<gate>$' ./swiftclosure/`, then
restores from the backup and `filecmp`s byte for byte. A run whose output
carries a build marker (`[build failed]`, `[setup failed]`, `build constraints
exclude`, `typecheck`, `# github.com/tmc/swiftgo`, `asm:`, `undefined:`) is
REJECTED, not counted; a `--- SKIP` is REJECTED; a run in which
`=== RUN <gate>` never appears is REJECTED. RED means `=== RUN` followed by
`--- FAIL`; three rows are marked *fault*, where the gate started, produced no
build marker, and the process died. One row was REJECTED on a first run for a
build marker (`declared and not used: v`) and is counted only after the
mutation was made to compile. The null control is the whole unmutated package
on the copy, printed before the first row: **34 PASS / 0 SKIP / 0 FAIL**.

**15 of 15 RED rows RED, and 3 of 3 expected-GREEN rows GREEN.**

| Gate | Failure mode | Mutation | Result |
| --- | --- | --- | --- |
| `TestEscapingCalleeRetainsTheContext` | the callee does not retain the context | `c2aInstallA`'s `slotA = f` → `_ = f` | RED |
| `TestEscapingRetainBalance` | Close leaks this package's reference | delete the `swift_release` call in `Close` | RED |
| `TestEscapingRetainBalance` | Close releases twice | duplicate the `swift_release` call | RED (fault) |
| `TestEscapingClosureSurvivesTheInstallingCall` | the token is read from the wrong word of the box | `box + boxPayload` → `box + 8` in `invokeEscaping` | RED |
| `TestEscapingClosureAfterCloseIsRevoked` | Close does not revoke | delete `s.fn = nil` in `Close` | RED |
| `TestRevokedContextIsNotConfusedWithItsSuccessor` | the generation is not checked, only the slot index | `if s.gen == gen {` → `if s.gen == gen \|\| true {` | RED |
| `TestEscapingLiveReturnsToZero` | a closed closure is still counted live | `if s.fn != nil` → `if s != nil` in `EscapingLive` | RED |
| `TestEscapingPanicIsContained` | a panic unwinds through Swift | `recover()` → `interface{}(nil)` in `runEscaping` | RED |
| `TestEscapingTrampolineKeepsCalleeSavedRegisters` | the trampoline clobbers a callee-saved register | delete `MOVD R27, 16(RSP)` | RED (fault) |
| `TestEscapingSymbolsAreTheMangledOnes` | the probe stops exporting the symbols the tests call | rename `c2aCallB` in `testdata/escaping.swift` | RED |
| `TestReturnedOpaqueLoanZeroesTheResultBuffer` | a returned loan leaves the indirect result buffer untouched | delete `e.zero(f)` from the returned branch of `invokeValue` | RED |
| `TestFailedIntArrayLoanAnswersTheEmptyArray` | the zero value is a null word rather than the empty Array | `f.X[0] = v.Word()` → `f.X[0] = 0` in the Array `zero` | RED (fault) |
| `TestLoansDoesNotCountReturnedLoans` | `Loans` counts a returned loan's tombstone | `if e.body != nil` → `if e != nil` in `Loans` | RED |
| `TestReturnedLoanStillZeroesAfterALaterLend` | **the refuted defect**: value-loan tokens are recycled, so one further `Lend` makes a returned token name the successor | `Return` pushes the token onto a free list and `lend` pops it LIFO, deleting the stale entry — the first attempt's registry, in three hunks | RED |
| `TestReturnedValueLoanIsNotConfusedWithALaterLoan` | the same | the same | RED |

Rows that must stay GREEN and do:

| Gate | Mutation | Result | Why the row exists |
| --- | --- | --- | --- |
| `TestReturnedOpaqueLoanZeroesTheResultBuffer` | the recycling mutation above | GREEN | **This is the Rule 3 failure the first attempt was refuted for, reproduced.** That gate returns and invokes immediately, so it only ever exercises the window before the next `Lend`; it is green with the general defect present and green without it. Its own targeted mutation reddens it, which is what made it look discriminating. It is kept, and the two rows above it are what actually cover the path. |
| `TestValueTrampolineKeepsCalleeSavedRegisters` | delete the escaping trampoline's `MOVD R27, 16(RSP)` | GREEN | the third trampoline's witness is independent of the second's |
| `TestCalleeSavedRegistersSurviveCallback` | the same | GREEN | and of the first's |

[PROVED] The two new value rows fail on the bytes, not on a counter. Under the
recycling mutation:

```
=== RUN   TestReturnedLoanStillZeroesAfterALaterLend
    value_darwin_arm64_test.go:677: the returned loan answered [0xcdcdcdcdcdcdcdcd 0xcdcdcdcdcdcdcdcd] after a later Lend, want zeroes
--- FAIL: TestReturnedLoanStillZeroesAfterALaterLend

=== RUN   TestReturnedValueLoanIsNotConfusedWithALaterLoan
    value_darwin_arm64_test.go:703: the returned loan answered [0xcdcdcdcdcdcdcdcd 0xcdcdcdcdcdcdcdcd]: its context reached the successor's func
--- FAIL: TestReturnedValueLoanIsNotConfusedWithALaterLoan
```

`0xCD` is the successor's byte and `0xAB` the predecessor's, so the text is the
confusion itself: the returned loan's context word reached the later loan's Go
func.

One more row deserves its own note. The **callee-saved** row was GREEN on the
first version of this slice's pressure probe, with the R27 save deleted and
with both the save and the restore deleted. That is the C1a defect exactly: the
probe kept a value in x27 that the answer did not depend on. The probe was
changed until the register held something the answer depends on, and the row
is RED against the probe that is checked in. A gate is only a gate once its
own defect has been shown to redden it.
