# C1b — the reverse trampoline: value arguments and results, nested reentry, panic containment

Slice: a nonescaping Swift closure lent from Go whose argument and result are
values rather than scalars; Swift reentering Go and Go reentering Swift inside
one callback; and the rule for a Go panic underneath a Swift frame.

Built on C1a (`08389c297fab4f08c13ce905f0b685429d06b018`), which measured the
thick-closure layout — two words, function pointer first, context second, and
the invocation function entered with the context in x20. C1b does not
re-measure that. It carries the B2/B3 value shapes across the same boundary.

## What is refused, by name

- **Escaping closures.** Unchanged from C1a and refused with C1a's reason:
  the callee retains the context, which must be a reference-counted heap box,
  and this package's context is an integer token. C2.
- **Callbacks from foreign threads.** Nothing here registers a loan that
  outlives its call. C2.
- **Non-trivial address-only values through `LendOpaqueFunc`.** The bytes are
  copied with `copy`, which is the whole of the value witness for a value that
  owns nothing and none of it for a value with a reference-counted field. A
  struct of `Int`s is admitted; a struct with a `String` or a class field is
  not, and the doc comment says so.
- **The generated bindings are not widened.** `swiftgen` and
  `swiftinterface` are untouched by this slice: a closure parameter whose
  argument or result is a value still classifies exactly as it did before, and
  the ledger is unchanged. C1b is the runtime layer only. Admitting these
  shapes into generated code is a later slice.

## The value shapes, measured

[PROVED] Probe built the way a resilient framework is built and disassembled.
The probe source is `swiftclosure/testdata/value.swift`; the commands below
were run against it.

```
$ swiftc -language-mode 5 -emit-library -enable-library-evolution \
    -module-name c1bvalue -o libc1bvalue.dylib testdata/value.swift
$ nm -gU libc1bvalue.dylib | grep -E 'c1bApply|c1bWrap'
00000000000008e8 T _$s8c1bvalue12c1bApplyPairyAA03C1bD0VA2DXE_ADtF
0000000000000a30 T _$s8c1bvalue13c1bApplyArrayySaySiGA2CXE_ACtF
0000000000000974 T _$s8c1bvalue14c1bApplyStringyS3SXE_SStF
0000000000000b84 T _$s8c1bvalue7c1bWrapyS3SXE_SStF
```

**Aggregate, `(C1bPair) -> C1bPair`.** Under library evolution `C1bPair` is
address-only outside its module, so the closure takes the argument's address
and an indirect result address. From `objdump -d
--disassemble-symbols='_$s8c1bvalue12c1bApplyPairyAA03C1bD0VA2DXE_ADtF'`:

```
 8fc: mov  x9, x0        <- x0 is the invocation function pointer
 900: mov  x20, x1       <- x1 is the context
 914: add  x8, sp, #0x20 <- x8 is the closure's indirect result address
 93c: add  x0, sp, #0x10 <- x0 is the closure's argument address
 948: blr  x9
 950: ldr  x9, [sp, #0x20]   <- the callee reads the result out of its buffer
```

**String, `(String) -> String`.** Two words direct, in and out. From
`_$s8c1bvalue14c1bApplyStringyS3SXE_SStF`:

```
 984: mov  x8, x0
 988: mov  x20, x1
 98c: mov  x0, x2        <- the String argument's two words are x0 and x1
 990: mov  x1, x3
 9bc: blr  x8
 9c0: str  x0, [sp, #0x8]    <- the result's two words come back in x0 and x1
 9c4: str  x1, [sp, #0x18]
```

Ownership: the callee passes `v`'s two words straight through and never
releases them, so the argument is **+0 borrowed**; the two words the closure
answers are released by the callee after it is finished with them (the two `bl 0xfa8` calls at `0xa0c` and `0xa14`, the only
instruction the callee repeats after the concatenation), so the result is **+1 owned**.

**Array, `([Int]) -> [Int]`.** One word direct, in and out. From
`_$s8c1bvalue13c1bApplyArrayySaySiGA2CXE_ACtF`:

