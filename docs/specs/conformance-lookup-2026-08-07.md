# Finding a witness table, and calling what is in it

Measurement report. macOS 26.6 arm64, Apple Swift 6.3.2
(swiftlang-6.3.2.1.108). Repo `swiftgo` @ e548982.

Every claim is tagged **[PROVED]** (I ran it and observed the result),
**[READ]** (read in a file, cited file:line) or **[INFERRED]** (reasoning from a
stated premise). Nothing here is tagged [READ] against the Swift sources:
there is no Swift checkout on this machine, so every statement below was
settled by calling something.

Files changed: this document, `internal/fixture/fixture.swift` (one protocol of
twelve requirements, one conformer, one generic type with an unconditional and
a conditional conformance, one type that conforms to nothing),
`swiftruntime/conformance_lookup_darwin_test.go` (new),
`swiftruntime/witness_call_darwin_test.go` (new). Nothing under
`swiftinterface/`, `swiftgen/`, `cmd/` or `example/` was touched.

---

## VERDICT (short)

**A witness table can be located at run time without dlsym'ing it, and a
witness in it can be called from Go — with arguments, mutating, and throwing —
with the result matching Swift's own compiled entry point on the same receiver.
[PROVED]**

Two claims that were handed to me turned out to be wrong, and one that this
repo's own spec recorded as a limitation turned out to be false:

- **A generic type's conformance is not always instantiated per type argument.**
  `SwiftwitnessyBox<Int>` and `SwiftwitnessyBox<String>` get the *same* table,
  which is the emitted `WP` symbol itself. Only a conformance that has to store
  something per-instantiation — a conditional one — is instantiated. **[PROVED]**
- **`witness-convention-2026-08-07.md` §4 says `swiftcall` "cannot currently
  express `swifterror` in `x21` for the witness case". It can.** A throwing
  witness was called, took both paths, and its `x21` matched the direct entry
  point's on both. **[PROVED]**
- The direct-return limit, left unbisected there, is **four words**: a
  four-`Int` result comes back in registers, a five-`Int` one through `x8`.
  **[PROVED]**

And one thing the tests here initially failed to prove, stated plainly in §6.

---

## Part A — `swift_conformsToProtocol2`

Six claims arrived from a summarizer with no local verification. Each was
settled by calling the function.

| | claim | verdict |
|---|---|---|
| A1 | `(const Metadata *, const ProtocolDescriptor *) -> const WitnessTable *` | **holds** [PROVED] |
| A2 | plain C convention, not `SWIFT_CC(swift)` | **consistent, but not decidable from a call site** — see below |
| A3 | returns nullptr when the conformance does not exist | **holds** [PROVED] |
| A4 | the returned table needs no release | **holds** [PROVED], weakly |
| A5 | a permanent negative cache makes a repeated miss cheap | **holds, and it is enormous** [PROVED] |
| A6 | a fully-instantiated generic type gets a table instantiated from the pattern | **false as stated** [PROVED] |

### A1 — the signature [PROVED]

`TestConformsToProtocol2Signature`. Metadata for `SwiftwitnessyImpl` comes from
its `Ma` accessor; the protocol descriptor is the `Mp` symbol. Called with those
two words in `x0` and `x1`, the function returns exactly the address the
`…SwiftwitnessyImplVAA0B6ShapesAAWP` symbol resolves to.

Order is not self-evident — both arguments are pointers, so a swapped pair
type-checks. Under mutation, swapping them **segfaults**, so the order is
measured and not assumed.

### A2 — the calling convention: what a call site can and cannot tell [PROVED, with a stated limit]

The function was called as plain C and worked. That is necessary but not
sufficient evidence for the claim: **for a signature of two pointer arguments
and a pointer result, the C and Swift conventions agree** — `x0`, `x1`, result
in `x0`. A successful call cannot distinguish them. **[INFERRED]**

What a call site *can* observe is that no argument is being taken from a
special register. `TestConformsToProtocol2IgnoresTheSelfRegister` calls it twice
with `0xfeedfacecafebeef` in `x20` and with zero, and gets the identical answer;
the error register comes back clear in every call in the suite. So there is no
`swiftself` and no `swifterror` parameter **[PROVED]**, which is the only part
of the C-versus-swiftcc distinction that could have corrupted anything.

**Honest statement: I did not prove it is declared plain C.** I proved that
calling it as plain C is correct, which is what the binding needs.

### A3 — absence is nullptr [PROVED]

`TestConformsToProtocol2ReportsAbsence` covers three kinds of absence, because
one is not a rule:

