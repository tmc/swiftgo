# Receiver member widening: Float, Int? parameters and Void methods

Date: 2026-09-03. Branch receiver-member-widen-dev (worktree
~/tmp/agent-collab/swiftgo/receiver-member-widen-wt, parent 171cccb on
integration-stage). Host m4max.local, macOS 26.6.2 (25G83), arm64. Swift
6.3.3 (swiftlang-6.3.3.1.3). Commits 7259788 (mechanism, fixture,
tests), 25492b5 (ledger refreeze), 2a96db4 (mutating Void methods kept
off the widened path; Foundation census repin).

## What the refusals said

Receiver initializers and methods took five parameter types — Int, Int64,
String, Bool, Double (receiverParams, swiftgen/swiftgen.go:3653) — and a
method had to answer with exactly one result (the old
`len(d.Results) != 1` at the head of methodBinding). A declaration
outside that set was refused as "initializer is ambiguous or unsupported"
or "receiver method is ambiguous or unsupported", the families this
slice draws from.

## Measurement before building

The plan named 76 initializers, 40 methods and 68 Void methods. The
census at 171cccb, read by scratch/family.py (histogram over the jsonl
identities), says smaller:

- initializers whose parameters are all in {the five} ∪ {Float, Int?}
  and that name at least one Float: 25, of which 22 sit on structs with
  no bound receiver (e.g. RealityFoundation.__RKWaitActionArguments
  .init(duration: Float)) and 3 on structs whose receiver is bound
  (CoreML.MLSendableFeatureValue.init(_: Float), RealityFoundation
  .DirectionalLightComponent.Shadow.init(maximumDistance:depthBias:),
  RealityFoundation.MeshJointInfluence.init(jointIndex:weight:));
- the same with Int?: 1 (SwiftUI._OverlayLayout.init(contentIndex:));
- methods with Float parameters and a supported result: 3;
- Void methods with supported parameters: 17 (12 on unbound structs, 4
  on classes, 1 on a bound struct: Foundation.URL
  .stopAccessingSecurityScopedResource); 235 more Void methods take a
  parameter this path does not lower (189 of them `any Swift.Encoder`).

So the whole family a Float/Int?/Void widening can move is on the order
of 45, not 184, and most of it sits on types whose receiver wrapper
does not exist because the widened initializer is the only one.

## Falsifier, named before the binding

The task's falsifier: a receiver init taking Float lands the value in x1
rather than s0 under -O. Refuted by the compiler's own code for the
fixture (scratch/asm/rmwprobe.s, `swiftc -O -enable-library-evolution
-emit-assembly`): the body of
`$s8rmwprobe12RmwFloatInitV5scale4biasACSf_SitcfC` (line 229) begins
`mov x19, x0; mov.16b v8, v0; mov x20, x8` (lines 235-237) and stores
`str s8, [x20, #8]; str x19, [x20, #16]` (244-245): scale is s0, bias
is x0, the indirect result is x8. The Int? initializer (line 369) is
`str x0, [x8]; strb w1, [x8, #8]; str x2, [x8, #16]`: payload x0, tag
x1 (one byte, 1 = none), bias x2. bump (line 285) reads self through
x20 and its argument in x0 and returns nothing.

## Mechanism

- receiverParamType (swiftgen.go:3685) maps Swift.Float to float32 and
  Swift.Int? to OptionalInt (3690) on top of receiverGoType;
  receiverParams (3653) admits the widened set and receiverParamsMatch
  (1980) asks the same map, so the accounting credits what the emitter
  binds. Before that change the Int? initializer was emitted and
  reported refused at once (the E1 shape), caught by the ledger diff.
- planPlacements (4028): a float32 (4052) is KindFloat, Width 4, in the
  next float-file index, exactly as the top-level shape path places it
  (mixIntDoubleFloat is x0, d0, s1); an OptionalInt (4066) is one
  ArgSpec with Count 2, payload then tag, needing two free x registers.
  A spilled argument packs by width through spill (4034).
- emitReceiverArgs (5010): float32 passes
  `swiftcall.Float(uint64(math.Float32bits(a)))` (5035); OptionalInt
  passes `swiftcall.Arg{Lo: payload, Hi: tag}` with tag 1 for none
  (5036), the optionalShape encoding.
- methodBinding (3240) admits zero results (3252); a Void method that
  throws, is async or is mutating stays refused there (3265) — the
  first two because x21 or a suspension combined with the plain x20
  convention is unmeasured on this path, the last because a mutating
  method is K2's shape, bound only by the value-chain route with
  Mutating recorded. methodPlanResult (3333) gives ResultNone.
- A Void method binds only when the receiver has witness properties
  (voidWitnesses, 3360: scalar or String getters that the property rows
  already compare); buildReceiverBinding drops it otherwise (3189). A
  call whose only evidence is that it returned proves nothing.
  emitVoidMethod (4980) emits `func (v *T) M(args) error`;
  emitVoidVerifyTail (6188) renders the witnesses after the call, and
  the Swift side of the row is `{ () -> String in let v = T(...);
  v.m(...); return "\(v.p1)|\(v.p2)" }()`.
