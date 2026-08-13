# Can a protocol requirement's witness table index be computed at run time?

Measurement report. macOS 26.6 (25G72), arm64, Apple Swift 6.3.2
(swiftlang-6.3.2.1.108). Swift checkout `swiftlang/swift @ 0b01a01b`. Repo
`swiftgo` @ e7f083f.

Every claim is tagged **[PROVED]** (I ran it and observed the result),
**[READ]** (read in the Swift sources, cited file:line), or **[INFERRED]**
(reasoning from a stated premise).

Files changed by this report: this document, `internal/fixture/fixture.swift`
(two protocols, one conforming struct, one existential caller),
`swiftruntime/witness_index_darwin_test.go` (new). Nothing under
`swiftinterface/`, `swiftgen/`, `cmd/`, `docs/specs/spec.md` or
`docs/specs/dispatch.md` was touched.

---

## VERDICT (short)

**Yes. A protocol requirement's index in a witness table is computable at run
time from two dlsym-able symbols, with no compiled Swift, and the computation
was verified differentially. [PROVED]**

    index = (dlsym("<protocol>" + reqSuffix + "Tq") - dlsym("<protocol>" + "TL")) / 8

Both symbols are `external` in a library-evolution dylib **[PROVED]**. The
computed indices were used to read words out of two real witness tables, each
word was *called*, and each result matched the same method invoked through
Swift's own compiled direct entry point on the same receiver **[PROVED]** — and
separately matched the linker's address for the correspondingly-demangled `TW`
protocol witness thunk **[PROVED]**.

So `dispatch.md` §11 Q3's blocking sub-question is answered. Witness dispatch
moves from **out of reach** to **measured but unbuilt**. §5 below states exactly
what remains.

**One correction to the arithmetic as it was posed.** The task description, and
the runtime's own code, add `WitnessTableFirstRequirementOffset` (= 1). A caller
working from the `TL` symbol must **not**. See §2 — this is the single most
likely way to get this wrong, and it is the error that a resolution-only check
would have shipped.

---

## 1. Do the symbols resolve, and are they global? (gates 1 and 2)

Fixture: `SwiftwitnessxThree` (three requirements) and `SwiftwitnessxTwo` (two),
both conformed to by `SwiftwitnessxImpl`, built with
`swiftc -emit-library -enable-library-evolution`.

`nm -gm` reports both kinds of symbol as `external`, in
`(__TEXT,__constg_swiftt)` **[PROVED]**:

```text
0000000000007d74  external  protocol requirements base descriptor for swiftfixture.SwiftwitnessxThree
0000000000007d7c  external  method descriptor for swiftfixture.SwiftwitnessxThree.first() -> Swift.Int
0000000000007d84  external  method descriptor for swiftfixture.SwiftwitnessxThree.second() -> Swift.Int
0000000000007d8c  external  method descriptor for swiftfixture.SwiftwitnessxThree.third() -> Swift.Int
0000000000007dc0  external  protocol requirements base descriptor for swiftfixture.SwiftwitnessxTwo
0000000000007dc8  external  method descriptor for swiftfixture.SwiftwitnessxTwo.zeta() -> Swift.Int
0000000000007dd0  external  method descriptor for swiftfixture.SwiftwitnessxTwo.alpha() -> Swift.Int
```

Mangled: `$s12swiftfixture18SwiftwitnessxThreeTL`,
`$s12swiftfixture18SwiftwitnessxThreeP5firstSiyFTq`. The `TL` suffix is
remangled at `lib/Demangling/Remangler.cpp:2933-2937` **[READ]**. Both resolve
through `dlsym` on the loaded dylib **[PROVED]** — the test resolves them, it
does not read `nm`.

Gates 1 and 2 are open.

## 2. The `+1` is already in the symbol, and must not be added again

`WitnessTableFirstRequirementOffset = 1` at
`include/swift/ABI/MetadataValues.h:1835` **[READ]**; the layout it describes is
asserted in `stdlib/public/runtime/Casting.cpp:1267` **[READ]**.

There are **two different bases** in the Swift sources and they are not
interchangeable:

- The **runtime** subtracts from `requirements.data()`, the address of the first
  requirement itself, and therefore must add the offset back
  (`stdlib/public/runtime/Metadata.cpp:6609`) **[READ]**:

      unsigned witnessIndex = (reqDescriptor - requirements.data()) +
        WitnessTableFirstRequirementOffset;

