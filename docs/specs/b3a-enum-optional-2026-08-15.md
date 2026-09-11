# B3a: payload and no-payload enums, and Optional

Branch `main-pi-session`, on top of `63e053a` (B2v). This document is committed
with the slice it records.

B3a is the first slice of B3. Optional spellings were refused outright by
`EncodeType` before G1m; G1m made them nameable, so what remained was the
lowering: where the tag lives.

## What was measured, before anything was written

A standalone probe compiled with the same `-enable-library-evolution` shape the
fixture uses, then disassembled with `otool -tvV`. Sources are
`~/tmp/b3a/probe.swift` and `~/tmp/b3a/probe2.swift`.

### Sizes

[PROVED] `MemoryLayout` on the probe types, printed by a program linked against
the probe library:

| type | size | stride |
|---|---|---|
| `Tri` (3-case, no payload) | 1 | 1 |
| `Tri?` | 1 | 1 |
| `Bool?` | 1 | 1 |
| `B1?` (frozen struct of one `Bool`) | 1 | 1 |
| `Int64?` | 9 | 16 |
| `Int?` | 9 | 16 |
| `Box1?` (frozen struct of one `Int`) | 9 | 16 |
| `P2?` (frozen struct of two `Int`) | 17 | 24 |

The split the slice turns on is right here: a payload with spare bits keeps the
optional at the payload's own size; a payload that fills its word grows the
optional by a tag byte.

### The no-payload enum travels as its declaration index, not its raw value

`Tri` is declared `case alpha = 10, beta = 20, gamma = 30`. `takeTri` compares
the incoming byte against 0 and then 1:

```
_$s8probelib7takeTriySiAA0C0OF:
	strb	w0, [sp, #0x18]
	and	w8, w0, #0xff
	cbz	w8, 0xb80          ; alpha
	and	w8, w8, #0xff
	subs	w8, w8, #0x1
	b.eq	0xb8c              ; beta
```

and `makeTri` returns 0, 1 or 2 in `w0`.

[PROVED] The tag is the case's position in the declaration. The raw value never
reaches the ABI. Binding the raw value would have been a plausible-looking
wrong answer for exactly this fixture, since `SimpleEnum`'s raw values are 10,
20 and 30.

[PROVED] A `.swiftinterface` prints the cases as `case alpha, beta, gamma` with
the raw values dropped, so the interface carries the order and nothing else —
which is the fact the ABI needs.

### Spare-bit optional: one word, `.none` is the first unusable value

`makeOptBool` returns `2` for nil and 0/1 otherwise:

```
_$s8probelib11makeOptBoolySbSgSiF:
	tbz	x0, #0x3f, 0xe78
	mov	w8, #0x2           ; .none
	...
	cset	w8, lt             ; .some(Bool)
	ldr	w0, [sp, #0xc]
```

`takeOptTri` compares the byte against `#0x3`, and `takeOptB1` against `#0x2`.

[PROVED] `.none` is `numCases` for an enum payload and `2` for a `Bool`: the
first value the payload's own byte cannot take. The whole optional is one word.

[PROVED] It consumes exactly one integer register.
`mixOptTri(Int, Tri2?, Int)` is `x0`, `w1`, `x2`:

```
_$s6probe29mixOptTriyS2i_AA4Tri2OSgSitF:
	str	x0, [sp, #0x50]
	stur	w1, [x29, #-0x44]
	stur	x2, [x29, #-0x40]
```

### Tag-word optional: two words, tag 0 for `.some` and 1 for `.none`

`takeOptInt(Int64?)` reads `x0` and `w1`; `makeOptInt` returns `x0` and `w1`
with `w1 = 0` on the `.some` path and `1` on the `.none` path:

```
_$s8probelib10makeOptIntys5Int64VSgADF:
	tbnz	x0, #0x3f, 0xcac
	mov	w8, #0x0           ; .some
	...
	mov	x9, #0x0
	mov	w8, #0x1           ; .none, payload zeroed
	...
	ldr	x0, [sp]
	ldr	w1, [sp, #0xc]
```

