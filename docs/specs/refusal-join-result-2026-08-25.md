# Refusal-mechanism join — RESULT: UNEXECUTABLE at current evidence; partial join attached (2026-08-25)

Prereg: docs/specs/refusal-join-prereg-2026-08-25.md (5a8f6ae, sha256 in
commit message). All controls below ran and passed before any classification.

## Verdict

**The 452-row partition the re-denomination decision needs CANNOT be computed
with current evidence.** Two independent structural blockers, both measured:

1. **The census carries no Swift-declaration correspondence.** root.decls has
   name/kind/file/group/disposition/milestone only. Joining to B1 refusals
   requires per-row semantic mapping (~390 judgments) that no artifact in the
   repo records.

2. **The B1 acceptance population is module-incomplete.** The swiftgen
   pipeline parses ONLY SwiftUI.framework's arm64e-apple-macos.swiftinterface
   (5,495 decls). SwiftUICore.framework — which this SDK demonstrably re-homed
   major families into — parses out as **4,387 additional declarations**
   (parse-only measurement, same parser/classifier). Verified absent from
   SwiftUI slice yet present in SwiftUICore: `struct Font` (+body),
   `Animation.bouncy`, `struct Axis` (+horizontal/vertical),
   `AccessibilityTraits` constants (`AccessibilityTraits.button` exists only
   there). The b3-framework-sole denominator phrase "all 5,495 declarations
   in the active SwiftUI interface" is accurate about that file but the file
   is not the framework surface; records should append a dated banner.

## Confident partial join (audited 100% by eye)

Mechanically strict rules (exact container+member after camel-split,
container-pluralization allowed; type rows require top-level type-name match;
func rows require exact init-target match). Baseline control passed first:
{5495, 343, 5152} reconciled exactly.

| bucket | generic rows | notes |
| --- | ---: | --- |
| (a) refused BY THE RULING | **0** | no mapped row's first blocker is a declined B3-classifier gate |
| (b) blocked by IN-SCOPE work | **32** | reasons verbatim: emit-into-client ×26, unavailable ×3, actor-isolated ×3 |
| (c) undetermined | **358** | no confident mapping |

The 32 mapped rows are all *Style-family static getters
(ToggleStyle/ListStyle/PickerStyle/ButtonStyle/LabelStyle/TextFieldStyle/
NavigationSplitViewStyle/NavigationViewStyle/ScrollTargetBehavior/HoverEffect/
ToolbarRole) — every one audited against its identity string. Full table:
docs/specs/refusal-join-2026-08-25.json (join-table2 content).

## Why bucket (a)=0 is reported but NOT extended to unmapped rows

Among everything mappable with confidence, nothing is blocked by a ruling-
declined gate — the style getters' blockers are other live gates. But the
358 unmapped rows include families whose counterparts provably live in the
unparsed SwiftUICore module (accessibility group included), so NO claim about
their refusal mechanisms is licensed. Extending (a)=0 to them would be exactly
the bulk inference the slice was commissioned to kill.

## What must land before the partition is computable

1. swiftgen parse coverage extended past SwiftUI.framework (SwiftUICore at
   minimum; module split inventory needed) — in-scope capability work; will
   change the cited 343/5,152 baseline.
2. Census manifest gains a per-row framework-declaration correspondence
   column (or an explicit "no-framework-counterpart" mark), populated by
   reviewed mapping, not bulk inference.
3. Re-run this join; buckets then partition all 452.

Until then the S6 re-denomination stays PREMISE-UNVERIFIED for a NEW reason:
not "390 generic = framework binding" (that claim was wrong), but "the
instrument that would classify them does not yet see half the framework."
