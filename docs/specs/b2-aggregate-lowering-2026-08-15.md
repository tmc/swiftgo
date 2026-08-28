# Roadmap B2 — aggregate and packed lowering, 2026-08-15

Status: completion record for roadmap B2 in
`docs/specs/generic-interop-roadmap-2026-08-14.md`. It records what an earlier
worker (W1) left behind, what this session did with it, the per-shape
denominators, the mutation teeth, and the shapes B2 leaves refused.

Every number below was produced by a command run on this host on 2026-08-15.
Measurement context: macOS 26.6.1 (25G76), arm64, Go 1.26.3, Apple Swift 6.3.3
(swiftlang-6.3.3.1.3), SDK `MacOSX.sdk` 26.5 from `/Applications/Xcode.app`.
[PROVED: `sw_vers`, `uname -m`, `go version`, `swiftc --version`,
`xcrun --show-sdk-version`]

---

## 1. Denominators

| | before | after |
| --- | --- | --- |
| fixture declarations | 252 | 252 |
| accepted | **58** | **83** |
| refused | 194 | 169 |
| reason buckets | 57 (stale, see §2) / 59 (live) | 48 |

Read back from disk: `swiftgen/testdata/swiftfixture.ledger.json` carries
`"total": 252` with 83 accepted and 169 refused declarations and 48 histogram
buckets. [PROVED: `swiftgo ledger write` output "252 declarations, 169
refused"; JSON readback]

The denominator did not move. Every admission moves a declaration from a named
refusal bucket into accepted; nothing was added to or removed from the fixture
catalogue. The six `b2x` declarations W1 added were renamed and two were
retyped (§4), which is an input change, not a count change.

---

## 2. What W1 finished, and what it did not

Inherited, uncommitted, in the working tree when this session started:
`internal/fixture/fixture.swift` (+65 lines), `swiftcall/plan.go`,
`swiftcall/plan_execute_darwin_arm64.go`, `swiftcall/swiftcall_darwin_arm64.go`
and their tests, `swiftgen/swiftgen.go`, `swiftgen/swiftgen_test.go`,
`swiftgen/testdata/swiftfixture.ledger.json`, `swiftinterface/swiftinterface.go`
and its test, plus the untracked `swiftgen/shape.go` and
`swiftgen/emit_shape.go`. A backup of the B2 portion is at
`~/tmp/b2-backup-20260814/`; the working copies of `shape.go` and
`emit_shape.go` differed from it only in gofmt alignment. [PROVED: `diff`]

### 2.1 Finished and correct

- **The `@inline(never)` parser fix** (`swiftinterface/swiftinterface.go`,
  `Parse`): the parameter list now opens at the first parenthesis *after* the
  declaration's own name. Its regression tooth is
  `TestParseAnchorsParametersAfterTheName`. Measured effect against clean HEAD
  `10c2b16`: `swiftclosurexEscapingContext` and `swiftclosurexGenericCall` had
  been parsed as one parameter of type `never`; they now parse with their real
  signatures. [PROVED: conformance diff, clean-HEAD clone vs working tree]
- **The `swiftcall` carrier extensions**: `ArgSpec.StackByte`, `ArgSpec.Count`,
  `ResultSpec.Count`, `Arg.W3`/`Arg.W4`, a byte-addressed 64-byte stack area
  (`callArgs.stack [numStackWords * 8]byte`), multi-word register placement in
  `Plan.Execute`, and the matching `Plan.Validate` rules. Their unit teeth in
  `swiftcall/plan_test.go` are W1's and they pass.
- **Most of `shape.go` and `emit_shape.go`**: the shape taxonomy, the
  register/stack allocator with natural-alignment packing, the per-shape
  argument and result emitters, and the differential sample renderer.

### 2.2 Half-finished

- **The struct machinery never ran.** `structLayout` read a stored property's
  type from `Decl.Params[0].Type`, but a property's type is retained in
  `Decl.Results[0]`. Every struct lookup therefore failed and every struct type
  fell through to `type %q has no measured Go lowering`. All of the frozen and
  resilient struct code in `shape.go` and `emit_shape.go` was dead by
  construction. [PROVED: probe over the parsed fixture printing
  `kind=var name="a" parent="AccF2" ... results=[Swift.Int]` with no params]
- **`receiverBound` could never return true.** It called `g.bind(d)` on an
  initializer declaration, and `bind` refuses anything that is not
  `KindFunc` on its first line.
- **Tuple results never reached the tuple shape.** `bind` refused
  `len(d.Results) > 1` before `shapeOf` was consulted, so the tuple branch of
  `shapeOf` was unreachable for results, and no fixture has a tuple parameter.

### 2.3 Untouched

- **Eligibility.** Accepted membership was byte-identical to clean HEAD
  `10c2b16`: 58 before, 58 after, same set. [PROVED: set comparison of the two
  generated `conformance.json` files]
- **Sub-word stack placement.** `swiftinterface.Classify` still refused any
  declaration with more than seven parameters unless every spilled value was a
  `Double` (`doubleSpillSafe`), so the three `b2x` spill fixtures were refused
  before `bind` saw them.
- **Vector.** No vector declaration was admitted, and none can be (§6).
- **Mangling.** The mangler had no form for a module type in a signature, for
  a tuple result, for `Float`, or for `Int8`/`Int16`/`Int32`/`Int64`, so even a
  correct shape had no symbol.

### 2.4 The inherited ledger was not a faithful freeze

The checked-in 252-declaration ledger disagreed with a live generation in 19
rows: 14 tuple-result identities spelled `->:Int` where the generator produces
`->Swift.Int`, 5 extension-member rows carrying the older
`member of extension swiftfixture` reason, and 2 rows whose refusal reason W1
had since changed. It reported 57 buckets against a live 59. The same gate was
already RED at clean HEAD `10c2b16` for the same rows, so this predates W1.
[PROVED: `TestB0LedgerGate` fails identically in a clean clone of `10c2b16`;
row-by-row diff of ledger against a live `conformance.json`]

**Consequence: the "B0 re-freeze is DONE" claim was true for the counts
(252/58/194 all reproduce exactly from a live generation) and false for the
identity list and the histogram.** The ledger in this change is written by
`swiftgo ledger write` from a live `conformance.json`, not edited.

---

## 3. What this session did

### 3.1 Shapes admitted, one at a time

Each row is a leave-one-out measurement against the final generator: the shape
is refused with a marker reason in a scratch copy of the tree, the fixture is
regenerated, and the accepted count is read back from
`conformance.json`. The exclusive contributions sum to 25, which is exactly
83 − 58, so no declaration is credited to two shapes. [PROVED: seven scratch
runs under `~/tmp/b2loo`, since removed]

| Shape | accepted without it | contribution | declarations moved |
| --- | --- | --- | --- |
| frozen struct value, ≤ 4 words | 80 | **3** | `swiftaccxReadF1a`, `b2xPairSum`, `b2xMakeQuad` |
| frozen struct value, > 4 words (indirect) | 81 | **2** | `swiftaccxReadF5e`, `b2xMakeQuint` |
| resilient struct parameter | 78 | **5** | `swiftaccxReadS1a` … `swiftaccxReadS5e` |
| homogeneous integer tuple result | 81 | **2** | `makeTwoTuple`, `makeThreeTuple` |
| homogeneous float aggregate (tuple of `Double`) | 81 | **2** | `returnFPTuple`, `abiMakeDoublePair` |
| stack placement, including packed sub-word | 76 | **7** | `sumEightArgs`, `abiSumEightInts`, `abiSumTwelveInts`, `abiNinthInt`, `abiSpillIntsWithDoubles`, `b2xSpillNarrow`, `b2xSumMixedOverflow` |
| scalar `Float` | 79 | **4** | `mixIntDoubleFloat`, `abiReturnFloat`, `abiMixIntsAndDoubles`, `b2xSumNineFloats` |
| | | **25** | 58 → 83 |

The stack row is measured against roadmap B1's own rule (`doubleSpillSafe`
restored verbatim), not against a blanket arity refusal, so it credits only
what B2 added.