`takeOptBox(Box1?)` is the same shape — `x0` payload, `w1` tag — so a frozen
one-word struct payload takes the tag-word layout too.

[PROVED] It consumes two consecutive integer registers.
`mixOpt(Int, Int64?, Int)` is `x0`, `x1`+`w2`, `x3`:

```
_$s8probelib6mixOptyS2i_s5Int64VSgSitF:
	str	x0, [sp, #0x20]
	str	x3, [sp, #0x28]
	str	x1, [sp, #0x48]
	strb	w2, [sp, #0x50]
```

This is the observation that separates the two layouts in a signature. A
one-argument optional starts at register 0 either way; only a following
argument makes the width visible.

[PROVED] On the `.none` path the payload register is written **zero**
(`mov x9, #0x0`). So `.none` and `.some(0)` differ only in the tag word. Reading
the payload without the tag reports `Optional(0)` for nil, which is the
confusion the third tooth pins.

### What Swift prints

[PROVED] `print` renders a bare enum unqualified — `beta` — and a wrapped one
module-qualified — `Optional(probe2.Tri2.b)`. A wrapped struct is
`Optional(probe2.Box1(v: 3))`; a wrapped scalar is `Optional(5)`; `.none` is
`nil`. The generated `String` methods reproduce exactly this, and the
differential compares against what the Swift program prints, not against a
number written into a test.

### Out of scope by measurement

[PROVED] `P2?` is 17 bytes and does not travel in registers the way the
one-word payloads do; nothing here measures it, so an optional of a
multi-word frozen struct stays refused by name. Multi-payload enums other than
Optional are likewise refused by name: `B3aPayload` reaches a reason that names
the payload case.

## What was implemented

- `swiftinterface`: `Decl.Cases`, filled by `enumCaseNames` from the lines
  inside an enum's braces. A case keeps its parenthesized payload, because the
  payload is what decides whether the enum has a measured layout. The order is
  the ABI order.
- `swiftgen/shape.go`: `shapeEnum` and `shapeOptional`; `enumShape` with its
  three named refusals (not frozen, payload case, no case printed);
  `optionalShape` with the four admitted payload families and one named
  refusal; `planResultShape` returns `ResultInt` with the shape's word count.
- `swiftgen/emit_shape.go`: argument packing for both layouts, result reading
  through a generated per-type decoder (`…FromSpare` / `…FromTag`), the
  generated enum type with one constant per case, and the generated optional
  type with the `String` method that reproduces Swift's rendering.
- `swiftgen/swiftgen.go`: `typeNames` now unwraps an optional; sample rows for
  enums and optionals; the `boolWord` helper.
- `internal/fixture/fixture.swift`: nine `b3ax` declarations.

### Finding: mangling was an obstruction after all, in one place

`b3axSpareTag`, `b3axMakeSpare` and `b3axBoxOptional` were refused with
`type "swiftfixture.SimpleEnum" needs a nominal kind`. `typeKinds` collected
the nominal kinds a symbol mentions by splitting tuples only, so the payload of
`swiftfixture.SimpleEnum?` named no type the map held. The fix is in
`typeNames`, which now unwraps an optional and recurses through tuple elements.
This is reported rather than papered over: it is a real gap G1m left, and
without it three of the six new bindings do not exist.

## Reachability, five steps per branch

Every branch below was deleted or disabled on a scratch copy of the source
(`~/tmp/b3a/backup` holds the originals; the sweep is `~/tmp/b3a/sweep.py`) and
the named gate re-run.

