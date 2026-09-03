# optfloat-prop: Optional<floating> receiver property getters (2026-09-03)

Lane: optfloat-prop. Base: 171cccb. Branch: optfloat-prop-dev.
Commits: 6e8c181 (lowering), 7029428 (ledger refreeze, TlxOptFloat),
8129524 (pins moved by the lowering), 591d414 (argument witness,
TlxOptFloatStatic), 8092781 (ledger refreeze, TlxOptFloatStatic).

## Target

113 SDK receiver property getters refused as "unsupported property type"
whose type is an optional floating scalar: Foundation.TimeInterval? (40),
Swift.Float? (37), CoreFoundation.CGFloat? (24), Swift.Double? (12), from
~/tmp/agent-collab/swiftgo/integration-logs/census-171cccb.jsonl.

## Measurement (the deliverable)

Probe: scratch/optfloat-probe.swift, compiled with `swiftc -O -emit-assembly`
to scratch/optfloat-asm.s (both kept in the lane worktree, not committed).

The plan predicted "payload in d0, tag in a fixed integer register". That
prediction is REFUTED on darwin/arm64:

- `Double?` getter: the Double's BITS travel in x0 and the tag in x1.
  `always` (scratch/optfloat-asm.s:47-48): `fmov x0, d0; mov w1, #0`.
  `signed` (:74-77): `fmov x8, d0; cmp x0, #1; csel x0, xzr, x8, lt; cset w1, lt`.
  d0 carries nothing on return.
- `Float?` is five bytes PACKED in ONE integer word: Float bits in the low
  32 bits, tag in byte 4. `halfNever` (:92): `mov x0, #4294967296 ; =0x100000000`.
  `halfAlways`: `fmov w0, s0`.
- Parameters match the results: `takeOptDouble` (:128-129, :139) tests
  `and w8, w1, #0xff; cmp w8, #1` and reads `fmov d0, x0`;
  `takeOptFloat` (:179-181) tests `and x8, x0, #0xff00000000; cmp x8, x9`
  with x9 = 0x100000000.
- `CGFloat?` and `TimeInterval?` are `Double?` under other names; the
  `interval` getter compiles to a branch to the `cg` getter.

