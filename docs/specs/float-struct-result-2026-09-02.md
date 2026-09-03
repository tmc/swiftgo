# All-Double frozen struct results — measurement record

Date: 2026-09-02. Branch typecoverage-dev. Host macOS 26.6.2, arm64.

This record says what the generator now admits for a frozen struct whose
stored properties are all Double (or CGFloat, which the interface prints as
CoreFoundation.CGFloat and Swift defines as Double on arm64), what was measured
to admit it, and what is refused because it was not.

## What was measured

[PROVED] A frozen struct of two Doubles is returned in d0 and d1, one field
per register in declaration order. The witness is
`swiftgen/unitpoint_oracle_darwin_test.go`
(`TestSwiftUICoreUnitPointSDKRoundTripWithPolarityProof`, tagged
`swiftgenmutation`), which generates a package for SwiftUICore from the SDK
interface, links the system framework, and runs the generated differential
over the ten UnitPoint static getters (`zero`, `center`, `leading`,
`trailing`, `top`, `bottom`, `topLeading`, `topTrailing`, `bottomLeading`,
`bottomTrailing`) against Swift's own values.

Two on-disk mutations of the generated reader make it fail:

- RED arm 1 swaps `result.F[0][0]` and `result.F[1][0]`; the differential
  reports every asymmetric point transposed (`leading/0: Go = UnitPoint(x:
  0.5, y: 0.0), Swift = UnitPoint(x: 0.0, y: 0.5)`).
- RED arm 2 adds 0.125 to x; the differential reports every point off by
  0.125.

[PROVED] The register-class consequence of the type's size. The value witness
tables read through `swiftruntime.TypeFromPointer` report, in
`swiftgen/group1_oracle_darwin_test.go` (`TestGroup1AlignmentTypeLayouts`):

| Type | size | stride | align |
|---|---|---|---|
| SwiftUICore.UnitPoint | 16 | 16 | 8 |
| SwiftUICore.HorizontalAlignment | 8 | 8 | 8 |
| SwiftUICore.VerticalAlignment | 8 | 8 | 8 |
| SwiftUICore.DepthAlignment | 8 | 8 | 8 |
| SwiftUICore.Alignment | 16 | 16 | 8 |
| SwiftUICore.Alignment3D | 24 | 24 | 8 |

All six are trivial, bitwise-takable and stored inline. The test pins each
row; changing Alignment3D's expected size to 16 fails it.

```text
$ cd swiftgen && go test -count=1 -timeout 90m -tags swiftgenmutation -run 'TestSwiftUICoreUnitPointSDKRoundTripWithPolarityProof|TestGroup1AlignmentTypeLayouts' -v .
```

## What is admitted

A frozen struct whose stored properties are all Double, of exactly two words,
as a **result**. `shapeOf` classifies it in the float file, `planResultShape`
plans it as `ResultFloat` with count 2, and the generated reader decodes each
field from `result.F[i][0]`. The generated Go type carries `float64` fields.

`TestFloatStructResultIsReturnedInTheFloatFile` in
`swiftgen/floatstruct_admission_test.go` pins the plan.

## What is refused, and why

Each of these is refused with a reason that names the mechanism, and
`TestFloatStructNeighboursAreRefusedByName` holds each to its reason.

- **As a parameter.** [INFERRED] a two-Double struct is passed in d0 and d1
  the way it is returned. Not measured: no callee has been watched reading
  them, and the argument emitter's word builder (`structWord`) converts a
  field to `uintptr`, which for a float64 is a value truncation, not a bit
  pattern. Refused: "frozen struct X is all floating-point; as a parameter
  it would travel in the d registers, which is unmeasured".
- **Mixed integer and floating-point fields.** Swift lowers such a struct to
  one value per field across both files (x0 and d0 for `{Int, Double}`).
  `swiftcall.ResultSpec` has one kind. Refused: "frozen struct X mixes
  integer and floating-point fields, which travel in different register
  files".
- **Three or more Double words.** [INFERRED] up to four are returned in d0
  through d3, as a Double tuple of that arity is
  (b2-aggregate-lowering-2026-08-15.md). Not measured on a struct. Refused:
  "frozen struct X is N floating-point words; an all-floating-point struct is
  measured only at two words".
- **Optional of an all-Double struct.** Where the tag travels beside a
  d-register payload was not measured; the tag-word reader would also
  convert the raw word to float64 by value. Refused: "optional of X has a
  floating-point payload".
- **Float (4-byte) fields.** Already refused by the sub-word packing rule
  ("packs field into part of a word"); the layout code no longer admits
  them into a struct's field list, so no reader for them exists.

## Falsifier

If a two-Double frozen struct returned from any SDK function disagrees with
Swift's own value under the generated differential, this record is wrong and
the admission must be withdrawn. The UnitPoint oracle above is the standing
check; run it after any change to `shape.go`, `emit_shape.go` or
`swiftcall`'s float result path.