Accepted membership is a strict superset: all 58 identities accepted before are
accepted after, and 25 were added. Nothing that was bound stopped being bound.
[PROVED: set difference of the two identity lists is empty in one direction and
25 in the other]

Where each admitted shape travels, as the generated plan records it:

- A frozen struct of *n* ≤ 4 words occupies *n* consecutive integer argument
  registers, and is returned in `x0`…`x(n-1)`.
- A frozen struct wider than four words travels as the address of a copy the
  caller lays out and pins, and is returned through the buffer `x8` points at.
- A resilient struct travels as the address of storage Swift initialized,
  whatever its width, because its layout is not part of its ABI.
- A homogeneous tuple of *n* elements occupies *n* consecutive registers of the
  element's own file: `x0`,`x1` for `(Int, Int)`; `v0`,`v1` for
  `(Double, Double)`.
- The two register files fill independently; overflow lands in a shared 64-byte
  stack area packed at each value's natural alignment.

The packed sub-word result is the one worth quoting, from the generated plan
for `b2xSumMixedOverflow(_ a…i: Int, _ j: Int8, _ k: Int16)`:

    {Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: -1, Stack: 0},
    {Kind: swiftcall.KindInt, Width: 1, Align: 1, Reg: -1, Stack: 1},
    {Kind: swiftcall.KindInt, Width: 2, Align: 2, Reg: -1, Stack: 1, StackByte: 2},