```
 a40: mov  x8, x0
 a44: mov  x20, x1
 a48: mov  x0, x2        <- the Array is one word, in x0
 a78: blr  x8
 a80: str  x0, [sp, #0x20]   <- and one word out, in x0
```

Same ownership: the argument is +0 and the result is +1.

[PROVED] The same facts re-measured from Go, without reading any
disassembly, in `swiftclosure/value_darwin_arm64_test.go`:
`TestStringValueRoundTrip`, `TestStringArgumentIsBorrowed` (the argument is
still readable after three callbacks, so nothing released it),
`TestOpaqueValueRoundTrip`, `TestIntArrayRoundTrip`.

## One trampoline, a register block

A Go callback cannot be handed x0 through x7, x8 and x20 as arguments: there
are ten of them. `swiftclosure/trampoline_value_darwin_arm64.s` writes them to
a block on the Swift stack and hands the callback that block's address; on the
way out it reloads x0 through x7, which is how a closure answers with a direct
result of one or two words. An indirect result was written through the address
that arrived in x8, so nothing comes back in x8.

The block is at a fixed offset from RSP, so it is per frame by construction:
each level of a nest has its own, and each level's context is the x20 that
level's caller supplied. That is the whole of the reentry mechanism.

R27 is saved and restored for the same reason as in C1a: the Go assembler
materialises the address of `·valueCallback` through R27, so a trampoline that
does not save it hands Swift a Go address in a callee-saved register.
`TestValueTrampolineKeepsCalleeSavedRegisters` is this trampoline's own gate —
C1a's gate cannot cover it, because it is a different trampoline.

[PROVED] The witness is `swiftclosure/testdata/valuepressure.swift`, built
with `-O`, and it is a witness rather than a hope: `objdump -d
--disassemble-symbols=_$s11c1bpressure15pStringPressureySiS2SXE_SSS7itF` shows

```
 514: stp  x28, x27, [sp, #0x10]
 540: mov  x27, x2       <- the String argument's first word
 554: blr  x26           <- first callback
 584: mov  x0, x27       <- and it is still needed after it
 58c: blr  x26           <- second callback
```

so a clobber of x27 corrupts the second callback's argument. The gate asserts
`mov\tx27,` appears in that disassembly before it trusts the call, and skips
loudly on a toolchain that allocates registers differently.

## Nested reentry

`c1bWrap` in the probe brackets its closure's answer with `<` and `>`, and
each Go level brackets with its own letter, so a run of three levels has one
and only one correct text. `TestNestedReentryKeepsEachLevelsContext` lends
three `(String) -> String` loans at once, each level's Go func calling back
into Swift with the next, and requires `<a(<b(<c(v-a-b)>)>)>`. It also asserts
three loans are live at the innermost point.

`TestNestedReentryMixesShapes` nests a different shape at each level —
indirect aggregate outside, String in the middle, Array inside — so a register
block shared between levels shows up as one level's words arriving at another.

## Panic containment: the rule, and why

**The rule is containment.** A Go panic inside a lent closure has a Swift
frame above it. Swift frames carry no Go unwind information, so a panic that
escapes the callback is not an error the program can report: the process dies
in the middle of a foreign call, with Swift's own cleanup unrun. Failing fast
is therefore not a design choice available at this boundary — it is what
happens if nothing is done, and what it produces is a crash, not a diagnosis.

So `loanBody.run` recovers. The closure answers the shape's zero value — the
empty `String`, an empty `Array`, a zeroed result buffer — the loan is failed,
and every later invocation of that loan answers zero **without running the
func again**. The lender reads `Loan.Err` after the Swift call returns; that
is the only channel a lent func has, because Swift has no Go error to receive.

The same containment covers the other failures that cannot be reported
inwards: a `LendOpaqueFunc` answer of the wrong length, text that cannot be
read out of a Swift `String`, a Go string that cannot be converted. All of
them become `Loan.Err`.

A panic whose value is an `error` is wrapped with `%w`, so a lender that
panics with a sentinel — `swiftcall.ErrClosed` is the one the generated
bindings use — can still test for it with `errors.Is`.