- emit_shape.go:1289 (a file another lane owns; the touch is eight
  lines) declares the OptionalInt value type whenever a receiver
  parameter names it, so a module whose only Int? is a receiver
  parameter compiles.

## Fixture and witnesses

internal/fixture/fixture.swift:3862 "receiver-member-widen (rmw)":
RmwFloatInit.init(scale: Float, bias: Int) (3896) with scaled = scale*4
+ Float(bias) and a reference-held counter that the non-mutating Void
method bump(_:) (3905) advances by n*3+bias; RmwOptionalInit.init(limit:
Int?, bias: Int) (3911) with limited = (limit ?? -1000)*7+bias and
resolved = limit.map { $0 + bias }. The weights make a swapped or
dropped word visible in the string.

- Differential: TestGenerateFixture, rows "RmwFloatInit.init(scale:bias:)",
  "RmwOptionalInit.init(limit:bias:)" (limit nil on every fourth row) and
  "RmwFloatInit.bump(_:)/0..5", green: scratch/rmw-genfixture-5.log.
- Mutation tooth: TestRmwReceiverWidenTeeth
  (swiftgen/rmw_receiver_widen_teeth_darwin_test.go:37, tag
  swiftgenmutation) — A: scale placed in x1 as an integer word; B:
  limit's tag word omitted and bias moved to x1; C: bump's Execute
  dropped. All three RED by disagreement: scratch/rmw-teeth-1.log.
  TestMutationManifestIsTheTaggedSuite green in the same log.
- Pins: TestRmwReceiverParamPlacement (rmw_receiver_widen_test.go:23),
  TestRmwReceiverParamsAdmit (83), TestRmwVoidMethodNeedsAWitness (156:
  witnessed bound, unwitnessed refused, throwing refused, mutating bound
  only with Mutating recorded), TestRmwReceiverWidenBinding
  (rmw_receiver_widen_darwin_test.go:21: the plans above and the three
  accepted identities).

## Ledger

swiftfixture.ledger.json refrozen at 7259788: 828 -> 841 declarations,
389 -> 392 refused. Ten new rows accepted (both initializers, bump,
seven getters); three refused (the two type rows, and
RmwOptionalInit.limit.getter, a settable Int? var the property route
does not lower — the get-only resolved is bound). No existing row
changed. B0 green: scratch/rmw-b0-2.log, and again at 2a96db4 in
scratch/rmw-genfixture-5.log.

## Census numbers

Before = census-171cccb.jsonl (2896 accepted of 42841 reachable). After
= scratch/census-7259788.jsonl (2962 accepted), joined by
scratch/numbers.py on (framework, identity, occurrence):
scratch/numbers-7259788.txt.

- left the two refusal families: 27
- reached accepted: 27
- entered another bucket: 0
- lost (accepted before, not after): 0

The 27: 25 Float initializers (the CoreML, CreateMLComponents,
RealityFoundation and WidgetKit rows listed in numbers-7259788.txt),
Foundation.URL.stopAccessingSecurityScopedResource, and
Network.ProxyConfiguration.applyCredential is not among them (its
receiver is unbound). SwiftUI._OverlayLayout.init(contentIndex: Int?)
did not move: the census row's next blocker is not this family.

39 further rows reached accepted from outside the families: 28 property
getters on types whose receiver wrapper now exists because the widened
initializer was their only one (e.g. RealityFoundation
.PerspectiveCameraComponent.near.getter), and 11 mutating Void methods
(Foundation.URL.appendPathComponent, Date.addTimeInterval,
AffineTransform.rotate/scale/translate, CreateML.MLDataTable
.removeColumn/renameColumn) that the widened path bound as plain
methods with Mutating unrecorded. Commit 2a96db4 refuses those 11 on
the widened path again; its census (scratch/census-2a96db4.jsonl,
numbers-2a96db4.txt) is the record for this branch's head and is
expected to show 27/27/0/0 with 28 outside-family gains and 2951
accepted. Until that file exists this paragraph is a prediction.

Foundation initializer census repinned 587 -> 588
(swiftgen/initializer_kind_sole_darwin_test.go:105): the one Foundation
row this slice moves.

## Gates

- scratch/rmw-untagged-1.log: the three untagged rmw tests, RUN 3, ok.
- scratch/rmw-genfixture-5.log: rmw + TestGenerateFixture + the ledger
  recipe tests + TestInitializerCensus, RUN 13, ok.
- scratch/rmw-teeth-1.log: -tags swiftgenmutation, RUN 2, ok.
- scratch/rmw-cryptokit-1.log: ./internal/cryptokit, RUN 70, ok
  (generated output byte-identical).
- The full ./swiftgen package gate at 2a96db4 is not in this record.

## Census at 2a96db4 (appended after the run finished)

scratch/census-2a96db4.jsonl, numbers-2a96db4.txt: accepted 2951 of
42841 reachable; left the two refusal families 27, reached accepted 27,
entered another bucket 0, lost 0; 28 gains from outside the families
(the property getters above) and none of the 11 mutating Void methods.
The prediction in the section above held on every count.
