# B2v: SIMD vector admission

Branch `main-pi-session`, on top of `6c9fc87`. This document is committed with
the slice it records.

B2 deferred the vector fixtures because they could not be mangled, and deleted
the generator's vector shape and emitters rather than leave code no declaration
could reach. G1m removed the mangling obstruction. This slice restores the
lowering — written fresh against measurement, not resurrected — and admits the
one vector whose register placement is measured.

## What was measured, before anything was written

A standalone probe, compiled with the same `-enable-library-evolution` shape the
fixture uses:

```swift
public func mixv(_ a: Double, _ v: SIMD4<Float>, _ b: Double) -> Double
```

`otool -tvV` on `_$s8probelib4mixvyS2d_s5SIMD4VySfGSdtF`:

```
str  d2,  [sp, #0x10]
stur d0,  [x29, #-0x18]
stur q1,  [x29, #-0x28]
stur d2,  [x29, #-0x30]
```

[PROVED] `a` is in `d0`, `v` is in `q1` **whole**, `b` is in `d2`. A vector
consumes exactly one index of the floating-point register file, the same file
the scalars fill and the same counter. The obvious alternative assumptions — a
vector getting its own file, or consuming two indices because it is two words
wide — are both wrong.

[PROVED] `MemoryLayout<SIMD4<Float>>` is 16 bytes at 16-byte alignment;
`SIMD4<Double>` is 32. A 32-byte vector needs two registers, which nothing here
measures, so it stays refused under a reason that names it.

[PROVED] Swift prints a vector as `SIMD4<Float>(1.0, 2.0, 3.0, 4.0)`, with
`-0.0`, `inf` and `nan` spelled the way the scalar renderer already spells them.

[PROVED] The whole-register result convention was already measured by
`swiftcall.TestSIMDRoundTrip`; lane 0 is the low 32 bits of `F[0][0]` and lane 3
the high 32 bits of `F[0][1]`.

## What was implemented

- `swiftinterface`: `isMeasuredVector` admits `SIMD4<Float>` and nothing else.
  `vectorRefusal` separates a vector refusal from the float-family one, so the
  ledger says which measurement is missing rather than lumping them together.
- `swiftgen/shape.go`: `shapeVector` — 16 bytes, 16-byte alignment, one word of
  `swiftcall.KindVector`, Go type `[4]float32`. `alloc.place` gives a vector one
  index of the shared floating-point counter, with no stack fallback: the spill
  area moves words and cannot express a 16-byte slot, so an index past the file
  is out of range and `Plan.Validate` refuses the call rather than spilling.
  `planResultShape` returns `ResultVector`.
- `swiftgen/emit_shape.go`: argument packing (`swiftcall.Vector` from two
  lane-pair halves) and result unpacking (four lanes out of `F[0]`).
- `swiftgen/swiftgen.go`: `swiftSIMD4Float`, the generated renderer that spells a
  Go `[4]float32` the way Swift prints a vector, and the vector sample rows.
- `internal/fixture/fixture.swift`: `b2vxMixVector` and `b2vxScaleWithBias`.

## Reachability, five steps per branch

Every branch below was deleted or disabled on a scratch copy and the named gate
re-run; the last column is what went RED.

| # | branch | accepted identity that enters it | gate that fails when it is deleted |
|---|--------|----------------------------------|------------------------------------|
| A | `isMeasuredVector` (classifier admission) | `swiftfixture..g1mxScaleVector:=Swift.SIMD4<Swift.Float>#false->Swift.SIMD4<Swift.Float>` | `swiftgen.TestGenerateFixture` |
| B | `scalarShape` vector case | same | `swiftgen.TestGenerateFixture` |
| C | `alloc.place` `KindVector` | `swiftfixture..b2vxMixVector:=Swift.Double#false:=Swift.SIMD4<Swift.Float>#false:=Swift.Double#false->Swift.Double` | `swiftgen.TestGenerateFixture` (generated differential) |
| D | `planResultShape` vector case | `swiftfixture..b2vxScaleWithBias:...->Swift.SIMD4<Swift.Float>` | `swiftgen.TestB2vVectorPlan` |
| E | `emitArg` vector case | `g1mxScaleVector` | `swiftgen.TestGenerateFixture` (generated differential) |
| F | `resultExpr` vector case | `g1mxScaleVector` | `swiftgen.TestGenerateFixture` (generated differential) |
| G | `goClosure` vector case | `b2vxScaleWithBias` | `swiftgen.TestGenerateFixture` (generated differential) |
| H | `packageUsesVector` / `swiftSIMD4Float` emission | `b2vxScaleWithBias` | `swiftgen.TestGenerateFixture` (generated differential) |
| I | `sampleShape` vector case | `b2vxMixVector` | `swiftgen.TestGenerateFixture` (generated differential) |
| J | `vectorRefusal` naming | `swiftfixture..g1mxVectorWidths` (refused) | `swiftgen.TestGenerateFixtureRefusals/g1mxVectorWidths` |

Steps 2 and 3 for each: the plan readback is pinned in
`swiftgen/vector_plan_darwin_test.go`, and every one of the five accepted vector
declarations is executed against Swift as a **value round trip** by the
generated `TestDifferential`, on six argument rows each, including negative
zero, infinity and NaN lanes. The expectation is what the Swift program prints,
not a number written into the test.