- `SwiftwitnessyNonConformer`, a fixture type that conforms to nothing → nil.
- `Swift.Int` against a fixture protocol — a type with many conformances, just
  not this one → nil.
- `SwiftwitnessyBox<Int>` against `SwiftwitnessyCarrier`, a **conditional**
  conformance whose condition is unmet → nil. This is the only one the runtime
  cannot answer from the conformance record alone; it has to evaluate the
  `T: SwiftwitnessxTwo` requirement and fail it.

### A4 — no release [PROVED, weakly]

The table is a plain pointer with no reference count in view, and repeated
lookups return the same address indefinitely with no accounting visible to the
caller. For the instantiated (conditional) case the address is stable across
lookups, so nothing is being handed out per-call that could need freeing
**[PROVED]**. This is weak evidence: it rules out a per-call allocation, not a
process-lifetime one, and there is no API to release such a thing anyway.

### A5 — the negative cache is real and large [PROVED]

`TestConformsToProtocol2CachesNegativeAnswers`, on a `(type, protocol)` pair no
other test in the suite touches:

    first miss 23.42ms, repeated miss 216ns, repeated hit 192ns

Five orders of magnitude. A repeated miss costs the same as a hit.

This measurement is easy to get wrong and I got it wrong first. My initial
version reused a pair an earlier test had already queried and reported a "first
miss" of 625ns — a cache hit, timed and labelled as a cold lookup. The
assertion still passed. The fixed test uses a pair queried nowhere else, and
says so in a comment; under mutation, pointing it back at a pre-warmed pair
makes it **pass** while measuring nothing, which is exactly the failure it now
documents.

The 23ms figure is a first-call cost that includes whatever one-time work the
runtime does on its first negative scan; I am not claiming every cold miss costs
23ms. The claim is the ratio's order of magnitude, and that is what the test
asserts.

### A6 — generic types: the claim is false as stated [PROVED]

`TestConformsToProtocol2OnGenericTypes`. Two different behaviours, and a rule
derived from either alone is wrong about the other:

**Unconditional conformance — one table, shared.**
`SwiftwitnessyBox<T>: SwiftwitnessxTwo`, whose witnesses need nothing from `T`:

    Box<Int>    : SwiftwitnessxTwo -> 0x…360
    Box<String> : SwiftwitnessxTwo -> 0x…360   (the same table)
    the WP symbol                  -> 0x…360   (and it is the emitted symbol)

Nothing is instantiated. The lookup hands back the emitted constant.

**Conditional conformance — instantiated, and cached.**
`SwiftwitnessyBox<T>: SwiftwitnessyCarrier where T: SwiftwitnessxTwo`, which
must store the element's own witness table:

    Box<SwiftwitnessxImpl> : SwiftwitnessyCarrier -> 0x1f5950e78
    repeated                                       -> 0x1f5950e78 (stable)

That address is in the runtime's metadata allocation region, not in the mapped
image, so it is not any emitted constant **[PROVED]**, and it is stable across
lookups, so it is cached **[PROVED]**. Word 0 of the instantiated table is its
conformance descriptor, exactly as for an emitted one, so
`witness-index-2026-08-07.md`'s index arithmetic applies to it unchanged
**[PROVED]**.

**The uninstantiated-pattern half of A6 is not a question that can be asked.**
The first argument is a `Metadata *`. An uninstantiated generic type has no
metadata to pass. There is no call to make.

### The two arguments, from Go

- **Protocol descriptor**: the `Mp` symbol, `dlsym`-able in a
  library-evolution dylib **[PROVED]**.
- **Type metadata**: the type's `Ma` accessor, called with a `MetadataRequest`
  of 0 (complete, blocking) in `x0`, and generic arguments in `x1`… one per
  register **[PROVED]** for zero and one generic parameter. Under mutation,
  dropping the request word so the generic argument shifts into `x0`
  **segfaults**, so the layout is measured.
- Both routes work for a type in a dylib this process `dlopen`ed **[PROVED]** —
  every fixture measurement here is exactly that.
- `swift_getTypeByMangledNameInContext` is the *other* route, already wired up
  in `swiftruntime.go:123`, and is not needed when the accessor symbol is known.
  Not compared here.

### Why the lookup function is not a convenience over dlsym [PROVED]

`TestConditionalConformanceHasNoWitnessTableSymbol`. The conditional conformance
emits a conformance descriptor (`Mc`) and **no witness table symbol at all**:
`dlsym` fails for the mangling, and no symbol in the image's whole table both
names the conformance and ends in `WP`. The table simply does not exist until
something asks for it. `swift_conformsToProtocol2` is the only route.