The ninth `Int` fills stack bytes 0–7, the `Int8` sits at byte 8, and the
`Int16` at byte 10 where its own alignment puts it — not at byte 9, and not in
a word of its own. Swift agrees: the weighted sum matches. [PROVED: generated
differential]

### 3.2 Changes this session made to reach those admissions

- `swiftgen/shape.go`: fixed `structLayout` to read a stored property's type
  from its single result and to skip static properties; computed a struct's
  word count from its last field's offset and width rather than by summing
  `width/8`; refused a frozen struct with a field narrower than a word, whose
  packing no fixture measures; made `alloc.place` place an indirect struct as
  one pointer word; named a generated tuple type after its arity and element
  type so two tuples cannot collide; removed the vector shape (§6).
- `swiftgen/swiftgen.go`: routed a tuple result through `shapeOf` instead of
  refusing it; supplied the mangler with the nominal kind of every module type
  a signature names; replaced the never-true `receiverBound` with one that
  consults the receiver bindings the generator will emit; made a binding that
  takes an owned value return `(T, error)` and reject a closed wrapper before
  entering Swift; validated the assembled plan and refused the declaration when
  it does not validate; stopped double-qualifying an extension member's
  identity and marked its scope (§5).
- `swiftgen/emit_shape.go`: pinned every Go address handed to Swift for the
  duration of the call, including argument buffers, which previously relied on
  a `runtime.KeepAlive` placed *before* the call; dropped the unused result
  variable on an indirect-return binding; deleted the unreachable vector and
  resilient-result emitters.
- `swiftinterface/swiftinterface.go`: deleted the arity-based `stack arguments`
  refusal and `doubleSpillSafe` — where a value travels is a placement the
  planner decides from the types, not a shape an argument count can settle —
  and widened the measured floating-point scalars from `Double` to
  `Double` and `Float`.
- `swiftmangle`: added `Func.TypeKinds`; added a signature encoder that spells
  a type of the function's own module as `AA` plus its identifier and kind,
  spells a tuple result as `<e1>_<rest>t`, and refuses what it does not model
  (§6); added `Sf` for `Float` and `s4Int8V`/`s5Int16V`/`s5Int32V`/`s5Int64V`
  for the sized integers, each pinned by a symbol in the compiled fixture.

### 3.3 Ledger

Re-frozen with `swiftgo ledger write -conformance <live> -o
swiftgen/testdata/swiftfixture.ledger.json`. `TestB0LedgerGate`,
`TestB0LedgerMutationTeeth`, `TestC6ReplayFromRecordedInputs` and
`TestC6ReplayMutationTeeth` are green against it. [PROVED: `go test -count=1
-run 'TestB0Ledger|TestC6Replay' ./swiftgen/`]

