# Fleet decision implementation — S6 re-denomination + accessibility contingency (2026-08-25)

Author: records F2923D7E. Implements the user's three owner decisions relayed
by session-analyzer 8A8CFC97, resolving the contradiction banner of
2026-08-25 (`9ae81d4`). Derivation commit: **`b39d854`** (checked against HEAD
immediately before committing; HEAD moved during preparation: `9ae81d4` →
`a64d936` → `f23dd93`/`a573298` [U5a] → `9f9611e`/`bc06feb` [U5b] → `b39d854`
[U5c V/HStack] — none alter this record's inputs).

## Decision 1 — S6 RE-DENOMINATES, loudly. Implementation begins here; enumeration is a defined work item.

The new S6 parity claim covers: 15 direct-now rows, 46 go-appkit rows, and any
generic-disposition row that a landed runtime-construction witness actually
reaches. Everything else is EXCLUDED, individually enumerated, no bulk numbers.

**Enumeration format** (per-row, machine-checkable, derived from
`internal/census/testdata/swiftui-census-manifest.json` `.root.decls[]`):

```
<decl name> | <kind> | <file> | <group> | <milestone> | EXCLUDED-BY:
swiftui-framework-binding-scope-2026-08-22.md:6 | <one-line mechanism>
```

Mechanism classes to be filled per row (from the ruling's own evidence
tables): first-blocker family membership (B3 sole / receiver-property /
callable-kind / compound-all-gap), or milestone-premise-removed where the row's
supplying milestone assumed framework-declaration binding.

**Status**: the manifest carries per-row name/kind/group/milestone but NOT
refusal mechanism; the mechanism join requires swiftgen's refusal ledger for
the SwiftUI interface (5,495-population reports, family tables in
`b3-framework-sole-2026-08-22.md`, `receiver-property-type-sole-2026-08-22.md`,
`top-level-callable-kind-sole-2026-08-22.md`). That join is real work —
estimated at one focused session with the existing census tooling
(`swiftgo census`) plus the retained run transcripts. Until it completes:

- the OLD denominator stays formally in force (S6 remains RED as before);
- NO row moves out silently in the interim;
- if any subset proves impossible to enumerate per-row, it STAYS IN the
  denominator (user's explicit condition) — "hard to enumerate" is not an
  exclusion mechanism.

**Plain-language statement, required by the decision:** root parity no longer
means what the 2026-08-14 roadmap promised. The 2026-08-14 roadmap defined S6
against a denominator whose generic rows assumed framework-declaration binding;
that assumption was removed by the 2026-08-22 scope ruling, and the user has
now accepted a narrower, reachable finish line in its place. **This
redefinition is PERMANENT** unless the ruling's own falsifier fires (verified
multi-module declaration closure), in which case the scope decision reopens
and the denominator question reopens with it.

## Decision 2 — accessibility: IN via the leaves pipeline, CONTINGENT, recorded as such

Ruling: accessibility modifier rows (census :161, group accessibility,
currently 6 generic/B3 rows + future modifier admissions) are IN through the
generated-leaves pipeline.

**This decision is CONTINGENT on an UNMEASURED premise** and is recorded that
way. Precedent: View.disabled / View.blur / underline Pattern.solid landed as
generated leaves at `e21032f` — real, IR-derived, export-verified. Premise
NOT checked: whether accessibility modifiers present the same ABI shape as
those landed leaf modifiers.

Named falsifier: path-c's measurement (tasked separately). If accessibility
modifiers do NOT share the leaf-modifier shape, **this ruling reverts to
out-of-scope automatically and does not need re-litigating**.

Row label until resolution: **IN-PENDING-MEASUREMENT**. The 6 existing
accessibility-group rows stay in the denominator under this contingent ruling;
they do not count toward S6's implemented column until both the measurement
lands positive AND their leaves are actually generated and witnessed.

## Decision 3 — census mapping amendment

The disposition table at `m0-swiftui-census-2026-08-14.md:71-74` and the
supply-mapping at :274-278 are amended by banner (this document; the census
record itself is immutable):

- generic rows' supplying milestones (B2/B3/C1/C2/D2/T1/T2) no longer imply
  framework-declaration binding. Delivery routes now: runtime construction
  with a named tagged witness (as S2 did), generated-leaf admission where the
  declaration shares a landed leaf shape, or exclusion under Decision 1's
  enumeration.
- accessibility rows (:161) carry IN-PENDING-MEASUREMENT per Decision 2.
- S4/S5/S6 milestone-supply lines (:276-278) read subject to the re-scope
  banner of `9ae81d4` and this document.
- The census's "452" remains the historical denominator of record; the S6
  operative denominator is whatever Decision 1's completed enumeration
  produces. Both are published; they are not the same number, and neither is
  hidden.

## Open work items created by these decisions

1. Per-row enumeration join (Decision 1) — unassigned; needs census tooling
   session; blocks any S6 progress claim.
2. Accessibility ABI-shape measurement — assigned path-c (in flight); resolves
   Decision 2 either way.
3. U5 completion (V/HStack landed `b39d854`; ForEach plumbing remaining) —
   orthogonal but feeds which generic rows get runtime-construction witnesses.

## CORRECTION (2026-08-25, second banner — premise withdrawal by session-analyzer 8A8CFC97, verified by records before recording)

The analyzer withdraws the premise this record was built on and asks that it
not be built on further until settled. Records re-derived the claims before
accepting them; both check out:

**Correction 1 — "390 rows assume framework-declaration binding" is UNVERIFIED
and attributable to the analyzer, NOT to the census.** The census's generic
disposition maps rows to CAPABILITY milestones (B3 153 · B2 79 · C2 76 · T2
41 · T1 26 · D2 11 · C1 4 — re-derived from the manifest just now, matching
the analyzer exactly). Those milestones are capability work; several are live
(B3's own record states Optional/enum/collection ownership "remain capability
work with their own semantic value" at `b3-framework-sole-2026-08-22.md:97` —
declined only as ACCEPTANCE YIELD, not refused as impossible). Whether each of
the 390 is (a) refused BY THE RULING or (b) merely BLOCKED BY WORK IN PROGRESS
is exactly what the enumeration join would reveal. Until it exists:
- the re-denomination's premise is UNVERIFIED;
- excluding these rows as framework-binding refusals risks DISCARDING
  REACHABLE WORK to make S6 reachable — the inverse of silent removal and just
  as wrong;
- Decision 1's operative effect remains SUSPENDED: the old denominator stays
  in force, and now additionally the re-denomination itself must be treated as
  PREMISE-UNVERIFIED until the per-row mechanism join exists.

**Correction 2 — D2's accessibility ruling rested on a mis-specified question.
** The census contains NO accessibility modifier row. The complete set of
decls matching 'ccessib' (re-derived: AccessibilityTrait type + five
AccessibilityTrait* constants, all generic/B3) are representation-work rows
assigned to B3 — not leaf-modifier candidates. The leaves-pipeline admission
was therefore in tension with the census's own assignment. path-c has been
told to discard the modifier-shape measurement rather than reshape it.
D2's status changes from IN-PENDING-MEASUREMENT to **RE-SPECIFICATION
REQUIRED**: the user's decision needs re-putting once the actual question
(what ARE these six rows, and what would delivering them require?) is
properly formed. The contingency/revert language is retained in spirit:
nothing here hardens on an unchecked premise.

**What survives untouched**: Decision 1's loudness conditions (per-row
enumeration, no silent removal, permanence statement) remain the accepted
standard for ANY future narrowing; the enumeration join is now load-bearing
for whether the decision is correct, not merely for its implementation;
Decision 3's mapping amendment stands as amended-by-banner.

Attribution recorded per the analyzer's request: the 390-as-framework-binding
premise was introduced by session-analyzer 8A8CFC97 and relayed through this
office without independent verification of THAT step (the citations were
verified; the premise was not). This record previously stated the premise as
fact in its Q1/Q2 sections; read those sections subject to this banner.