That test also passed for the wrong reason at first — see §6.

---

## Part B — calling a witness

Every witness below is reached by locating the table with
`swift_conformsToProtocol2` (**not** by resolving `WP`) and reading the word at
the index computed by `witness-index-2026-08-07.md`'s formula. Every result is
compared against Swift's own compiled entry point on the same receiver, never
against a Go-side expectation.

### B1 — nullary, called [PROVED]

`TestWitnessCallNullary`. Matches `SwiftwitnessyImpl.nullary()`.
`witness-index-2026-08-07.md` proved this at the index level; it is now called.

### B2 — a requirement with arguments [PROVED]

`TestWitnessCallWithArguments`. `twoArgs(10, 20)` through the witness matches
the direct entry point. Arguments are weighted by distinct powers of ten, so a
misplaced register is an absurd number rather than a near-miss, and the receiver
is checked to be unchanged afterwards.

This is the case that discriminates. Under the mutation that puts `Self` and the
witness table *first* — the rule that
`witness-index-2026-08-07.md` originally recorded — this test, the mutating
test, the throwing test and both spill tests go **RED**, while the nullary test
and the whole direct-return bisection stay **GREEN**. That is the correction of
`witness-convention-2026-08-07.md`, reproduced as an executable fact.

### B3 — mutating [PROVED]

`TestWitnessCallMutating`. `self` is `@inout` and stays in the `swiftself`
register; the witness writes through it, and the caller's own storage holds the
same value the direct entry point produced on a second receiver. Making the
fixture's `bump` a no-op turns it RED.

### B4 — throwing: `swiftcall` handles it [PROVED]

`TestWitnessCallThrowing`. **The claim in `witness-convention-2026-08-07.md` §4
that `swiftcall` cannot express `swifterror` in `x21` for the witness case is
false.** `swiftcall.Invoke` zeroes `x21` before the call and reads it back, and
that is all a `swifterror` parameter needs on arm64.

Both paths are exercised: a succeeding call returns a clear `x21` and a result
matching the direct entry point; a throwing call returns a non-nil error object
in `x21`, as does the direct entry point on the same argument. Making the
fixture never throw turns it RED.

`Self` metadata and the witness table still *trail the formal arguments* in the
throwing case — `swifterror` is not an argument and displaces nothing
**[PROVED]**, which is what the argument list in this test asserts.

### B5 — the direct-return limit is four words [PROVED]

`TestWitnessDirectReturnLimit`. Requirements returning tuples of one through
five `Int`s. Each call is given a result buffer prefilled with a sentinel; if
Swift wrote into it the return was indirect, and if the sentinel survived, `x8`
was ignored and the return was direct. This reads no compiler output.

| result | words | bytes | return |
|---|---|---|---|
| `Int` | 1 | 8 | direct, `x0` |
| `(Int, Int)` | 2 | 16 | direct |
| `(Int, Int, Int)` | 3 | 24 | direct |
| `(Int, Int, Int, Int)` | 4 | 32 | direct |
| `(Int, …, Int)` | 5 | 40 | **indirect, through `x8`** |

**The boundary is 32 bytes: four registers.** Consistent with, and sharper than,
the 48-byte observation in `witness-convention-2026-08-07.md`. The test also
asserts the transition is monotone — a width that returned directly after a
narrower one went indirect would mean the rule is not a width threshold at all.

Only `Int` results were bisected. A struct with mixed integer and floating-point
fields is a different question and was not asked.

### B6 — arity past the register file [PROVED]

`TestWitnessCallArgumentsSpillToStack`, the two arities that bracket the end of
the integer register file:

- `sevenArgs`: seven formal arguments take `x0`–`x6`, `Self` metadata takes
  `x7`, and the witness table is the **first stack word**.
- `eightArgs`: eight formal arguments fill `x0`–`x7`, and **both** trailing
  words go on the stack.

Both match the direct entry point. `witness-convention-2026-08-07.md` marked
this inferred; it is now measured.

---

## The corrected convention table

Nothing here contradicts `witness-convention-2026-08-07.md` §2; it removes its
inferences and sharpens one row.

| | position | evidence |
|---|---|---|
| indirect result | `x8`, for results wider than four words | **[PROVED]**, §B5 |
| formal arguments | `x0`… in declaration order, then the stack | **[PROVED]**, §B2, §B6 |
| `self` | `x20`, mutating or not | **[PROVED]**, §B2, §B3 |
| error slot | `x21` | **[PROVED]**, §B4 |
| `Self` metadata | the first free argument slot **after** the formal arguments — register or stack | **[PROVED]**, §B2, §B6 |
| `Self` witness table | the one after that | **[PROVED]**, §B2, §B6 |

