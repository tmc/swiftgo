# S4 executable gate — scope + predictions (2026-08-25 finishing run)

Lane: PATH-A. Do NOT touch swiftgen/ (codex owns it exclusively). Planted-positive mandatory, mirroring path-c's S3 gate shape (15007a5).

## What the gate is

`swiftui/s4_gate_darwin_arm64_test.go` — wait, no build tag needed: it is fs.FS-pure (untagged, runs everywhere):

File: `swiftui/navigation_gate_test.go` (untagged).

1. ENUMERATOR (pure function of fs.FS over swiftui package sources,
   `_test.go` excluded) + census manifest rows: discovers S4 capability
   units from internal/census/testdata/swiftui-census-manifest.json groups
   {navigation: 35, presentation: 4, animation: 17} = 56 named rows, then
   classifies each BOUND vs ABSENT by matching the row name against Go
   declarations in the package (`func (a *App) <Name>(`, `type <Name>`,
   `<Name>` const patterns).
2. CHECKER per family: type rows must carry their value constants
   (e.g. PresentationDragIndicatorKind needs at least one value const);
   an orphaned kind or an orphaned const = RED naming the unit.
3. PLANTED DECOY (enumerator polarity): same-run injected fs.FS file with
   a synthetic S4 unit (e.g. `func (a *App) NavigationStackProbe(...)`)
   MUST be found BOUND; missed => gate fails reporting its own vacuity.
4. PLANTED VIOLATION (checker polarity): same-run injected INCOMPLETE
   family (kind without constants) MUST turn RED naming it.
5. OUTPUT: JSON coverage table group x row -> BOUND/ABSENT + explicit
   UNMEASURED list (behavioral clauses: presentation observation,
   dismissal, environment propagation, navigation mutation via AX
   readback, animation completion/restoration — these need the hosted
   runtime and are named, not claimed). Verdict vocabulary:
   BOUND-STATIC / ABSENT / RUNTIME-UNMEASURED. The gate may not claim
   S4 EVIDENCE this run.
6. MANIFEST GAP NAMED: environment values have NO census denominator
   group. The gate records the environment clause as UNENUMERABLE rather
   than silently zero — a coverage hole in the manifest itself.

## Predictions

P-DECOY: injected marker found in same run; missed => self-reported vacuity FAIL.
P-VIOLATION: injected incomplete family goes RED with unit named.
P-REAL-POP: all 56 rows classify ABSENT on the current tree (verified by
hand grep before this preregistration: no Sheet/Navigation*/Environment*/
Animation* constructors exist in swiftui/*.go non-test files). Any row
unexpectedly BOUND is itself a finding — mis-enumeration or genuine
binding, either must be explained, never absorbed.
P-ENVIRONMENT-GAP: reported as UNENUMERABLE, not zero.

## Falsifiers

F1: decoy missed => enumerator blind, gate FAILS its own polarity check.
F2: violation accepted => checker blind, gate FAILS.
F3: counts move without pinned manifest change.
F4: verdict vocabulary claims EVIDENCE/COVERED for runtime-unmeasured clauses.

## Gate sequence

g1 null PASS on base; g2 scratch mutations both polarities -> precise
restore; g3 landed tree full ./... + merge-base --is-ancestor BEFORE
reporting closed.
