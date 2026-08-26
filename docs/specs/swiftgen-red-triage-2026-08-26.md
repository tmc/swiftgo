# S3/S4/S5 finishing run — formal triage of the 17 swiftgen reds (2026-08-26)

Author: path-a (7A91760B). All 17 reproduced at HEAD (907e67d lineage) in an
isolated worktree. Partition combines analyzer's diagnosis with my own
verification runs; each classification carries its evidence.

## CASCADE — 14 tests, one root cause: initDeclAt restore added generic initializers, moving total and refused counts while accepted counts stayed stable

Every test in this group pins a denominator triple [total, accepted, refused]
where **accepted is unchanged** from the pre-cascade value. Only total and
refused moved. The pattern was confirmed five independent times:

| # | Test | Evidence |
|---|---|---|
| 1 | TestB3FrameworkSoleCounterfactual | [6151 343 5808] want [5609 343 5266] — accepted 343 stable |
| 2 | TestInitializerCensus | [617 59 558] + [6645 235 6410], accepted stable |
| 3 | TestSwiftUIFirstBlockerCensus | [6151 343 5808] want [5609 343 5266] |
| 4 | TestTopLevelCallableKindSoleCounterfactual | same triple as #1 |
| 5 | TestStoredLetDecisionSiteCounterfactual | [6151 343 5808] want [5609 343 5266] |
| 6 | TestReceiverPropertyTypeSoleCounterfactual | [6151 343 5808] want [5609 343 5266] |
| 7 | TestGenerateFixtureRefusals | "frozen receiver" count = 6, want 5 (+1 from initDeclAt) |
| 8 | TestF0SelectionGate | CK-F0-1 module total 666 want 565; frozen 565→? |
| 9 | TestF0SelectionMutationTeeth | same f0-selection.json source |
| 10 | TestF0SDKPinMutationTeeth | same f0-selection.json source |
| 11 | TestF1ClosureAdmission | ModuleTotal 666 want 565; CoreML 457 want 432. Analyzer CONFIRMED: all six other checks MATCH |
| 12 | TestK5InsecureValueChainsMoveExactlyTwelve | Accepted=42 UNCHANGED; Refused moved |
| 13 | TestK6HPKECiphersuiteMovesExactlyFive | Accepted=54 UNCHANGED; Refused moved |
| 14 | TestK7NestedValueChainCandidatesMoveExactlyTwelve | same shape as #12–#13 |

Root cause: commit 3e7bd55 restored `initDeclAt`, adding generic-initializer
declarations to the parse output. This moved the TOTAL and REFUSED
denominators across every gate that pins them, while the ACCEPTED set (the
population these gates actually measure) stayed stable.

## INDEPENDENT — 2 tests

| # | Test | Root cause |
|---|---|---|
| 15 | TestGeneratedOpenChecksTheHostBeforeLoading | `docs/specs/evidence-2026-08-25/swiftgen.json` does not exist. g2v_version_darwin_test.go:63 cannot open it. The evidence landing (8bf7c9c) committed generated .go files without a swiftgen.json manifest naming their interface/library/-macos origin. NOT a count cascade. |
| 16 | TestCommittedOutputIsCurrent | Same evidence-dir root cause: drift_darwin_test.go:52 reports `_tmp__yield-chain__ck__cryptokit.go` as swiftgen output that nothing can regenerate or check because there is no manifest. The `_` prefix rename at bfb1a84 cleared the build break but left the drift break. |

Remedy for both: add `swiftgen.json` to docs/specs/evidence-2026-08-25/
naming interface/library/-macos, or delete the two renamed .go files.
Either is acceptable per the drift test's own error message.

## AGGREGATING LAUNCHER — 1 test

| # | Test | Root cause |
|---|---|---|
| 17 | TestSwiftgenMutationSuite | Tagged launcher aggregating the above 16. Fails because its children fail. Not independently broken. |

## Pattern established five times

Across B3, InitializerCensus, SwiftUIFirstBlocker, TopLevelCallable, and
StoredLet: **the meaningful number (accepted) is stable; the incidental
denominator (total/refused) moved; the gate asserts both.**

Three K-gates add a second layer: because the denominator pin uses Fatalf,
**their real assertion (k5RequireAcceptedDelta) has not executed since the
cascade landed.** Their subject is unverified, and re-deriving refused counts
to green would leave it unverified.