---

## Mutation evidence

Every check was mutated on a scratch copy in `~/tmp/claude-tmp/`, the mutation
was **grepped for to confirm it landed**, the suite was run, and the file was
restored from the copy. No `git checkout --` was used.

| # | mutation | result |
|---|---|---|
| M1 | witness args: `Self`/table lead instead of trail | **RED** — B2, B3, B4, B6 all fail; B1 and B5 pass, which is the point |
| M2 | requirement index `+1` | **RED** — every witness test |
| M3 | swap the two trailing words | **survived at first**; see §6. **RED** after adding B7 |
| M4 | fixture: mutating `bump` becomes a no-op | **RED** — B3 |
| M5 | fixture: `fallible` never throws | **RED** — B4 (throwing subtest) |
| M6 | wrong expected result value in the bisection | **RED** — all five widths |
| M7 | `swift_conformsToProtocol2` arguments swapped | **RED** (segfault) |
| M8 | `MetadataRequest` word dropped from the accessor call | **RED** (segfault) |
| M9 | negative-cache test times a pre-warmed pair | **survived**; see §6 |
| M10 | no-symbol test points at a symbol that does resolve | **survived at first**; see §6. **RED** after the fix |
| M11 | the `nm` sweep looks for `Mc` instead of `WP` | **RED** |

M7 and M8 are segfaults rather than clean failures. That is a real RED — the
process dies — but it is a coarse signal, and I note it rather than dress it up.

---

## What the tests did not prove, and what was done about it

Three tests were toothless when first written. All three were found by mutation,
not by reading.

**M3 — the two trailing words were interchangeable.** Swapping `Self` metadata
and the `Self` witness table changed nothing. Every requirement of
`SwiftwitnessyShapes` was witnessed by a thunk that forwards straight to a
concrete method on `SwiftwitnessyImpl` and *never reads either word*. So B1–B6
prove the two words do not displace the formal arguments — which is the
correction that mattered — but they could not say which is which.

The fix is `chained()`, satisfied by a **protocol extension default
implementation** rather than by anything the conformer declares. Its witness is
the extension's generic body, which re-dispatches `nullary()` through the
witness table it was handed. `TestWitnessCallSelfWitnessTableIsUsed` calls it
and compares against Swift computing the same thing; with the words swapped it
now segfaults, because the metadata pointer is being used as a witness table.
**[PROVED]**

**M9 — the negative-cache timing measured a warm cache.** Described in §A5.

**M10 — the "no such symbol" test passed because nothing had loaded the
library.** Pointing it at a symbol that does exist still passed. It now resolves
a control symbol from the same image first, so a failure below is absence rather
than an unmapped image, and additionally sweeps the image's entire symbol table
for any `WP` symbol naming that conformance, which does not depend on guessing
the mangling right.

---

## Still unmeasured

- **arm64e.** Witness table entries are signed pointers there. Nothing here
  applies.
- **Relative witness tables.** Unchanged from
  `witness-index-2026-08-07.md` §4: still not called against a real conformance.
- **Non-method requirements.** Associated types and inherited conformances
  occupy slots and are not functions. `SwiftwitnessyShapes` has neither.
- **The direct-return limit for anything but `Int`.** Mixed integer and
  floating-point aggregates, and types with non-trivial copy, were not bisected.
- **`modify`/`read` coroutine requirements.** Not attempted.
- **`async` requirements.** Not attempted.
- **Generic requirements** — a requirement with its own type parameters, which
  would push further witness tables in after `Self`'s. Not attempted.
- **Whether `swift_conformsToProtocol2` is declared plain C.** §A2: proved
  callable as C, not proved declared as C.
- **Whether a returned table ever needs release.** §A4 rules out a per-call
  allocation only.
- **`swift_getWitnessTable`**, the other route named in `dispatch.md` §11 Q3.
  Resolves; never called here.
- **Cross-image conformances.** Everything measured is one type, one protocol,
  one dylib. A conformance declared in image A for a type in image B was not
  tried.

## Provenance

Measurements executed 2026-08-07 on macOS 26.6 arm64 against a fixture built by
the shipping Swift 6.3.2 toolchain with
`swiftc -emit-library -enable-library-evolution`. Every witness was reached
through a run-time conformance lookup and a computed index; none through a
hardcoded index or a dlsym'd table.