---

## 4. The b2x fixtures were renamed and two were retyped

W1's six `b2x` declarations could not be mangled as written. Swift's mangler
compresses an identifier by reusing words of identifiers already in the symbol,
and `swiftmangle` does not model that compression: `b2xTakeF2(AccF2)` mangles
as `…9b2xTakeF2ySiAA03AccD0VF`, where `03AccD0` is `AccF2` written against the
word `F2` of the function's own name. [PROVED: `nm -gU` on the compiled
fixture] Three were renamed so that the type's words do not appear in the
function's name, and two were retyped so that no nominal type appears twice in
one signature, which needs a substitution the mangler also does not model.

| W1 | now | why |
| --- | --- | --- |
| `b2xTakeF2(AccF2) -> Int` | `b2xPairSum(AccF2) -> Int` | `F2` is a word of both names |
| `b2xRetF4(...) -> AccF4` | `b2xMakeQuad(...) -> AccF4` | `F4` is a word of both names |
| `b2xRetF5(...) -> AccF5` | `b2xMakeQuint(...) -> AccF5` | `F5` is a word of both names |
| `b2xSumNineInt8(9 × Int8) -> Int` | `b2xSpillNarrow(7 × Int, Int8, Int16) -> Int` | `Int8` repeats, and is a word of the old name |
| `b2xSumNineFloats(9 × Float) -> Float` | unchanged | `Sf` is an abbreviation, so it repeats as `S8f` |
| `b2xSumMixedOverflow(9 × Int, Int8, Int8)` | `b2xSumMixedOverflow(9 × Int, Int8, Int16)` | `Int8` repeated |

The retyped pair still exercises what W1 intended and rather more of it:
`b2xSpillNarrow` puts a sub-word value in a register (`Int8` in `x7`) and a
differently-sized one on the stack, and `b2xSumMixedOverflow` packs two
different widths at two different offsets inside one stack word.

Declaration count is unchanged at six, and the fixture total is unchanged at
252.

---

## 5. Two accounting defects found and fixed

Neither was introduced by B2; both were fixed because the ledger this milestone
re-freezes is release evidence.

1. **The module prefix was applied twice to an extension member.**
   `declIdentity` prefixed `Module + "."` onto `Decl.ExtensionNominal`, which
   the parser already retains module-qualified for `swiftfixture`, producing
   `swiftfixture.swiftfixture.SwiftwitnessxImpl.zeta` — a name no declaration
   has. Present at clean HEAD `10c2b16`.
2. **Removing the duplicate prefix exposed an identity collision.**
   `SwiftwitnessyShapes.chained` is declared twice: once as a protocol
   requirement and once as the extension that provides its default
   implementation. With the prefix corrected they became one identity for two
   declarations. [PROVED: indices 196 and 197 shared an identity]

An extension member's identity is therefore `Module.ext:Nominal.name…`. The
scope is a fact the identity should carry, and it makes the two `chained`
declarations distinct again. 0 duplicate identities across all 252 rows.
[PROVED: readback] This changes 5 fixture identities, 5 CryptoKit identities
and 2 CoreML identities in `swiftgen/testdata/f0/f0-selection.json`; the F0
closure denominators (18 and 15) and module totals (527 and 383) are unchanged.

---

## 6. Shapes B2 leaves refused, each with a named reason

