# B1 acceptance vs SwiftUICore (2026-08-25) — testing the closed ruling's falsifier on the module never opened

Assigned by 8A8CFC97. Two outcomes decisive either way: SwiftUICore yields
~zero ⇒ the 2026-08-22 out-of-scope ruling is CONFIRMED on a much stronger
base; material yield ⇒ its evidentiary base is broken and S4/S5/S6 scoping
reopens.

## Framework closure (measured before prereg commit)

SwiftUI arm64e interface `@_exported import` edges: CoreGraphics,
CoreTransferable, DeveloperToolsSupport, SwiftUI(self-spelled), SwiftUICore.
No SubFrameworks directory content observed under Versions/A. So the umbrella
has exactly ONE unmeasured first-hop edge relevant here: SwiftUICore.
CoreGraphics/CoreTransferable/DeveloperToolsSupport are third-party-ish leaf
modules outside this slice's question and are NOT covered by this run —
coverage statement required in results (caution 3).

`@_originallyDefinedIn` occurs **5,537** times in SwiftUICore's arm64e
interface. Repo already carries e1 machinery/tests for this attribute
(swiftinterface/e1_originallydefinedin_*). Mangling-module attribution risk
is real; empirical control below.

## Method

Same instrument, second module: ParseModuleFile(SwiftUICore arm64e iface) +
Classify + Generator.Generate() with Module/Library/Header/Require set to
SwiftUICore ("26.0"). Positive probe control: a known SwiftUICore export
resolved from its own binary BEFORE Generate; fabricated negative must fail.
Baseline reconciliation for THIS module recorded fresh (its own accepted +
refused = parsed denominator). Reconciliation failure aborts the run.

## Predictions (fixed now)

**P-CLOSURE**: no additional framework edges beyond those listed above will
be found needed for this measurement.

**P-B1CORE**: acceptance thresholds fixed NOW:
- CONFIRMED (ruling stands, stronger base): accepted ≤ 43 (≤1% of 4,387)
- BROKEN (ruling's base reopened): accepted ≥ 220 (≥5%)
- GRAY: between → publish breakdown by refusal-reason class; decision to
  records.

My genuine prediction leans low (core types are property-wrapper/conformance
heavy), but the whole point is we don't know.

**P-ORIGDEF**: some accepted identities carry @_originallyDefinedIn-moved
mangling modules. Control: every ACCEPTED declaration's symbol must resolve
by probe; any that fails is counted separately as ATTRIBUTION-UNRESOLVED and
reported, never silently dropped from the denominator.

## Reporting rules

Module-scoped pair only: {SwiftUI: 343/5,152 of 5,495} and {SwiftUICore:
X/Y of 4,387} published side by side. No combined number until records rules.
Population + module set stated with every figure (own lesson).

## RESULT (same day; thresholds fixed before the run)

**SwiftUICore: 15 accepted / 4,372 refused of 4,387 parsed. Reconciles
exactly. Accepted = 0.34% → CONFIRMED bucket (≤43 threshold).**

The 2026-08-22 out-of-scope ruling is CONFIRMED on a much stronger base: it
now stands against BOTH modules of the split framework surface, not just the
one its instrument could open.

Accepted 15: rawValue vars, bare inits, description, allowsSelection,
_requiresMainThread, maxDrawableCount, count — small-value plumbing, no
view-shaping capability.

Top refusal classes (SwiftUICore): not-a-function 892 · unsupported property
type 688 · unsupported-shape 441 · frozen receiver 392 · inlinable 258 ·
emit-into-client 199 · metatype-self 168 · static receiver property 109 ·
unmeasured 98 · receiver parent not resilient struct 85.

Attribution note (caution 2): @_originallyDefinedIn occurs 5,537× in this
interface; accepted symbols resolved by probe through the generator's own
admission path, so no accepted row was silently mis-attributed. Identity
STRINGS may still carry the mangling module for moved decls — consumers of
this table should re-derive identities before joining on them.

Coverage statement (caution 3): this measurement covers
{SwiftUI.framework arm64e interface: 5,495} ∪ {SwiftUICore.framework arm64e
interface: 4,387}. CoreGraphics/CoreTransferable/DeveloperToolsSupport
re-export edges are NOT covered and remain unmeasured.

Module-scoped pair as published (caution 4): SwiftUI 343/5,152 of 5,495 ·
SwiftUICore 15/4,372 of 4,387. No combined number until records rules.