Gates: `TestPanicIsContained` and `TestPanicInsideNestIsContainedAtItsOwnLevel`.
Both run the panicking call in a subprocess, because the defect they
discriminate kills the process rather than failing a test. The nested one
additionally requires that the *outer* level resumes and finishes and that
only the inner loan is failed.

## The G2h handle contract

Unchanged and still enforced: a closure value belongs to the handle whose
binding lends it, a returned loan is not invoked (`Revoked` counts it), and
`Close` from inside a callback rejects every later invocation.
`TestValueClosureAfterHandleClosed` is the value-shaped statement of it: the
handle closes from inside the first callback, the second call answers the zero
value and reports `swiftcall.ErrClosed` through `Loan.Err`, and the count of
times the lender's func ran does not move afterwards.

`TestReturnedValueLoanIsNotInvoked` is the lifetime half.

## Changed expectations

[PROVED] Derived from the working diff against
`08389c297fab4f08c13ce905f0b685429d06b018`. Nothing was deleted: no checked-in
expectation was removed, and no existing test's expected value was changed.
Two behaviour changes and one derived count are disclosed below.

| Expectation | Before | After | Disclosed at |
| --- | --- | --- | --- |
| `swiftclosure.Loans` — what it counts | live `IntFunc` loans only | live loans of every shape, scalar and value | `swiftclosure/closure_darwin_arm64.go`, doc comment "how many loans are live, of every shape". No checked-in test asserts a composition: the generated `TestClosureLoansAreReturned` compares the count before and after a call, which stays correct. |
| `swiftclosure.Revoked` — what advances it | an invocation of a returned scalar loan | that, and an invocation of a returned or unknown value loan | `swiftclosure/value_darwin_arm64.go`, `invokeValue`; `TestReturnedValueLoanIsNotInvoked` pins it. C1a's `Revoked` gates compare deltas and are unaffected. |
| `go vet ./...` line count | 22 | 26 | the four new lines are all `possible misuse of unsafe.Pointer` in `swiftclosure/value_darwin_arm64.go`, at the three `unsafe.Pointer(f.X[0])` / `unsafe.Pointer(f.Ret)` conversions and the `unsafe.Pointer(block)` one. Every one converts an address Swift supplied, which is what the check exists to flag and what this boundary is made of; the pre-existing 22 in `internal/swiftuiprobe` and `internal/objcblock` are the same shape. |

No ledger entry changed: `swiftgen/testdata/swiftfixture.ledger.json` is not
in this slice's diff.

## Gates and the null control

[PROVED] `go test -count=1 -v ./swiftclosure/`: **20 PASS, 0 SKIP, 0 FAIL**.
That is the null control, and it includes C1a's seven.

[PROVED] `gofmt -l . | wc -l` prints `0`. `go build ./...` succeeds.
`go test -count=1 ./...` exits 0.

New gates in this slice:

| Gate | What it holds |
| --- | --- |
| `TestValueSymbolsAreTheMangledOnes` | the probe exports the four mangled symbols the tests call |
| `TestStringValueRoundTrip` | `(String) -> String` over five rows, inline and heap-backed storage in both directions, plus non-ASCII |
| `TestStringArgumentIsBorrowed` | the argument is +0: three callbacks and it is still readable |
| `TestOpaqueValueRoundTrip` | address-only aggregate, argument address in x0 and result address in x8 |
| `TestIntArrayRoundTrip` | `([Int]) -> [Int]`, one word each way, argument still readable after |
| `TestNestedReentryKeepsEachLevelsContext` | three levels, each with its own context |
| `TestNestedReentryMixesShapes` | three levels, a different value shape at each |
| `TestReturnedValueLoanIsNotInvoked` | a returned value loan does not run |
| `TestValueClosureAfterHandleClosed` | G2h: Close from inside a callback rejects, and the func stops running |
| `TestPanicIsContained` | a panic does not unwind through Swift |
| `TestPanicInsideNestIsContainedAtItsOwnLevel` | it is contained at its own level, and the outer level finishes |
| `TestOpaqueWrongSizeIsContained` | a wrong-length answer does not write past Swift's buffer |
| `TestValueTrampolineKeepsCalleeSavedRegisters` | this trampoline's AAPCS64 obligation |