- The **`TL` symbol** does not point at the first requirement. It is emitted at
  the first requirement's address biased by `-WitnessTableFirstRequirementOffset`
  requirement-strides (`lib/IRGen/GenMeta.cpp:1062-1077`) **[READ]**:

      int offset = WitnessTableFirstRequirementOffset;
      auto firstReqAdjustment = llvm::ConstantInt::getSigned(IGM.Int32Ty, -offset);
      address = llvm::ConstantExpr::getGetElementPtr(
          IGM.ProtocolRequirementStructTy, address, firstReqAdjustment);

  and so `computeResilientWitnessTableIndex`
  (`lib/IRGen/GenProto.cpp:4622-4652`) **[READ]** is a bare subtract-and-divide
  with no addend:

      auto offset = IGF.Builder.CreateSub(reqtAddress, baseAddress);
      unsigned factor = protoReqSize / 8;          // protoReqSize is in bits
      return IGF.Builder.CreateUDiv(offset, factorConstant);

A Go caller works from the `TL` symbol, so it is in the compiler's case:
**subtract, divide, do not add.** **[INFERRED from the two cited sites,
[PROVED] by §3.**

The measured addresses agree: `0x7d7c - 0x7d74 = 8`, and `first()` is at witness
table index **1**, not 2 **[PROVED]**.

### Stride

`sizeof(ProtocolRequirement)` is 8 on a 64-bit target: a 4-byte
`ProtocolRequirementFlags` plus a 4-byte relative-pointer union
(`include/swift/ABI/Metadata.h:1849-1858`) **[READ]**. Note the compiler's
`factor` above is `protoReqSize / 8` where `protoReqSize` is measured in *bits*
(`getTypeAllocSizeInBits`), i.e. 64/8 = 8 bytes — not a coincidence of two
eights. **[READ]**

## 3. The computed indices, and the differential verification (gates 3, 4, 5)

`TestWitnessIndexIsComputableFromSymbols`. Computed by the formula, from symbols
resolved at run time; no index appears in the computation:

| protocol | requirement | computed index |
|---|---|---|
| `SwiftwitnessxThree` | `first()`  | 1 |
| `SwiftwitnessxThree` | `second()` | 2 |
| `SwiftwitnessxThree` | `third()`  | 3 |
| `SwiftwitnessxTwo`   | `zeta()`   | 1 |
| `SwiftwitnessxTwo`   | `alpha()`  | 2 |

**[PROVED]**

Three requirements and two protocols, per gate 5. An off-by-one shows up as
`third()` landing outside the four-word table; a stride error shows up at
index 2.

**Landing inside the table proves nothing, so each slot was called.** For every
row above the test reads the word at the computed index, calls it, and compares
against `SwiftwitnessxImpl`'s own compiled non-witness entry point for the same
method with the same receiver. All ten calls agree **[PROVED]**.

The receiver is a stored `base: Int` and each method returns `base + k` for a
distinct `k` (111/222/333/44/55), so a witness invoked with a wrong `self`, or a
read of a neighbouring slot, is a wrong integer rather than a right constant.
Observed under mutation: swapping two comparators yields
`index 1 returned 118, direct entry returned 229` **[PROVED]** — 118 = 7+111 and
229 = 7+222, which is simultaneous evidence that `self` reached the witness and
that the two slots are distinct.

### Independent check against the linker

`TestWitnessIndexMatchesLinkedWitnessSymbol` recovers the load slide from one
known symbol and checks that the word at each computed index equals
`nm`'s address for the correspondingly-demangled protocol witness thunk
(`$s12swiftfixture17SwiftwitnessxImplVAA0B5ThreeA2aDP5firstSiyFTW` and friends)
**[PROVED]**. Calling proves the slot behaves correctly; this proves it *is* the
symbol the name says, so a witness that happened to forward correctly could not
pass by accident.

### The one leading word

`TestWitnessTableWordZeroIsTheConformanceDescriptor` re-measures, for both
conformances, that word 0 is exactly the address the `Mc` symbol resolves to
**[PROVED]**. If a future toolchain grew the header every index would shift by
one; this test fails first and names the reason.

### Witness calling convention

A witness thunk is `convention(witness_method)`. Read from the IR `swiftc`
emits for a minimal protocol **[PROVED]**:

    define swiftcc i64 @"$s2wm1SVAA1PA2aDP1fSiyFTW"(ptr noalias swiftself %0, ptr %Self, ptr %SelfWitnessTable)

so `self` arrives by address in `x20`, and `Self` metadata and the `Self`
witness table are ordinary leading arguments in `x0`/`x1`. This is what the
test's `callWitness` does, and the calls return correct values, so the shape is
confirmed for this signature **[PROVED]**. It is *not* generalised: a witness
taking arguments, returning indirectly, throwing, or mutating was not measured.

### Mutation evidence

Each check was mutated on a scratch copy and confirmed RED, then restored from
the copy (never `git checkout --`):

| mutation | result |
|---|---|
| stride 8 → 16 | RED: `requirement offset 8 is not a multiple of 16` |
| add the runtime's `+1` | RED: index assertions fire, then the read runs off the table |
| swap two direct comparators | RED: `returned 118 … direct entry returned 229` |
| word 0 → word 1 in both header checks | RED, both |

**[PROVED]**

## 4. Relative witness tables (gate 6)

**Darwin's shipping stdlib uses absolute tables. [PROVED]**
`TestDarwinStdlibWitnessTablesAreAbsolute` resolves `$sSiSQsWP` and `$sSiSQsMc`
through `RTLD_DEFAULT` and confirms word 0 of the stdlib's
`Swift.Int : Swift.Equatable` table is the whole address of the conformance
descriptor, not a small displacement. The fixture, built with the shipping
toolchain's defaults, is likewise absolute.

The relative mode is reachable but is not the default:
`-Xfrontend -enable-relative-protocol-witness-tables`
(`include/swift/Option/FrontendOptions.td:1558`) **[READ]** builds, and the IR
it emits makes the difference plain **[PROVED]**:

    @"$s2wm1SVAA1PAAWP" = constant [2 x i32] [ ... relative displacements ... ]

Two consequences, both **[INFERRED]** from that IR:

- The **index is unchanged** — still word 0 for the conformance descriptor, then
  one word per requirement. Only the word width (4 vs 8) and the dereference
  (add the displacement to the slot's own address) differ. So this report's
  arithmetic survives; the *load* does not.
- **Nothing at run time announces which mode a dylib was built in.** A Go
  binding cannot detect it. Refusing to guess is the correct posture, and the
  stdlib test above is the tripwire: if Apple ever ships relative tables, it
  goes red.

The relative case is therefore **unmeasured against a real conformance** — I did
not call a witness out of a relative table.

## 5. What this does and does not license

**Established:**

- The index is computable from two run-time symbols, resilient by construction
  **[PROVED]**.
- The formula, including the `TL` bias that the obvious reading gets wrong
  **[PROVED]**.
- Word 0 of a witness table, on two conformances and on the stdlib **[PROVED]**.
- The witness_method convention for a nullary `() -> Int` requirement
  **[PROVED]**.

**Not established, and required before anything is generated:**

1. **Locating the witness table at run time for a conformance that is not
   exported by name.** The test dlsym'd `WP` directly. A real binding would go
   through `swift_conformsToProtocol2` / `swift_getWitnessTable`, which
   `dispatch.md` §11 Q3 records as resolving but which have not been *called*.
2. **The witness convention beyond the nullary case.** Arguments, indirect
   returns, `throws` (`x21`), `mutating` (`@inout self`), and associated-type
   requirements are all unmeasured. `swiftcall`'s existing gaps apply unchanged.
3. **Non-method requirements.** Associated types and inherited-protocol
   conformances also occupy slots (the runtime handles them separately at
   `Metadata.cpp:7199, 7329, 7393` **[READ]**) and were not measured. A protocol
   mixing them is untested here.
4. **Generic conformances.** `WP` on a generic type is a *pattern*, instantiated
   per type-argument, not a table. Untested.
5. **arm64e.** Witness entries would be signed pointers there. Untested; this
   report is arm64 only.
6. **Relative tables against a real conformance** (§4).

### Doctrine

The index must be **computed from the two symbols at run time**, every time.
Emitting a literal — even a correct one — discards exactly the resilience that
makes the route viable: requirement order is a source-order property of the
protocol and moves when the protocol's owner edits it, with no symbol change to
notice. The constant `1` appearing as an expected value in a *test* is an
assertion; the same constant in generated code is a defect.

## 6. Provenance

Measurements executed 2026-08-07 on macOS 26.6 arm64 against a fixture built by
the shipping Swift 6.3.2 toolchain with `-enable-library-evolution`. Ten witness
calls were made through slots located by the computed index; no witness was
called through a hardcoded index. Source citations are against
`swiftlang/swift @ 0b01a01b`.