Step 4 (mutate the branch's result, observe RED) is the teeth section below.

### Finding: `ResultVector` is not observable through a value round trip

Deleting the `planResultShape` vector case left the whole differential GREEN.
The executor reads every result register back regardless of what the plan's
result convention says, so `ResultVector` versus `ResultNone` changes nothing a
call can observe. Rather than claim a branch the round trip proves, the plan is
pinned directly: `TestB2vVectorPlan` asserts the argument and result specs of
all three shapes, and deleting the case makes it RED with
`result = {Kind:0 ...}, want {Kind:3 ...}`. This is recorded as a limit of the
differential, not papered over.

### Two guards were deleted rather than shipped unreachable

A "tuple of vectors is unmeasured" check in `shapeOf` and a register-exhaustion
branch in `alloc.place` were both written and then removed: no declaration
reaches either, and `Plan.Validate` already refuses both shapes (a vector with
`Count != 1`, and a register index past the file). Shipping them would have
repeated B2's mistake.

## Teeth

`swiftgen.TestB2vVectorMutationTeeth`, using the repository's `runMutationTeeth`
discipline — mutate the generated package on disk, read it back, fail if the
differential still passed. All four are RED under mutation and GREEN without:

1. **vector argument in the wrong vector register** — `b2vxMixVector`'s vector
   moved from `v1` to `v3`; the callee reads a register the caller never wrote.
2. **vector halves exchanged** — lanes 0,1 and 2,3 swapped for
   `b2vxScaleWithBias`; a permutation of the same four numbers, which a sum
   would hide and a returned vector does not.
3. **vector classified by size as two float words** — plan spec becomes
   `KindFloat, Width: 8, Count: 2` and the argument a two-word float aggregate,
   so lanes 2 and 3 land in `v1` instead of the high half of `v0`. This one
   needs the plan and the argument to move together; a single-sided change is
   refused by the executor before the call, which would prove the validation
   rather than the lowering. `mutation` gained a `then` field for that.
4. **vector result read from the low half only** — lanes 2 and 3 become copies
   of lanes 0 and 1.

## Ledger

| | before (6c9fc87) | after |
|---|---|---|
| declarations | 276 | 278 |
| accepted | 91 | 96 |
| refused | 185 | 182 |
| reason buckets | 49 | 49 |

Two fixture declarations added (**denominator moved, disclosed**):

- `swiftfixture..b2vxMixVector:=Swift.Double#false:=Swift.SIMD4<Swift.Float>#false:=Swift.Double#false->Swift.Double`
- `swiftfixture..b2vxScaleWithBias:=Swift.Double#false:=Swift.SIMD4<Swift.Float>#false->Swift.SIMD4<Swift.Float>`

Five newly accepted, no acceptance lost — a strict superset:

- `swiftfixture..processSIMD:=Swift.SIMD4<Swift.Float>#false->Swift.SIMD4<Swift.Float>`
- `swiftfixture..abiScaleSIMD4:=Swift.SIMD4<Swift.Float>#false->Swift.SIMD4<Swift.Float>`
- `swiftfixture..g1mxScaleVector:=Swift.SIMD4<Swift.Float>#false->Swift.SIMD4<Swift.Float>`
- the two new ones above

Bucket movement is one renaming, not a net change:

- removed: `unsupported-type: float or vector argument beyond scalar Double and Float is unmeasured`
- added: `unsupported-type: vector argument Swift.SIMD4<Swift.Double> has no measured register lowering; only SIMD4<Float> is measured`

Every declaration that carried the removed reason was a `SIMD4<Float>` one, so
the float-family bucket emptied. `g1mxVectorWidths` keeps a refusal, now under a
name that says what is missing: its second parameter is a 32-byte
`SIMD4<Double>`.

The refusal surface G1m left in place is untouched: function types, parenthesised
types, labelled tuple elements, nested types, existentials, implicitly unwrapped
optionals, unmeasured generic types, unmeasured stdlib types, and a
back-reference past the letter form are all still refused.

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
ok  	github.com/tmc/swiftgo/cmd/swiftgo	0.556s
ok  	github.com/tmc/swiftgo/internal/census	1.694s
ok  	github.com/tmc/swiftgo/internal/cgofreeprobe	4.111s
ok  	github.com/tmc/swiftgo/internal/dl	1.902s
ok  	github.com/tmc/swiftgo/internal/objcblock	3.879s
ok  	github.com/tmc/swiftgo/internal/swiftuiprobe	3.075s
ok  	github.com/tmc/swiftgo/internal/swiftuiprobe/v2gen	1.083s
ok  	github.com/tmc/swiftgo/swiftarray	5.852s
ok  	github.com/tmc/swiftgo/swiftcall	23.478s
ok  	github.com/tmc/swiftgo/swiftgen	42.310s
ok  	github.com/tmc/swiftgo/swiftinterface	3.029s
ok  	github.com/tmc/swiftgo/swiftmangle	27.059s
ok  	github.com/tmc/swiftgo/swiftruntime	16.018s
ok  	github.com/tmc/swiftgo/swiftstring	7.500s
ok  	github.com/tmc/swiftgo/swiftui	5.118s
exit=0
```

Anti-vacuity: `go test -count=1 -v ./...` reports exactly five skips, all
pre-existing at `6c9fc87` — `swiftui.TestGeneratedSupportedExecution`,
`swiftmangle.TestDlsymResolvesNominalKind/CryptoKit.SymmetricKeySize`, and the
three delegating stubs `TestGetpid`, `TestRuntimeCarrier` and
`TestOnMainFailureReporting` (each logs "run by <other test>"). Every B2v test
reports PASS, not SKIP.