## Rule 3 ledger: every gate, its failure mode, and the mutation that reddens it

[PROVED] Run by `teeth.py` in the session scratchpad. Each row copies the
source to a byte backup, mutates the copy on disk in place, runs
`go test -count=1 -v -run '^<gate>$' ./swiftclosure/`, then restores from the
backup and `filecmp`s byte for byte — `git checkout` is never used, because
the tree is dirty. A run whose output carries a build marker
(`[build failed]`, `[setup failed]`, `build constraints exclude`, `typecheck`,
`# github.com/tmc/swiftgo`) is REJECTED, not counted; a `--- SKIP` is
REJECTED. RED means `=== RUN <gate>` followed by `--- FAIL: <gate>`. Four rows
are marked *fault*: the gate started, did not pass, produced no build marker,
and the process died — the classifier's other accepted form, and the same one
C1a's `gateMutation.fault` exists for. The null control is the whole
unmutated package, green at 20 PASS / 0 SKIP, printed before the first row.

**15 of 15 rows RED.**

| Gate | Failure mode | Mutation | Result |
| --- | --- | --- | --- |
| `TestNestedReentryKeepsEachLevelsContext` | a level dispatches with a neighbouring level's context | `valueLoans.m[f.Ctx]` → `valueLoans.m[f.Ctx-1]` | RED (fault: SIGSEGV inside the Swift call, a wrong level's context word read as a String) |
| `TestNestedReentryKeepsEachLevelsContext` | the context does not come from x20 | trampoline stores R21 instead of R20 | RED (fault) |
| `TestNestedReentryMixesShapes` | the answer is not carried back out of the block | trampoline drops the x0/x1 reload | RED (fault) |
| `TestPanicIsContained` | a panic unwinds through Swift | `recover()` → `interface{}(nil)` in `loanBody.run` | RED |
| `TestPanicInsideNestIsContainedAtItsOwnLevel` | the same, at an inner level | the same mutation | RED |
| `TestValueClosureAfterHandleClosed` | a failed loan runs its func again | delete the `b.loan.Err() != nil` early return | RED |
| `TestOpaqueWrongSizeIsContained` | a wrong-length answer is written anyway | delete the `len(out) != size` check | RED |
| `TestStringArgumentIsBorrowed` | the closure releases a +0 argument | `in.Release()` in `LendStringFunc` | RED |
| `TestReturnedValueLoanIsNotInvoked` | a returned loan still runs | `Loan.Return` is a no-op | RED |
| `TestIntArrayRoundTrip` | the Array result word is not written back | `f.X[0] = v.Word()` → `_ = v.Word()` | RED (fault) |
| `TestStringValueRoundTrip` | the context does not come from x20 | trampoline stores R21 instead of R20 | RED |
| `TestStringValueRoundTrip` | a direct result is not carried back | trampoline drops the x0/x1 reload | RED |
| `TestOpaqueValueRoundTrip` | the indirect result address in x8 is lost | trampoline stores ZR instead of R8 | RED |
| `TestValueTrampolineKeepsCalleeSavedRegisters` | the trampoline clobbers a callee-saved register | delete `MOVD R27, 8(RSP)` | RED |
| `TestValueSymbolsAreTheMangledOnes` | the probe stops exporting the symbols the tests call | rename `c1bWrap` in `testdata/value.swift` | RED |

Two rows deserve their own note, because they are the ones C1a was refuted
over the shape of.

- The **panic** rows are subprocess gates on purpose. With the recover removed
  the child process dies rather than failing a test, and the parent reports
  that as `--- FAIL`. A same-process assertion would have been a gate that
  cannot witness its own defect.
- The **callee-saved** row is a separate gate from C1a's, against a separate
  `-O` probe, because the two trampolines are separate code. Deleting C1a's
  R27 lines does not redden anything of C1b's and deleting C1b's does not
  redden anything of C1a's; each has its own witness.