| # | branch | accepted identity that enters it | gate that fails when it is deleted |
|---|--------|----------------------------------|------------------------------------|
| A | `enumCaseNames` parsing | `swiftfixture..processEnum:=swiftfixture.SimpleEnum#false->swiftfixture.SimpleEnum` | `swiftgen.TestGenerateFixture` |
| B | `typeNames` optional unwrap | `swiftfixture..b3axSpareTag:=swiftfixture.SimpleEnum?#false->Swift.Int` | `swiftgen.TestGenerateFixture` |
| C | `enumShape` admission | `swiftfixture..b3axEnumRoundTrip:...` | `swiftgen.TestGenerateFixture` |
| C1 | `enumShape` not-frozen refusal | `swiftfixture..b3axTakeResilient` (refused) | `swiftgen.TestB3aEnumRefusals` |
| C2 | `enumShape` payload-case refusal | `swiftfixture..b3axTakePayload` (refused) | `swiftgen.TestB3aEnumRefusals` |
| C3 | `enumShape` caseless refusal | `swiftfixture..b3axTakeEmpty` (refused) | `swiftgen.TestB3aEnumRefusals` |
| D | `optionalShape` spare, enum payload | `swiftfixture..b3axSpareTag:...` | `swiftgen.TestGenerateFixture` |
| E | `optionalShape` spare, Bool payload | `swiftfixture..b3axOptionalBool:=Swift.Bool?#false->Swift.Bool?` | `swiftgen.TestGenerateFixture` |
| F | `optionalShape` tag word, Int/Int64 | `swiftfixture..wrapOptionalInt:=Swift.Int64#false->Swift.Int64?` | `swiftgen.TestGenerateFixture` |
| G | `optionalShape` tag word, frozen struct | `swiftfixture..b3axBoxOptional:=swiftfixture.AccF1?#false->swiftfixture.AccF1?` | `swiftgen.TestGenerateFixture` |
| H | `optionalShape` default refusal | `swiftfixture..g1mxOptionalPair` (refused) | `swiftgen.TestB3aEnumRefusals` |
| I | `planResultShape` enum/optional | `swiftfixture..b3axBoxOptional:...` | `swiftgen.TestB3aEnumPlan` |
| J | `emitArg` enum case | `swiftfixture..b3axEnumRoundTrip:...` | `swiftgen.TestGenerateFixture` |
| K | `emitArg` optional spare case | `swiftfixture..b3axSpareTag:...` | `swiftgen.TestGenerateFixture` |
| L | `emitArg` optional tag case | covered by K's `else` path; see below | `swiftgen.TestGenerateFixture` |
| N | `resultExpr` optional spare case | `swiftfixture..b3axMakeSpare:=Swift.Int#false->swiftfixture.SimpleEnum?` | `swiftgen.TestGenerateFixture` |
| P2 | optional `.none` sample rows | `swiftfixture..b3axSpareTag:...` | `swiftgen.TestB3aEnumMutationTeeth` |
| Q | `boolWord` helper emission | `swiftfixture..b3axOptionalBool:...` | `swiftgen.TestGenerateFixture` |
| R | `optionalPayloadWord` struct field | `swiftfixture..b3axBoxOptional:...` | `swiftgen.TestGenerateFixture` |

K disables `if s.spare` in `emitArg`, which routes the spare-bit arguments down
the tag-word path — that is the same edit as deleting L from the other side, and
it is RED. The two arms are not separately deletable without leaving the switch
without a body.

Steps 2 and 3 for each: the plan readback is pinned in
`swiftgen/enum_plan_darwin_test.go`, and every one of the nine newly accepted
declarations is executed against Swift as a **value round trip** by the
generated `TestDifferential`, on six argument rows each, with `.none` on one row
in four and every enum case reached across the rows. The expectation is what the
Swift program prints.