| Shape | Declarations | Reason as recorded |
| --- | --- | --- |
| vector (`SIMD4<Float>`) | `processSIMD`, `abiScaleSIMD4` | `unsupported-type: float or vector argument beyond scalar Double and Float is unmeasured` |
| resilient struct **result** | `makeResilientLargeStruct` | `result type ResilientLargeStruct is a resilient struct; its size is not part of its ABI` |
| resilient struct whose initializer is not bound | `packedSubwordSum` | `parameter 0 type PackedSubword cannot be constructed; its initializer is not bound` |
| type whose name Swift compresses against the declaration's own | `swiftaccxReadComputedV`, `swiftaccxReadComputedBase` | `type "swiftfixture.AccComputed" shares a word with the declaration's own name; the compressed identifier form is unmeasured` |
| mixed tuple, and a tuple of four or more elements | no fixture declaration has either; both rules are covered by `TestBindRefuses` | `mixed tuple; B2 measures only homogeneous tuples`, `tuple of N elements has no measured Go lowering` |
| frozen struct with a field narrower than a word | no fixture declaration has one — `PackedSubword` is resilient — so this rule is stated and unexercised | `frozen struct X packs field f into part of a word, which is unmeasured` |

### 6.1 Finding: KindVector cannot be admitted from the frozen fixture

The brief asked B2 to admit `KindVector`. It cannot be admitted honestly from
the 252-declaration catalogue, and the obstruction is mangling rather than
lowering. `swiftcall` already carries a vector argument and result whole
(`VLD1`/`VST1` over `v0`–`v7`) and has its own measured tests for it.

Both vector fixtures take *and* return `SIMD4<Float>`:

    $s12swiftfixture11processSIMDys5SIMD4VySfGAEF
    $s12swiftfixture13abiScaleSIMD4ys0D0VySfGAEF

[PROVED: `nm -gU`] The result is a bound generic type, `s5SIMD4VySfG`, and the
parameter is `AE` — a back-reference to an entity the symbol created earlier.
`swiftmangle` models neither generic argument lists nor entity numbering, and
its stated contract is to refuse rather than emit a symbol that names something
else. Admitting a vector therefore needs either a substitution model (G1 work:
"Add symbol forms only when a compiled fixture and demangler pin them") or a
fixture declaration that mentions `SIMD4<Float>` exactly once, which would
change the frozen denominator.

Because no vector declaration can be bound, the generator's vector shape and
its emitters were unreachable code and were deleted; `swiftcall.KindVector` and
its measured tests remain.

### 6.2 Finding: substitution is the general limit

The same limit sets the boundary for several shapes at once: a signature may
name at most one module nominal, may not repeat a non-abbreviated stdlib
nominal, and may not name a type whose words appear in the declaration's own
name. `swiftmangle` refuses each of these by name rather than emitting a
symbol the probe would fail to resolve. Modelling Swift's entity numbering is
the single change that would widen all of them.

---

## 7. Mutation teeth

`TestB2AggregateMutationTeeth` in `swiftgen/swiftgen_darwin_test.go`. Each
mutation rewrites one anchored span of the generated package on disk, the file
is read back, and the generated differential must fail. A mutation whose anchor
is absent fails the test on its own.

| Tooth | Mutation | Observed |
| --- | --- | --- |
| argument register/stack cutover moved one word | `abiNinthInt`'s plan: the eighth argument moves from `x7` to stack word 0 and the ninth to stack word 1 | differential RED |
| frozen struct argument cutover moved one word | `b2xPairSum` passes `AccF2`'s address instead of its two words | differential RED |
| result register/indirect cutover moved one word | `b2xMakeQuint` reads its five-word value out of the four result registers | differential RED |
| misaligned packed stack value | `b2xSumMixedOverflow`'s `Int16` moved to stack byte 11 | differential RED |
| displaced packed stack value | the same `Int16` moved to stack byte 12, which is aligned and wrong | differential RED |
| non-trivial value classified by size, not by flags | `swiftaccxReadS1a` sends the one word its resilient value points at instead of the address, as a size test would | differential RED |

All six pass, meaning all six made the check RED. [PROVED: `go test -count=1 -v
-run TestB2AggregateMutationTeeth ./swiftgen/` — six subtests PASS]

The pre-existing `TestDifferentialCatchesAWrongBinding` teeth are unchanged and
still bite; the two tests now share one `runMutationTeeth` loop.

---

## 8. Gates

Run verbatim on the default toolchain.

    go build ./...                       exit 0, no output
    go vet -unsafeptr=false ./...        exit 0, no output
    gofmt -l cmd swiftgen swiftinterface swiftcall swiftruntime \
      swiftmangle swiftarray swiftstring swiftui internal
                                         no output
    go test -count=1 ./...               FAIL, two tests, both pre-existing

The two failures are `TestF0SelectionGate` and `TestF0SelectionMutationTeeth`:

    CK-F0-1 interface sha256: got aa317d8e…, want 438e51da…

They are **not** caused by this change and fail identically in a clean clone of
`10c2b16`. [PROVED: clone at `~/tmp/b2-baseline`, since removed]

Diagnosis, measured: F0 froze the CryptoKit interface from
`/Applications/Xcode-beta.app/…/MacOSX27.0.sdk`, whose file still hashes to
`438e51da…`. The gate discovers its SDK with `xcrun --sdk macosx
--show-sdk-path`, which on this host now resolves to `/Applications/Xcode.app`
and SDK 26.5, whose file hashes to `aa317d8e…`. [PROVED: `shasum -a 256` on
both files] With `DEVELOPER_DIR` pointed at the frozen SDK, both F0 tests are
green, including the identity changes of §5. [PROVED: `DEVELOPER_DIR=… go test
-count=1 -run TestF0Selection ./swiftgen/` → ok]

**Finding: the repository's gates are split across two toolchains.** Under the
default toolchain everything passes except F0. Under the toolchain F0 was
frozen against, F0 passes and the fixture gates go RED, because the beta Swift
prints the fixture's extensions and tuple signatures differently and
`makeTwoTuple`, `makeThreeTuple`, `returnFPTuple` and `abiMakeDoublePair` are
not bound there. [PROVED: `DEVELOPER_DIR=… go test -count=1 ./...`] Pinning
F0's SDK, rather than discovering it, is F0's business and is left as a named
follow-up.

### 8.1 The four fixture-compiling harnesses

All four compile `internal/fixture/fixture.swift` and all four pass:

    ok  github.com/tmc/swiftgo/swiftgen        (swiftgen_darwin_test.go:60)
    ok  github.com/tmc/swiftgo/swiftcall       (swiftcall_darwin_arm64_test.go:30)
    ok  github.com/tmc/swiftgo/internal/swiftuiprobe
                                               (e5_closure_darwin_test.go:284,
                                                t33_synthetic_view_darwin_test.go:47)

`swiftgen` is `ok` for every test except the two F0 ones above.

---

## 9. Files

Changed by this session on top of W1's work:

    internal/fixture/fixture.swift
    swiftgen/shape.go              (untracked; W1's file, corrected)
    swiftgen/emit_shape.go         (untracked; W1's file, corrected)
    swiftgen/swiftgen.go
    swiftgen/swiftgen_darwin_test.go
    swiftgen/swiftgen_test.go
    swiftgen/testdata/swiftfixture.ledger.json
    swiftgen/testdata/f0/f0-selection.json
    swiftinterface/swiftinterface.go
    swiftinterface/swiftinterface_test.go
    swiftmangle/function.go
    swiftmangle/swiftmangle.go

Inherited unchanged from W1:

    swiftcall/plan.go
    swiftcall/plan_execute_darwin_arm64.go
    swiftcall/plan_execute_darwin_arm64_test.go
    swiftcall/plan_test.go
    swiftcall/swiftcall_darwin_arm64.go

<!-- WITHDRAWN 2026-08-28: lines 87,122 — both cite generated `conformance.json`
contents produced by runs whose inputs no longer exist. Line 122 names its own
evidence as "seven scratch runs under `~/tmp/b2loo`, since removed"; line 87
compares two generated files neither of which the tree retains. Neither claim
can be re-derived: the SDK has moved since, which the section-5 ledger's 666/617
split already records. The commit that wrote both, 786da74b, carries a git note
reading model=claude-opus-5[1m], so these are agent-authored and there is no
human who could supply the command. The freeze that held them treated the gap as
owed to an author; there is no such author, so the claim is retracted rather than
left pending. The prose is retained for history; the [PROVED:] tags no longer
assert. -->
