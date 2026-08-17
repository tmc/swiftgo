# T2b — opaque result types and erasure

Slice T2b, the other half of T2. T2a measured the existential container; this
slice measures the two ways a Swift API declines to *name* a result: an opaque
result type (`some P`) and an erasing box (SwiftUI's `AnyView`, and the
fixture's `T2bxAnyValue`).

They are different mechanisms and conflating them produces a plausible wrong
answer rather than a fault, which is this project's specification section 3.2.
An opaque result is resolved **statically**: the compiler fixes the underlying
type and records it in an opaque type descriptor emitted beside the symbol,
which the caller reads at run time. An erasing box is resolved by **nothing**:
it is an ordinary nominal struct holding a retained class reference, it has no
descriptor, and the erased child's type is genuinely gone.

Baseline: 6f7ad54. Toolchain: Apple Swift 6.3.3 (swiftlang-6.3.3.1.3),
arm64-apple-macosx26.0, macOS 26.5 SDK. Host: darwin/arm64.

## What landed

* **`swiftopaque`**, a new package. It resolves an opaque type descriptor from
  a function symbol, recovers the underlying type through
  `swift_getOpaqueTypeMetadata`, allocates the indirect-result buffer from that
  type's value witness table, owns the value, and destroys it exactly once. It
  also owns the one place the hidden argument words are ordered.
* **`swiftmangle`** writes `Qr` in result position, gated against the compiler's
  own export table.
* **`swiftgen`** admits `some P` results. Four declarations moved from refused
  to admitted, including `makeOpaqueValue`, which had stood refused since the
  fixture was written.
* **`internal/fixture/fixture.swift`** gained the shapes the measurements need:
  a provenance trio, an argument-order operand, an erasing box, and one
  declaration per named refusal.

## The descriptor, measured

[PROVED] The opaque type descriptor's symbol is the function's own mangled
symbol with `QOMQ` appended. Run on a fresh `-enable-library-evolution` build of
the shipped fixture:

```
$ nm -gU libswiftfixture.dylib | grep -E 't2bxOpaque(Direct|Indirect|Owned)|t2bxOrderCode'
0000000000010e24 T _$s12swiftfixture16t2bxOpaqueDirectyQrSiF
0000000000010e48 T _$s12swiftfixture18t2bxOpaqueIndirectyQrSiF
0000000000010e6c T _$s12swiftfixture15t2bxOpaqueOwnedyQrSiF
0000000000011148 T _$s12swiftfixture13t2bxOrderCodeyQrSi_S2itAA04T2bxC0RzAaCR_r0_lF
000000000001d52c S _$s12swiftfixture16t2bxOpaqueDirectyQrSiFQOMQ
000000000001d554 S _$s12swiftfixture18t2bxOpaqueIndirectyQrSiFQOMQ
000000000001d57c S _$s12swiftfixture15t2bxOpaqueOwnedyQrSiFQOMQ
000000000001d5d0 S _$s12swiftfixture13t2bxOrderCodeyQrSi_S2itAA04T2bxC0RzAaCR_r0_lFQOMQ

$ nm -m libswiftfixture.dylib | grep t2bxOpaqueDirectyQrSiFQOMQ
000000000001d52c (__TEXT,__constg_swiftt) external _$s12swiftfixture16t2bxOpaqueDirectyQrSiFQOMQ

$ xcrun swift-demangle '$s12swiftfixture16t2bxOpaqueDirectyQrSiFQOMQ'
$s12swiftfixture16t2bxOpaqueDirectyQrSiFQOMQ ---> opaque type descriptor for
  <<opaque return type of swiftfixture.t2bxOpaqueDirect(Swift.Int) -> some>>
```

[PROVED] The descriptor is found by `dlsym`, which searches only images the
process loaded globally. `swiftruntime.Runtime.Load` opens with `RTLD_LOCAL`, so
`swiftopaque.Open` takes a resolver — `*swiftcall.Image`, which opens with
`RTLD_GLOBAL` and is what a generated package already holds.

## Provenance: the underlying type comes from the descriptor

The existing fixture could not prove this. `CustomValueProtocol` had exactly one
conformer, so recovering `ConcreteCustomValue` is indistinguishable from
guessing "the module's conformer of the protocol named in the signature". The
fixture now declares three functions whose signatures are **identical apart from
their names**:

```swift
@inline(never) public func t2bxOpaqueDirect(_ n: Int)   -> some CustomValueProtocol
@inline(never) public func t2bxOpaqueIndirect(_ n: Int) -> some CustomValueProtocol
@inline(never) public func t2bxOpaqueOwned(_ n: Int)    -> some CustomValueProtocol
```

[PROVED] by `TestT2bUnderlyingComesFromTheDescriptor` (swiftopaque):

| function | underlying type | size | inline | trivial | value read back |
|---|---|---|---|---|---|
| `t2bxOpaqueDirect` | `swiftfixture.ConcreteCustomValue` | 8 | true | true | 105 |
| `t2bxOpaqueIndirect` | `swiftfixture.T2bxWideValue` | 40 | **false** | true | 235 |
| `t2bxOpaqueOwned` | `swiftfixture.T2bxOwnedValue` | 8 | true | **false** | 305 |

No function of the source spelling produces this table. A size rule gets two of
the three wrong; a "unique conformer" rule gets two of the three wrong; and the
first and third are the same size and differ only in triviality, so a residency
or width rule cannot separate them either.

The value is read back through the protocol, not by reading the buffer: the
metadata comes from the descriptor and the witness table from a conformance
query, and both are handed to `t2bxOpaqueCode<T: CustomValueProtocol>(_ v: T)`.

[PROVED, teeth] Deleting the descriptor read and answering with the protocol's
canonical conformer reddens the gate — see the Gates table, case M1. If it did
not, the gate would be planting its own evidence (the G2m shape) and this
section would be a refutation.

## Argument order

[PROVED] Measured, then gated. `t2bxOrderCode<A: T2bxOrder, B: T2bxOrder>(_ p0:
Int, _ p1: Int, _ p2: Int) -> some CustomValueProtocol` carries every hidden
word an opaque call can carry: three formals, two type metadata words, two
witness tables and an indirect-result register. Each operand contributes its own
decimal field, so no transposition can coincidentally agree:

| field | source | value with `A=T2bxOrderA, B=T2bxOrderB` |
|---|---|---|
| units | `p0` | 1 |
| tens | `p1` | 20 |
| hundreds | `p2` | 300 |
| thousands | `MemoryLayout<A>.size` | 8_000 |
| hundred-thousands | `MemoryLayout<B>.size` | 2_400_000 |
| ten-millions | `A.t2bxTag` (a **static** requirement, through wt(A)) | 30_000_000 |
| hundred-millions | `B.t2bxTag` (through wt(B)) | 700_000_000 |

`t2bxOrderCode<A, B>(1, 2, 3)` reads back as **732408421** and
`t2bxOrderCode<B, A>(1, 2, 3)` as **370824421** (the trailing 100 is
`ConcreteCustomValue.getValue`). The measured placement is

```
x8  indirect result | x0..x2 formals in declaration order | x3..x4 all metadata
| x5..x6 all witness tables
```

which is the order `swiftgen/generic.go`'s single non-restarted allocator
already builds and which `docs/specs/witness-convention-2026-08-07.md` records
for Self.

The witness fields use a **static** protocol requirement deliberately: a
`wt(A) <-> wt(B)` transposition then dispatches against the other type with no
instance involved, which is silent and confidently wrong rather than a fault.

[PROVED] `TestT2bFormalOrderIsObservable` calls all six permutations of
(1, 2, 3) and requires six distinct answers, so a transposition among the
three same-typed Int formals is visible. This matters because
`swiftcall` fills `x0..` for `KindInt` and `v0..` for `KindFloat` with
independent counters: a gate whose operands were floats and ints could not
discriminate at all.

## Opaque and erasure take different paths

[PROVED] by `TestT2bOpaqueAndErasureTakeDifferentPaths` (swiftopaque), one
measurement per row:

| | opaque result | erasing box |
|---|---|---|
| descriptor | `…QOMQ` exists, exported | **no such symbol** for either erase function |
| underlying type | recovered: 8-byte `ConcreteCustomValue` / 40-byte `T2bxWideValue` | not recoverable |
| return | indirect, through x8, into a VWT-sized buffer | direct, one word in the first result register |
| child's identity | is the answer | gone: both children erase to the same `T2bxAnyValueStorage` |
| ownership | underlying type's destroy witness | the box type's destroy witness over one word |

[PROVED] `swiftfixture.T2bxAnyValue` measures size 8, stride 8, align 8,
non-trivial, inline, value witness flags `0x00010007`. [READ] The survey
measured the same flags on `SwiftUI.AnyView`; no gate here asserts that, and
real `AnyView` is unbound, so the comparison is not a property of this commit.
`T2bxAnyValue` is a `@frozen` one-word wrapper around
a retained class reference, which is why it comes back directly in a register
even out of a resilient module.

[PROVED] Erasure round-trips with the child's *behaviour* observable and its
*type* not: `t2bxEraseDirect(5)` and `t2bxEraseWide(5)` both return a
`T2bxAnyValueStorage`, and only `t2bxAnyValueCode` tells them apart, at 105 and
235. Two erasures then destroyed move `T2axTracker.gone` by exactly 2.

In the generator the two are separated by admission: `some P` is bound,
`T2bxAnyValue` is refused **by name** (see Disclosed limits), not by the generic
"no measured Go lowering" that would have left them indistinguishable in the
ledger.

## The descriptor index

[PROVED] The descriptor's argument list is the underlying types followed by the
conformance entries, and `swift_getOpaqueTypeMetadata` neither bounds-checks the
index nor type-checks what it returns. Asking `t2bxOpaqueDirect`'s
single-result descriptor for index 1 returns a **witness table as metadata with
`err == nil`** (it reads back as `kind=class`); index 2 is a clean `ErrNotFound`.
A gate that only checked the error would be vacuous here.

`swiftopaque.Open` therefore takes the number of opaque results the signature
declares, and `Underlying` refuses any index outside it. That is prevention, not
detection: the conformance entry is unreachable by construction rather than
caught after the fact. Two teeth cover it anyway — M2 moves the index past the
bound inside the package, and M3 loosens the bound itself.

`t2bxOpaquePair`'s descriptor really does declare two, and index 0 and 1 resolve
to `ConcreteCustomValue` and `T2bxWideValue`; index 2 is refused.

## Gates

Every tree mutation runs against a tar copy of the working tree (never
`git checkout --`), with the null control first, and the runner rejects
`[build failed]`, `[setup failed]`, `build constraints exclude`, typecheck
errors and `--- SKIP`, and requires `=== RUN <gate>`.

| # | mutation | file | gate | result | caught by |
|---|---|---|---|---|---|
| null | none | — | `go test ./swiftopaque/` | GREEN (required before any row below) | — |
| M1 | underlying type answered from the protocol, not the descriptor | `swiftopaque/swiftopaque.go` | `TestT2bUnderlyingComesFromTheDescriptor` | RED | assertion |
| M2 | descriptor index moved past the underlying types | same | `TestT2bUnderlyingComesFromTheDescriptor` | RED | fault |
| M3 | opaque-result count off by one | same | `TestT2bDescriptorIndexIsBounded` | RED | assertion |
| M4 | `QOMQ` suffix dropped from the symbol | same | `TestT2bOpaqueAndErasureTakeDifferentPaths` | RED | assertion |
| M5 | type metadata arguments reversed — md(A) ↔ md(B) | same | `TestT2bArgumentOrder` | RED | assertion |
| M6 | witness table arguments reversed — wt(A) ↔ wt(B) | same | `TestT2bArgumentOrder` | RED | assertion |
| M7 | witness tables placed before the type metadata | same | `TestT2bArgumentOrder` | RED | fault |
| M8 | hidden words placed before the formal arguments | same | `TestT2bArgumentOrder` | RED | fault |
| M9 | opaque value's destroy skipped | same | `TestT2bOwnershipLedger` | RED | assertion |
| null | none | — | generated package's own tests | GREEN | — |
| M10 | generated `UnderlyingType` answered by a constant | generated `swiftfixture.go` | `runMutationTeeth` | RED | differential disagreement |
| M11 | generated call's indirect-result register dropped | generated `swiftfixture.go` | `runMutationTeeth` | RED | fault |

[PROVED] The "caught by" column is the runner's own report, not an inference:
`runTreeMutationTeeth` logs `caught by an assertion` when the output contains
`--- FAIL: <gate>` and `caught by a fault during the gate` otherwise, and
`runMutationTeeth` distinguishes a differential disagreement from a fault the
same way.

M5 and M6 are the two silent ones. Neither faults, neither changes any error,
and both are visible only because the answer is a decimal composition: md(A) ↔
md(B) swaps the 8_000 and 2_400_000 fields, and wt(A) ↔ wt(B) swaps the
30_000_000 and 700_000_000 fields.

M2, M7, M8 and M11 fault. They are real REDs and the gate ran — the runner
requires `=== RUN <gate>` and rejects a build failure — but a fault is a defect
that announces itself, so they are reported as faults and not as evidence that
the gate can see a plausible wrong answer. M5, M6, M1 and M9 are what carry that
claim.

Every row is registered in `swiftgen/mutationmanifest_test.go`, which the
untagged suite checks: the tagged suite's case set must be exactly the recorded
set, each with its gate, its null control and an anchor found in the case.

## What the gates do NOT cover — RULE 5

* **Erasure taking the opaque path** cannot be constructed from the fixture:
  `t2bxEraseDirect` has no `…QOMQ` symbol at all, so nothing about the fixture
  makes an erasing box acquire a descriptor. What *is* constructible, and is
  gated, is the generator-side collapse: M4 drops the suffix rule, after which
  `swiftopaque.Open` succeeds on an erasing symbol, and
  `TestT2bOpaqueAndErasureTakeDifferentPaths` reddens by assertion. The gate
  asserts the erasure rows before it opens any opaque descriptor, deliberately:
  in the other order M4 faulted on the opaque side and never reached the claim
  it is supposed to cover.
* **Metadata and witness tables interleaved inside `Arguments`** is not
  constructible from outside the package: they go in through `AddType` and
  `AddWitness` and are ordered in one function. That is prevention, not gate
  coverage, and it is not banked as a RED. What is gated is `Words` itself
  (M5–M7), which is where the ordering lives.
* **A formal-argument transposition** has no shipped site to mutate: the caller
  chooses the order of its own arguments. What is proved instead is
  *discriminability* — six permutations, six distinct answers — which is the
  property that makes such a transposition visible at all. It is stated as a
  positive measurement, not as a RED.
* **A double destroy** of an opaque value is not constructible: `Value.Destroy`
  nils its handle, so the second call is a no-op. `TestT2bOwnershipLedger`
  asserts that the counter does not move on the second call, which is a property
  and not gate coverage.

## Changed expectations

Every value below is a checked-in expectation whose value changed. None was
deleted.

1. `swiftgen/testdata/swiftfixture.ledger.json`, read from the file:
   * `total` 423 → **481** (58 declarations added to the fixture: 4 admitted, 54 refused)
   * accepted 181 → **185**
   * refused 242 → **296**
   * `reason_histogram` keys 61 → **70**
2. The accepted-identity **set** diff against 6f7ad54 has **zero removals** and
   exactly four additions:
   ```
   swiftfixture..makeOpaqueValue:=Swift.Int#false->some swiftfixture.CustomValueProtocol
   swiftfixture..t2bxOpaqueDirect:=Swift.Int#false->some swiftfixture.CustomValueProtocol
   swiftfixture..t2bxOpaqueIndirect:=Swift.Int#false->some swiftfixture.CustomValueProtocol
   swiftfixture..t2bxOpaqueOwned:=Swift.Int#false->some swiftfixture.CustomValueProtocol
   ```
   The refused-identity set loses exactly one identity,
   `swiftfixture..makeOpaqueValue:…`, which is the same declaration moving to
   accepted.
3. The histogram key
   `result type "some swiftfixture.CustomValueProtocol": type "some swiftfixture.CustomValueProtocol" has no measured Go lowering`
   is **gone**, and the `has no measured Go lowering` family drops from 7 to 6.
   The other six declarations that shared the family string are unchanged.
4. `swiftgen/swiftgen_darwin_test.go`, `TestGenerateFixture`'s bound list: four
   names added — `MakeOpaqueValue`, `T2bxOpaqueDirect`, `T2bxOpaqueIndirect`,
   `T2bxOpaqueOwned`. None removed.
5. `swiftgen/swiftgen_darwin_test.go`, `TestGenerateFixture`'s
   `wantIdentities`: the same four identities added in declaration order. None
   removed.
6. `swiftgen/swiftgen_darwin_test.go`, `TestGenerateFixture`'s
   `wantReceiverReasons` counts, all of which grew because the fixture grew:
   `deinitializer is not callable from Go` 7 → 10;
   `property accessor is unresolved or unsupported` 30 → 41;
   `receiver parent has inheritance or conformance` 26 → 37;
   `receiver parent is not a resilient struct` 37 → 42;
   `static receiver property is unsupported` 4 → 7;
   `unsupported property type` 14 → 15.
   The other eleven keys are unchanged.
7. `swiftgen/swiftgen_darwin_test.go`, `TestGenerateFixtureRefusals`: the row
   `{"makeOpaqueValue", "no measured Go lowering"}` is **replaced**, in the
   project's established style, by a comment recording that it is now bound
   plus seven rows naming the shapes T2b still declines. This is a value
   change with disclosure, not a deletion of coverage: `makeOpaqueValue` now
   appears in the accepted-identity list and in the ledger.
8. `swiftmangle/function_darwin_test.go`: `fixtureSource` gained
   `protocol Marked`, `struct Marker` and `opaqueResult`, and the case table
   gained `opaqueResult`. The gate requires the case count to equal the export
   count, so both moved together.
9. `swiftgen/mutationmanifest_test.go`: eleven entries added. None removed.

## Disclosed limits

Every shape below is refused by a **named** reason produced by a declaration the
fixture actually contains. The ledger index and the exact string are listed so
that no refusal here is a string no input can reach — the C2c defect.

| shape | fixture declaration | ledger | refusal |
|---|---|---|---|
| a protocol with an associated type | `t2bxOpaqueAssoc -> some T2bxAssoc` | 466 | `protocol swiftfixture.T2bxAssoc has associated type Element; the underlying type is in the descriptor and its associated type is not, which needs the associated-type walk` |
| a refined protocol | `t2bxOpaqueRefined -> some T2axRefined` | 472 | `protocol swiftfixture.T2axRefined refines swiftfixture.T2axValue; nothing here reads a refined protocol's own requirements, so the conformance the underlying type carries is not known` |
| a class-constrained protocol | `t2bxOpaqueClassOnly -> some T2axClassOnly` | 477 | `opaque result some swiftfixture.T2axClassOnly is constrained to a class; its underlying type is a reference and the return convention for one is unmeasured` |
| a tuple of opaque results | `t2bxOpaquePair -> (some P, some P)` | 478 | `result element 0 is the opaque type "some swiftfixture.CustomValueProtocol"; a tuple of opaque results shares one descriptor and its element placement is unmeasured` |
| a protocol of another module | `t2bxOpaqueForeign -> some Swift.Hashable` | 479 | `opaque result some Swift.Hashable names protocol Swift.Hashable, which this module does not declare` |
| `@_alwaysEmitIntoClient` | `t2bxOpaqueInlined -> some P` | 480 | `emit-into-client: body is emitted into the client; no ABI symbol exists to call` |
| the erasing box, as a result | `t2bxEraseDirect -> T2bxAnyValue` | 458, 459 | `T2bxAnyValue is an erasing box: a frozen struct whose one stored property is the class reference swiftfixture.T2bxAnyValueStorage, so the value is returned directly in one register at +1 and nothing here runs the release it owes` |
| the erasing box, as a parameter | `t2bxAnyValueCode(_ b: T2bxAnyValue)` | 460 | the same string, wrapped as `parameter 0 has type …` |
| a generic function with an opaque result | `t2bxOrderCode<A, B>` | 452 | `generic-runtime: conformance requirement A : swiftfixture.T2bxOrder; no witness table is acquired` (T1b's opt-in; no substitution is listed for it) |

[PROVED] The `@_alwaysEmitIntoClient` case is a real absence, not a guess:
`nm -gU libswiftfixture.dylib | grep t2bxOpaqueInlined` prints nothing, so
neither the function nor a `…QOMQ` descriptor exists to call.

Further limits, stated rather than refused, because writing a refusal string no
input can produce is itself a defect:

* **Result builders.** Nothing in the fixture declares one, so no refusal string
  was written for them. They are out of scope for this slice.
* **Real `SwiftUI.AnyView`.** Not bound and no refusal mentions it. Three
  measured obstacles, each disqualifying: `@_originallyDefinedIn` remaps the
  printed module (`SwiftUICore.AnyView` in the interface,
  `7SwiftUI0eF0V` in the symbol, and `11SwiftUICore7AnyViewV` does not resolve at
  run time while `7SwiftUI7AnyViewV` does), and nothing in `swiftinterface` or
  `swiftmangle` reads that attribute; `swiftmangle.EncodeType("SwiftUICore.AnyView")`
  reports `needs a nominal kind`; and there is no public accessor for the erased
  child, so the round trip this slice requires is not constructible against it.
  Reaching any of those would mean adding `import SwiftUI` to the fixture, which
  this slice declines. The fixture's box is shown to model it by layout:
  8/8/8, non-trivial, inline, flags `0x00010007`.
* **Opaque parameters.** `some P` in argument position is a generic parameter
  with a requirement, not this mechanism, and is not routed to
  `opaqueResultShape`. It has no fixture input and therefore no refusal string:
  it would fall to the generic lowering message.
* **The associated-type walk (task #65)** is still not built. Nothing in this
  slice derives a dependent member; `t2bxOpaqueAssoc` is refused rather than
  approximated.
* **`swiftgen/shape.go`'s `existentialShape`** still has two guards emitting
  `existential %s cannot be mangled`, the second of which is reported
  unreachable. T2b does not touch `existentialShape` and did not fix it; it is
  disclosed here rather than papered over. `opaqueResultShape` has no such
  branch: it makes no mangler call and no probe, because neither had a reachable
  failure and an unreachable branch is the defect this project has shipped
  before.
* **Nits #61, #62 and #66** are untouched and unfixed. #66 in particular
  (`headerName` truncating a multi-parameter generic nominal, ledger index
  `swiftfixture..T1cxPair<A,`) is still present; T2b does not move those
  identities and does not fix it.

## Fixed in passing

`swiftgen/swiftgen.go`'s comment on `existentialProducers` cited
`TestT2aProducersAreBound`, which existed nowhere in the repository. The test is
now written (`swiftgen/swiftgen_darwin_test.go`) and asserts what the comment
claims: every producer the generator names for an existential parameter is a
binding the generator emits. It reports `5 producer references, all bound`.

## Release commands

[PROVED] Both were run back to back on the tree being shipped, on an otherwise
idle host, and both exited zero.

```
$ go test -count=1 ./...
ok  	github.com/tmc/swiftgo/cmd/swiftgo	1.410s
ok  	github.com/tmc/swiftgo/internal/census	0.842s
ok  	github.com/tmc/swiftgo/internal/cgofreeprobe	3.835s
ok  	github.com/tmc/swiftgo/internal/dl	0.825s
ok  	github.com/tmc/swiftgo/internal/objcblock	3.654s
ok  	github.com/tmc/swiftgo/internal/swiftuiprobe	0.705s
ok  	github.com/tmc/swiftgo/internal/swiftuiprobe/v2gen	1.448s
ok  	github.com/tmc/swiftgo/swiftarray	110.799s
ok  	github.com/tmc/swiftgo/swiftcall	29.605s
ok  	github.com/tmc/swiftgo/swiftclosure	11.884s
ok  	github.com/tmc/swiftgo/swiftexistential	7.870s
ok  	github.com/tmc/swiftgo/swiftgen	25.459s
ok  	github.com/tmc/swiftgo/swifthashed	8.659s
ok  	github.com/tmc/swiftgo/swiftinterface	2.411s
ok  	github.com/tmc/swiftgo/swiftmangle	35.577s
ok  	github.com/tmc/swiftgo/swiftopaque	9.270s
ok  	github.com/tmc/swiftgo/swiftruntime	24.049s
ok  	github.com/tmc/swiftgo/swiftstring	10.380s
ok  	github.com/tmc/swiftgo/swiftui	4.577s
(cmd/swiftcensus and example/swiftuicounter have no test files)
exit 0

$ go test -count=1 -tags swiftgenmutation -timeout 60m ./swiftgen/
ok  	github.com/tmc/swiftgo/swiftgen	1029.323s
exit 0
```

[RULE 4] Those timings are this host, this run, and are not a property of the
code. The tagged run is a strict superset of the untagged one for `./swiftgen/`,
since a build tag only adds files.

`swifthashed` passed in the same run at 8.659s. The known host-load sensitivity
of `TestHashedOwnershipBalance` — observed at 742 blocks against a 500-block
budget under concurrent load, and green in isolation — did not appear here; the
host was idle. That is a condition of this run, not a claim that the test is
insensitive to load.

```
$ gofmt -l ./cmd ./internal ./swiftgen ./swiftmangle ./swiftopaque ./swiftruntime \
    ./swiftexistential ./swiftcall ./swiftui ./swiftarray ./swiftstring \
    ./swifthashed ./swiftclosure ./swiftinterface ./example
(no output)
```

Nothing was committed. The working tree carries the change for the checkpoint
agent.
