# The `witness_method` calling convention on arm64

Measurement report. macOS 26.6 arm64, Apple Swift 6.3.2
(swiftlang-6.3.2.1.108). Repo `swiftgo` @ 74a0a77.

Every claim is tagged **[PROVED]** (I ran it and observed the result),
**[READ]** (read in the Swift sources, cited file:line), or **[INFERRED]**
(reasoning from a stated premise).

---

## VERDICT (short)

**`Self` metadata and the `Self` witness table are *trailing* parameters. They
follow the formal arguments; they do not lead them.** **[PROVED]**

This corrects a claim that would have passed every test we had. In the nullary
case the two trailing words happen to land in `x0` and `x1`, because there is
nothing in front of them — and the nullary case is the only one
`witness-index-2026-08-07.md` measured. A binding built on "metadata in `x0`,
witness table in `x1`" works on the measured shape and silently corrupts every
requirement that takes an argument.

## 1. Parameter order, from the emitted IR [PROVED]

`swiftc -emit-ir -enable-library-evolution` on a five-requirement protocol.
Signatures of the `TW` witness thunks, verbatim:

```llvm
define swiftcc i64 @"…P7nullarySiyFTW"(
    ptr noalias swiftself %0, ptr %Self, ptr %SelfWitnessTable)

define swiftcc i64 @"…P7twoArgsyS2i_SitFTW"(
    i64 %0, i64 %1, ptr noalias swiftself %2, ptr %Self, ptr %SelfWitnessTable)

define swiftcc void @"…P6mutateyySiFTW"(
    i64 %0, ptr swiftself %1, ptr %Self, ptr %SelfWitnessTable)

define swiftcc i64 @"…P8fallibleyS2iKFTW"(
    i64 %0, ptr noalias swiftself %1, ptr noalias swifterror %2,
    ptr %Self, ptr %SelfWitnessTable)

define swiftcc void @"…P3bigSi_S5ityFTW"(
    ptr noalias sret(<{ 6 x %TSi }>) %0, ptr noalias swiftself %1,
    ptr %Self, ptr %SelfWitnessTable)
```

`%Self` and `%SelfWitnessTable` are last in all five, without exception
**[PROVED]**.

Also visible here: `mutate` is the only one whose `swiftself` is not `noalias`,
which is the `@inout self` of a mutating requirement **[PROVED]**. It stays in
the `swiftself` position; mutating does not change where the receiver goes.

## 2. Register assignment, from the emitted assembly [PROVED]

The IR fixes the order; it does not by itself fix the registers. Compiling a
generic caller `callTwo<T: P>(_ v: T) -> Int { v.twoArgs(10, 20) }` with `-O`
gives the call sequence directly:

```asm
    mov  x3, x2          ; witness table -> x3
    mov  x2, x1          ; Self metadata -> x2
    mov  x20, x0         ; self          -> x20
    ldr  x8, [x3, #16]   ; load witness from the table
    mov  w0, #10         ; first argument
    mov  w1, #20         ; second argument
    blr  x8
```

The formal arguments take `x0` and `x1`; `Self` is pushed to `x2` and the
witness table to `x3` **[PROVED]**. The receiver is in `x20` and is decoupled
from the argument registers, so it displaces nothing **[PROVED]**.

The general rule, then:

| | position |
|---|---|
| indirect result | `x8` (`sret`), when the result is too large to return in registers |
| formal arguments | `x0`… in declaration order |
| `self` | `x20` (`swiftself`), always, mutating or not |
| error slot | `x21` (`swifterror`), for a throwing requirement |
| `Self` metadata | first free argument register **after** the formal arguments |
| `Self` witness table | the one after that |

The last two rows are the correction. **[PROVED]** for the zero- and
two-argument cases; **[INFERRED]** for other arities, from the IR order in §1
plus the standard `swiftcc` register assignment.

`big()` returns six `Int`s — 48 bytes — and is returned indirectly through
`sret`, consistent with a four-register direct-return limit **[PROVED]**. The
exact boundary was not bisected.

## 3. A second, independent confirmation of the index formula [PROVED]

`ldr x8, [x3, #16]` loads the witness from byte offset 16 of the table, which is
word 2. `twoArgs` is the second requirement declared, and
`witness-index-2026-08-07.md` computes its index as 2 — conformance descriptor
at word 0, then one word per requirement in source order.

That report derived the index by subtracting `dlsym` addresses. This one reads
the offset the *optimizer* chose, by a completely different route, and gets the
same number. The `+1` bias that report warns about is visible here as the reason
word 0 is skipped.

## 4. What remains unmeasured

All four of the following were closed by `conformance-lookup-2026-08-07.md`,
which calls witnesses rather than reading compiler output. Two of them were
closed by being contradicted:

- ~~**No witness was called through these conventions from Go.** This report
  reads compiler output. `swiftcall` cannot currently express `swifterror` in
  `x21` for the witness case, nor a `modify` coroutine.~~ **Witnesses are now
  called, and the `swifterror` claim is false**: `swiftcall` zeroes `x21` before
  a call and reads it back, which is all a `swifterror` parameter needs, and a
  throwing witness was called on both paths. The `modify` coroutine remains
  unattempted.
- ~~**Arity beyond two**, and the point at which arguments spill to the stack and
  push `Self`/`SelfWitnessTable` with them. §2 marks this inferred.~~ Measured
  at seven and eight formal arguments.
- ~~**The direct-return register limit** was not bisected; only the 48-byte case
  was observed to go indirect.~~ Bisected: **four words (32 bytes)** for an
  all-`Int` result.
- **arm64e**, where the witness table pointer and the entries are signed.
- **Associated-type and inherited-conformance requirements**, which occupy slots
  but are not functions.
