# S5 executable gate — scope + predictions (2026-08-25 finishing run)

Lane: PATH-A. Do NOT touch swiftgen/. Planted-positive mandatory; same shape as S2/S3/S4 gates. Preregistration committed before implementation; sha256 goes in the landing commit message.

## Existing-gate check (per standing rule)

NO S5-named gate exists under another name: greps for TestS5*, *S5Gate*,
*lifecycle_gate*, *LifecycleGate* across *_test.go return zero. Nearest
neighbors are TestLifecycle / TestLifecycleOracle / TestLifecycleMutation
(lifecycle_darwin_arm64_test.go:28/:136/:140) — operation witnesses for the
run-loop lifecycle, not a milestone gate — plus registry concurrency tests.
No duplicate will be built.

## Denominator

Census manifest root rows in groups {lifecycle: 18, windows: 6,
menus-commands: 21, settings: 1, accessibility: 6} = 52 named units
(walked programmatically this session; None placeholders excluded).

## Measured premises (probed by hand grep this session)

P1. Bound today at minimum: App type (swiftui_darwin_arm64.go:22), Run
    (:155) — so the real-tree result is expected PARTIAL, not clean-zero.
    Exact bound count is whatever the mechanical matcher reports; it is
    pinned AFTER first observation and any later movement is fatal.
P2. Absent today at minimum: AccessibilityTrait family, OpenPanel/SavePanel/
    WindowConfig/OpenWindow, MenuBar*, SettingsConfig — no matching
    declarations exist outside _test.go.

## The recorded NEGATIVE (the point of this gate)

docs/specs/s5-compatibility-handoff-2026-08-13.md carries [PROVED]: no
physical operator session was available; automated tests are not physical
session evidence; S5 is BLOCKED on external runner/physical-session evidence,
not on code failure. The gate MUST carry this as STANDING-NEGATIVE with its
own evidence citation — a distinct verdict component. It may NOT be listed
under unmeasured clauses and may NOT be turned green by any future edit.

## Deliverable

`swiftui/appscene_gate_test.go` (untagged, fs.FS-pure):
1. ENUMERATOR: census manifest rows for the five groups above; count pinned
   at 52 fataling either direction with recorded-reason demand.
2. CLASSIFIER: token-boundary declaration match over swiftui/ non-test
   sources (same mechanism as S4 gate; substring rejected at design time).
3. FAMILY CHECKER: a bound `type` row requires >=1 bound constant prefixed
   by its name; orphaned either way fires RED naming the unit.
4. PLANTED DECOY: synthetic source declaring a real currently-absent row
   (e.g. OpenPanel) MUST flip that row BOUND in-run.
5. PLANTED VIOLATION: synthetic source binding ONLY AccessibilityTrait (the
   type) while its constants stay absent MUST fire RED naming it.
6. VERDICT vocabulary (all components always present):
   PARTIAL-STATIC bound=<n>/52;
   LIFECYCLE-RUNTIME-COVERED-BY-TAGGED-SUITE (TestLifecycleOracle/Mutation);
   BREADTH-UNMEASURED (multi-window, commands, accessibility actions);
   PHYSICAL-UI-STANDING-NEGATIVE (s5-compatibility-handoff-2026-08-13 [PROVED]).
   The verdict may not claim EVIDENCE and the negative may not be absorbed.

## Falsifiers

F1: decoy missed => enumerator blind, FAIL.
F2: violation accepted => checker blind, FAIL.
F3: counts move without recorded reason => FAIL (both directions).
F4: physical-UI negative appears anywhere except as STANDING-NEGATIVE => FAIL.
F5: counts change without pinned manifest change => ledger violation.

## Gate sequence

g1 null PASS on base; g2 scratch mutations both polarities -> precise restore;
g3 landed tree full ./... (swiftgen failures documented as codex lane),
merge-base --is-ancestor BEFORE reporting closed.
