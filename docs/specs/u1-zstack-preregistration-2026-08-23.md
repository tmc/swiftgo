# Preregistration — S2 U1, ZStack family (2026-08-23)

Worktree: `/Users/tmc/tmp/swiftgo-fleet6-patha`, merged onto `main-pi-session`
at `a4009fb`. Written BEFORE any code change. Scope source:
`docs/specs/s2-decomposition-2026-08-23.md` §3-U1 including all three
appended banners (the banner content concerns U3; U1-relevant items are the
unit definition §3 lines ~110-112 and the planning-time refusal falsifier in
§4).

## Baseline re-derived at HEAD a4009fb

calls 53 / lookups 25 / operations 43 (`jq`, both manifests).

## Candidate

Identity (spelling follows the landed V/HStack convention):
`SwiftUI.ZStack.init<Content where Content: SwiftUI.View>(alignment: SwiftUI.Alignment, content: () -> Content)`

Interface: SwiftUICore.swiftinterface line 344:
`@inlinable public init(alignment: SwiftUICore.Alignment = .center,
@SwiftUICore.ViewBuilder content: () -> Content)`. NOTE: no spacing
parameter, unlike V/HStack.

## Measured evidence (gathered before this file)

1. Caller IR (`~/tmp/swiftgo-s1-probe/probe-zstack.swift` → `.ll`,
   swiftc -Onone arm64-apple-macos26.0):
   - line 82 (call) and 123 (declare):
     `swiftcc void @"$s7SwiftUI6ZStackV9alignment7contentACyxGAA9AlignmentV_xyXEtcfC"
     (ptr noalias sret(%swift.opaque), i64, i64, ptr, ptr, ptr, ptr)`
   - Lowering read from the call site operands, in order: indirect result;
     Alignment as TWO i64 registers; content closure function; closure
     context; AnyView nominal metadata; AnyView View witness.
2. Export check (SwiftUICore exports, 46111 lines): init symbol → 1 hit;
   ZStack generic descriptor `_$s7SwiftUI6ZStackVMn` → 1 hit; positive
   control Alignment.center getter → 1 hit; fabricated negative → 0 hits.

## Predictions

| Item | Prediction |
|------|-----------|
| Delta | calls 53→**54** (+ZStackInit); lookups 25→**25 (+0)**; operations 43→**44** (+ZStack op with oracle+mutation teeth) |
| DEVIATION from decomposition record | Record §3-U1 predicts "calls +1..+2, lookups +1". I predict lookups **+0**: the V/HStack precedents carry the container's generic descriptor as a handwritten const consumed by `rt.Symbol` + `swift_getGenericMetadata` (`hstack_darwin_arm64.go:12-13`, `stackType` at `swiftui_darwin_arm64.go:502`); no `TypeByMangledName` consumer exists for a ZStack type lookup, so adding one would be dead machinery. The record instructs re-deriving deltas at own HEAD; this is that re-derivation. |
| Plan shape | self:none, indirect_result:true, args = int reg0 + int reg1 (Alignment two words), int reg2 + int reg3 (closure fn/context), hidden content-metadata reg4 + content-witness reg5, result none. Same schema, new arity — no predicate widened. |
| Wrapper | `App.ZStack(children ...*View)` on the container-generic `buildStack` path; `buildStack`'s alignment callback widens from one word to `[]uintptr` because Alignment is 16 bytes / two registers (the existing single-word form cannot express it; this is a signature widening of shared plumbing, not an eligibility change). Alignment value comes from the ALREADY-LANDED `static SwiftUI.Alignment.center.getter` plan (result count 2 → R1,R2). |
| Sharing declaration | The center getter currently backs only `View.Frame`; listing it in ZStack's identities makes it back two operations, which the conservation gate accepts ONLY via an explicit `sharedS1IdentityOperations` entry `{View.Frame, ZStack}` plus each op having its own semantic oracle (both do). |
| Bridge | Sibling repo gains additive `SUIZStack(children, count)` in bridge_views.gen.swift, pattern-identical to SUIHStack (:176); dylib rebuilt by oraclePath on next tagged run. |

## Refusal criteria (any one ⇒ named refusal, no predicate widened)

- Init or descriptor symbol absent from SwiftUICore exports. (Not triggered:
  both present.)
- IR lowering not expressible in plan schema (e.g. error result, context
  allocation, sub-word aggregate packing the schema can't name). (Not
  triggered: shape above is plain int registers + existing hidden pattern.)
- Runtime generic-metadata construction fails for `ZStack<Content>` by
  descriptor (the decomposition record's planning-time falsifier). This one
  is only decidable at first execution; if it fires, the unit converts to a
  named refusal record rather than a forced landing.

## Teeth plan

- Oracle `TestZStackCompositionOracle`: child process renders Go-built
  ZStack of known Text leaves; asserts render EQUALS bridge `SUIZStack`
  fixture, and DIFFERS from (a) HStack arrangement of same children and
  (b) blank/single-child render.
- Mutation `TestZStackCompositionMutation`: child swaps the ZStack descriptor
  constant for a fabricated `$s7SwiftUI24FabricatedZStackDescriptorVMn`;
  must go RED with a named message. Red proven BEFORE landing, with null
  control (unmutated copy PASSing in the same lane session), per last slice's
  method. Marker uniqueness checked by grep before landing.

sha256 of this file at registration:
67129271d6a02c1c4a55e5bfa2c7101778948f9af39b9bae4ef2a834a697b1db