Step 4 (mutate the branch's result, observe RED) is the teeth section.

### Finding: the enum-result mask was unobservable and was deleted

`resultExpr` first emitted `SimpleEnum(result.R1 & 0xff)`. Deleting the mask
left every gate green, because the generated Go type is a `uint8` and the
conversion already keeps exactly the byte the callee wrote. Rather than ship a
defensive expression no gate can hold, the mask is gone and the comment says
why. The tooth that offsets the tag is unaffected.

### Finding: the enum sample rotation is coverage, not a branch

`sampleShape` picks case `row % len(cases)` so the rows reach every case.
Reducing it to case 0 leaves both `TestGenerateFixture` and
`TestB3aEnumMutationTeeth` green: a narrower sample is not a wrong answer, only
a weaker one. It is kept because it costs nothing and widens the differential,
but it is recorded here as a branch with no gate that fails, not claimed as
proven. The `.none` row selection (P2) is different: removing it does make the
teeth green, so it is load-bearing.

## Teeth

`swiftgen.TestB3aEnumMutationTeeth`, using the repository's `runMutationTeeth`
discipline — mutate the generated package on disk, read the artifact back, fail
if the differential still passed. All seven are RED under mutation and GREEN
without.

1. **spare-bit tag read from the wrong location** — `OptionalSimpleEnumFromSpare`
   fed `result.R2` instead of `result.R1`, a register the callee never wrote.
2. **spare-bit `.none` encoded as a zero payload** — the argument word becomes 0
   instead of 3, so nil is delivered as `.some(alpha)`.
3. **a tag byte assumed where the payload has spare bits** — `b3axSpareTag`'s
   argument becomes a payload word plus a tag word, and the plan grows to
   `Count: 2` to match. This needs plan and code to move together; a one-sided
   change is refused by the executor before the call, which would prove the
   validation rather than the lowering, so `mutation.then` carries the second
   half.
4. **`.none` decoded as a zero payload** — `OptionalInt64FromTag` returns
   `{Value: 0, Some: true}` for the nil tag. This is the mistake the measurement
   above predicts: Swift really does zero the payload register on the `.none`
   path, so the value looks like a legitimate `Optional(0)`.
5. **the tag word not counted against the register file** — `b3axMixOptional`'s
   third argument moves from `x3` to `x2`, where it lands on the tag.
6. **struct-optional tag read from the payload register** —
   `OptionalAccF1FromTag(result.R1, result.R1)`.
7. **bare enum tag offset by one** — the case index is read one case along,
   which is the raw-value mistake in miniature.

## Ledger

| | before (`63e053a`) | after |
|---|---|---|
| declarations | 278 | 293 |
| accepted | 96 | 105 |
| refused | 182 | 188 |
| reason buckets | 49 | 49 |

Fifteen fixture declarations added (**denominator moved, disclosed**). Nine of
them are the functions:

- `swiftfixture..b3axSpareTag:=swiftfixture.SimpleEnum?#false->Swift.Int`
- `swiftfixture..b3axMakeSpare:=Swift.Int#false->swiftfixture.SimpleEnum?`
- `swiftfixture..b3axOptionalBool:=Swift.Bool?#false->Swift.Bool?`
- `swiftfixture..b3axMixOptional:=Swift.Int#false:=Swift.Int64?#false:=Swift.Int#false->Swift.Int`
- `swiftfixture..b3axBoxOptional:=swiftfixture.AccF1?#false->swiftfixture.AccF1?`
- `swiftfixture..b3axEnumRoundTrip:=swiftfixture.SimpleEnum#false->swiftfixture.SimpleEnum`
- `swiftfixture..b3axTakeResilient:=swiftfixture.B3aResilientChoice#false->Swift.Int` (refused)
- `swiftfixture..b3axTakePayload:=swiftfixture.B3aPayload#false->Swift.Int` (refused)
- `swiftfixture..b3axTakeEmpty:=swiftfixture.B3aEmpty#false->Swift.Int` (refused)

and six are the type declarations and synthesized members the interface prints
for them: `B3aResilientChoice`, `B3aPayload` and `B3aEmpty` themselves, plus
`B3aResilientChoice.==`, `.hash(into:)` and `.hashValue`, which swiftc
synthesizes for a Hashable enum. Those three land under reasons that already
existed, which is why `receiver parent is not a resilient struct` moves 24 → 26
and `property accessor is unresolved or unsupported` 22 → 23.

The three refused `b3ax` functions exist to reach the three enum refusals. Each
one was written because the guard it reaches would otherwise have been dead by
construction — B2's mistake.

Nine newly accepted, no acceptance lost — a strict superset:

- `swiftfixture..wrapOptionalInt:=Swift.Int64#false->Swift.Int64?`
- `swiftfixture..processEnum:=swiftfixture.SimpleEnum#false->swiftfixture.SimpleEnum`
- `swiftfixture..g1mxOptionalInt:=Swift.Int?#false->Swift.Int?`
- the six accepted `b3ax` declarations above

Bucket movement, five removed and five added, net zero:

removed

- `parameter 0 has type "Swift.Int?": type "Swift.Int?" has no measured Go lowering`
- `parameter 0 has type "swiftfixture.SimpleEnum": type "swiftfixture.SimpleEnum" has no measured Go lowering`
- `result type "Swift.Int64?": type "Swift.Int64?" has no measured Go lowering`
- `parameter 0 has type "swiftfixture.AccF2?": type "swiftfixture.AccF2?" has no measured Go lowering`
- `parameter 0 has type "swiftfixture.DestroyTracker?": type "swiftfixture.DestroyTracker?" has no measured Go lowering`

added

- `parameter 0 has type "swiftfixture.AccF2?": optional of swiftfixture.AccF2 has no measured tag placement; a spare-bit payload (Bool or a no-payload enum) and a one-word payload (Int, Int64 or a one-word frozen struct) are what is measured`
- `parameter 0 has type "swiftfixture.DestroyTracker?": optional payload swiftfixture.DestroyTracker: type "swiftfixture.DestroyTracker" has no measured Go lowering`
- `parameter 0 has type "swiftfixture.B3aResilientChoice": enum B3aResilientChoice is not frozen; its cases are not part of its ABI`
- `parameter 0 has type "swiftfixture.B3aPayload": enum B3aPayload case value(Swift.Int) carries a payload, whose layout is unmeasured`
- `parameter 0 has type "swiftfixture.B3aEmpty": enum B3aEmpty declares no case the interface printed`

The first two are the same declarations under reasons that now name the missing
measurement instead of saying only that the spelling was unknown.
`AccF2?` is a 17-byte optional and `DestroyTracker?` wraps a class.

The refusal surface G1m left in place is untouched: function types,
parenthesised types, labelled tuple elements, nested types, existentials,
implicitly unwrapped optionals, unmeasured generic types, unmeasured stdlib
types, and a back-reference past the letter form are all still refused. B3a
took nothing out of that list — the sugared `T?` it now admits was never on it.

Nothing from String, Array, Dictionary, Set or variadics was touched; those are
later slices.

## Gates

All four green, run from this tree.

```
$ go build ./...
exit=0

$ go vet -unsafeptr=false ./...
exit=0

$ gofmt -l cmd swiftgen swiftinterface swiftcall swiftruntime swiftmangle swiftarray swiftstring swiftui internal | wc -l
0

$ go test -count=1 ./...
ok  	github.com/tmc/swiftgo/cmd/swiftgo	0.256s
ok  	github.com/tmc/swiftgo/internal/census	1.086s
ok  	github.com/tmc/swiftgo/internal/cgofreeprobe	2.911s
ok  	github.com/tmc/swiftgo/internal/dl	0.558s
ok  	github.com/tmc/swiftgo/internal/objcblock	2.764s
ok  	github.com/tmc/swiftgo/internal/swiftuiprobe	0.821s
ok  	github.com/tmc/swiftgo/internal/swiftuiprobe/v2gen	1.064s
ok  	github.com/tmc/swiftgo/swiftarray	5.972s
ok  	github.com/tmc/swiftgo/swiftcall	21.725s
ok  	github.com/tmc/swiftgo/swiftgen	50.441s
ok  	github.com/tmc/swiftgo/swiftinterface	1.642s
ok  	github.com/tmc/swiftgo/swiftmangle	25.754s
ok  	github.com/tmc/swiftgo/swiftruntime	16.148s
ok  	github.com/tmc/swiftgo/swiftstring	7.290s
ok  	github.com/tmc/swiftgo/swiftui	3.701s
exit=0
```

Anti-vacuity: `go test -count=1 -v ./...` reports exactly five skips, all
pre-existing at `63e053a` — `swiftui.TestGeneratedSupportedExecution`,
`swiftmangle.TestDlsymResolvesNominalKind/CryptoKit.SymmetricKeySize`, and the
three delegating stubs `TestGetpid`, `TestRuntimeCarrier` and
`TestOnMainFailureReporting`. Every B3a test reports PASS: `TestB3aEnumPlan`
with five subtests, `TestB3aEnumRefusals`, `TestB3aEnumMutationTeeth` with seven
subtests, and `swiftinterface.TestParseEnumCases`.
