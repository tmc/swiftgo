# gateledger coverage extension — scope + predictions (2026-08-25 finishing run)

Brief: R1 clause 1. Transcribe the ledger's prose derivation
(docs/specs/section5-gate-ledger-2026-08-25.md:866-897, re-derived at
ebbe131) into machine-run wiring. Never wire a row to a test that does not
exercise it; honest NOT-DERIVABLE beats vacuous PASS.

## Scope

internal/gateledger Table() gains rows for all 27 milestone IDs:

- WIRED (EVIDENCE rows; each names the tests the auditor ran): B0, B1, B2,
  B4, C1, C2, D1, T1, T2, T3, A1, M0, S1, F0, F2 — ExpectPass=true,
  untagged patterns as named in prose, package per grep of func TestX(.
- NOT-DERIVABLE with reason: B3 (scope limit, judged), D2 (vacuous tooth
  under repair by codex), A2 (named remainder unwired), G1/G2 (judged
  criterion / second host absent), S2 (no milestone-named gate), S3
  (static-only gate landed 6627d1e/6408aaa; runtime clauses unmeasured —
  wiring would certify half), S4 (suspended premise), S5 (no named gate),
  S6-R (ratio against live manifests, no freeze), F1 (no running consumer +
  CoreML arm skipped), R1 (this tool's own parent clause).

## Predictions

P-WIRE-15: 15 EVIDENCE rows derive DERIVED-PASS in one run on the clean
shared tree; total wall time under 10 minutes (D1 ~82s, F2 ~22-31s are the
long poles). Falsifier: any wired row FAIL/SKIP ⇒ DISAGREE line naming it
(that is the tool working); investigate before landing.
P-SKIP-LIVE: M0 derives SKIPPED when SWIFTUI_SIBLING_REPO is absent
(records' skip machinery already witnessed both directions at 77a409e) —
proving new rows can go non-PASS.
P-HAZARD-NAMED: swiftgen-package rows compile the CURRENT shared tree; if
codex's lane dirt is present mid-repair, results measure dirty state. Named
here as an accepted exposure inherited from the existing 5.2 wiring, not new.
