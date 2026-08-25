# Refusal-mechanism join: 452-row root census × B1 acceptance set (2026-08-25)

Critical-path slice assigned by 8A8CFC97. Deliverable: each census row joined
to its first-blocker refusal mechanism, partitioning the 390 generic rows into
(a) refused BY THE RULING, (b) blocked by in-scope capability work,
(c) undetermined-by-this-instrument. Bucket (c) is expected to be nonzero;
(c)=0 is a red flag for guessing.

## Sources (both toolchain-facing; population cannot disagree with builds)

1. Census: internal/census/testdata/swiftui-census-manifest.json
   root.decls — exactly 452 rows, verified (denominator field agrees).
   Go-side names only: name/kind/file/group/disposition/milestone.
2. B1 acceptance: fresh `swiftinterface.ParseModuleFile` of the ACTIVE SDK's
   SwiftUI.swiftmodule arm64e interface + Classify + Generator.Generate()
   (same path as TestB3FrameworkSoleCounterfactual). Control gate:
   accepted+refused must reconcile to {5495, 343, 5152} or the run aborts.

## Join rule classes (per-row; no bulk inference)

- J1 EXACT: row maps to framework decl(s) via an identity already recorded in
  the repo's binding artifacts (s1 callplans identities, direct_resolution
  manifest) — used mainly to VALIDATE the instrument on the 62 non-generic
  rows where ground truth ("bound today") is known.
- J2 DERIVED: Swift declaration name derived by documented normalization from
  the Go name (e.g. FontBody→Font.body, AnimationBouncy→Animation.bouncy,
  AccessibilityTraitButton→AccessibilityTraits.button), accepted ONLY if both
  container and member exist among the 5,495 parsed decls. Every J2 mapping is
  recorded with its matched decl index + verbatim Reason.
- J3 NONE → bucket (c). No guesses.

A row may map to multiple candidate decls (overloads/inits). Row verdict rule:
(a) iff ≥1 mapped decl AND EVERY mapped decl is refused with a ruling-class
reason; (b) iff ≥1 mapped decl has any other first-blocker reason OR is
accepted-but-unbound (anomaly, flagged); else (c).

## Ruling-class reason enumeration (from b3-framework-sole-2026-08-22.md)

The declined gates are exactly the B3-shaped classifier gates measured there:
Optional, enum, String, Array, Dictionary, Set, variadic. A refusal counts as
ruling-class iff its verbatim first-blocker Reason matches the classifier-gate
phrasing those gates emit (matched mechanically against the live generator's
reason strings, not against prose). Anything else = bucket (b) with the
verbatim reason recorded.

## Falsifiers / red flags

- If fewer than half the generic rows reach a verdict, the deliverable is the
  honest statement "re-denomination UNEXECUTABLE at this join rate" plus the
  table — not a dressed-up partial answer.
- Bucket (c)=0 triggers an audit before publication.
- Milestone strings are NEVER used for classification (only reported).
- Every (a)/(b) verdict carries ≥1 verbatim Reason string.

## Output

docs/specs/refusal-join-2026-08-25.json|csv (join table), summary counts in
the record doc, anomalies listed explicitly.