The refuted prediction is kept as mutation arm TL-10 ("the Double? payload
is read from d0"), which goes RED.

## Mechanism

Shape path (arguments and results of bound functions):
- swiftgen/shape.go:85 adds `tagByte` to `shape` (a packed optional: one
  integer word with the tag in byte `tagByte`).
- swiftgen/shape.go:836 (`shapeDouble`: two words, noneTag 1, no spare) and
  :847 (`shapeFloat`: one word, noneTag 1, tagByte 4). The
  `shapeStruct`+KindFloat refusal at :855 is unchanged.
- swiftgen/emit_shape.go:866 builds the packed argument word
  (`uintptr(noneTag) << 8*tagByte`, replaced by the payload when Some);
  :1249 reads a packed result with `FromWord(result.R1)`; :1455 emits the
  FromWord decoder (`(w>>32)&0xff == 1` is none); :1484 decodes the Double?
  payload word with `math.Float64frombits(uint64(lo))`; :1491
  `packedValueExpr` with `math.Float32frombits(uint32(w))`.

Property path (receiver getters):
- swiftgen/swiftgen.go:3690-3693 `propertyGoType` maps Swift.Double?,
  Double?, CoreFoundation.CGFloat?, CoreGraphics.CGFloat?, CGFloat?,
  Foundation.TimeInterval?, TimeInterval? to OptionalFloat64 and
  Swift.Float?/Float? to OptionalFloat32.
- Allow-sets: swiftgen/swiftgen.go:1779 (receiverRefusalKind) and :3703
  (propertyBinding); :3781 gives OptionalFloat64 a two-register result
  (Count 2); :3799 drops the setter for both (setters stay refused).
- swiftgen/swiftgen.go:4934 `OptionalFloat64FromTag(result.R1, result.R2)`
  and :4937 `OptionalFloat32FromWord(result.R1)` in receiverResultExpr;
  :4986 zero values.
- swiftgen/emit_shape.go:1345-1348 `propertyValueShape` maps the two Go
  types back to the Swift.Double?/Swift.Float? shapes.

Not in scope, and why the argument builder is still witnessed: top-level
functions taking Double?/Float? are refused by the swiftinterface float
guard (swiftinterface/swiftinterface.go: "float or vector argument beyond
scalar Double and Float is unmeasured"; not this lane's file), but static
members reach the shape path, so the builder was live for them. The
witness is TlxOptFloatStatic (below).

## Fixture and witnesses

- internal/fixture/fixture.swift:3627 `TlxOptFloat` (always, never, zero,
  signed, halfAlways, halfNever, halfZero, halfSigned, interval, cg) and
  :3648 `TlxOptFloatStatic` (echoDouble, echoFloat, tagDouble, tagFloat).
- Differential (Go vs Swift `String(describing:)`): the generated
  package's TestDifferential samples every TlxOptFloat getter and the four
  static members (scratch/optfloat-generated-pkg-1.log, 103 RUN, 0 FAIL;
  TestGenerateFixture: scratch/optfloat-genfixture-6.log).
- Typelower rows: swiftgen/testdata/typelower/zz_typelower_test.go:51
  "Double? bits in x0, tag in x1" (11 rows incl. zero.some(0), interval,
  cg), :94 "Float? packed word" (6 rows incl. halfZero), :130 "Double? and
  Float? parameters round-trip" (some, some(-), some(0), none through echo
  and tag for each).
- Mutation teeth (swiftgen/typelower_teeth_darwin_test.go, tag
  swiftgenmutation; registered swiftgen/mutationmanifest_test.go:572-580):
  :97 TL-10 "the Double? payload is read from d0" (the refuted prediction),
  :108 TL-11 "the Double? tag word is not read", :121 TL-12 "the Double?
  payload word is converted, not bit-cast", :134 TL-13 "the Float? tag is
  read from x1", :146 TL-14 "the Float? tag is read from the low byte".
  All five RED-caught with null control: scratch/optfloat-teeth-1.log
  (17 RUN, 0 FAIL, 14 arms caught).

## Pins moved (each with a cause comment at the site)

SwiftUI accepted 413 -> 416: the three Double? stored-let getters
SwiftUI.ProgressiveImmersionStyle.{initial,maximum,minimum}ImmersionAmount
(base-vs-lane diff: scratch/swiftui-accepted-optfloat-prop-{base-,}wt.txt).
- swiftgen/receiver_property_sole_darwin_test.go:34 (416), :45 (population
  483 -> 473), :65 (next blockers 480 -> 470).
- swiftgen/swiftui_first_blocker_darwin_test.go:35 (416), :145-147
  ("receiver property type lowering" 483 -> 473, "receiver property
  accessor selection" 104 -> 111).
- swiftgen/initializer_kind_sole_darwin_test.go:133 (SwiftUI 416/5735).
- swiftgen/b3_framework_sole_darwin_test.go:45 (416), :64 (optional family
  accepted 0 -> 3).
- swiftgen/let_decision_sole_darwin_test.go:45 (416); the three getters
  reach the decision site, and the settable counterfactual gains 14 -> 17
  (:139). My prediction that they would not be in the gains was refuted
  and is recorded at the site: the non-scalar-with-setter refusal in
  propertyBinding runs before the setter drop.
- swiftgen/top_level_callable_kind_sole_darwin_test.go:39 (416).
- swiftgen/testdata/f1/f1-closure-admission.json:246, :270 CoreML
  module_accepted 10 -> 12 (MLSendableFeatureValue.doubleValue/floatValue
  getters), refrozen with SWIFTGO_F1_ADMISSION_WRITE=1
  (scratch/optfloat-f1-write-1.log); the diff is those two fields only.
- Ledger swiftgen/testdata/swiftfixture.ledger.json refrozen twice:
  7029428 (TlxOptFloat, +13 rows) and 8092781 (verified_at_commit 591d414,
  total 846, +5 rows); both additions only, no verdict or reason changed.

## Falsifier

If a Double? or Float? getter's tag or payload travelled anywhere other
than measured (payload bits in x0 with the tag in x1; a packed word with
the tag in byte 4), the typelower rows and the differential would
disagree with the Swift oracle, and TL-10/TL-13 would not go RED. A
register-placement change in a future Swift would show as
TestTypeLowerProperties red before any SDK count moved.

## Three numbers (171cccb -> 8092781)

Re-derived with scratch/optfloat-numbers.sh (wraps scratch/census-diff.py)
over ~/tmp/agent-collab/swiftgo/integration-logs/census-171cccb.jsonl and
the lane census scratch/census-8092781.jsonl (summary
scratch/census-8092781.txt; exit 0). Output kept as
scratch/census-diff-171cccb-8092781.txt.

- leftRefusal = 113 (all of the family: TimeInterval? 40, Float? 37,
  CGFloat? 24, Double? 12)
- reachedAccepted = 5: CoreML.MLSendableFeatureValue.doubleValue.getter,
  CoreML.MLSendableFeatureValue.floatValue.getter,
  SwiftUI.ProgressiveImmersionStyle.{initial,maximum,minimum}ImmersionAmount.getter
- enteredOther = 108, all "property accessor is unresolved or unsupported"
  (the next blocker for these receivers is accessor selection, not the type)
- lost = 0 (accepted-identity set diff: none lost, exactly the five gained)

Summary: accepted 2896 -> 2901; reachable denominator 42841 -> 42840. The
-1 is explained: three static members with Double?/CGFloat? parameters
passed optionalShape and moved to their next blocker (Charts greedy -> Go
name clash; Symbols periodic -> cannot be mangled;
_ManagedAppDistribution_SwiftUI installing -> unavailable macOS 26.4,
which is an unreachable reason, hence the denominator change). No
percentage is published.

## Gate

The full ./swiftgen gate at 7029428 (scratch/optfloat-gate-swiftgen-7029428.log,
308 RUN) was terminated externally at 1843s inside TestSwiftgenMutationSuite
("signal: terminated", exit 144, not a test failure); before the kill it
showed the three pins that 8129524 moves. The gate at 8092781 is
scratch/optfloat-gate-swiftgen-8092781.log; its RUN count and FAIL lines
are in the lane report, and are appended below when known.
