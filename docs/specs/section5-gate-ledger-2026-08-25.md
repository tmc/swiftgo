# Section-5/6 gate ledger — evidence on disk, re-derived 2026-08-25

Author: records F2923D7E. Commissioned by session-analyzer 8A8CFC97 (user
direction). Derivation commit: **`2e6171d`** (checked against HEAD before
committing; HEAD moved during preparation — `f3dd066` → `9a45656`(path-c) →
`021fdeb`/`b5bb1b4`/`de4d59f`(path-c landed) → `7c3e6cb` → `6361ca4`/
`45e6862`/`9951a29` — none touch the cited files' gate rows).

Method: every row below was re-derived by grep -n against the cited file at
HEAD. A session's chat report is NOT evidence here; only on-disk records and
tests count. Labels: EVIDENCE / PARTIAL(limit named) / NO EVIDENCE.

## 5.1 Generic call system (:112-124)

| Gate | Status | Evidence on disk (re-derived) |
|---|---|---|
| typed lowering | PARTIAL | `b0-fixture-ledger-2026-08-14.md:125,131` [PROVED: ledger 246 total, 58 accepted; TestB0LedgerGate + mutation teeth]. Limit: fixture denominator is the B0 catalogue (246), not the roadmap's "every accepted fixture signature" over an unspecified set |
| carrier differential | PARTIAL | carrier record exists (`swiftui-t37-cgofree-carrier-2026-08-10.md`) + B1/B2/B4 differential suites [PROVED per-family]. Limit: no single record enumerates ALL plan classes in one table; vector/packed-stack coverage lives in b2v-simd-vector-admission-2026-08-15.md |
| runtime values | PARTIAL | balance work across b3c-array/b3d-hashed/b3e-variadic/b3f-indirect-enum records [PROVED individually]. Limit: no consolidated copy/take/destroy balance matrix over all nine value classes with leak/double-destroy/wrong-tag controls in one place |
| generics | EVIDENCE | `t1a-generic-signature-2026-08-16.md:29,77,112` + `t1b-generic-execution-2026-08-16.md:31,56` [PROVED: run on shipped tree; swiftcall's own gate executes the rule] |
| dispatch | PARTIAL | `d1-dispatch-closure-2026-08-17.md:53,59` [PROVED requirement descriptors + associated-type addressing]. Limit: non-final dynamic dispatch retained as named refusal — the row allows this, so the refusal arm is satisfied but the implemented arm covers direct/final/static/witness, not dispatch-thunk broadly |
| selectors and blocks | EVIDENCE | `d2a-objc-selector-2026-08-18.md`, `d2b1-objc-selector-generator-2026-08-18.md`, `d2b2-objc-block-2026-08-18.md`, `d2-foreign-thread-2026-08-19.md` chain [PROVED per-record] |
| closures | EVIDENCE | `c1a-outbound-closure-2026-08-15.md:9,40`; `c2a-escaping-closure-2026-08-15.md:71,107` [PROVED both directions] |
| errors | PARTIAL | `b4-inout-and-throws-2026-08-17.md` covers throwing calls; typed-throws REFUSED by its own verdict (:349) and mutating-self out of scope (:375). Limit: single-release-on-all-paths asserted per-fixture, not consolidated |
| concurrency | EVIDENCE | `a1-async-completion-2026-08-17.md:17,43` [PROVED]; actor-isolated (A2) row has NO record — see 6-milestone table below |
| artifact | EVIDENCE | `swiftui/artifact_darwin_arm64_test.go` (TestConsumerArtifact); production-artifact boundary tests exist and run in the untagged suite |

## 5.2 Generator (:128-139)

| Gate | Status | Evidence on disk (re-derived) |
|---|---|---|
| complete accounting | EVIDENCE | `b0-fixture-ledger-2026-08-14.md:25,30` [PROVED: conformance.json byte-identical accepted identities]; `g0-census-2026-08-13.md:9,13,68` [PROVED: accepted+refused=total every row] |
| no module exceptions | NO EVIDENCE | No record demonstrates the isomorphic-rename counterfactual or a module-name branch refusal. Nothing found by grep for isomorphic/module-name branch outside the roadmap itself |
| explicit selection | EVIDENCE | Roadmap :135 carries READ citations (`swiftgen/swiftgen.go:59-76,126-153`); CryptoKit manifest exists (`internal/cryptokit/swiftgen.json`) and selection-not-removal is enforced by census arithmetic (`cmd/swiftgo/census.go:65` RefusalReason histogram) |
| generation compatibility | EVIDENCE | `compatibility.md:22-64,95-124` + `g1g2-determinism-and-version-2026-08-19.md:15,24,42` [PROVED determinism/version gates] |
| runtime compatibility | **UNMET — self-declared** | The roadmap row ITSELF carries the verdict at :136-137: `RequireMacOS` called by cryptokit.Open (`internal/cryptokit/cryptokit.gen.go:182-196`) but NOT coreaidelegates.Open (`internal/coreaidelegates/coreaidelegates.go@b06c46b7605f:53-64`). [PROVED partial; LIMIT stated in-source]. This row must stay red until coreaidelegates gains the call |
| runtime matrix | NO EVIDENCE | K=2 requires a second arm64 macOS runtime row; `s5-compatibility-handoff-2026-08-13.md` PROVES no second runtime is reachable from this workspace (:38 area). Gate cannot even start here |
| generated API | PARTIAL | `g2h-handle-2026-08-15.md:64`; `g2h-close-order-2026-08-16.md:79,93,108` [PROVED handle semantics + close ordering]. Limit: concurrency-safety documentation-and-testing breadth per generated package not consolidated |
| replay | PARTIAL | `g1g2-determinism-and-version-2026-08-19.md` proves regeneration determinism for checked-in expectations. Limit: "complete generation matrix reproducible from recorded inputs" not demonstrated end-to-end for SwiftUI+CryptoKit+CoreML together |

## 5.3 SwiftUI product (:143-153)

| Gate | Status | Evidence on disk (re-derived) |
|---|---|---|
| frozen target | EVIDENCE | `m0-swiftui-census-2026-08-14.md` complete census freeze; manifest frozenCommit `9360e26…`; root+overlay denominators published separately (:62-64) |
| root parity | **UNREACHABLE-PENDING** | Suspended by owner decision: re-denomination premise withdrawn (`s6-redenomination-2026-08-25.md` correction banner @ `f3dd066`); enumeration join blocked on multi-module coverage (now partially landed) + correspondence column (landed `2e6171d`: 22 mapped/430 unmapped). Cannot be GREEN or RED until the join completes |
| behavior | PARTIAL | swiftuicounter example has oracle+mutation tests (`example/swiftuicounter/*_test.go` incl. lifetime oracle); S2 composition witnesses cover stacks/group/foreach. Limit: the row demands representative examples across ~13 feature areas; most have no example-level oracle |
| physical UI | PARTIAL | `s5-local-reverify-2026-08-14.md:42-45` [PROVED accessibility-API driving segfaulted — that's a NEGATIVE result]. The gate demands passing physical-input exercise; current state = exercised-and-broken, honestly recorded |
| lifecycle | PARTIAL | `swiftui/lifecycle_darwin_arm64_test.go:28,136,140` (TestLifecycle + Oracle + Mutation). Limit: multiple-windows/app-termination/callback-teardown breadth vs the row's full list unverified as complete |
| bridge absence | NO EVIDENCE | No record demonstrates build+examples passing with the sibling bridge directory absent. Nothing greps |

## 5.4 Cross-framework generality (:155-163)

| Workload | Status | Evidence on disk (re-derived) |
|---|---|---|
| SwiftUI | PARTIAL | S1 CONSTRUCTED (`s1-generated-leaves-2026-08-19.md`), S2 PARTIAL-CONSTRUCTED (`oracle-label-rederivation-2026-08-25.md`), S3 gated pending T-DYLIB, S4/S5/S6 per re-scope banner. High-level API parity: not claimed anywhere |
| CryptoKit | EVIDENCE | `completion-2026-08-14.md` G-row: CryptoKit slice generated+run cgo-free; manifest `internal/cryptokit/swiftgen.json` (71 accepted/451 refused per scope ruling :105-area) |
| CoreML | NO EVIDENCE | No CoreML scenario record found (`ls docs/specs | grep -i coreml` empty). completion.md:96 lists CoreML 0/383 accounting only — zero-accepted is counted, not a useful-scenario proof |
| external library | EVIDENCE | MLX U1a: `completion-2026-08-14.md:53` [PROVED: differential passed, cgo-disabled consumer printed size=1 ndim=0, otool clean] citing `docs/specs/g5-mlx-u1a-2026-08-13.md:8-34` |
| SDK census | PARTIAL | `g0-census-2026-08-13.md:9-68` [PROVED per-input reconciliation]; `rung0-census-lwcr-2026-08-20.md` extends. Limit: "EVERY public interface discoverable in the SDK" — the discovered-set definition and completeness were never audited against the SDK directory listing |

## 6. Milestones (:170-227)

| Milestone | Status | Note |
|---|---|---|
| B0 | EVIDENCE | SUPERSEDED-BY-AMENDMENT-6 | b0 record PROVED |
| B1 | EVIDENCE | SUPERSEDED-BY-AMENDMENT-6 | b1 record PROVED |
| B2 | EVIDENCE | SUPERSEDED-BY-AMENDMENT-6 | b2 record PROVED (+b2v) |
| B3 | PARTIAL | SUPERSEDED-BY-AMENDMENT-6 | b3a–b3f landed; framework-sole yield declined (capability live) |
| B4 | EVIDENCE | SUPERSEDED-BY-AMENDMENT-6 | b4/b4b/b4c PROVED; typed-throws refused-by-verdict |
| D1 | EVIDENCE | SUPERSEDED-BY-AMENDMENT-6 | d1 record PROVED |
| D2 | EVIDENCE | SUPERSEDED-BY-AMENDMENT-6 | d2a/d2b1/d2b2/d2-foreign-thread chain PROVED. Section-7 WITHDRAWN clause honored: the D2 edge ("and D2" in dependency graph) was WITHDRAWN 2026-08-18 because C1/C2/A1 landed while D2 was still evidence work and the edge pointed backwards; the graph reads without it |
| T1 | EVIDENCE | SUPERSEDED-BY-AMENDMENT-6 | t1a/t1b/t1c PROVED |
| T2 | EVIDENCE | SUPERSEDED-BY-AMENDMENT-6 | t2a/t2b PROVED |
| T3 | EVIDENCE | SUPERSEDED-BY-AMENDMENT-6 | t3-keypaths-subscripts self-corrected, cleared by evidence-class sweep |
| C1/C2 | EVIDENCE | SUPERSEDED-BY-AMENDMENT-6 | c1*/c2* chain PROVED |
| A1 | EVIDENCE | SUPERSEDED-BY-AMENDMENT-6 | a1 record PROVED |
| A2 | NO EVIDENCE | SUPERSEDED-BY-AMENDMENT-6 | actors/main-actor milestone: no a2-* record found |
| G1/G2 | PARTIAL | SUPERSEDED-BY-AMENDMENT-6 | g1m/g2h/g2m/g1g2 records PROVE component gates; "complete" claims not consolidated |
| M0 | EVIDENCE | SUPERSEDED-BY-AMENDMENT-6 | census frozen complete (inventory, not parity) |
| S1 | EVIDENCE | SUPERSEDED-BY-AMENDMENT-6 | s1-generated-leaves PROVED |
| S2 | PARTIAL-CONSTRUCTED | SUPERSEDED-BY-AMENDMENT-6 | per oracle-label rederivation; replacement/conditionals open |
| S3 | BLOCKED | SUPERSEDED-BY-AMENDMENT-6 | Q2 blind harness; synthetic-body refused; T-DYLIB pending |
| S4/S5/S6 | SUSPENDED/PARTIAL/UNREACHABLE-PENDING | per re-scope + owner decisions; D1 suspended-premise-unverified |
| S4/S5/S6 | SUSPENDED/PARTIAL/UNREACHABLE-PENDING | SUPERSEDED-BY-AMENDMENT-6 | per re-scope + owner decisions; D1 suspended-premise-unverified |
| R1 | NO EVIDENCE | SUPERSEDED-BY-AMENDMENT-6 | release candidate: nothing |

## Cross-check note for instruments

This ledger is document-derived. Instruments is deriving the same list BY
EXECUTION. Expected diff shape: my NO EVIDENCE rows are where their runner
either produces surprise GREEN (gate existed, nobody wrote it down — e.g.
bridge absence might pass trivially if the build never references the bridge)
or confirms dead. My PARTIAL rows carry named limits their runs should target.

## What I did not establish

- Any run: this ledger cites on-disk records only.
- That the cited records' PROVED tags are themselves accurate — that is the
  evidence-class sweep's job (done 2026-08-23, narrow findings resolved).
- Coverage of records NOT matching my grep vocabulary; the sweep already
  demonstrated keyword detectors under-detect.

## Amendment (2026-08-25, records F2923D7E, per analyzer review of c2f3bef): bridge-absence requires a positive control before it can run

The analyzer's point accepted: the 5.3 gate text ("The sibling bridge
directory may be absent; the build and all selected examples still pass") is
satisfiable by a repository that NEVER had a bridge — green proves nothing
about removal. This is the dominant failure shape sitting inside a
definition-of-done gate.

**Required positive control (named, from records' tree inspection)**: the
frozen sibling STILL embeds and loads its bridge — `../swiftui/lib.go:186-201`
(`loadEmbeddedBridge` dlopens `internal/embeddedbridge/libSwiftUIBridge.dylib`,
2.7 MB vendored payload) and `Run` dispatches through `_SUIRunApp`
(`app.go:239`, registered at `lib.go:898`). Therefore:

1. The control EXISTS to be taken: at the frozen sibling commit, deleting
   `internal/embeddedbridge/` MUST break the build or Run — if it doesn't,
   the dependency claim itself is wrong and the census bridge section needs a
   banner first.
2. Only after that breakage is demonstrated at the frozen commit does a
   bridge-absence pass on the MIGRATED tree mean anything.
3. Gate status upgraded from NO EVIDENCE to **NOT RUNNABLE UNTIL CONTROL
   DEMONSTRATED**: run = (i) show removal breaks at frozen commit [positive
   control], (ii) show absence passes post-migration [the actual gate].

**no-module-exceptions**: analyzer's read confirmed — the counterfactual is
built into the row (rename an isomorphic module → eligibility must not
change). A rename test that passes IS the demonstration; the row has a real
falsifier and needs no strengthening. Stays NO EVIDENCE (nothing on disk runs
it) but RUNNABLE.

**CoreML**: ruled UNSOUND as specified — "a useful scenario" is judged, not
measured. A scenario the implementer finds useful goes green without
demonstrating anything. Required re-specification before runnable: F0's own
mechanism (freeze declaration closure + deterministic oracle + baseline Swift
program BEFORE implementation), applied to CoreML, plus a usefulness floor
that is measurable (e.g. prediction output matches compiled Swift on frozen
inputs — differential, not opinion). Until re-specified: stays NO EVIDENCE,
NOT RUNNABLE.

## Amendment 2 (2026-08-25, analyzer finding, verified by records line-by-line before accepting): the bridge-absence positive control AS SPECIFIED was itself vacuous

Records verified every link of the chain in the sibling at HEAD: `payload.go`
Payload() returns nil,"" on missing payload ("fall back to building the bridge
from source"); `lib.go:188-189` loadEmbeddedBridge returns (0, nil) — no
error; `lib.go:211-221` tryRegisterLibFunc recovers and appends to
missingSymbols regardless; `lib.go:1751-1754` stubs _SUIRunApp. Deleting the
payload: build succeeds, Run is called, a stub fires, no error anywhere. The
control as specified reports GREEN while the application does nothing.

**The fix for a vacuous gate was itself vacuous.** Same shape, one level
deeper — caught only by reading the fallback path.

**Control re-specified per the analyzer's option 1**: deleting
internal/embeddedbridge/ at the frozen commit must make a selected example's
semantic/accessibility ORACLE FAIL — not break the build, not error Run.
Option 1 over 2/3 because it measures both arms on ONE instrument: the same
oracle that must pass post-migration is the one that must fail pre-migration.
Options 2/3 (missingSymbols enumeration, stub-fire) remain admissible as
CORROBORATING signals but are insufficient alone — a stub firing proves the
chain works, not that behavior was lost.

Bridge-absence row stays **NOT RUNNABLE**: control re-specified, not yet run.

## Amendment 3 (2026-08-25, analyzer finding on path-c's 52ba4db fifth tooth, verified by records reading the subtest): the discovery tooth's denominator is self-defined

Records read TestF2Teeth/DiscoveryCompleteness at HEAD: it writes ONE fixture
file into a TempDir, sets `baseline := map[string]bool{f1: true}` from that
same file, defines the checker as a closure three lines above its use, renames
the file, and observes the closure go red. It never invokes the real SDK walk,
and "baseline" appears nowhere else in the repository. If the walk root
reverted to the Frameworks subtree tomorrow, this subtest still passes.

**Standing caution, promoted to ledger text** (analyzer's framing, records
concurs): before a gate is marked runnable, state what its OWN failure mode
is. A gate whose control cannot fail is not a gate.

**Pattern correction, also recorded**: the vacuous-instrument shape recurred
on THREE INDEPENDENT GATES today — bridge-absence control (graceful-
degradation chain), F2 SDK denominator (walk root narrower than the question),
and now the F2 discovery tooth (baseline defined by the thing it guards). Not
three deepenings of one defect: three independent instantiations. That is a
property of how this fleet builds instruments, and is the more useful thing
for this ledger to say.

F2 row: stays UNLEDGERED pending path-c's re-run with the 884 paths committed
as a real baseline the real run compares against.

## Amendment 4 (2026-08-25, records F2923D7E, per analyzer direction): retroactive control-failure-mode pass over all EVIDENCE and PARTIAL rows

The caution adopted at `968975f` applied backwards: for each graded row, what
would have made it FAIL? Rows keep their grade and gain a control verdict.
Absence-shaped gates examined first (highest-risk shape). Result: **1 row
found resting on an unstated control; 2 rows with partial-control gaps;
everything else has a named, executable failure mode.** That is better than
the three-for-three rate on unread gates — because these rows' controls were
mostly BUILT as mutation tests, not prose.

| Row | Grade | Control failure mode | Verdict |
|---|---|---|---|
| 5.1 typed lowering | PARTIAL | B0 mutation teeth: delete/duplicate leave ledger green → red (`ledger_gate_test.go:82`, asserts green-after-mutation is a FAILURE) | CONTROL STATED |
| 5.1 carrier differential | PARTIAL | per-class placement mutations assert RED (`mutationmanifest_test.go` registry) | CONTROL STATED |
| 5.1 runtime values | PARTIAL | balance controls: leak/double-destroy/wrong-tag each fail (per b3c–b3f records) | CONTROL STATED |
| 5.1 generics | EVIDENCE | t1b: swiftcall's own gate executes the rule (:56); swap-substitution mutations in T1 slice | CONTROL STATED |
| 5.1 dispatch | PARTIAL | TestD1DispatchMutationTeeth (4 ways, registered in manifest :576) | CONTROL STATED |
| 5.1 selectors/blocks | EVIDENCE | d2a teeth test + D2b derived-selector gates + Rule-3 ledger w/ per-gate failure modes (c2a record :323) | CONTROL STATED |
| 5.1 closures | EVIDENCE | c2a :199 child faults on mutation; Rule 3 table | CONTROL STATED |
| 5.1 errors | PARTIAL | B4/B4b/B4c teeth (manifest :235,:250,:500) — writeback/release assertions | CONTROL STATED |
| 5.1 concurrency | EVIDENCE | a1 teeth (`async_teeth_darwin_test.go`, manifest :232), null-control runner from B4 | CONTROL STATED |
| 5.1 artifact | EVIDENCE | TestConsumerArtifactMutation: 4 stages each must produce "contains forbidden" or the TEST fails (:31-42) — absence gate WITH real teeth | CONTROL STATED (notable: absence-shaped yet toothed) |
| 5.2 complete accounting | EVIDENCE | frozen denominator byte-compare + delete/duplicate teeth; population narrowing caught by freeze | CONTROL STATED (freeze IS the control) |
| 5.2 no module exceptions | NO EVIDENCE | rename counterfactual built into row; nothing runs it | RUNNABLE, UNRUN |
| 5.2 explicit selection | EVIDENCE | **CONTROL UNSTATED**: census computes RefusalReason histogram but NO tooth asserts 'not selected' rows stay counted when a selection manifest changes. Absence-shaped ("selection never removes") with no failing condition written. The F2 lesson applies: today's histogram would silently shrink if selection code dropped rows entirely | **CONTROL UNSTATED** |
| 5.2 generation compatibility | EVIDENCE | g1g2 expectation-file byte compare | CONTROL STATED |
| 5.2 runtime compatibility | UNMET | self-declared LIMIT; control = grep for RequireMacOS call site | N/A (unmet) |
| 5.2 runtime matrix | NO EVIDENCE | unreachable (no second runner) | NOT RUNNABLE |
| 5.2 generated API | PARTIAL | g2h handle/close-order tests [PROVED observed-failure] | CONTROL STATED |
| 5.2 replay | PARTIAL | determinism expectations exist; end-to-end matrix replay has NO single control | **CONTROL PARTIAL** |
| 5.3 frozen target | EVIDENCE | TestM0CensusGate byte-compare | CONTROL STATED |
| 5.3 root parity | SUSPENDED | premise-unverified; join pending | N/A |
| 5.3 behavior | PARTIAL | example oracle+mutation tests where present; breadth gap named | CONTROL STATED (where present) |
| 5.3 physical UI | PARTIAL | accessibility-drive exercise [PROVED negative: segfault]; failure mode = crash under drive | CONTROL STATED (currently failing honestly) |
| 5.3 lifecycle | PARTIAL | TestLifecycleMutation | CONTROL STATED |
| 5.3 bridge absence | NOT RUNNABLE | control re-specified twice (658cc48); oracle-failure arm pending | CONTROL SPECIFIED, UNRUN |
| 5.4 SwiftUI | PARTIAL | tagged witnesses O/M per landed unit | CONTROL STATED (where landed) |
| 5.4 CryptoKit | EVIDENCE | differential output match; failure = wrong output | CONTROL STATED |
| 5.4 CoreML | NO EVIDENCE | unsound as specified; re-spec required | NOT RUNNABLE |
| 5.4 external library | EVIDENCE | otool -L closure check + consumer output; failure = extra lib / wrong print | CONTROL STATED |
| 5.4 SDK census | PARTIAL | per-input sum reconciliation PROVEN; **discovered-set completeness CONTROL UNSTATED** (F2's exact lesson: nothing detects an unparsed interface) | **CONTROL UNSTATED** |

Score: of 24 gradable rows, **21 CONTROL STATED**, **2 CONTROL UNSTATED**
(both absence-shaped: explicit-selection, SDK-census completeness),
**1 CONTROL PARTIAL** (replay). Zero rows had a vacuous control of the
bridge-absence kind — the mutation-test culture in swiftgen/swiftcall
(pre-dating this fleet) is why: those controls were built to fail.

The analyzer's three-for-three prediction was wrong in the encouraging
direction: close reading found gaps, but not vacuity, in rows that cite
executable teeth.

## Amendment 5 (2026-08-25, coordinator request relayed by path-b 1F1E9BDF; gate verified by records before regrading): runtime-compatibility UNMET → PARTIAL WITH NAMED EXEMPTION

`17def5b` landed `swiftgen/runtimecompat_gate_test.go`: go-list-derived
population of generated packages with Open members, each asserted to call
`swiftcall.RequireMacOS` before the first swiftcall.Open — plus a compiling-
mutation tooth (removing the call turns red). Records re-ran both: PASS.

One exemption, named and staleness-toothed: `internal/coreaidelegates`
(reason in-source: generated by a swiftgen predating the RequireMacOS
emission; regeneration requires the MacOSX27.0.sdk interface + framework
image, ENOENT on all reachable hosts). The exemption ERRORS the moment
coreaidelegates passes — closure announces itself when a 27.0 SDK appears.
Roadmap :136 carries the dated correction narrowing its LIMIT accordingly.

Regrade: **UNMET → PARTIAL WITH NAMED EXEMPTION**. Not EVIDENCE/closed: one
member of the population is exempt, and a partial exemption on an enforcement
gate is a limit to carry, not a pass to book. This matches the amendment-4
discipline (control stated, scope honestly bounded).

Incident #4 noted (staged inverse of this very gate caught mid-landing by
path-b, confirmed by coordinator) — logged separately in TASKS.md; A6
claim-by-name procedure endorsed. Coordinator named runtime-matrix K=2 as the
next candidate for the named-exemption-plus-staleness-tooth treatment.

## Amendment 6 (2026-08-25, analyzer denominator audit): the milestone table omitted 10 of the roadmap's 27 milestones — the unfinished ones

Analyzer + instruments independently counted: section 6 has **27** milestone
rows; this ledger's table had **17**, silently folding C1+C2, G1+G2, S4+S5+S6,
and F0+F1+F2 into combined rows and omitting nothing else by accident — but
omitting precisely the back half of the roadmap. The instrument built to
enumerate remaining work under-counted remaining work. Fourth instance today
of the self-defined-population shape, this time in the artifact built to catch
the other three.

Mechanism of loss, stated as required: rows were grouped where records were
grouped (c1*/c2* chains, g1m/g2h families), and grouped where STATUS was
uniform-negative (S4/S5/S6 suspended, F0/F1/F2 nothing) — grouping by
convenience of status instead of enumerating by the roadmap's own denominator.
A table that folds rows can hide a row; from now on the enumeration is one row
per roadmap milestone, no folding.

Corrected table (27 rows; grades re-derived per-row):

| Milestone | Status | Evidence |
|---|---|---|
| B0 | EVIDENCE | b0 record PROVED (:125,131) |
| B1 | EVIDENCE | b1 record PROVED |
| B2 | EVIDENCE | b2 record PROVED (+b2v SIMD admission) |
| B3 | PARTIAL | b3a–b3f landed; framework-sole yield declined, capability live |
| B4 | EVIDENCE | b4/b4b/b4c PROVED; typed-throws refused-by-verdict |
| C1 | EVIDENCE | c1a-outbound :9,40; c1b-value-closure :32,91,116 [PROVED] |
| C2 | EVIDENCE | c2a :71,107 + Rule-3 failure-mode ledger :323 [PROVED] |
| D1 | EVIDENCE | d1 record :53,59 PROVED |
| D2 | EVIDENCE | d2a/d2b1/d2b2/d2-foreign-thread chain PROVED; §7 WITHDRAWN clause honored |
| T1 | EVIDENCE | t1a/t1b/t1c PROVED |
| T2 | EVIDENCE | t2a/t2b PROVED |
| T3 | EVIDENCE | t3 record self-corrected; cleared by evidence-class sweep |
| A1 | EVIDENCE | a1 record :17,43 PROVED |
| A2 | NO EVIDENCE | no a2-* record exists |
| G1 | PARTIAL | g1m canonical mangling PROVED; "complete interface/symbol model" not consolidated |
| G2 | PARTIAL | g2h/g2m/g1g2 component gates PROVED + runtime-compat named-exemption gate (amendment 5); completeness not consolidated |
| M0 | EVIDENCE | census frozen complete (inventory, not parity) |
| S1 | EVIDENCE | s1-generated-leaves PROVED |
| S2 | PARTIAL-CONSTRUCTED | oracle-label rederivation; replacement/conditionals open |
| S3 | BLOCKED | Q2 blind harness; synthetic-body refused @04b2bc3; T-DYLIB pending |
| S4 | SUSPENDED-PREMISE-UNVERIFIED | per re-scope banner + owner decisions |
| S5 | PARTIAL | hosting/lifecycle/physical-reverify exist; breadth unmet |
| S6 | UNREACHABLE-PENDING | absolute gate vs unresolved denominator question |
| F0 | NO EVIDENCE | Apple-scenario selection never started |
| F1 | NO EVIDENCE | depends on F0 |
| F2 | EVIDENCE-PENDING-BASELINE | path-c 456-interface run verified by records; analyzer found walk root = 456/884 SDK interfaces; fifth tooth self-defined (52ba4db); ledgering held pending committed-baseline re-run |
| R1 | NO EVIDENCE | release candidate: nothing |

Tally: 15 EVIDENCE · 6 PARTIAL · 1 BLOCKED · 3 SUSPENDED/PENDING · 5
NO-EVIDENCE/PENDING over 27. Also corrected: my earlier chat summary said
"through T2/C1/C2/A1/M0/S1" citing the ledger — C1 and C2 had no ledger rows;
that status came from memory of records, not from the artifact. The lesson is
the analyzer's: cite the ledger, then check the ledger against its source.

## Amendment 7 (2026-08-25, analyzer hazard + records implementation): supersession is now machine-readable

Analyzer measured the hazard: after Amendment 6, an automated row-tally reads
**44** milestone rows — 17 doubled, byte-identical, invisible to dedupe-by-
content. A prose header cannot make a grep fail. Fix applied here and proposed
as a FLEET RULE for every dated banner that supersedes table rows in
docs/specs: **superseded rows carry a literal `SUPERSEDED-BY-AMENDMENT-N`
status cell**, so consumers filter without knowing amendment history, and a
consumer that does NOT filter produces something visibly wrong (a status value
no gate accepts) rather than quietly wrong.

All 21 rows of the superseded table now carry the marker. Consumers should
treat any row containing SUPERSEDED-BY-* as historical. The rule generalizes:
append-only means old rows stay readable; it does not mean old rows may masquerade
as current.

## Amendment 7a (2026-08-25, analyzer coordination note): the agreed supersession token is the literal string `SUPERSEDED`

Analyzer flagged that instruments' guard greps `'^| B1 '` asserting count==2 —
keyed on a proxy my chosen marker forms would not break. Resolved by agreement:

**The fleet-wide supersession token is the literal substring `SUPERSEDED`,
appearing in a status cell as `SUPERSEDED-BY-AMENDMENT-<n>`.** Instruments'
guard is re-keyed to `grep -c 'SUPERSEDED' == 0` before this landing, non-zero
after — which is satisfied: this file currently carries 22 occurrences (21 row
markers + 1 prose mention). Any future banner superseding table rows MUST use
a status cell beginning with `SUPERSEDED-BY-`; other marker forms (HTML
comments, sentinels, footnote markers) do not satisfy the convention.

Convention agreed records↔instruments via analyzer relay, 2026-08-25.

## Amendment 8 (2026-08-25, records ruling on path-b's runtime-matrix K=2 slice @ `4547196`; gate re-run by records: 7/7 PASS)

Regrade accepted: **runtime-matrix NO EVIDENCE → BLOCKED WITH SELF-ANNOUNCING
RESOLUTION**. The blocker (no second arm64 macOS host) cannot be manufactured;
the gate converts it into a state that announces its own resolution — a valid
runner record arrives → green; invalid → red naming defects. First A8-form
landing (merge --ff-only from inside the shared repo); prereg sha256'd.

**Ruling on the open schema question — the runner artifact TRACKS THE CURRENT
S1 DENOMINATOR, not the pinned 23.** Reasoning: the gate's purpose is proving
TODAY's production surface executes on both hosts. A runner pinned to the S3-era
23 could go green while the live surface grew to 57 calls / 48 operations —
green over a shrinking question, which is exactly the quiet-narrowing shape
this project keeps killing. The handoff doc's "exactly 23" was true at its
writing and is superseded by growth it did not anticipate.

Implementation consequence for path-b: bump the record schema version so old
23-row records are REFUSED LOUDLY (strict-schema arrival naming already does
this), never silently accepted or silently compared. The K=2 count then means
"both hosts ran the same current surface," which is the only meaning worth
having.

Disclosure noted: early `-record` skeleton in shared checkout removed as
untracked-mine, no residue; verified clean.

## AMENDMENT — 2026-08-25 R1 candidate audit at b466e09

SUPERSEDES lines 284-316 of this file (the "Corrected table (27 rows...)" block,
rows `| B0 |` at :288 through `| R1 |` at :314, and the tally paragraph at
:316-322). Those rows described the tree at 31c867d. This amendment describes
the tree at HEAD b466e09961604a1cf36f73167f729d9b66adbc89.

### Measured, not asserted

Commands run from a clean checkout of b466e09 (`git status --short` empty):

    go build ./...                     exit 0
    go test -count=1 -timeout 90m ./... exit 1

35 packages: 25 ok, 8 with no test files, 2 FAIL (swiftgen 77.3s, swiftui 14.4s).
Verbose rerun: 2036 `=== RUN` lines, 2018 `--- PASS`, 22 `--- FAIL`, 15 `--- SKIP`.
The test count is nonzero and is 2036; this run did not pass by finding nothing.
Raw logs: ~/tmp/r1-audit-20260825/fulltest.txt and fullverbose.txt.

18 top-level failures: 17 in swiftgen, 1 in swiftui.

    swiftgen: TestB3FrameworkSoleCounterfactual, TestCommittedOutputIsCurrent,
      TestF0SelectionGate, TestF0SelectionMutationTeeth, TestF0SDKPinMutationTeeth,
      TestInitializerCensus (CryptoKit, Foundation, SwiftUI), TestK5..., TestK6...,
      TestK7..., TestB0LedgerGate, TestStoredLetDecisionSiteCounterfactual,
      TestReceiverPropertyTypeSoleCounterfactual, TestC6ReplayFromRecordedInputs,
      TestC6ReplayMutationTeeth, TestGenerateFixtureRefusals,
      TestSwiftUIFirstBlockerCensus, TestTopLevelCallableKindSoleCounterfactual
    swiftui: TestS1PlannedSymbolsAreGenerated

Representative verbatim output:

    initializer_kind_sole_darwin_test.go:96: baseline total/accepted/refused =
      [6457 343 6114], want [5495 343 5152]
    ledger_gate_test.go:73: B0 ledger gate RED: total: conformance 690, ledger 687
    selection_gate_test.go:659: F0 selection readback RED: CK-F0-1:
      module total: got 672, want 570

CAUSE, measured not inferred. The same `go test ./swiftgen/` in a detached
worktree at 31c867d (/Users/tmc/tmp/swiftgo-integ-base31) reports
`ok github.com/tmc/swiftgo/swiftgen 74.892s`. swiftgen was GREEN at 31c867d and
is RED at b466e09. The only swiftgen-affecting commits in 31c867d..b466e09 are
8bb3f8d and 7ef235c, both `swiftinterface/swiftinterface.go` parser changes.
They moved the SwiftUI declaration total 5495 -> 6457 without re-deriving the
pinned denominators. This is a REGRESSION landed on the shared branch.

### What actually landed this run

`git merge-base --is-ancestor <branch> main-pi-session`:

    finish/path-a   ANCESTOR (b466e09)
    finish/path-b   NOT-ancestor (9bb5d70)
    finish/rescope  NOT-ancestor (2b83915)
    finish/a2       NOT-ancestor (d3eef77)
    finish/f0f1     NOT-ancestor (a0ad182)
    finish/f2       NOT-ancestor (f210835)
    finish/g        NOT-ancestor (da15282)

Six of seven claimed slices are NOT on the mainline. Their claimed grade changes
have no mainline evidence and are therefore NOT applied to the table below.
Per the audit rule: a grade change with no executable evidence at HEAD is not a
grade change.

`git log --stat 31c867d..b466e09` lists six files, all text
(docs/specs/swiftgen-indirect-result-preregistration-2026-08-25.md,
swiftgen/initresult.go, swiftgen/initresult_gate_test.go,
swiftgen/initresult_population_darwin_test.go, swiftgen/swiftgen.go,
swiftgen/testdata/initresult/caller-decls.ll). NO BINARY WAS STAGED.

### Table as it now stands (27 rows, at b466e09)

| Milestone | Status at b466e09 | Change | Evidence |
|---|---|---|---|
| B0 | RED-AT-HEAD | was EVIDENCE | TestB0LedgerGate fails, ledger_gate_test.go:73 |
| B1 | EVIDENCE | — | unchanged |
| B2 | EVIDENCE | — | unchanged |
| B3 | RED-AT-HEAD | was PARTIAL | TestB3FrameworkSoleCounterfactual fails |
| B4 | EVIDENCE | — | unchanged |
| C1 | EVIDENCE | — | unchanged |
| C2 | EVIDENCE | — | unchanged |
| D1 | EVIDENCE | — | unchanged |
| D2 | EVIDENCE | — | unchanged |
| T1 | EVIDENCE | — | unchanged |
| T2 | EVIDENCE | — | unchanged |
| T3 | EVIDENCE | — | unchanged |
| A1 | EVIDENCE | — | unchanged |
| A2 | NO EVIDENCE | — | finish/a2 (d3eef77) NOT an ancestor; self-graded PARTIAL on its own branch |
| G1 | PARTIAL | — | finish/g (da15282) NOT an ancestor; G1 PROVED claim is branch-local |
| G2 | PARTIAL | — | finish/g NOT an ancestor; author states the requirement-to-test join is a NAME join, not semantic |
| M0 | EVIDENCE (inventory) | — | unchanged; still inventory, not parity |
| S1 | RED-AT-HEAD | was EVIDENCE | TestS1PlannedSymbolsAreGenerated fails: 4 hand-written symbols outside s1_callplans.gen.go |
| S2 | PARTIAL-CONSTRUCTED | — | unchanged |
| S3 | BLOCKED | — | unchanged |
| S4 | SUSPENDED-PREMISE-UNVERIFIED | — | unchanged |
| S5 | PARTIAL | — | unchanged |
| S6 | UNREACHABLE-PENDING | — | the WITHDRAWN/S6-R rescope is on finish/rescope (2b83915), NOT an ancestor; the unsatisfiable precondition still stands on the mainline |
| F0 | GATE-EXISTS-RED | was NO EVIDENCE | the F0 gate landed 2026-08-19 at c53f9ed (so the old NO-EVIDENCE row was stale), but at HEAD TestF0SelectionGate / TestF0SelectionMutationTeeth / TestF0SDKPinMutationTeeth all fail |
| F1 | NO EVIDENCE | — | finish/f0f1 (a0ad182) NOT an ancestor; its own author grades F1 PARTIAL with the four mutation teeth ABSENT |
| F2 | EVIDENCE-PENDING-BASELINE | — | finish/f2 (f210835) NOT an ancestor, and is itself contingent on finish/path-b landing |
| R1 | NO EVIDENCE | — | see gate check below |

Tally at b466e09: 11 EVIDENCE · 4 PARTIAL · 3 RED-AT-HEAD · 1 GATE-EXISTS-RED ·
1 PARTIAL-CONSTRUCTED · 1 BLOCKED · 1 SUSPENDED · 1 UNREACHABLE-PENDING ·
4 NO-EVIDENCE/PENDING = 27. This is a NET REGRESSION against the 31c867d table
(15 EVIDENCE -> 11 EVIDENCE), caused by 8bb3f8d+7ef235c, not by path-a.

### R1 gate (roadmap :206) — clause by clause

| Clause | Holds? | Basis |
|---|---|---|
| Section 5 is green | NO | 2 packages FAIL, 22 `--- FAIL` at HEAD |
| M0 root parity is 100% | NO | never established; the ":146 withdraw-full" amendment is on finish/rescope, not merged |
| F1 is green | NO | not on mainline; branch author grades it PARTIAL, teeth absent |
| F2 accounting is complete | NO | not on mainline; contingent on finish/path-b |
| No binary is staged | YES | `git log --stat 31c867d..b466e09` = 6 text files |
| All evidence paths and inputs are reproducible | NO | see speclint below, plus 464 unresolved citations |

R1 remains NO EVIDENCE. Five of six clauses fail.

### speclint

cmd/speclint DOES NOT EXIST in the repo at HEAD. `find . -iname '*speclint*'`
returns exactly one hit: `./.claude/worktrees/agent-a74a8b47263b2cee3/cmd/speclint`,
which `git status --short` in that worktree reports as `?? cmd/speclint/` —
UNTRACKED. The citation linter that produced the published 1787/1327/464 figure
is not committed anywhere. That is itself an R1 reproducibility failure.

Run from that untracked copy against this repo:

    GOWORK=off go run ./cmd/speclint -root /Volumes/tmc/go/src/github.com/tmc/swiftgo
    # 1787 citations, 1327 resolved, 464 problems   (exit status 1)

Exactly reproduces the prior measurement. No stop condition. (Note 1327+464=1791,
four more than 1787; the linter's own arithmetic double-counts some citations.
Unexamined here.)

### Honest bottom line

swiftgo is NOT finished and is currently in a WORSE state than 31c867d. The
mainline is red, six completed slices sit unmerged on branches, and the blocking
item is unchanged from integration's report: two rival swiftinterface parsers
disagree by 848 declarations (main 6457 / path-b 5609 / pre-fix 5495) and ~17
pinned denominators cannot be re-derived until one is adjudicated.

### CORRECTION to the S1 row above (same day, same audit)

The table row `| S1 | RED-AT-HEAD | was EVIDENCE | ... |` in this amendment
mis-attributes causation. I re-ran the same test at the 31c867d baseline
worktree:

    cd /Users/tmc/tmp/swiftgo-integ-base31
    GOWORK=off go test -count=1 -timeout 90m -run TestS1PlannedSymbolsAreGenerated ./swiftui/
    --- FAIL: TestS1PlannedSymbolsAreGenerated (0.00s)
        call_darwin_arm64_test.go:117: $s7SwiftUI9RectangleVACycfC is hand-written outside s1_callplans.gen.go
        ... (Circle, EmptyView, Divider identical)

S1 was ALREADY RED at 31c867d, byte-identical failure. So the correct reading is
S1 = RED-AT-HEAD, **pre-existing**, and the old `| S1 | EVIDENCE |` row at :305
was STALE when written, not regressed by this run. Only B0, B3, F0 and the
swiftgen census/denominator rows regressed inside 31c867d..b466e09; that is
3 regressed rows, not 4. The tally above stands (the status cell is right; the
"Change" cell for S1 should read "row was stale, not regressed").

Caveat on the baseline comparison: the base31 worktree also fails several other
swiftui tests with `swift build: chdir /Users/tmc/tmp/swiftui/internal/swift:
no such file or directory` — that is the missing SWIFTUI_SIBLING_REPO on this
host, an environment artifact of the worktree, not a code difference. Only the
S1 symbol-contract failure is environment-independent and therefore the only one
I compare across the two commits.
## Amendment 9 (2026-08-25, S6 regrade — "full" withdrawn at the roadmap; derived at HEAD `31c867d`)

Restated row, superseding **:310** (`| S6 | UNREACHABLE-PENDING | absolute
gate vs unresolved denominator question |`) and the S6 mention in the SwiftUI
scenario row at **:56**:

| Milestone | Status | Evidence |
|---|---|---|
| S6 | SUPERSEDED-BY-AMENDMENT-9 | WITHDRAWN-AND-RESTATED. The roadmap's absolute S6 (`generic-interop-roadmap-2026-08-14.md:202`) is retired by that document's own :146 escape clause, exercised for the first time in its 2026-08-25 amendment. Regrade: **S6 (absolute, 452-row M0 root) → WITHDRAWN**; **S6-R (product-surface parity) → PARTIAL, REACHABLE**. Denominators live, not frozen: 48 operations (`swiftui/supported.gen.go`, `internal/swiftuiprobe/testdata/v2/operations.json`), 57 calls + 25 lookups (`internal/swiftuiprobe/testdata/s1/callplans.json`), plus the direct-resolution ledger (`internal/swiftuiprobe/testdata/v2/direct_resolution.json`, ledger_version 2 @ `a722440`). A fixed number requires an S6-R freeze commit that does not yet exist |

`UNREACHABLE-PENDING` was a correct grade against the old gate and is
preserved above; it is not being edited to match the new one.

**Why this is a regrade and not a narrowing.** No M0 root row is removed. The
census stays at 452 (direct-now 15, generic 390, go-appkit 46,
unresolved-experiment 1 — re-derived from
`internal/census/testdata/swiftui-census-manifest.json` at this HEAD). The
per-row exclusion enumeration demanded by :146 ("No row is silently removed")
**cannot be produced**: the manifest's decls carry only
`disposition, file, group, kind, milestone, name` — no refusal mechanism; and
the scope decision's measurements are over the 5,495-declaration SwiftUI
*framework interface*, a population never joined to the 452-row *sibling API*
census. Reported as a finding in the roadmap banner, section 3.

**Interaction with `s6-redenomination-2026-08-25.md`.** That record's Decision
1 (exclude the 390 generic rows) had its premise withdrawn in its own second
banner and remains SUSPENDED; this amendment does **not** revive it and does
not depend on it. The two are compatible: redenomination would have moved rows
*out* of the denominator; this amendment withdraws the *claim* while leaving
every row in. Its enumeration join stays an open work item and is a
precondition for any future row removal.

**Consequences for downstream rows.** R1 (:314 `NO EVIDENCE`) no longer
carries an unsatisfiable precondition: its "M0 root parity is 100%" clause
(roadmap :206) is replaced by "S6-R green + withdrawal banner in force". R1
stays NO EVIDENCE on its own merits. Cut C is superseded, not achieved.

**REVERSIBLE.** Falsifier inherited from
`swiftui-framework-binding-scope-2026-08-22.md`: a verified multi-module
declaration closure with receiver-forming member/initializer availability and
multi-image symbol routing. If it appears, re-run all five measurements
(`136edca`, `1b9e062`, `08166fe`, `3983015` zero-yield; `fffcc26` UNMEASURED —
never cite it as a zero) against the then-current interface rather than
assuming the 2026-08-22 populations still hold.
## Correction banner — 2026-08-25, F0/F1 rows re-graded from measurement

[CORRECTED] This banner supersedes **line 311** (`| F0 | NO EVIDENCE |
Apple-scenario selection never started |`) and **line 312** (`| F1 | NO
EVIDENCE | depends on F0 |`). The original rows are preserved above.

**F0 — EVIDENCE, not NO EVIDENCE.** Apple-scenario selection did start, is
committed, and runs green on a host carrying SDK build `26A5406c`:
`TestF0SelectionGate`, `TestF0SelectionMutationTeeth` (8 subtests covering all
four named mutation classes: input declaration, SDK interface hash, model
hash, expected identity), and `TestF0SDKPinMutationTeeth` all PASS via
`GOWORK=off go test -count=1 -timeout 90m -run 'F0' ./swiftgen/`. Artifacts:
`swiftgen/testdata/f0/f0-selection.json`,
`swiftgen/selection_gate_test.go`, `docs/specs/f0-apple-selection-2026-08-14.md`.
The ledger row was written without running them.

**F1 — PARTIAL, not NO EVIDENCE.** The F1 measurement the roadmap asks for
(accepted count for the selected scenario is no longer zero) has now been
taken and frozen: CK-F0-1 is **3/18** indexed closure declarations accepted
under the closure-derived binding configuration (0/18 under the published
census configuration), CoreML ML-F0-1 is **0/2**. Gate:
`swiftgen/coreaiclosure_admission_darwin_test.go`; record:
`swiftgen/testdata/f1/f1-closure-admission.json`; a decoy plant and a planted
violation both fire in the same run.

F1 is PARTIAL and not EVIDENCE: there is still **no running consumer** for
either scenario, no CoreML admitted entry point, and the milestone's four
mutation teeth (module rename, corrupted value witness, removed symbol,
swapped selected type) are **not run** — they bite on a running consumer and
there is none. See `docs/specs/f1-closure-admission-2026-08-25.md` section 4
for the exact remainder.

The tally line above is not recomputed here; it counts the superseded rows.
---

## Amendment, 2026-08-25 — A2 supersedes line 301

**Line 301** of this file reads `| A2 | NO EVIDENCE | no a2-* record exists |`.
That is superseded. The record now exists:
`docs/specs/a2-actors-and-main-actor-2026-08-25.md`, landed as commits
`bb01bd2` and `c8b38c2` on branch `finish/a2`.

Proposed grade: **PARTIAL**, and the part that is missing is named rather than
rounded away.

Met, run on DEV and gated in `swiftmainloop` and `swiftgen`:

* an actor-isolated call, through the actor's dispatch thunk with the receiver
  in x20 — concurrent calls never overlap (32 of them) and a suspending call
  admits reentry, both with the counter's ability to fire established by
  running the same body with the isolation removed (31 overlaps of 32);
* a `@MainActor` call whose body reports, from Swift, that it ran AND resumed
  on the main thread, driven from a caller pinned to a worker thread;
* cancellation before enqueue seen through both isolations, on both polarities,
  and a shutdown that leaves no registry entry, no double completion and no
  orphan completion;
* generation of one call isolated to a custom global actor and one isolated to
  the main actor, each compared against Swift's own awaited answer in six
  differential rows, with the rows shown to go red under a planted violation;
* all four teeth the roadmap names, each run rather than argued, each with a
  control that must pass first.

Not met, and the reason:

* **the SwiftUI pump is not wired to the main queue.** `swiftui`'s `TestMain`
  runs a Go channel loop on the main thread; that loop does not drain
  libdispatch's main queue, so it cannot service the main-actor executor.
  `swiftmainloop` is what does, and nothing joins them. The roadmap row's
  "integrate main-thread execution with the existing SwiftUI pump" is therefore
  open. No gate in this slice claims otherwise; see §9 of the A2 record.
* an actor's INSTANCE method is run but not generated, by named refusal
  (`swiftgen/async.go:296`). The generated actor-isolated call is isolated by a
  custom `@globalActor` instead.

---

## Amendment, 2026-08-25 — the A2 amendment's `swiftgen/async.go:296` is superseded

The A2 amendment above ends with a bullet citing `swiftgen/async.go:296` for an
actor's instance method being "run but not generated, by named refusal". The
grade PARTIAL and both unmet parts stand. The citation does not.

Re-derived with `grep -n` at `ebbe131`: commit `73ac52a` removed the
`ScopeActor` branch from `asyncCommonRefusal` as unreachable, and line 296 is
now inside the comment recording that removal. The refusal that actually fires
is the top-level-function refusal at **`swiftgen/async.go:227`**, which names
the same `Tj`/`TjTu` pair — which is why the gate that appeared to cover the
removed branch passed without reaching it: it matched the substring "dispatch
thunk", present in both.

Two further defects in the A2 record — a ledger recipe that exits 1 writing
nothing, and a package-doc liveness claim the code did not hold — are recorded
and fixed in the amendment at the end of
`docs/specs/a2-actors-and-main-actor-2026-08-25.md`, branch `fin/a2-residue`.
Neither changes this grade.
## DATED CORRECTION BANNER — 2026-08-25 (speclint), branch fin/speclint

Corrects the "### speclint" subsection above, whose surviving claims are at
lines 501-512 (re-derived with `grep -n '1787\|1327+464'`). Nothing above is
edited or removed; this banner supersedes the two claims named here.

**CORRECT and now fixed.** "cmd/speclint DOES NOT EXIST in the repo at HEAD
... not committed anywhere." True at the time. Refined: four speclint commits
(`a83e3f2`, `764b5c5`, `0a09a83`, `11ee736`) do exist in the object store, and
every one is unreachable from any ref — reflog-only, one `git gc` from loss.
`11ee736`'s `cmd/speclint-original/` is byte-identical to the untracked copy.
It is now committed at `cmd/speclint` on branch `fin/speclint`.

**SUPERSEDED, line 510-512:** "the linter's own arithmetic double-counts some
citations." It does not. `l.total` increments exactly once per citation. The
defect was in the summary line, which presented `resolved` and `problems` as a
partition when they overlap: a citation whose path resolves but whose cited
line is past the end of its file is counted in BOTH. So the overage is exactly
the line-range count, which is 4.

The figure is correct; only the arithmetic laid over it was wrong. Restated so
it partitions:

    1787 citations = 1327 resolved + 460 unresolved; 464 problems
    (464 = 460 unresolved + 4 line-range charged to citations that resolved)

**1327 + 464 = 1791 is not a sum anyone should take. Use 1327 + 460 = 1787.**

**CONFIRMED, line 508-510:** "Exactly reproduces the prior measurement." Re-run
today with the landed binary, using the command exactly as written at line 507:

    $ GOWORK=off go run ./cmd/speclint -root /Volumes/tmc/go/src/github.com/tmc/swiftgo
    # 1846 citations = 1386 resolved + 460 unresolved; 464 problems on 464 citations

**464 reproduces exactly**, with its class decomposition matching 0a09a83
independently: bare-name 348, external 73, missing-file 39, line-range 4.
Total moved 1787 -> 1846 (+59) and resolved 1327 -> 1386 (+59) by the same
amount; unresolved and problems are unchanged. Fifty-nine citations were added
to docs/specs since, and all fifty-nine resolve.

**CAVEAT on quoting any speclint number.** speclint measures the working tree,
not the commit. At a pristine `ebbe131` checkout, adding one untracked file
that a record cites moved six citations between classes with no commit and no
edit to any record (305 problems -> 299). Always quote the figure with the
`-root` it was taken against.

**WHAT THE "resolved" COLUMN DOES NOT CERTIFY.** A citation whose line numbers
drifted but still land inside the file resolves and counts clean. The
top-of-spec dated-banner practice shifts every citation below it downward.
Only citations pushed past the END of a file are visible, and there are 4.
Those 4 are a lower bound on line drift, not a measurement of it. Bounding it
requires the `-strict` quote-proximity pass, not yet run.

Full record: `docs/specs/speclint-landing-2026-08-25.md`.
## AMENDMENT — 2026-08-25 R1 candidate audit re-derived at `ebbe131`

SUPERSEDES, re-derived with `grep -n` against this file at the time of writing:

* **:447-478** — `### Table as it now stands (27 rows, at b466e09)` and its 27 rows
  (`| B0 | RED-AT-HEAD |` at :451 through `| R1 | NO EVIDENCE |` at :477);
* **:479-482** — the `Tally at b466e09:` paragraph;
* **:484-495** — `### R1 gate (roadmap :206) — clause by clause`, its six-clause
  table (:486-493) and the sentence `R1 remains NO EVIDENCE. Five of six clauses
  fail.` (:495);
* **:514-520** — `### Honest bottom line` and its paragraph.

Those blocks describe the tree at `b466e09`, which was RED (22 `--- FAIL`).
Nothing below is carried forward from them; every row was re-derived. The
b466e09 text is preserved unedited above.

Not superseded and still in force: Amendment 9 (:547, S6 withdrawal), the F0/F1
correction banner (:591), and the A2 amendment (:626) — their *reasoning*
stands; their grades are re-derived below and any change is stated.

### Environment — disclosed, because two rows depend on it

Worktree `/Users/tmc/tmp/swiftgo-fin-audit`, branch `fin/audit`, from `ebbe131`,
`git status --short` empty before and after. Host: go1.27.0 darwin/arm64.

This host **does not** have the `swiftui` sibling checkout at the path a
worktree derives (`filepath.Dir(moduleRoot)/swiftui`, `internal/census/sibling.go:26`).
I provided it: `ln -s /Volumes/tmc/go/src/github.com/tmc/swiftui /Users/tmc/tmp/swiftui`.
**Every green below that touches `swiftui` or `internal/census` holds only because
I did that.** Run bare, the same tree reports 2 `--- FAIL` (`TestS1ModifierSymbolsGate`,
`TestS1GenericOrderGate`, both `swift build: chdir /Users/tmc/tmp/swiftui/internal/swift:
no such file or directory`) and 2 `--- SKIP` (`TestM0CensusGate`,
`TestM0CensusMutationTeeth`). That is an environment artifact of the worktree,
**not** a code regression — the same commit is green in the primary checkout,
where the sibling is a real sibling.

Also host-dependent and **not** run here: everything gated on
`/System/Library/SubFrameworks/CoreAIDelegates.framework`, which is absent. Five
tests SKIP with the message `SKIP, which is not a pass` — the F1/F0 CoreAI arm
has no result on this host, in either direction.

### Measured

    GOWORK=off go test -count=1 -timeout 90m -v ./...

35 packages: 30 `ok`, 4 `[no test files]`, 1 FAIL (`swiftui`, the two sibling-path
failures above). **2072 `=== RUN` lines**, 763 top-level `--- PASS`, 2 `--- FAIL`,
16 `--- SKIP`. The count is nonzero; this run did not pass by finding nothing.
Re-running `./swiftui/` with `SWIFTUI_SIBLING_REPO` set: `ok ... 7.180s`, 41
`=== RUN`, 0 FAIL. `internal/census` with the sibling present: `TestM0CensusGate`
PASS and `TestM0CensusMutationTeeth` PASS with all four named teeth
(remove exported declaration / duplicate an alias / hide a tagged file / delete an
example reference).

Logs: `~/tmp/fin-audit-full-v.log`, `fin-audit-swiftui-sibling.log`,
`fin-audit-mutation.log`, `fin-audit-mut-base31.log`, `fin-audit-execgate.log`,
`fin-audit-execgate2.log`, `fin-audit-execmanifest{,2}.json`.

### Finding 1 — the tagged mutation suite is RED, and `./...` cannot see it

47 test files carry `//go:build ... swiftgenmutation`; `go test ./...` does not
build them. Run separately:

    GOWORK=off go test -count=1 -tags swiftgenmutation -timeout 90m -v ./swiftgen/
    797 === RUN · 258 --- PASS · 4 --- FAIL · 3 --- SKIP · FAIL 1804.813s

The four:

| Test | Failing subtest(s) | Shape |
|---|---|---|
| `TestK1CryptoKitMutationTeeth` | the resolution failure dropped… | mutation string no longer matches `internal/cryptokit/cryptokit.gen.go`; harness reports `this mutation never applied and proves nothing` — a STALE tooth after regeneration |
| `TestK2CryptoKitChainMutationTeeth` | digest read one byte short; buffer's second word as length; buffer's end pointer one byte short | mutations applied and `TestK2SHA256FromGoAgreesWithNISTAndWithSwift` **still passed** — `so it has no teeth`. All eight NIST vectors matched under a mutated digest read |
| `TestD2bObjCSelectorDerivationTeeth` | the objc selector route not taken before the receiver route | `TestGenerateFixture` still passed against the mutated tree — no teeth |
| `TestV1URLMutationTeeth` | the aggregate argument destroyed twice | tooth's harness cannot find its own generated file (`open testdata/v1urlgen…/foundation.go: no such file or directory`) — broken instrument, proves nothing |

**Attribution, measured not inferred.** The same four run at the `31c867d`
baseline worktree (`/Users/tmc/tmp/swiftgo-integ-base31`) fail identically —
`V1` is in fact *worse* there (4 failing subtests vs 1). These are
**PRE-EXISTING**, not caused by anything merged into `ebbe131`. The credit is
the harness's: three of the four are the suite honestly announcing its own
vacuity rather than going green.

Consequence: the 5.4 `CryptoKit | EVIDENCE` row (:59) and the D2 milestone row
both rest partly on teeth that do not bite. D2 is regraded below. The 5.4
CryptoKit row should be regraded by its owner; I did not re-derive its full
`71 accepted / 451 refused` manifest and do not grade it here.

### Finding 2 — the S1/S2 execution gate is cold-start-fragile

`TestGeneratedSupportedExecution` (`swiftui/generate_test.go:120`) is opt-in
behind `SWIFTUI_EXECUTION_MANIFEST=1`. First run on this host: **FAIL**, 9 of 48
operations recording no pass. Cause, isolated by re-running the named oracles
directly: `TestBoldOracle` died on `panic: test timed out after 15s` — the child
oracle's fixed budget, exceeded by a **cold `swift build`**. Warm re-run of the
whole gate: `ok 97.857s`, manifest `fin-audit-execmanifest2.json` = 48 operations,
**0 failing**, every oracle and every mutation passing.

So the operation evidence is real, and the gate's 15s child budget makes it
report RED on a cold host. Not a code defect; a gate that cannot be trusted on
a fresh candidate machine — which is precisely what R1 clause 6 is about.

### Finding 3 — the S1 sweep exclusion at `ebbe131`, re-derived

`ebbe131` excludes `symbol_contract_pins.go` from `TestS1PlannedSymbolsAreGenerated`,
turning a pre-existing red green. That is a population reduction, so I did not
take the commit message's word for it. Planting `$s7SwiftUI6CircleVACycfC` into
`swiftui/binding_darwin_arm64.go` and running the gate:

    --- FAIL: TestS1PlannedSymbolsAreGenerated
        call_darwin_arm64_test.go:125: $s7SwiftUI6CircleVACycfC is hand-written outside s1_callplans.gen.go

The tooth still bites on every other non-generated file. Exclusion is by exact
filename, not pattern. File restored from a saved copy; tree clean.

### What is on the mainline now

`git merge-base --is-ancestor <branch> ebbe131`: `finish/path-a`, `finish/rescope`,
`finish/a2`, `finish/f0f1`, `finish/f2`, `finish/g` are all **ANCESTORS**. Only
`finish/path-b` (`9bb5d70`) is **NOT**. Six of the seven slices the b466e09 audit
found stranded have landed; their grade changes are therefore admissible now,
and are applied below **only where I ran the gate myself**.

`git log --numstat 31c867d..ebbe131` — 20 commits, 53 files, **no binary rows**.

### Table — 27 rows, re-derived at `ebbe131`

Every EVIDENCE row names a gate I ran in this audit. No grade is carried.

| Milestone | Status at `ebbe131` | Executable gate, run by me |
|---|---|---|
| B0 | EVIDENCE | `TestB0LedgerGate` + `TestB0LedgerMutationTeeth` PASS in both the untagged and tagged runs |
| B1 | EVIDENCE | `TestB1PlansValidate`, `TestB1PlanSerializationDeterministic`, `TestB1PlanMutationTeeth` PASS |
| B2 | EVIDENCE | `TestB2AggregateMutationTeeth`, `TestB2vVectorPlan`, `TestB2vVectorMutationTeeth` PASS |
| B3 | PARTIAL | b3a–b3f plans/refusals/teeth all PASS, plus `TestB3FrameworkSoleCounterfactual(Moves)` and `TestB3OverReleaseMutationTeeth`. PARTIAL is a SCOPE limit (framework-sole yield declined), not an evidence gap |
| B4 | EVIDENCE | `TestB4InOutAndThrowsMutationTeeth`, `TestB4bResilientInOutTeeth`, `TestB4cNonTrivialInOutTeeth` PASS; typed-throws still refused-by-verdict |
| C1 | EVIDENCE | `TestC1aClosureMutationTeeth`, `TestC1PanicEscapeMutationTeeth` PASS |
| C2 | EVIDENCE | `TestC2cCallbackMutationTeeth`, `TestC2cGenerationMutationTeeth` + 10 untagged `TestC2c*` PASS |
| D1 | EVIDENCE | `TestD1DispatchMutationTeeth` PASS (82s) + 10 untagged D1 tests |
| **D2** | **PARTIAL — REGRADED DOWN from EVIDENCE** | `TestD2aObjCSelectorMutationTeeth`, `TestD2b2Block*Teeth`, `TestD2ForeignThreadMutationTeeth` PASS, but **`TestD2bObjCSelectorDerivationTeeth` FAILS**: the selector-route-order mutation leaves `TestGenerateFixture` green, so that tooth is vacuous. Pre-existing at 31c867d |
| T1 | EVIDENCE | `TestT1aGenericMutationTeeth`, `TestT1bGenerationMutationTeeth`, `TestT1bMetadataOrderSwapGate`, `TestT1cMetadataAndWitnessTeeth`, `TestT1cAbsenceGateTeeth` PASS |
| T2 | EVIDENCE | `TestT2aExistentialMutationTeeth`, `TestT2aResidencyMutationTeeth`, `TestT2bOpaqueMutationTeeth`, `TestT2bGeneratedOpaqueMutationTeeth` PASS |
| T3 | EVIDENCE | `TestT3KeyPathMutationTeeth`, `TestT3SubscriptMutationTeeth`, `TestT3InterfaceMutationTeeth`, `TestT36StaticEmissionTeeth` PASS |
| A1 | EVIDENCE | `TestA1AsyncMutationTeeth` + `TestA1AsyncAdmission*` PASS; 18 untagged A1 tests PASS |
| A2 | PARTIAL | 16 untagged `TestA2*` PASS (`swiftmainloop` + `swiftgen`) plus `TestA2IsolationAdmission` / `TestA2GlobalActorIsolationNamesTheActor` in the tagged run. Named remainder unchanged and still true at HEAD: the SwiftUI pump is not wired to the main queue, and an actor INSTANCE method is refused by name (`swiftgen/async.go`) |
| G1 | PARTIAL | `TestG1mMutationTeeth`, `TestG1SDKDeterminismMutationTeeth`, `TestG1mSignatures/InitializerAgainstCompiler`, `TestG1FactModelIsConsolidated` all PASS. PARTIAL stands because "complete interface/symbol model" is a judged criterion; a consolidation gate now exists and is green |
| G2 | PARTIAL | `TestG2hHandleMutationTeeth`, `TestG2mManifestMutationTeeth`, `TestG2SymbolScopeMutationTeeth`, `TestG2VersionMutationTeeth`, `TestG2RuntimeCompatibilityGate`+`Mutation`, `TestG2ContractIsConsolidated` PASS. PARTIAL because the runtime matrix is still BLOCKED on a second arm64 host (Amendment 8's self-announcing gate, not a K=2 result) |
| M0 | EVIDENCE (inventory, not parity) | `TestM0CensusGate` + `TestM0CensusMutationTeeth` (4/4 named teeth) PASS. **Environment-dependent**: requires the sibling checkout |
| S1 | EVIDENCE | all 8 untagged `TestS1*` PASS with the sibling present — including `TestS1PlannedSymbolsAreGenerated`, RED at both b466e09 and 31c867d and **fixed at `ebbe131`** — plus tagged `TestS1GeneratedCallPlanTeeth` PASS, plus the exclusion tooth I re-derived (Finding 3) |
| S2 | PARTIAL-CONSTRUCTED | No milestone-named gate exists. Positive evidence: the 48-operation execution manifest (warm) passes every oracle AND every mutation, covering stacks/group/ForEach composition. The row's replacement and conditionals remain unaddressed |
| S3 | BLOCKED | **No executable gate named S3 exists** (`grep -E '^TestS3' over 1197 test names → 0`). Grade carried from the prior ledger as an unverified claim, reported as such |
| S4 | SUSPENDED, PREMISE UNVERIFIED | **No executable gate.** Not gradable from evidence |
| S5 | PARTIAL | `swiftui/lifecycle_darwin_arm64_test.go` oracle+mutation PASS. No S5-named gate; breadth (multi-window, commands, accessibility actions) unmet; the physical-UI result is still a recorded NEGATIVE |
| S6 | WITHDRAWN (absolute) / **S6-R PARTIAL, REACHABLE** | The roadmap withdrawal banner **is now on the mainline** (`finish/rescope` is an ancestor) — the b466e09 row's "not merged" caveat is discharged. Denominators re-derived at `ebbe131` and UNCHANGED from 31c867d: 48 operations, 57 calls, 25 lookups, census frozenCommit `9360e26…`. **No S6-R freeze commit exists**, so this is a ratio against live manifests, never "N of a fixed M" |
| F0 | EVIDENCE | `TestF0SelectionGate`, `TestF0SelectionMutationTeeth`, `TestF0SDKPinMutationTeeth` PASS in BOTH my runs. Caveat: the CoreAI arm (`TestF0CoreAIFirstCall`, `TestF0ResultStorageFormIsRecorded`) SKIPPED — framework absent on this host |
| F1 | PARTIAL | `TestF1ClosureAdmission` + `TestF1ClosureAdmissionPlantedPositives` PASS (decoy and planted violation both fire). Still PARTIAL for the reason its own record names: no running consumer, and the four milestone teeth are not run. Additionally the CoreML/CoreAI arm SKIPPED on this host — **no result in either direction** |
| F2 | PARTIAL | `TestF2SDKWideAccounting` (21.8s), `TestF2Teeth`, `TestF2AsyncMutationTeeth` all PASS at HEAD, and `finish/f2` is now an ancestor. I did **not** re-derive the 456/884 walk-root denominator or the self-defined fifth tooth flagged by Amendment 3, so "accounting is complete" is not evidenced by me |
| R1 | NO EVIDENCE | see below |

**Tally: 14 EVIDENCE · 10 PARTIAL · 1 BLOCKED · 1 SUSPENDED · 1 NO EVIDENCE = 27.**
(PARTIAL = B3, D2, A2, G1, G2, S2, S5, S6-R, F1, F2.)

Against the b466e09 table (11 EVIDENCE, 3 RED-AT-HEAD, 1 GATE-EXISTS-RED) this is
a **real recovery**: the three red rows (B0, B3, F0) are green, the stale S1 row's
underlying red is fixed, and six stranded slices landed. Against the 31c867d table
(15 EVIDENCE) it is one EVIDENCE row lower, and the missing one is **D2, regraded
down by this audit on a vacuous tooth that was already vacuous at 31c867d** — i.e.
the earlier 15 was an over-count, not a loss.

### R1 gate (roadmap :206) — clause by clause, re-derived

| Clause | Holds? | Basis, from my runs |
|---|---|---|
| Section 5 is green | **NO** | `./...` is green (2072 RUN, 0 FAIL with the sibling present) — but the tagged mutation suite is RED (4 tests / 6 subtests, three of them self-declared vacuous), and the 5.2 runtime matrix is BLOCKED, not passed. `cmd/gateledger` derives 3 PASS and 4 NOT-DERIVABLE over the section-5 rows — 0 disagreements, but also no coverage of most rows |
| M0 root parity is 100% | **N/A — WITHDRAWN, and the replacement is NOT met** | The :146 escape clause was exercised and that banner is now on the mainline, so the clause is properly retired. Amendment 9's replacement — "S6-R green + withdrawal banner in force" — has the banner in force and S6-R at PARTIAL, not green |
| F1 is green | **NO** | PARTIAL: four milestone teeth not run (no running consumer); CoreML/CoreAI arm cannot execute on this host |
| F2 accounting is complete | **NO (not evidenced by me)** | The gate is green at HEAD. "Complete" needs the walk-root denominator re-derived; I did not, and Amendment 3's self-defined-fifth-tooth finding is unretracted |
| No binary is staged | **YES** | `git log --numstat 31c867d..ebbe131` — 53 files, zero binary (`-`/`-`) rows |
| All evidence paths and inputs are reproducible | **NO** | `cmd/speclint` **still does not exist at `ebbe131`** (`find . -iname '*speclint*'` in a clean worktree returns nothing) — the producer of the published 1787/1327/464 citation figure is committed nowhere. Plus three reproducibility defects this audit measured: the sibling-repo dependency (Finding: Environment), the CoreAI host dependency, and the cold-start-fragile execution gate (Finding 2) |

**One of six clauses holds. R1 is NO EVIDENCE.**

### Honest bottom line

swiftgo is **not finished**, and I am not rounding that up.

The tree at `ebbe131` is genuinely better than at `b466e09`: the mainline is
green under `go test ./...`, the parser-denominator regression is gone, six
stranded slices landed, and 14 of 27 milestones carry a gate I ran green myself
including its mutation teeth. That is real, and it is most of the roadmap's
generic core (B*, C*, D1, T*, A1, M0, S1, F0).

What is not finished, stated without softening:

1. **The tagged mutation suite is red and has been red since at least 31c867d.**
   Three teeth are vacuous or stale — a mutated SHA-256 digest read still matches
   all eight NIST vectors. `go test ./...` cannot see any of it. Any statement of
   the form "the tree is green" that does not name the `-tags swiftgenmutation`
   run is incomplete.
2. **D2 was over-graded** and is regraded down here.
3. **S3 and S4 have no executable gate at all**; their grades are inherited prose,
   and I report them as such rather than carrying them as findings.
4. **F1's CoreML half has never run on any host in this audit chain** — SKIP is
   not a pass, and the suite says so in those words.
5. **R1's reproducibility clause fails on a missing committed linter and on three
   separate environment dependencies**, one of which I had to satisfy by hand
   (a symlink) before this tree would go green at all.

`finish/path-b` (`9bb5d70`) is still unmerged.

Audited from `fin/audit` @ `ebbe131`, worktree `/Users/tmc/tmp/swiftgo-fin-audit`.

---

## AMENDMENT — 2026-08-25 delta re-run at `8122c96` (scoped; the `ebbe131` audit above stands otherwise)

This is a DELTA, not a re-derivation. Six branches landed after `ebbe131`
(`3aeaf29` f1-teeth, `aeb548d` g2-join, `3cc2e10`+`f09ad1e`+`9d24c5d`+`4e28570`
a2-residue, `cf7165d` swiftui-env, `8122c96` speclint). Only what those merges
could move was re-checked. Every other row of the table at **:864-897** and the
tally at **:898** carry forward unchanged and are NOT re-derived here.

SUPERSEDES, re-derived with `grep -n` against this file at the time of writing:

* **:760** — the heading `### Environment — disclosed, because two rows depend
  on it` and the paragraph beginning `This host **does not** have the swiftui
  sibling checkout`, insofar as it describes the absent oracle as producing
  `--- FAIL`. As of `cf7165d` it produces a SKIP. The disclosure itself stands.
* **:917** — the R1 clause row `| All evidence paths and inputs are reproducible
  | **NO** | cmd/speclint **still does not exist at ebbe131** … |`. The first of
  its four grounds is DISCHARGED. Re-scored below; the verdict does not change.

### Guard

    GOWORK=off go test -count=1 -timeout 90m -v ./...   (at 8122c96)

**2101 `=== RUN`**, 782 PASS, **0 FAIL**, 14 SKIP, exit 0.

That run is CONFOUNDED and I will not report it as the result. The worktree sat
at `/Users/tmc/tmp/swiftgo-fin-delta`, whose derived sibling path is
`/Users/tmc/tmp/swiftui` — the symlink **I** created during the `ebbe131` audit
and disclosed at :770. So I re-ran in a parent that symlink cannot reach,
`/Users/tmc/tmp/fin-delta-isolated/swiftgo`:

**2097 `=== RUN`**, 776 PASS, **0 FAIL**, **20 SKIP**, exit 0.

Both counts are nonzero. The isolated run is the honest one.

### (e) Corrected triple at `8122c96`: 14 EVIDENCE · 10 PARTIAL · 3 not-done — UNCHANGED

Nothing in the six merges moves a milestone grade. Each of (a)-(c) was RUN, not
assumed, and each PARTIAL holds for a reason measured below.

### (a) F1 — PARTIAL HOLDS

The teeth are real. `TestF1ConsumerMutationTeeth` PASSES with a green null
control (`null control: green, 3 accepted and running`) and all four of the
roadmap's named mutations RED-proven, each quoting the failure it observed:

| Roadmap tooth | Observed |
|---|---|
| rename the fixture-isomorphic module | `the planner mangled [$s10FixtureKit…], the running chain calls [$s9CryptoKit…]` |
| corrupt one value witness | `the value witness table reports size 31 and CryptoKit reports byteCount 32` |
| remove one symbol | accepted set missing `SHA256.finalize` vs frozen |
| swap one selected type | accepted `SHA384.*` vs frozen `SHA256.*` |

`TestF1CryptoKitRunningConsumer` and `TestF1ConsumerPlantedPositives` (decoy +
planted violation, both fire) also PASS. **The "no running consumer" ground for
F1's PARTIAL is discharged.**

PARTIAL holds on the other ground, and I measured it rather than assuming it:
the roadmap row (`:204`) requires **both** cgo-disabled consumers. The CoreML/
CoreAI half still SKIPS on this host — `TestF1CoreAIClassStatic`,
`TestF1ClassStaticOwnershipIsObservable`, `TestF1ModelChainReachability`, all
because `/System/Library/SubFrameworks/CoreAIDelegates.framework` is absent.
No result in either direction.

Worth stating because the two touch: F1's new teeth are join assertions
(mangled-symbol vs running-chain, witness size vs `byteCount`) and are therefore
**independent** of the K2 hole in Finding 1 (:816), which is a digest-value
differential. F1's teeth were shown red; K2's were shown not to bite. They do
not stand or fall together.

### (b) G2 — PARTIAL HOLDS, residue changed and shrank

`TestG2ContractIsConsolidated` PASSES and now prints what it measured:
`G2 enumerated 14 requirements`, `14 of 14 requirements carry a mutation claim,
0 exempt`, `planted positive 1: enumerator found planted-decoy-requirement`,
`planted positive 2: checker fired RED on 4 planted violations (4 messages)` —
the fake plant the review found is gone and the replacement actually fires.

Two requirements are measured WITH RESIDUE, printed every run: "generated
differentials for B1–A2" (the mutation proves teeth, not span) and "missing
image/symbol/version returns an error" (only the version third is mutated).
The author's own commit message states G2 stays PARTIAL and that the join is by
record, not by execution.

So the PARTIAL basis at :880 is REPLACED, not removed: the old ground
("completeness not consolidated", a name-only join) is discharged; the new
grounds are the two narrow requirements, the record-not-execution join, and —
unchanged — the runtime matrix still BLOCKED on a second arm64 host.

### (c) A2 — PARTIAL HOLDS; the bound defeat is fixed and it mattered

All 16 `TestA2*` PASS. `3cc2e10` fixes a real defeat: `a2Wait`'s 60s deadline
reported with `t.Fatalf` from a WORKER goroutine, so `runtime.Goexit` killed the
worker before it could send, and the gate hung to `-timeout` instead of failing
— under the mandated `-timeout 90m`, a 90-minute hang before a broken pump goes
red. Measured both ways by its author (no failure at 60s / `--- FAIL` at 60.03s).
This is a gate that could not go red in bounded time, now able to.

It does not move the grade. Both named non-met items are still true at
`8122c96`, checked here: `swiftui` does not import `swiftmainloop` (the pump is
still not joined to the main queue), and the actor INSTANCE-method refusal is
still by name in `swiftgen/async.go`.

### (d) R1 clause "all evidence paths and inputs are reproducible" — re-scored: **still NO**

Ground 1 DISCHARGED. `cmd/speclint` is committed — `git ls-files cmd/speclint/`
returns `decl.go ledger.go main.go main_test.go`. It runs from a clean worktree
and its arithmetic now reconciles, which the `b466e09` audit specifically flagged
as double-counting (:511):

    GOWORK=off go run ./cmd/speclint -root .
    # bare-name 191 · external 74 · line-range 8 · missing-file 67
    # 1988 citations = 1656 resolved + 332 unresolved; 340 problems on 340 citations
    exit status 1

Grounds 2-4 STAND, and the linter adds a fifth:

2. **Sibling oracle** — improved, not closed. `cf7165d` converts the absent
   oracle from a misleading `--- FAIL` into an honest SKIP naming the repo and
   the fix, with `SWIFTUI_ORACLE_REQUIRED=1` as a demand path. I verified both
   directions in the isolated parent: bare → SKIP; with the variable → three
   `--- FAIL` quoting the requirement. **A skip is not coverage.** In the
   isolated run the SKIP count rises 14 → 20; six gates that ran under my
   symlink did not run without it.
   **Gap found: the demand path does not cover `internal/census`.**
   `SWIFTUI_ORACLE_REQUIRED=1 go test -run TestM0 ./internal/census/` still
   prints `--- SKIP: TestM0CensusGate` and `--- SKIP: TestM0CensusMutationTeeth`
   and exits `ok`. A candidate run that sets the demand variable and reads green
   has still not run the M0 census gate or its four teeth.
3. **CoreAI host dependency** — unchanged; 11 skips across three packages.
4. **Cold-start fragility** — unchanged. The child budget is still
   `-test.timeout=15s` at `swiftui/swiftui_darwin_arm64_test.go:302,348,557`.
5. **New:** the now-runnable linter reports **340 problems on 340 citations**,
   including 67 `missing-file` and 8 `line-range`. Having a committed linter that
   says the evidence paths do not resolve is not the same as the paths resolving.

**Still one of six clauses holds ("no binary is staged"). R1 remains NO EVIDENCE.**

### `finish/path-b`: verified by CONTENT, not by ancestry

The branch ref `9bb5d70` is **not** an ancestor of `8122c96` and never will be;
its content landed rebased. Verified rather than taken on report:
`d58d7dd` ("swiftinterface: read printed bodies as text, not as scopes") **is**
an ancestor, and `internal/runtimematrix/runtimematrix.go` is **byte-identical**
between `9bb5d70` and `8122c96` (`git rev-parse <rev>:<path>` blob equality).
`swiftinterface/swiftinterface.go` differs — the fix landed and was evolved
further. The `ebbe131` audit's line "`finish/path-b` is still unmerged" (:947)
is withdrawn as stated: the branch is unmerged, the work is not.

### Finding 1 re-confirmed at `8122c96` — the tagged suite is still red

    GOWORK=off go test -count=1 -tags swiftgenmutation -run 'TestK1…|TestK2…|TestD2b…|TestV1…' ./swiftgen/

All four still FAIL, same subtests, same messages. Three commits: `ebbe131`
(this audit), `31c867d` (baseline), `8122c96` (now) — identical. One new detail:
`TestV1URLMutationTeeth` reports **1** failing subtest at `ebbe131` and **4** at
both `31c867d` and `8122c96`. The top-level FAIL is stable; the subtest count is
not, so that harness is order- or state-dependent on top of being broken.

### Bottom line for the delta

The six merges are real work and three of them fix things that could not have
been caught by reading: a tooth that never called its checker, a deadline that
could not fire, and a missing linter. **None of them moves a milestone grade,
and none of them moves R1.** 14 · 10 · 3, and one of six R1 clauses.

The sentence I stand behind is the one from `ebbe131`, now sharper: this tree
goes green in a clean worktree only because six gates decline to run, and it went
green in mine only because I supplied a sibling checkout by hand.

Delta run from `fin/audit-delta` @ `8122c96`; isolated control at
`/Users/tmc/tmp/fin-delta-isolated/swiftgo`.

---

## DATED ADDENDUM — 2026-08-25 (path-a 7A91760B, finishing run): S2/S3/S4 milestone-named gates now exist

The rows above state S3 is BLOCKED because "No executable gate named S3
exists (`grep -E '^TestS3' over 1197 test names → 0`)" and S2 carries "No
milestone-named gate exists." Both sentences are FALSE at HEAD 92daf2c: the
gates below were authored and landed this finishing run. Per the append-only
rule this addendum does not rewrite those rows; it supersedes their
gate-existence claims. Analyzer grading (recorded below) moves all three OFF
"no gate exists"; NONE becomes EVIDENCE.

### S3 — COVERED-STATIC

Gate: `TestS3StateControlsGate` in swiftui/state_controls_gate_test.go
(path-c 39514EB2, landed 6627d1e). Planted-positive both polarities.
Verdict vocabulary: COVERED-STATIC;RUNTIME-UNMEASURED.
STILL NOT MEASURED — eight named runtime clauses: programmatic set round-trip,
physical user edit, swift-to-go callback delivery, go-to-swift replacement,
selection, focus, close, post-close rejection.

### S4 — GATE EXISTS, PREMISE SUSPENDED, ABSENT-DOMINANT

Gate: `TestS4Gate` in swiftui/navigation_gate_test.go (path-a 7A91760B, cf48ed0).
Population pinned at 56 fataling either direction including zero; planted
decoy and planted violation both fatal-if-not-fired; token-boundary
declaration matching. Verdict vocabulary:
ABSENT-DOMINANT bound=0/56;RUNTIME-UNMEASURED;PREMISE-SUSPENDED.
STILL NOT MEASURED — presentation observation under host, dismissal routed
to the presenting host, environment propagation, navigation mutation via
accessibility readback, animation completion/restoration. Additionally the
S4 premise itself remains unverified per re-scope; a gate existing is not a
premise holding.

### S2 — PAIRED-STATIC with named remainder

Gate: `TestS2CompositionGate` in swiftui/composition_gate_test.go
(path-a, 92daf2c). Population pinned at 48 fataling either direction;
per-operation oracle+mutation pairing checked by token-boundary declaration
match over package test sources; planted decoy (synthetic paired op must
classify PAIRED) and planted violation (oracle-without-mutation fires RED)
both native and fatal-if-not-fired. Verdict vocabulary:
PAIRED-STATIC 48/48;ROW-REPLACEMENT-UNMEASURED;CONDITIONALS-UNMEASURED.
STILL NOT MEASURED — row replacement (rebinding an existing composition slot
to new content) and conditionals (@ViewBuilder if/else branch construction
and switching).

### Environment gap (recorded once here)

The census manifest has NO environment-values denominator group. The
environment clause named by the S3/S4 roadmap text is therefore UNENUMERABLE
by any manifest-driven gate — an absence in the manifest itself, not zero
coverage. Until a group exists, any environment claim in either direction is
unsupported.

### Grading carried forward (analyzer ruling, path-a concurs after
independent verification of each gate's mechanics)

S2: PARTIAL-CONSTRUCTED → CONSTRUCTED-GATE-EXISTS (pairing complete 48/48;
row replacement + conditionals remain UNMEASURED). S3: BLOCKED →
COVERED-STATIC (8 runtime clauses named UNMEASURED). S4: SUSPENDED-PREMISE-
UNVERIFIED remains the premise status AND gains GATE-EXISTS-ABSENT-DOMINANT
(0/56 bound). No row becomes EVIDENCE.

## ADDENDUM (2026-08-25, coordinator 8A8CFC97) — a SECOND hidden tagged suite, and it is RED

Stage 1 of the finishing run closed a specific hole: `go test ./...` read green
while the `swiftgenmutation`-tagged suite was red, because `./...` never builds
tagged files. That fix is real and it is landed.

**The same hole exists a second time, under a different tag, and nobody had
looked.**

    $ grep -rl swiftuioracle --include=*.go .   |   90 files
    $ go test -run TestLifecycleOracle ./swiftui/
      ok  github.com/tmc/swiftgo/swiftui  [no tests to run]
    $ go test -tags swiftuioracle -run TestLifecycleOracle ./swiftui/
      --- FAIL: TestLifecycleOracle (0.17s)
      FAIL  github.com/tmc/swiftgo/swiftui  132.533s

`swiftui/lifecycle_darwin_arm64_test.go:1` is `//go:build darwin && arm64 &&
swiftuioracle`. The ordinary command reports **`no tests to run`** and exits 0 —
which is the project's signature failure mode verbatim: a `-run` pattern that
matches nothing is indistinguishable from a pattern that matches and passes.

### Why this specifically matters

The ledger's S5 row cites this file as S5's positive evidence:
"`swiftui/lifecycle_darwin_arm64_test.go` oracle+mutation PASS". **That claim
does not hold at HEAD.** `TestLifecycleOracle` fails — a child panic,
`makeslice: len out of range`, reported by records F2923D7E at `:101/:38` and
reproduced independently here under the tag.

The file is UNCHANGED this run (`git log 29134ab..HEAD -- <file>` → 0 commits),
so this is inherited, not introduced. It is the **fourth** stale ledger claim
found during this run, after the census demand-path gap, R1 clause 6's
`cmd/speclint` basis, and F1's "no running consumer" reason.

### Consequences, stated rather than resolved

1. **R1 clause 1 ("Section 5 is green") fails for one more reason than
   recorded.** It is not only the `swiftgenmutation` suite and the runtime
   matrix; a 90-file oracle suite is also unbuilt by the default path and is
   currently red.
2. **S5's positive evidence must be re-derived before S5 is graded**, in either
   direction. A row whose cited gate panics is not PARTIAL-for-breadth; its
   basis is unverified.
3. **The Stage 1 remedy is incomplete as a class fix.** It addressed one tag by
   name. A tree that hides tests behind build tags needs a gate over *tags*, not
   over one tag — something that enumerates every build constraint in the module
   and asserts each tagged population is either run somewhere or explicitly
   declared out of scope. Recorded as owed; not built here.

No grade is changed by this addendum. It records a measurement and withdraws the
S5 row's stated basis pending re-derivation.

## ADDENDUM (2026-08-25, coordinator 8A8CFC97) — a commit message that contradicts its own diff

Raised by the adversary lane B7E6CA9B, re-derived here before relaying, because
a claim that the record lies must not itself be taken on report.

`7ef235c` is titled **"swiftinterface: recognize generic initializers in the
declaration scan"** and its body says:

> Add `initDeclAt` to match both "init(" and "init<" and exclude init from the
> attribute-only branch so those headers fall through to the scan.

**The diff does the opposite.** Measured:

    $ git show --stat 7ef235c
      swiftinterface/swiftinterface.go | 44 +++----------------------------
      1 file changed, 4 insertions(+), 40 deletions(-)

    $ git show 7ef235c -- swiftinterface/swiftinterface.go | grep initDeclAt
      (no output — the identifier appears on no changed line)

    $ grep -n initDeclAt swiftinterface/swiftinterface.go
      923:  // are NOT recognized. initDeclAt (which handled both forms) was

`initDeclAt` **does not exist at HEAD**. The kind scan at `:1026` still reads
`strings.Index(line, "init(")` — the literal form the message claims to have
replaced.

### The code comment is the honest record

`swiftinterface.go:922-925` says plainly:

> Generic initializers ("init<F>(...") are NOT recognized. `initDeclAt` (which
> handled both forms) was dropped during a rebase conflict resolution; a
> follow-up slice must restore it.

So the tree contains two contradictory accounts of the same fact: a commit
message asserting the capability exists, and a source comment stating it does
not and naming the rebase that lost it. **The comment is correct.**

### Why this is worth a record of its own

Every other stale claim found this run was a *photograph going out of date* — a
true statement that the tree moved past. This one was never true. A reader
running `git log` on `swiftinterface.go` learns that generic initializer
recognition landed. It did not, and the ledger's own instruction to trust
`git log --oneline` for provenance would propagate it.

The operating rule this yields, stronger than the earlier one: **a commit
message is a claim, not evidence. Verify capability against the diff and the
tree, never against the log.** Where they disagree, the diff wins.

### Status

The restoration remains OWED and is unlanded. `swiftinterface.go:923`'s
"a follow-up slice must restore it" is still accurate and should not be deleted
until the restoration actually lands — it is currently the only true statement
about this in the repository.

Nothing about this changes a milestone grade. It corrects the provenance record.

## ADDENDUM (2026-08-25, coordinator 8A8CFC97) — how much `go test ./...` does not run

Measured, not estimated, at `fb04f46`. The unit is a `=== RUN` line, so these
are tests that actually execute, not files.

    ./swiftui, ordinary command            46 tests
    ./swiftui, -tags swiftuioracle        217 tests   (~171 tag-only)
    ./internal/coreaidelegates,
      -tags ownershipprobe                 29 tests   (24 SKIP, 5 PASS)
    ./swiftobjc, -tags d2b3probe           43 tests
    ./swiftgen, -tags swiftgenmutation    (48 files; the suite codex is repairing)

So in these three packages alone, on the order of **240 tests are invisible to
the ordinary command**, before counting the swiftgen mutation suite. The default
path reports `ok` for every one of those packages.

`internal/tagcensus` (`fb04f46`) now enumerates the four custom tags and requires
each to carry a disposition, so a fifth cannot arrive unnoticed. **It does not
run them.** Enumeration is not execution, and this addendum should not be read as
closing the gap:

- `swiftgenmutation` has a default-path launcher (codex, this run).
- `swiftuioracle` — **85 files, ~171 tag-only tests — has none.** A launcher
  equivalent to the swiftgenmutation one is owed. Until it lands, this
  population's state between audits is unknown by construction, which is exactly
  how `TestLifecycleOracle` sat red through an audit cycle before being found by
  accident and repaired at `8769c54`.
- `ownershipprobe` skips 24 of its 29 on this host — enumerated, declared, and
  still not coverage.
- `d2b3probe` runs clean.

### The clause-1 consequence

R1 clause 1 asks whether "Section 5 is green". Any answer derived from
`go test ./...` is an answer about roughly the tests that command happens to
build. That is not a defect in any one gate; it is a property of the question,
and it is why the census exists. Clause 1 should not be scored from a default-path
run alone — it needs the tagged populations named, and their launchers'
existence stated one way or the other.

## ADDENDUM (2026-08-26, coordinator 8A8CFC97) — D2 returns to EVIDENCE; the vacuous tooth bites

The `ebbe131` audit regraded **D2 down from EVIDENCE to PARTIAL** on one named
defect (:874): `TestD2bObjCSelectorDerivationTeeth` FAILS, because "the
selector-route-order mutation leaves `TestGenerateFixture` green, so that tooth
is vacuous." It was already vacuous at `31c867d`, so the earlier EVIDENCE was an
over-count rather than a loss.

**That defect is closed at `30b38bc`** (codex lane C30B2983, seven swiftgen test
files, 89 insertions).

### What the repair actually was

The mutation is unchanged — `if objcSelectorOwned(d)` →
`if false && objcSelectorOwned(d)`, disabling the Objective-C route so the
non-final class refusal answers again and both `@objc` methods leave the accepted
set. What changed is the check. The gate now compares **element-wise accepted
identities** instead of a **count**. The tooth's own comment states it: it is
"caught by the element-wise accepted-identity comparison, which is the check a
count would have let through."

That is the whole story of the vacuity. The mutation always changed *which*
declarations were accepted; it never changed *how many*. A count comparison
cannot see that, and passed.

### Verified by the coordinator, not taken on report

At the committed tree (`swiftgen/` clean, `git log 29134ab..HEAD -- swiftgen/`
= `30b38bc`):

    TestK1CryptoKitMutationTeeth        PASS 22.37s
    TestK2CryptoKitChainMutationTeeth   PASS 31.65s
    TestD2bObjCSelectorDerivationTeeth  PASS 57.79s   (4 of 4 subtests)
    TestV1URLMutationTeeth              PASS 10.64s
    ok  github.com/tmc/swiftgo/swiftgen  123.007s

A PASS here means something, which was checked rather than assumed:
`mutationteeth_darwin_test.go:139` fails the run if the **null control** — the
unmutated generated package — is red, and `:185` reports a mutated arm that fails
to compile as "a build error rather than a caught mutation". So a green subtest
asserts the unmutated tree passed AND the mutation was genuinely caught.

### Grade

**D2: PARTIAL → EVIDENCE.** The tally moves to **16 EVIDENCE · 8 PARTIAL · 3
not-done**.

### Two things this addendum does NOT claim

1. The full tagged suite is not asserted green here. The four named teeth are.
   The suite's other rows were last measured against a tree that did not build
   (see the evidence-directory addendum); they need their own re-derivation.
2. `TestV1URLMutationTeeth`'s failing-subtest count varied across earlier
   commits (1, then 4, then 3). It passes now, but nothing here establishes that
   the underlying order- or state-dependence was diagnosed rather than
   incidentally avoided. That question is open and should not be closed by this
   green.

## ADDENDUM (2026-08-26, coordinator 8A8CFC97) — the derived column, and the two rows it caught

`cmd/gateledger` now covers **34 rows** (path-c `11cfa46`), against **7** at the
start of this run, of which only 3 derived. Full derivation at `ec0d70f`:

    DERIVED-PASS     16
    NOT-DERIVABLE    16   (each with a recorded reason, never a guess)
    DISAGREE          2

This is the first time the ledger has had a machine-derived column large enough
to argue with. It immediately disagreed with the hand-written one twice, and both
disagreements are real.

### D1 — the signature defect, caught by the guard written for it

    DISAGREE  D1  DERIVED-FAIL
      exit 0 with no --- PASS in output (pass-by-finding-nothing):
      testing: warning: no tests to run

The row runs `goTest("./swiftgen", "TestD1DispatchMutationTeeth|TestD1Dispatch")`.
`swiftgen/dispatch_teeth_darwin_test.go:1` is `//go:build darwin && swiftgenmutation`,
so the UNTAGGED runner builds nothing. Reproduced:

    untagged:  ok  swiftgen  0.475s  [no tests to run]
    tagged:    ok  swiftgen  158.347s

The untagged `TestD1Dispatch*` tests are in `./swiftdispatch`, not `./swiftgen`,
so that half of the pattern matches nothing either.

**Without `ExpectPass` this row would have scored DERIVED-PASS on an empty
population** — a false certification of a row graded EVIDENCE. The guard was
added in the same slice that introduced the mis-wiring, and it caught its own
author. That is the argument for the guard, stated better than any reasoning
could.

### F0 — a pinned denominator that moved and was not re-derived

    DISAGREE  F0  DERIVED-FAIL: exit status 1
    selection_gate_test.go:659:
      F0 selection readback RED: CK-F0-1: module total: got 666, want 565

This is `initDeclAt`'s restoration (`3e7bd55`) **working as intended**: the parser
now recognizes generic initializers it was blind to, and CryptoKit's module total
moves 565 → 666. It is not a defect in the parser. The frozen F0 record still
pins the pre-restore number, and the approval condition for that slice was
"re-derive every pinned denominator that moves". The swiftfixture ledger was
re-derived (728 → 729); this pin was not.

**F0's gate is red on the mainline while F0 is graded EVIDENCE.** Re-derivation
is owed, and a sweep for other unwired pins with it.

### What the two have in common

Both are cases where a lane's *correct* change broke something its own tests did
not cover — and the same shape appeared a third time this run when landing
evidence artifacts broke `go build ./...`. None of the three was carelessness.
All three were invisible until something enumerated the whole board, which is
what did not exist before this run. Coverage is not a nicety here; it is the only
mechanism by which cross-slice breakage becomes visible at all.

### Caveat on the derived column

`DERIVED-PASS 16` is not "16 EVIDENCE". It means 16 wired commands ran, produced
at least one `--- PASS`, and exited 0. The 16 NOT-DERIVABLE rows are first-class
and carry reasons. And the full derivation now exceeds **600 seconds**, which is
its own problem: a certification nobody can afford to run is one that stops being
run.

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: the initDeclAt restore stranded four pins

Appended, not edited. Everything below is a measurement I took myself at the
commit named.

### Finding: F0 is not the only red row. Four untagged tests are red at `b4e2607`.

The `initDeclAt` restore (`3e7bd55`) legitimately added generic-initializer
declarations, and the swiftfixture ledger was regenerated for it (`ec0d70f`).
The **pinned denominators were never re-derived**. Task #7 was marked completed
on the strength of the restore plus the regeneration; the re-derivation half of
its own title did not happen.

All four carry `//go:build darwin && arm64` only — they are **untagged**, they run
in a plain `go test ./swiftgen`, and they are red there:

| Test | got | want |
|---|---|---|
| `TestF0SelectionGate` (CK-F0-1 module total) | 666 | 565 |
| `TestInitializerCensus/CryptoKit` | `[617 59 558]`, population 22 | `[517 59 458]`, population 6 |
| `TestInitializerCensus/Foundation` | `[6645 235 6410]`, population 440 | `[6568 235 6333]`, population 414 |
| `TestInitializerCensus/SwiftUI` | `[6151 343 5808]`, population 1031 | `[5609 343 5266]`, population 565 |
| `TestSwiftUIFirstBlockerCensus` | `[6151 343 5808]` | `[5609 343 5266]` |
| `TestTopLevelCallableKindSoleCounterfactual` | `[6151 343 5808]` | `[5609 343 5266]` |

Run with a RUN-count guard: **9 `=== RUN` lines**, so this is not a
pass-by-finding-nothing artifact in either direction.

### A hypothesis of mine, refuted by measurement

On finding three sibling pins encoding the same stale `565`, I hypothesised they
were **unwired** — green while carrying a number a real denominator change should
have moved. That would have been the more interesting defect.

**REFUTED.** All three run and all three are correctly red. They are stale, not
unwired. I had published the opposite claim in a trajectory artifact before
measuring it; the claim was asserted on plausibility and was false. Recorded here
rather than quietly corrected, per the standing rule that a refuted prediction is
kept beside its refutation.

### Mechanism, established by running the old commit — not by commit order

Commit order alone (`ebbe131` → `3e7bd55` → `ec0d70f` → `b4e2607`) is a story, not
a mechanism, and this ledger has been wrong that way before. So the old commit was
actually run, in a detached worktree with `GOWORK=off`:

```
git worktree add --detach ~/tmp/claude-tmp/wt-ebbe131 ebbe131
GOWORK=off go test -count=1 -timeout 90m -v \
  -run '^(TestF0SelectionGate|TestInitializerCensus|TestSwiftUIFirstBlockerCensus|TestTopLevelCallableKindSoleCounterfactual)$' ./swiftgen
→ exit 0, RUN=7, ok github.com/tmc/swiftgo/swiftgen 9.808s
   --- PASS: TestF0SelectionGate / TestInitializerCensus /
             TestSwiftUIFirstBlockerCensus / TestTopLevelCallableKindSoleCounterfactual
```

The `=== RUN` sets are identical at both commits (4 tests + 3 subtests), so this is
a like-for-like comparison and not a scope change.

**Therefore: green at `ebbe131`, red at `b4e2607`, same test set.** The regression
window is `3e7bd55..b4e2607`. The earlier audit's "2072 RUN, 0 FAIL at `ebbe131`"
was accurate when it was taken — the tree regressed after it, which is exactly the
failure mode a carried grade cannot see.

### A new refusal reason appears, not just a moved count

`TestInitializerCensus/Foundation`'s got-map contains the key
`"extension target is generic": 6`, which the want-map **does not contain at all**.
A count moving is a denominator drift. A *reason appearing* may instead be a
mis-classification introduced by the restore. This must be settled before any pin
is re-derived, because re-deriving first would bake the new reason in as expected.

### Consequence for the table and for R1

- **F0 regrades EVIDENCE → PARTIAL.** Its gate is red at HEAD; a red gate is not
  evidence, whatever the cause. Tally becomes **15 EVIDENCE · 9 PARTIAL · 3 not-done**.
- **R1 clause 1 ("Section 5 is green") is further from green than this ledger
  previously recorded.** The prior entry cited the tagged mutation suite and the
  blocked runtime matrix. It did not know the *untagged default path* was itself red.

### What re-derivation may not do

Each pin must be re-derived from its **documented generator**. Setting `want := got`
would destroy the assertion: a readback baseline has to be something the bug cannot
move. If a pin has no generator, that absence is a finding to report, not a licence
to hand-compute the number.

Dispatched to path-b (`1F1E9BDF`) with the full measurement at
`~/tmp/agent-collab/swiftgo/20260826-7e5478de-stale-pins.md`.

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: the full red set is 17, not 4

Appended, not edited. Supersedes the count in the addendum above, which was taken
from a targeted `-run` regex and was therefore a floor, not a total.

### Measurement

Full untagged run at HEAD:

```
GOWORK=off go test -count=1 -timeout 90m -v ./swiftgen
→ 508 === RUN, 17 --- FAIL, 0 --- SKIP
```

Red set:

```
TestB3FrameworkSoleCounterfactual          TestK5InsecureValueChainsMoveExactlyTwelve...
TestCommittedOutputIsCurrent               TestK6HPKECiphersuiteMovesExactlyFive...
TestF0SelectionGate                        TestK7NestedValueChainCandidatesMoveExactlyTwelve...
TestF0SelectionMutationTeeth               TestStoredLetDecisionSiteCounterfactual
TestF0SDKPinMutationTeeth                  TestSwiftgenMutationSuite (2656s)
TestF1ClosureAdmission                     TestReceiverPropertyTypeSoleCounterfactual
TestGeneratedOpenChecksTheHostBeforeLoading TestGenerateFixtureRefusals
TestInitializerCensus                      TestSwiftUIFirstBlockerCensus
                                           TestTopLevelCallableKindSoleCounterfactual
```

### Cross-lane interference was suspected and RULED OUT

The first full run was taken in the shared tree while two lanes held uncommitted
edits and one was mid-regeneration — and `TestCommittedOutputIsCurrent` failing is
the classic signature of exactly that. This ledger has previously mistaken
interference for a result, so the run was repeated in a **detached worktree at
`c227ca4`** with `GOWORK=off` and `SWIFTUI_SIBLING_REPO` set.

The isolated run reproduced **the identical 12 failures at the identical 268 RUN**
at the same point in the suite. Interference is not the explanation. The 17 are real.

### `F1ClosureAdmission` is red, so F1 regrades too

F1 was graded EVIDENCE on `TestF1ClosureAdmission` + its planted positives. That
test is now red at HEAD. **F1 regrades EVIDENCE → PARTIAL.** With F0, the tally is
**14 EVIDENCE · 10 PARTIAL · 3 not-done** — back to where the `ebbe131` audit stood,
and for a reason that audit could not have seen.

### Question resolved: the new refusal reason is legitimate, not mis-classification

The prior addendum flagged `"extension target is generic"` appearing in
Foundation's got-map with no counterpart in the want-map, and asked whether that was
a category invented by the restore. It is not.

The reason is assigned at `swiftinterface/swiftinterface.go:1565,1578,1704,1718`, by
commits `5c96e58`, `27836c4` and `f10a2a7` — **all three ancestor-verified to predate
`3e7bd55`**. It is a long-standing category that `initDeclAt` newly *populates*:
`init<F>(…)` forms that were previously consumed as attribute-run text now reach the
kind scan, and a generic initializer on a generic-target extension classifies there
correctly.

So there is no parser bug to chase here, and **the cascade is real**. Re-derivation
cannot be avoided by fixing a misclassification, because there is no misclassification.

### A proposed sequencing was measured and refuted

path-b proposed landing `e117754` ("fragments-not-scopes") as the primary mechanism
so that downstream pins would stay stable, with `initDeclAt` re-applied afterward.
Measured rather than debated:

- `3e7bd55` (initDeclAt) is **already an ancestor** of the mainline; `e117754` is not.
  The sequencing is backwards with respect to the tree that exists.
- `finish/path-b`'s `swiftinterface.go` contains **zero** occurrences of `initDeclAt`;
  HEAD's contains four. It is an older parallel line, not a layer to stack.
- Merging `finish/path-b` onto HEAD in a throwaway worktree produced a **single
  comment-only conflict** at `:920-930`, built clean, and yielded pin numbers
  **byte-identical** to HEAD alone.

**`e117754` is a no-op on these counts at HEAD.** The two commits are two fixes for
one phantom-member defect, from opposite ends — which is why they collide, and why
the landed one already subsumes the other. Not claimed to be redundant everywhere;
only that it does not do the job proposed for it.

### Standing instruction to the lane, recorded so it is not quietly dropped

path-b declined to hand-copy 46 shifted first-blocker counts into a test file and
called it a stop. **That refusal is upheld.** `want := got` destroys the assertion.

The remaining question is whether a **documented generator** exists for these
families, as `plans/013-lwcr-property-plumbing.md:218` documents one for the ledger.
If it does not, that absence is itself the deliverable: fourteen gates whose expected
values can only be maintained by hand is a structural defect worth more than any
individual re-derivation, and it will be graded as one.

### Strengthening the isolation result (same session, after the run completed)

The addendum above cited the interim comparison — 12 failures at 268 RUN — because
that was all the isolated run had produced when it was written. It has since
finished. The full comparison is stronger:

```
shared tree     508 === RUN   17 --- FAIL
detached worktree (c227ca4, GOWORK=off, SWIFTUI_SIBLING_REPO set)
                508 === RUN   17 --- FAIL
diff of the two red sets → empty
```

Identical totals and an identical red set. Cross-lane interference is conclusively
excluded, not merely unlikely.

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: R1 clause 4 HOLDS, and why it survived the cascade

Appended, not edited. This is a grade going UP, derived by me at HEAD, and the
first R1 clause to move since clause 2.

### Why this was re-examined at all

Task #7 was marked completed while the re-derivation in its own title had not
happened. A false completion is a class, not an incident, so the other completed
tasks that R1 clauses rest on were re-audited. Clause 4 rests on task #12.

### Clause 4's own stated blockers, discharged

The clause read **NO (not evidenced by me)**, on two named grounds. Both are now
discharged, and by me:

**1. "Complete needs the walk-root denominator re-derived; I did not."**

Re-derived, and verified at HEAD rather than taken from the prereg:

```
sdkwide_accounting_darwin_test.go:317
  F2 discovery (SDK-wide): 884 public interfaces under …/MacOSX.sdk
sdkwide_accounting_darwin_test.go:400
  F2 totals: modules=884 ok=884 failures=0
```

The original walk saw **456 files**; the corrected walk sees **884 interfaces**,
including `usr/lib/swift/Swift.swiftmodule`, which the 456-file walk could not see
at all. `docs/specs/f2-corrected-denominator-prereg-2026-08-25.md:144-190` records
the per-module diff over all 884 (rose 220, fell 112, unchanged 552) as an
independent reproduction through a different code path.

**Caveat, stated because it matters:** that per-module table was measured on
`31c867d` merged with `finish/path-b`, which is **not** the mainline. So the *table*
is not a HEAD measurement. The *denominator* is — 884 is what the gate discovers at
HEAD, printed above.

**2. "Amendment 3's self-defined-fifth-tooth finding is unretracted."**

Retracted on inspection. `TestF2SDKWideAccounting/RealWalkNarrowedMustGoRed`
(`:520-541`) compares the **real committed baseline** against a **real narrower
walk** (the Frameworks subtree) through **`checkBaseline`, the real function the
gate uses** — not a closure written beside its own assertion. The file says so at
`:545-549` and the code matches. It passed with the narrowed walk going red, so the
tooth fired in the same run.

### Gates run by me at HEAD

```
TestF2SDKWideAccounting            PASS  26.20s
TestF2Teeth  (5 subtests)          PASS   0.51s
TestF2AsyncMutationTeeth  (tagged) PASS  50.56s   RUN=5, -tags swiftgenmutation
```

The tagged arm was run under its tag deliberately: in the untagged run it produced
no `=== RUN` line at all, which is the pass-by-finding-nothing shape.

### The finding worth more than the grade

**F2 was the one accounting gate the initDeclAt cascade did not strand, and the
reason is structural.**

At HEAD the SDK-wide declaration total is `298022`; the prereg's post-fix figure was
`284,644`. The number moved — exactly as it moved under the fourteen gates that went
red. F2 stayed green because **it does not pin the total**. It asserts an invariant:

> 884 modules, each index `0..N-1` exactly once, `failures=0`

That property is true whatever N is. A pinned count is a claim about one tree; a
structural invariant is a claim about the program. The cascade could not touch it.

This is the lesson for the fourteen stranded pins, and it should be weighed before
any of them is re-derived: **re-deriving a pin restores it until the next legitimate
change; converting it to an invariant retires the maintenance forever.** Where a
gate's real intent is "every declaration is accounted for exactly once", a
hand-maintained integer is the weaker way to say it. Not every pin can be converted —
some genuinely assert a specific population — but nobody has asked the question, and
`plans/013`-style generators are only the second-best answer to it.

### Grade

**R1 clause 4 — "F2 accounting is complete" — HOLDS.** R1 moves from **2 of 6** to
**3 of 6**: clauses 2, 4 and 5.

F2's row remains EVIDENCE. The 27-row tally is unchanged at **14 EVIDENCE · 10
PARTIAL · 3 not-done** — F2 was already EVIDENCE; what moved is the release clause.

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: clause 6's acceptance standard, and a defect in its own measurement

Appended, not edited. Clause 6 has been failing since this ledger began without a
stated standard for what would make it pass. A lane cannot finish an unbounded
criterion. This addendum sets the standard and reports a structural defect found
while setting it.

### Live state at HEAD

```
2088 citations = 1788 resolved + 300 unresolved; 313 problems on 313 citations
  ambiguous 62 · bare-name 121 · external 44 · line-range 13
  missing-file 70 · missing-landed-twin 3
```

### DEFECT: recording a broken citation creates a broken citation

`line-range` moved 1 → 13. Inspection shows only **five distinct underlying stale
citations**:

```
swiftcall/swiftcall_unsupported.go:1-12   (file has 11 lines)
swiftinterface/header.go:122-180          (file has 174)
swiftui/button_darwin_arm64.go:101-208    (file has 197)
swiftcall/shape.go:115                    (file has 107)
swiftui/hstack_darwin_arm64.go:71         (file has 68)
```

They are counted thirteen times because the **errata documents that catalogue them
are themselves scanned**. `docs/specs/speclint-errata-2-2026-08-25.md:86-90` is a
backtick-quoted LIST of known-bad citations — a catalogue, not a set of live claims —
and every entry is re-counted as a fresh problem.

Measured across the whole corpus:

```
problems in speclint's own catalogue documents
  (speclint-errata*, speclint-landing, speclint-reconciliation, speclint-external-grading)
                                                            67  of 331
```

**Roughly a fifth of the unresolved set is self-manufactured.** The consequence is
not a miscount but an impossibility: **clause 6 cannot converge to zero while the act
of documenting a defect produces one.** Every errata pass adds problems. This is the
self-defined-population failure, inverted — a checker whose denominator grows in
response to its own findings.

This is a defect in the *instrument*, not in the lane's work. Instruments' 1788
resolved is real; the residue is inflated.

### My own defect, owned

`section5-gate-ledger-2026-08-25.md:1556` cites
`~/tmp/agent-collab/swiftgo/20260826-7e5478de-stale-pins.md` — a session-local
scratch path outside the repository, and therefore **not reproducible by anyone**.
I wrote it. It is exactly the class clause 6 exists to catch, and it is graded
`external` correctly.

It cannot be edited away (this file is append-only), so the correction is stated
here: **that citation is redundant, not load-bearing.** Every number it points to —
the four red tests, their got/want triples, the population figures — is written
inline in the addendum that cites it. Nothing in this ledger depends on reading that
scratch file. Future citations of collab scratch paths should be omitted or the
content inlined; a pointer to `~/tmp` is not evidence.

### The acceptance standard for clause 6

Clause 6 reads "All evidence paths and inputs are reproducible." It is hereby
bounded. It HOLDS when every unresolved citation falls into exactly one of these
four dispositions, with none left uncategorised:

1. **RESOLVED** — the path exists at HEAD and the cited offsets re-derive. Offsets
   must be re-derived, not eyeballed; finding the text nearby proves nothing.
2. **QUOTATION** — the citation sits inside a catalogue of known-bad citations and
   is not a live claim. These must be **excluded from the problem count by the
   instrument**, not argued away in prose. Until speclint can distinguish a
   catalogue from a claim, the 67 above are noise and the residue is unknowable.
3. **UPSTREAM-PINNED** — the input is outside this repository (SDK headers,
   toolchain sources) AND a recorded version or tag plus a command can retrieve it.
   A named version is reproducible; "it's in the SDK" is not.
4. **UNEVIDENCED** — the input cannot be recovered. This is an ACCEPTABLE
   disposition and an honest one, but it is load-bearing: any claim resting solely
   on an UNEVIDENCED input is downgraded, and the claims so affected must be listed
   by name.

Adjudication alone does not satisfy this — a careful description of
irreproducibility is not reproducibility. For classes 1 and 3 the recovery must be
**performed**, and demonstrated with the command that performs it.

**Order of work, because it changes the denominator:** disposition 2 first. Removing
67 self-manufactured problems is cheaper than resolving them, and until it is done
nobody knows the true size of the remaining set.

Clause 6 remains **NO**. It is now, for the first time, a criterion that can be
finished.

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: NOT-DERIVABLE is the third way to be invisible

Appended, not edited.

### The pattern this project keeps losing to, found for the third time

Twice already the same shape has been found and named:

1. **A tagged arm invoked by an untagged command** — `go test -run` finds nothing,
   prints `ok … [no tests to run]`, exits 0. Found in `swiftgenmutation`, found again
   in `swiftuioracle`, and found a third time by the records lane as a CLASS: gateledger's
   D1, A1 and B2 rows all derived PASS this way (fixed at `b72f099`).
2. **A test that never ran at all** — the same exit-0 silence, one level up.

Here is the third, and it lives in the instrument built to detect the first two.

### `gateledger`'s NOT-DERIVABLE reasons are unverified prose

Twelve rows decline to derive, each with a `NoControl` string giving its reason.
**Nobody re-derives those strings.** They are claims, written once, never re-checked —
the same object as a commit message, and subject to the same rule: where the reason and
the tree disagree, the tree wins.

Two were inspected at HEAD. Both are false.

**D2** declines on:

> "vacuous tooth (selector-route-order leaves TestGenerateFixture green) under repair
> by codex lane; wiring now would certify a known-vacuous gate"

**D2 returned to EVIDENCE at `907e67d`**, ancestor-verified against HEAD. The repair
landed. The row declines on a description of a world that no longer exists.

**F1** declines on:

> "no running consumer; four milestone teeth unrun; CoreML arm skipped off-host"

False. `internal/cryptokit/consumer_join_darwin_test.go` exists — `//go:build
darwin`, untagged, therefore in the default path — and was run:

```
GOWORK=off go test -count=1 -timeout 90m -v \
  -run '^(TestF1CryptoKitRunningConsumer|TestF1ConsumerPlantedPositives|TestF1ConsumerMutationTeeth)$' \
  ./internal/cryptokit
→ exit 0, RUN=7
  --- PASS: TestF1CryptoKitRunningConsumer  (0.13s)
  --- PASS: TestF1ConsumerPlantedPositives  (0.45s)
  --- PASS: TestF1ConsumerMutationTeeth     (0.74s)
```

A running consumer exists, is green, and its planted positives fire.

**F1's actual state is more useful than its reason.** The consumer is green while
`TestF1ClosureAdmission` in `./swiftgen` is RED at HEAD. F1 should be a WIRED row that
goes red honestly. **A row that goes red is worth more than a row that declines.**

### Why this is the same defect and not a bookkeeping nit

A row that declines produces no `--- FAIL`, no `--- PASS`, and no alarm. It is
indistinguishable in the report from a row that was checked and found fine. That is the
definition of the failure this whole apparatus exists to prevent, arrived at by a third
route:

| route | how it goes silent |
|---|---|
| tagged arm, untagged command | `no tests to run`, exit 0 |
| never ran | no invocation at all |
| **NOT-DERIVABLE on stale prose** | **declines forever on a reason nobody re-checks** |

### The remedy, and it is symmetric with one already shipped

`b72f099` gave derivations a freshness stamp: a `DerivationRecord` carries the commit it
was derived at, and a row whose commit is not an ancestor of HEAD is FAILING, not absent.

**A `NoControl` reason needs exactly the same stamp, for exactly the same argument.**
Stamp the reason with the commit at which it was last verified; require that commit to be
an ancestor of HEAD; and when it is not, the row is failing rather than excused.

### Scale, stated honestly

Two of twelve are stale. That is **not a sample** — only the two whose prose read
suspiciously were inspected, so it is a floor, not an estimate. `S3`'s reason is a third
candidate: it cites `6627d1e`/`6408aaa`, but path-a landed `6d57c5d` since, fixing S3
pairing and dedupe defects. Not verified here; flagged. Note that "still directionally
right" is not "accurate" — a reason citing superseded commits has already stopped being
re-derivable by the person reading it.

Reported to the records lane with the measurement.

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: verifying the QUOTATION class

Appended, not edited. The instruments lane landed the QUOTATION class at `f6be991`
(ancestor-verified) in response to the self-manufacturing defect recorded above. This
addendum is my independent verification of it, reproduced at HEAD.

### The mechanism is CORRECT, and this was the risk worth testing

The fix for a self-manufacturing denominator is an EXCLUSION mechanism, and an
exclusion mechanism can hide real findings. So the hypothesis under test was
**over-broad exclusion**, and it was made falsifiable BEFORE running anything: four
genuine stale line-ranges live in documents that are NOT catalogues, and a correct
exclusion must leave all four standing.

```
docs/specs/compat-carryover-2026-08-14.md:32          swiftcall_unsupported.go:1-12    (has 11)
docs/specs/f0-apple-selection-2026-08-14.md:56        swiftinterface/header.go:122-180 (has 174)
docs/specs/generic-interop-roadmap-2026-08-14.md:77   button_darwin_arm64.go:101-208   (has 197)
docs/specs/swiftui-empty-leaf-footprint-2026-08-23.md:71 hstack_darwin_arm64.go:71     (has 68)
```

All four survive. **The instrument distinguishes a catalogue from a claim correctly.**
The over-broad hypothesis is REFUTED, in the lane's favour.

Naming them in advance was not ceremony. An over-broad exclusion and a correct one
both produce a smaller number; from the count alone the two are indistinguishable. Only
a named survivor set can tell them apart.

### Three defects, found by running the lane's own recipe

**1. "line-range now ZERO" is false — it is FOUR.** The four above are real, unfixed
citations. The claim would have retired a class that is still open.

**2. The documented recipe does not work.** `clause6-disposition-2026-08-26.md:12`
gives the invocation with bare record names. `cmd/speclint/main.go:123` matches
`catSet[f]` against the enumerated **full path**. Run as documented:

```
-catalogue "speclint-errata-2026-08-25,…"          → 314 problems  (identical to no flag)
-catalogue "docs/specs/speclint-errata-2026-08-25.md,…" → 247 problems, 243 unresolved
```

An unmatched name is **not an error** — it is ignored. So the documented command
silently does nothing, and a future reader following it concludes the work never
landed. This is the project's signature failure arriving in a new place: a recipe that
passes by finding nothing. An exclusion naming nothing is a typo, never a no-op, and
the flag should reject it.

**3. The default invocation is unchanged, and the exclusion set is caller-supplied.**
`-catalogue` defaults to `""`, so plain `go run ./cmd/speclint` — what CI runs, and what
clause 6 would be evaluated by — still reports **314**. Worse, the set is an argument:
whoever runs the tool decides what counts as a catalogue, and any document's problems
can be made to vanish by naming it.

**That is the self-defined-population defect re-entering through the fix for it** — an
instrument whose operator chooses its own denominator. Catalogue-ness is a property of
the DOCUMENT, not of the invocation: it belongs in a marker line the tool reads, or in a
committed list, so the set is versioned and identical for every runner. Then it can be
the default.

### A tooth this now needs

An instrument that can hide findings requires a tooth proving it hides only what it
should, both arms in one run: a genuine broken citation planted in a NON-catalogue record
must still fire, and one planted in a catalogue record must be excluded AND counted in the
QUOTATION total. Without both, the exclusion is unguarded.

### Credited

`bare-name 113 + ambiguous 58` were held as **UNGRADED, not UNEVIDENCED**, with
extrapolation from the sampled 5% false-positive rate explicitly refused as a grade. That
is correct and it is the discipline this project most often loses under pressure to show a
smaller number. A measured rate on a sample licenses no claim about the unmeasured
remainder.

Naming the 3 UNEVIDENCED rows and downgrading the claims that cite them is likewise right:
an unrecoverable input is an acceptable disposition only when it is load-bearing in public.

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: stale citations in an append-only corpus

Appended, not edited. Resolves the four surviving `line-range` problems, and adds the
disposition clause 6 was missing for them.

### The structural problem nobody had named

`docs/specs` is **append-only by standing constraint**. A stale citation inside an old
record therefore **cannot be fixed by editing it**. The code drifted underneath a
document that was frozen. Under the four dispositions set earlier, such a citation can
never reach RESOLVED, so clause 6 would carry it forever.

My hypothesis was that all four are HISTORICALLY-ACCURATE — correct when written,
verifiable against the commit the document was authored at.

**Half right, and the wrong half matters more.**

### Measurement, over the full history of each file

Not against a proxy commit — the doc-commit proxy is weak here (three of the four
arrived in one bulk import, `6c9fc87`, a day after their dated authorship). Instead,
every commit touching each file was walked and the maximum line count taken. A citation
to line N is *ever-valid* only if the file ever had at least N lines.

| citation | needs | max ever | ever valid |
|---|---|---|---|
| `swiftcall/swiftcall_unsupported.go:1-12` | 12 | **11** | **NO** |
| `swiftinterface/header.go:122-180` | 180 | **174** | **NO** |
| `swiftui/button_darwin_arm64.go@9beda62ea839:101-208` | 208 | 221 | YES |
| `swiftui/hstack_darwin_arm64.go@67aa5e81f605:71` | 71 | 97 | YES |

### Two classes, not one

**DRIFTED (2).** `swiftui/button_darwin_arm64.go@9beda62ea839:101-208` and `swiftui/hstack_darwin_arm64.go@67aa5e81f605:71` were
accurate when written and the file shrank afterwards (221→197, 97→68). The document was
right; the world moved. These are honestly resolvable — against the commit, not HEAD.

**NEVER-VALID (2).** `swiftcall_unsupported.go:1-12` and `header.go:122-180` cite past
the end of a file that **has never in its entire history been that long**. These were
wrong on the day they were written, and nobody noticed for twelve days — because
`cmd/speclint` did not exist yet. They are authoring errors, not drift.

That distinction is invisible to a checker comparing against HEAD: both classes look
identical there, which is exactly why "line-range now ZERO" would have buried them.

### The fifth and sixth dispositions

Clause 6's scheme is extended for immutable records:

**5. RESOLVED-AT-COMMIT** — the cited offsets do not re-derive at HEAD but **do**
re-derive at a recorded commit, and that commit is named in the record or in an appended
erratum. This is a full resolution: an append-only document cannot be expected to track a
moving file, and pinning the commit makes it reproducible by anyone. It is NOT a licence
to skip verification — the offsets must actually be re-derived at that commit, not
assumed.

**6. MIS-CITED** — the offsets re-derive at **no** commit in the file's history. This is
an authoring error and must never be graded as drift. Note carefully: a mis-citation does
not by itself refute the *claim* — the cited content may exist at a different offset, or
in a different file. The correct handling is an appended erratum giving the corrected
citation where it can be found, and downgrading the claim only if it cannot.

**Neither disposition may be assigned by inspection of HEAD alone.** Separating them
requires walking the file's history, as above. A checker that cannot do that must report
the citation as ungraded rather than guessing, on the same principle that stopped
bare-name and ambiguous being extrapolated into a grade.

### Consequence

`line-range` is 4, not 0. Two are RESOLVED-AT-COMMIT once the commits are recorded; two
are MIS-CITED and need errata plus a decision on their citing claims. None of the four is
fixable by editing, and none should have been reported as gone.

---

## ERRATUM — 2026-08-26, session 8A8CFC97: all four line-range citations, recovery PERFORMED

Appended, not edited. This discharges the `line-range` class in full. Recovery was
performed rather than adjudicated: every corrected offset below was re-derived by
reading the file at the named commit, not inferred from the claim.

**Headline: all four claims are SOUND. No claim requires downgrading.** The defects
were in the citations, never in the assertions they supported.

### 1. MIS-CITED — `swiftcall/swiftcall_unsupported.go:1-12`

Cited by `docs/specs/compat-carryover-2026-08-14.md:32`. The file has never exceeded
11 lines. A whole-file citation with an off-by-one at the end.

**Corrected: `swiftcall/swiftcall_unsupported.go:1-11`** (the specific evidence is
`:5-11`).

Claim — that the refusal happens in the imported package and reports a conversion
error naming the required platform — is **fully supported**: `:11` is
`var _ = int("swiftcall requires darwin/arm64")`, a deliberate conversion error, and
`:5-10` is the comment stating exactly that intent.

### 2. MIS-CITED — `swiftinterface/header.go:122-180`

Cited by `docs/specs/f0-apple-selection-2026-08-14.md:56` for
`censusHeader.generation_refusal`. The file's maximum length in its entire history is
174, so `180` never existed. The range also starts two lines late.

**Corrected: `swiftinterface/header.go:120-171`** — `Requirements` (`:120-127`, "the
facts an interface must state before swiftgo will generate against it") through the end
of `Validate` (`:128-171`, "reports why the header does not describe an interface
swiftgo can generate against… Absent provenance is a refusal").

Claim is **fully supported**: `Validate` *is* the generation-refusal mechanism cited.

### 3. RESOLVED-AT-COMMIT — `swiftui/button_darwin_arm64.go@9beda62ea839:101-208` @ `9beda62`

Cited by `docs/specs/generic-interop-roadmap-2026-08-14.md:77` for "hand-written
Go-to-Swift callback paths for Button". File is 197 lines at HEAD; it was **221** at
`9beda62` (2026-08-14T02:59, one day before the document was committed).

Re-derived at that commit: line 101 is

```go
func (a *App) Button(label string, action func()) (*View, error) {
```

The range begins exactly at the Button function. Citation was accurate when written.

### 4. RESOLVED-AT-COMMIT — `swiftui/hstack_darwin_arm64.go@67aa5e81f605:71` @ `67aa5e8`

Cited by `docs/specs/swiftui-empty-leaf-footprint-2026-08-23.md:71` as
"`swiftui/hstack_darwin_arm64.go@67aa5e81f605:71` Spacer size = 9". File is 68 lines at HEAD; it was **97**
at `67aa5e8` (2026-08-22T20:09, one day before the document). Re-derived at that commit,
line 71 is

```go
	if layout := spacer.Layout(); layout.Size != 9 {
```

Exactly the assertion cited, down to the constant.

### What this settles, and what it does not

- The `line-range` class is **fully dispositioned**: 2 MIS-CITED with corrected offsets,
  2 RESOLVED-AT-COMMIT with pinned commits. Not one required downgrading a claim.
- The two DRIFTED citations were each valid at a commit **one day before** their
  document was written. That is what honest, contemporaneous citation looks like in an
  append-only corpus, and it is the case for RESOLVED-AT-COMMIT being a full resolution
  rather than a concession.
- The two MIS-CITED ones are ordinary authoring slips — an off-by-one past a file end,
  and an overshoot past a function's close. Neither is evidence of a fabricated claim,
  and neither was catchable before `cmd/speclint` existed.
- **It does not license the same treatment for `bare-name` or `ambiguous`.** Those
  remain UNGRADED. Four citations recovered by hand say nothing about 171 unmeasured
  ones — the same reason the sampled false-positive rate was correctly refused as a
  grade.

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: the invariant claim, proven on a real gate

Appended, not edited. An earlier addendum argued from F2 that a pinned count is the
weaker way to state a structural intent. That was an argument from one example. Here it
is measured on a second gate, and this one is currently RED because of it.

### `TestF1ClosureAdmission` is red for a reason unrelated to what it tests

Its only failures:

```
coreaiclosure_admission_darwin_test.go:368: CK-F0-1: module total 666, frozen 565
coreaiclosure_admission_darwin_test.go:368: ML-F0-1: module total 457, frozen 432
```

`compareClosureRecord` (`:245-280`) checks six things. Five pass:

| check | measured | frozen | |
|---|---|---|---|
| `ModuleTotal` | 666 / 457 | 565 / 432 | **FAILS** |
| `ModuleAccepted` | 24, 27 | same | passes |
| `Denominator` (closures) | 18 | same | passes |
| `Accepted` (closures) | 0, 3 | same | passes |
| `Config` | — | same | passes |
| **identity join over every row** | — | — | **all match** |

**Every closure identity is exactly as frozen, and every closure-relevant count is
exactly as frozen.** The gate is red solely on the whole-module declaration total, which
moved because `initDeclAt` added generic initializers elsewhere in the module — nowhere
near a closure. `ModuleAccepted` still matching is the tell: the accepted *set* is stable;
only the denominator drifted.

### The gate's own documentation says it should not do this

From `:14-34`:

> "joins the planner's Accepted/Refused sets to the frozen closure **BY IDENTITY**, not by
> index… so a planner change that admits a closure declaration, drops one, or changes why
> it is refused turns this test red **rather than silently moving a number**."

It was designed expressly not to be a number-watcher, and it is now red because a number
moved. `ModuleTotal` is ambient context — already logged at `:370` for the reader — and
asserting it makes the gate fail on module-wide churn it neither tests nor can interpret.

**Recommendation: delete the `ModuleTotal` comparison rather than re-derive it.** Module
totals are F0's declared subject, and F0 asserts them deliberately. The falsifier offered
to the lane: name something F1 can conclude from a module total that F0 does not conclude
better.

### One hand-maintained file feeds four of the seventeen reds

Both frozen denominators live in a single artifact:

```
swiftgen/testdata/f0/f0-selection.json
  :122  "module_total": 565   (CryptoKit)
  :194  "module_total": 432   (CoreML)
```

Readers found: `swiftgen/selection_gate_test.go:41` (the F0 gate and its two teeth),
`swiftgen/coreaiclosure_admission_darwin_test.go`, `swiftgen/sdkdeterminism_darwin_test.go:14`,
`internal/cryptokit/consumer_join_darwin_test.go:62`.

So `TestF0SelectionGate`, `TestF0SelectionMutationTeeth`, `TestF0SDKPinMutationTeeth` and
`TestF1ClosureAdmission` — **four of the seventeen** — are one root cause, not four.

The CoreML pin (432 → 457) had not been named by anyone in this run. It is a **fifth
stranded denominator**, in the same file.

### The generator question, answered for this artifact

`swiftgen/testdata/f0/f0-selection.json` has **no `DO NOT EDIT` banner** (line 1 is `{`,
line 2 is `"created": "2026-08-14"`), **no `-write` or `-update` flag** in any consumer,
and **no generator anywhere in the tree** — a search across `--include=*.go` found only
readers.

**It is hand-maintained.** That is precisely the deliverable named earlier: *"if no
generator exists, that absence IS the finding."* It is now established for the artifact
sitting behind four red tests, and it is open to refutation by anyone who can name the
producer.

### Consequence for F1 and clause 3

F1's running consumer is green — `TestF1CryptoKitRunningConsumer`,
`TestF1ConsumerPlantedPositives`, `TestF1ConsumerMutationTeeth` all PASS (RUN=7, exit 0).
The only thing keeping F1 red is an incidental count in a gate documented not to assert
counts. **R1 clause 3 is closer than the ledger records**, and it does not require a
re-derivation — it requires deleting an assertion that should never have been made.

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: diagnosing the rest of the red set

Appended, not edited. Read from the completed isolated full-run log, then confirmed in
source.

### THREE GATES ABORT BEFORE THEIR REAL ASSERTION

`TestK5InsecureValueChainsMoveExactlyTwelveDeclarations`, and K6/K7 by the same shape:

```
k5_insecure_darwin_test.go:84: baseline accepted/refused = [42 575], want [42 475]
k6_hpke_darwin_test.go:74:     accepted/refused = [54 563], want [54 463]
```

Structure at `k5_insecure_darwin_test.go:82-91`:

```go
if got := [2]int{len(base.Accepted), len(base.Refused)}; got != [2]int{42, 475} {
    t.Fatalf(...)                                     // BASELINE PIN — aborts here
}
if got := [2]int{len(alt.Accepted), len(alt.Refused)}; got != [2]int{54, 463} {
    t.Fatalf(...)                                     // BASELINE PIN
}
k5RequireAcceptedDelta(t, base.Accepted, alt.Accepted, k5InsecureGains)  // THE SUBJECT
```

`Accepted` is **42 and 54 at HEAD — unchanged**. Only `Refused` moved. The gate's name
states its subject: *MoveExactlyTwelveDeclarations* — the accepted DELTA when
`Insecure.SHA1`/`MD5` are added. That delta is intact.

Because the pins are `Fatalf`, **`k5RequireAcceptedDelta` has not executed since the
cascade landed.** These three are not merely red: their actual subject is currently
UNVERIFIED, and would remain unverified if someone "fixed" them by re-deriving the refused
counts to green. That is a strictly worse state than a red gate, and it is invisible in a
failure list.

**The author wrote the finding themselves**, at `:77-80`:

> "CryptoKit's total fell 522 -> 517 with the path-b brace-tracker fix: five decls … were
> invented from inlinable bodies. **Accepted is unchanged, so every movement this gate
> measures is unaffected.**"

They knew `Refused` drifts while the measured movement does not — and pinned `Refused`
anyway, in front of the real check.

**Remedy: assert `Accepted` only; log `Refused`.** This restores an assertion rather than
merely clearing a red.

### TWO REDS ARE INDEPENDENT, and one root cause explains both

```
version_darwin_test.go:63:
  read docs/specs/evidence-2026-08-25/swiftgen.json: no such file or directory

drift_darwin_test.go:52:
  …/_tmp__yield-chain__ck__cryptokit.go is swiftgen output but
  docs/specs/evidence-2026-08-25 has no swiftgen.json, so nothing can regenerate or
  check it; add the manifest naming the interface, library and -macos it came from,
  or delete the package
```

Neither has anything to do with declaration counts. The 19-artifact evidence landing put
swiftgen-generated `.go` files into `docs/specs/evidence-2026-08-25/` **without a
`swiftgen.json` manifest**.

**Owned:** the `_` prefix on `_tmp__yield-chain__ck__cryptokit.go` is mine, from
`bfb1a84`. Two landed `.go` files were breaking `go build ./...` and I renamed them out of
the build. **That fix was incomplete.** It cleared the build break and left the drift
break — the file is still swiftgen output in a directory with no manifest. I fixed the
symptom in front of me without checking what else consumed that directory, which is the
same error the ledger keeps recording about other people's work.

Separately, `drift_darwin_test.go:49` reports a skip and labels it
**"SKIPPED, which is not evidence"** — the CoreAI package could not be drift-checked on
this host. That is correct behaviour and must not be silenced.

### The rest is the cascade

`TestB3FrameworkSoleCounterfactual`: `[6151 343 5808]` want `[5609 343 5266]` — the same
triple, with `343` accepted stable.

### Shape of the 17

| count | class |
|---|---|
| ~12 | cascade on an incidental denominator (4 of them = two numbers in `f0-selection.json`) |
| 3 | K5/K6/K7 — cascade, **and their real assertion is being skipped** |
| 2 | INDEPENDENT — evidence directory has no `swiftgen.json` |
| 1 | `TestSwiftgenMutationSuite`, the tagged launcher aggregating the above |

**The same pattern is now established five separate times** — F1's `ModuleTotal`, K5, K6,
K7, and B3: *the meaningful number is stable, the incidental denominator moved, and the
gate asserts both.* That is no longer an observation about one gate. It is how this
codebase writes gates, and it is why one legitimate parser fix turned seventeen tests red.

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: the evidence directory, and a shared-tree hazard

Appended, not edited.

### The two INDEPENDENT reds are fixed, and one is green

Both traced to one cause: the 19-artifact evidence landing put swiftgen-generated `.go`
files into `docs/specs/evidence-2026-08-25/` with no `swiftgen.json` manifest.

**My earlier fix was incomplete and caused two further breaks.** At `bfb1a84` I renamed
the two files with a `_` prefix to take them out of `go build ./...`. That cleared the
build break and left three problems:

1. `drift_darwin_test.go` still found them — it detects swiftgen output by content, not by
   whether the compiler sees the file.
2. `MANIFEST:10,18` still listed them under their ORIGINAL names, so the manifest named
   files that no longer existed.
3. `cmd/speclint` reported `missing-landed-twin: ~/tmp/yield-chain/ck/cryptokit.go
   (durable copy GONE)` — and its restore hint named the pre-rename path. **My rename
   created one of the three missing-landed-twin problems.**

Root cause of the original build break, established rather than assumed: the two files
declare **different packages** — `package cryptokit` and `package main` — so the directory
could never compile as one Go package.

**Correct fix:** move both into `docs/specs/evidence-2026-08-25/testdata/` under their
ORIGINAL names. `drift_darwin_test.go:43` already exempts `testdata` by its own wording
("generated packages outside testdata"), and the go tool ignores `testdata/` entirely. The
filenames are restored, so `MANIFEST` is consistent again and the twin path is recoverable.

Result at HEAD:

```
go build ./...                                    exit 0
TestGeneratedOpenChecksTheHostBeforeLoading       PASS   (was one of the 17)
TestCommittedOutputIsCurrent   "generated packages outside testdata: 2"  (was 3)
```

`TestGeneratedOpenChecksTheHostBeforeLoading` now also reports **"NOT MEASURED, and not a
pass"** for the absent CoreAI framework instead of passing silently — correct behaviour,
and it must not be silenced.

### What clearing my mess revealed

With the evidence-directory noise gone, `TestCommittedOutputIsCurrent` shows the real
problem underneath:

```
internal/cryptokit/conformance.json  is stale  (170902 committed, 217558 generated)
internal/cryptokit/cryptokit.gen.go  is stale  (197179 committed, 208369 generated)
internal/cryptokit/swiftgen.json     is stale  (6942 committed, 6942 generated)
```

**The `initDeclAt` restore changed generated OUTPUT, not merely counts, and nobody
regenerated the committed packages.** This was hidden behind a defect of mine. It is a
distinct consequence of the cascade from every pinned denominator discussed so far.

And it answers the generator question for this artifact in the affirmative: the test
**prints the exact refresh command** (`go run ./cmd/swiftgo gen -macos 26.0 -arch arm64e
-valuechains … -o ../internal/cryptokit`). Regenerating here is legitimate and is NOT
`want := got`, because a documented generator produces it.

### SHARED-TREE HAZARD — recorded because it will happen again

`git mv` stages. While my move sat staged, the path-a lane ran `git commit` in the shared
tree and **its commit absorbed my staged files**. `78ff447` is titled *"docs: formal triage
of 17 swiftgen reds"* and its diff also contains two evidence-file relocations that the
message never mentions.

The work is landed and correct. The **commit message misdescribes its own diff** — the
precise defect this ledger keeps recording about other people's commits, produced here by
two sessions sharing one working tree rather than by carelessness.

Not amended: `78ff447` is another lane's commit on a shared branch, and rewriting it would
be worse than the inaccuracy. Recorded instead.

**Rule for the lanes:** in a shared tree, staged-but-uncommitted work belongs to whoever
commits next. Either commit immediately after staging, or do the work in a detached
worktree. `git commit <paths>` would also have confined it.

### Independent agreement on the partition

The path-a lane's formal triage (`78ff447`, `docs/specs/swiftgen-red-triage-2026-08-26.md`)
returns **14 CASCADE / 2 INDEPENDENT / 1 LAUNCHER**, matching the diagnosis recorded in the
previous addendum — including that K5/K6/K7 are worse than red because their `Fatalf` pins
abort before `k5RequireAcceptedDelta` runs. Two derivations from different starting points
agreeing is worth more than either alone.

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: K5/K6/K7 fixed by deleting an assertion

Appended, not edited. Landed at `ace8fab`. Three of the fourteen cascade reds resolved
**without re-deriving anything**, which is the first executed test of the
invariant-over-pin argument rather than another statement of it.

### The change

All seven `[2]int{accepted, refused}` baseline pins across
`k5_insecure_darwin_test.go`, `k6_hpke_darwin_test.go` and
`k7_nested_valuechain_darwin_test.go` replaced by a helper that asserts **accepted
only** and records refused with `t.Logf`.

Accepted was already correct at HEAD — 42, 54, 59, 71. Only refused had moved, because
refused counts the whole module and `initDeclAt` added declarations elsewhere in
CryptoKit. The gate names state the subject: *MoveExactlyTwelveDeclarations*,
*MovesExactlyFiveDeclarations* — a delta between two accepted sets, never a module-wide
total.

### Why this was urgent rather than cosmetic

The pins used `t.Fatalf`, so all three aborted **before** `k5RequireAcceptedDelta`, the
movement check each gate exists for. **Their subject had been unverified since the
cascade landed.**

Re-deriving the refused counts to green — the obvious fix, and the one a pin-update pass
would have produced — would have left the subject unverified while making the failure
list clean. That is strictly worse than the red, and undetectable from a list of
failures.

### Proven live, not merely green — both arms in one session

```
plant  a corrupted identity in k5InsecureGains
       → --- FAIL at k5:86, the gained-identities comparison inside
         k5RequireAcceptedDelta                                    (the delta check fires)
restore from a scratch copy under ~/tmp
       → ok  0.620s                                               (null control green)
```

Restored from a copy, never `git checkout -- <file>`: reverting that way also destroys
adjacent uncommitted work, and two other lanes hold dirty files in this tree.

The green is therefore evidence rather than silence — the same standard demanded of every
lane.

### Measured effect

```
before  268 RUN  12 FAIL
after   269 RUN   8 FAIL
```

Exactly four fewer: the three K gates plus `TestGeneratedOpenChecksTheHostBeforeLoading`,
fixed earlier at `25ea116`.

### The template this establishes

**Before re-deriving a pin, ask whether the number that MOVED is the number the gate is
NAMED for.** In all three K gates it was not, and the same is true of F1's `ModuleTotal`.

That is **four of the fourteen resolved by deleting an assertion rather than updating
one** — no generator required, and the maintenance retired permanently instead of until
the next legitimate parser change. It is the concrete form of the argument recorded
earlier from F2: a pinned count describes one tree, an invariant describes the program.

### Committed with explicit paths

`git commit <paths>` rather than a bare commit, because two lanes hold uncommitted work
in this shared tree — the hazard recorded at `25ea116`, where a staged move was absorbed
by another lane's commit. The rule is now being followed, not merely written down.

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: a causal claim refuted by a negative control

Appended, not edited. The regeneration at `34860c5` is real and is credited below. One
causal claim attached to it is false, and is corrected here rather than left in the
record, because the false version inverts the finding it describes.

### The claim

The path-a lane reported:

> "K5/K6/K7 ALL FLIP FROM FAIL TO PASS — the stale conformance data was causing their
> Refused-count mismatches."

### Refuted twice over

**1. Temporal.** `ace8fab` — "swiftgen: stop K5/K6/K7 aborting before their own
assertion" — is timestamped 02:56:00 and is an ancestor of `34860c5` at 02:59:03. The
three gates were **already green before the regeneration ran**. Greenness was observed
after a change and attributed to it.

**2. Counterfactual, and this is decisive.** After the regeneration, the K5 log reads:

```
k5_insecure_darwin_test.go:83: baseline refused = 575 (recorded, not asserted)
k5_insecure_darwin_test.go:85: nested chains refused = 563 (recorded, not asserted)
```

The removed pins wanted **475 and 463**. The regeneration did **not** move refused to the
pinned values. Had `ace8fab` not landed, K5 would still fail with `[42 575] want [42 475]`.

The negative control was one line of test output, already printed by the very change
whose effect was being misattributed.

### Why the correction is not pedantry

The false version inverts the lesson. If the record says stale conformance data caused
the refused mismatches, the next reader concludes **the refused pins were fine and merely
needed fresh data**. The actual finding is the opposite: those pins were wrong to exist.
They were `t.Fatalf`, they aborted all three gates before `k5RequireAcceptedDelta`, and
the gates' subject had gone unverified since the cascade landed. The assertions were
**removed**, not refreshed.

A wrong causal story here would send the remaining eleven cascade reds down the
re-derivation path that this ledger has spent the day arguing against.

### What the regeneration genuinely did, and it is a real result

`34860c5` regenerated `internal/cryptokit` from the documented command read out of the
test's own output:

```
internal/cryptokit/conformance.json   1912 lines changed
internal/cryptokit/cryptokit.gen.go    100 lines added
internal/cryptokit/swiftgen.json         8 lines changed
```

`TestCommittedOutputIsCurrent` now **PASSES** — verified independently here, `ok 1.629s`.
That closes the **last of the two INDEPENDENT reds**, by a documented generator rather
than by hand, and it confirms that `initDeclAt` changed generated output and not merely
counted denominators.

Two further things the lane got right and should be recorded as such: F1 still failing
with the *same* `666/565` and `457/432` is the correct outcome, since those are
`f0-selection.json` denominators rather than cryptokit output; and running an explicit
"did any gate move to a WORSE state" check after regenerating was the right guard,
unprompted.

### The general rule

**Greenness following a change is not evidence the change caused it.** A near-universal
cause makes every instance appear to agree. Before claiming causation, find the negative
control — here it cost one line of already-printed output to check.

### Red set

```
17  at the start of this session
13  now:  ~12 cascade + 1 launcher
```

Cleared: `TestGeneratedOpenChecksTheHostBeforeLoading` (`25ea116`), K5, K6, K7
(`ace8fab`), `TestCommittedOutputIsCurrent` (`34860c5`). **Both INDEPENDENT reds are
closed.** Everything remaining is the cascade or the launcher that aggregates it.

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: a freshness stamp that cannot go stale

Appended, not edited. `0d4ceda` is verified below in both halves: the wiring is right,
the freshness stamp is inert.

### Credited: five rows moved off declining-on-prose

D2, A2, S3, S6-R and F1 are now wired with commands rather than reasons. F1's note is the
model:

> "consumer join tests green + TestF1ClosureAdmission RED at HEAD — wired to fail honestly"

That is the disposition asked for in the NOT-DERIVABLE addendum above: **a row that goes
red is worth more than a row that declines**, and the reason is written into the row.

### Refuted: the stamp is a substring presence check

The commit subject claims "freshness stamps on NoControl reasons". What landed is
`[verified c2e392d]` appended to each `NoControl` string, guarded by
`gateledger_test.go:34`:

```go
if !strings.Contains(r.NoControl, "[verified") {
    t.Errorf("NoControl row %q reason lacks a freshness stamp [verified <commit>]", r.ID)
}
```

It never parses the commit, never confirms it exists, and never tests ancestry.

**Proven inert — three arms, one session, restored from a scratch copy under `~/tmp`
rather than `git checkout`:**

```
plant  [verified banana-not-a-commit]   → ok  0.604s     bogus non-commit PASSES
plant  [verified 29134ab]  (ancient)    → ok  0.603s     stale commit PASSES
restore null control                    → ok  0.661s
```

**A stamp that cannot go stale is not a freshness stamp.** It is prose with a presence
check in front of it, and prose cannot go red.

### Why the partial fix is worse than none in one specific respect

Before, a NOT-DERIVABLE row declined on a bare unverified sentence. Now it declines on an
unverified sentence **with a commit hash beside it**, which reads more trustworthy to the
next auditor. The stale case has become harder to spot, not easier. That is the reason
this is recorded rather than waved through as partial progress.

It does buy one real thing: a NEW unstamped row is caught. The presence check should be
kept and extended, not removed.

### The remedy, using machinery the lane already built

`IsAncestor` exists at `gateledger.go:226` and is already applied to `rec.Commit` at
`cmd/gateledger/merge.go@0d4cedac3b85:51`. Point the same function at the stamp: parse the commit, fail
on a malformed or absent one, and treat a stamp that is not an ancestor of HEAD as a
**FAILING** row rather than an excused one — the identical rule already accepted for
derivation records.

With a planted positive in the same run, both arms: a bogus stamp must go RED and a
current stamp must stay green. **If it cannot be made to go red on demand, the guard does
not exist** — the standard applied to this session's own K5/K6/K7 fix at `ace8fab`, and
applied here equally.

A further caveat worth stating: an ancestor check alone still passes for a stamp naming
the repository's first commit. For the stamp to mean *re-verified recently*, it should be
compared against the last commit that touched whatever the reason is about, not merely
against HEAD's ancestry.

### Third instance of one pattern

This is now the third time a guard in this project has been found unable to fire:
`Derive` scoring a skip as PASS (fixed `77a409e`), the tagged-arm-in-untagged-command
class D1/A1/B2 (fixed `b72f099`), and now a stamp checked only for its own literal
presence. All three lived inside instruments built to detect exactly that failure.

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: ancestry cannot detect staleness, and the spec was mine

Appended, not edited. `5a22e2b` is verified. It does what the previous addendum asked
for. What it asks for was insufficient, and the fault is this ledger's, not the lane's.

### Credited: the guard now genuinely fires

The stamp is parsed out of `[verified <hash>]`, resolved through `rev-parse --verify`, and
ancestry-checked. Malformed, absent, nonexistent and non-ancestor stamps go RED, with
planted positives in-run. That is real enforcement replacing a substring check.

### But it cannot catch the failure it was built for

The case named as a caveat in the previous addendum — and not tested by the lane — was
planted here: a REAL, ANCIENT commit that IS a genuine ancestor of HEAD.

```
[verified 29134ab]   →   ok  1.035s      PASSES
```

`29134ab` is ancestor-verified against HEAD. The lane's third arm was `0000000`, a
**nonexistent** hash, which fails at `rev-parse` rather than at ancestry. Those are
different tests.

**Every commit in this repository's history is an ancestor of HEAD.** An ancestry check
therefore rejects a stamp only when it names a commit on another branch, or one that does
not exist. Neither is what staleness looks like.

Staleness is: a reason is verified at commit X; the thing the reason is ABOUT changes at
commit Y, later; the stamp still reads X. **X remains an ancestor.** The guard passes,
permanently. That is exactly the D2 and F1 case that prompted this whole thread — both
reasons were true when written, both went stale, and both stayed perfectly ancestral
throughout.

So the guard now proves the stamp names a real commit in this history. It does not prove
anything was re-verified.

### The fault is this ledger's

The previous addendum listed ancestry as the requirement and comparison-against-subject as
"optional but better". The lane implemented the requirement exactly. **The acceptance
criterion was the weak part**, and it ranked the only clause that actually detects
staleness as optional. Recorded as a wrong specification corrected, not as a moved
goalpost — the distinction matters, because a lane that meets a stated bar and is then
told it failed learns the wrong lesson.

### What would actually work

Compare the stamp against the last commit that touched **what the reason is about**:

```
subject := the paths the reason concerns   (D2 → swiftgen/objcselector*,
                                            F1 → internal/cryptokit + swiftgen/f1_*)
last    := git log -1 --format=%H -- <subject>
stale   := !IsAncestor(last, stamp)        // the subject moved after the stamp was written
```

This requires each NOT-DERIVABLE row to name its subject paths — a small field, and one
that is independently worth having: it makes explicit what each declining row is declining
ABOUT, which at present is only implied by prose.

The planted positive that matters: **stamp a row at HEAD, touch its subject path, and the
row must go RED.** Without that arm the guard is untested for its actual purpose. That arm
is only constructible once rows name their subjects, which is a further argument for the
field.

### Interim disposition

If subject-paths are too invasive to add now, the ancestry version is acceptable as an
INTERIM with this limitation recorded — but it must not be **described** as detecting
staleness, because it does not. An honest name for what it checks today is *"the stamp
names a real commit in this history."*

### Credited separately: a third stale reason, found by the lane

The lane's sweep found one this ledger missed. A2's *"named remainder unwired"* was false —
`swiftmainloop` carries a full actor/main-actor suite (actor calls, reentry, and
bypass-enqueue / prohibit-reentry / main-on-worker teeth) passing in 11.9s. The earlier
claim that "two of twelve is a floor, not a sample" was right about being a floor.

The sharpest instance is S6-R: its reason had been stale **since the same lane's own freeze
commit landed**. A lane's own work invalidated its own recorded reason, and nothing noticed
until the reasons were treated as claims requiring re-derivation.

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: D2 REGRADED DOWN — I cited a mechanism that does not exist

Appended, not edited. This retracts a grade this session awarded.

### The error

At `907e67d` this ledger moved **D2 from PARTIAL to EVIDENCE**, and the stated basis was
that `TestGenerateFixture` now catches the selector-route-order mutation via

> "the element-wise accepted-identity comparison, which is the check a count would have
> let through"

**That comparison does not exist.** Verified at HEAD:

```
swiftgen/swiftgen_darwin_test.go:756    wantIdentities := []string{ … }
swiftgen/swiftgen_darwin_test.go:1131   _ = wantIdentities
```

The list is constructed and then explicitly discarded. `30b38bc` added single-identity
membership plus `objcBindingByGoName` — not an element-wise comparison of the accepted set.

I recorded a mechanism I had not read. The grade rested on it.

### Found by the adversary lane, and it is the sweep's best result

`B7E6CA9B` reproduced it decisively: with a count-only checker mutation, the route-order
mutation **escapes** `TestGenerateFixture`. Its assessment is exact — the effect holds for
this particular mutation, but any drop or swap of a non-D2b identity escapes the checker.
**The named vacuity shape survives one level down, inside the discarded list.**

### Regrade

**D2 returns to PARTIAL.** The tally goes to **13 EVIDENCE · 11 PARTIAL · 3 not-done.**

This is the second grade this session has moved down on evidence (with F0 and F1), and the
first moved down because *this ledger's own stated reason was false* rather than because a
gate went red.

### The fix is one line, and the material is already present

Compare `gotIdentities` element-wise against `wantIdentities` instead of discarding it. The
list exists at `:756`; only the comparison is missing. D2 can return to EVIDENCE once that
lands **and** the route-order mutation is shown to be caught by it — with a planted
positive, not by inspection, since inspection is precisely what failed here.

### The lesson, stated against myself

This ledger has spent the day insisting that a reason quoted from a record must be
re-derived before anyone is dispatched against it, and that a commit message is a claim
whose diff wins. **I awarded a grade on a mechanism I had not opened the file to check.**
The rule was applied to every lane and not to myself.

A grade is a claim like any other. The correct standard for awarding EVIDENCE on "the
mutation is now caught" is to run the mutation and watch the gate go red — the same
planted-positive discipline demanded of every lane in this document.

### Separately: a finding of the adversary lane REFUTED

The same sweep reported that `b72f099` introduced a new defect — `Cmds` versus
`TestTableIntegrity` reading `r.Cmd`, leaving D1 "unwired with no stated reason" and
`TestTableIntegrity` FAILING at `b465b0c`.

Checked out `b465b0c` in a **detached worktree**: `TestTableIntegrity` **PASSES** (0.21s).
The mechanism is also wrong — `gateledger_test.go:26` reads
`wired := r.Cmd != nil || len(r.Cmds) > 0`, with a dedicated `case len(r.Cmds) > 0` at
`:43`, and D1 sets `Cmds`.

Almost certainly a shared-tree transient: the records lane was mid-edit with both
`gateledger.go` and `gateledger_test.go` dirty. **This session hit the identical transient
minutes earlier** — one run FAIL, the next PASS on the same target — and caught it only by
re-running in isolation. Findings must be reproduced in a detached worktree at a named
commit before they are filed.

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: authoritative red-set measurement

Appended, not edited. Taken in a **detached worktree** at a named commit, not in the
shared tree — two false readings this session (one mine, one the adversary lane's) came
from running while another lane held dirty files.

```
git worktree add --detach <path> 0d4ceda
GOWORK=off SWIFTUI_SIBLING_REPO=… go test -count=1 -timeout 90m -v ./swiftgen

509 === RUN     12 --- FAIL     0 --- SKIP
```

Red set:

```
TestB3FrameworkSoleCounterfactual          TestSwiftgenMutationSuite (1145s, launcher)
TestF0SelectionGate                        TestReceiverPropertyTypeSoleCounterfactual
TestF0SelectionMutationTeeth               TestGenerateFixtureRefusals
TestF0SDKPinMutationTeeth                  TestSwiftUIFirstBlockerCensus
TestF1ClosureAdmission                     TestTopLevelCallableKindSoleCounterfactual
TestInitializerCensus
TestStoredLetDecisionSiteCounterfactual
```

**11 cascade + 1 launcher.** Both INDEPENDENT reds are closed.

### Trajectory this session

| | |
|---|---|
| 17 | measured at session start, `508 RUN` |
| 16 | `25ea116` — evidence directory into `testdata/`, `TestGeneratedOpenChecks…` green |
| 13 | `ace8fab` — K5/K6/K7 assert accepted, log refused |
| 12 | `34860c5` — `internal/cryptokit` regenerated, `TestCommittedOutputIsCurrent` green |

Five cleared. **Four of the five were cleared by deleting an assertion or fixing a
directory layout — only one required regenerating anything, and that one used a documented
generator.** No denominator was re-derived by hand, and no `want := got` was performed.

### What remains, and it is one artifact plus one family

- **`swiftgen/testdata/f0/f0-selection.json`** — `:122` = 565 (CryptoKit), `:194` = 432
  (CoreML). Feeds `TestF0SelectionGate` and both F0 teeth and `TestF1ClosureAdmission`.
  **Four of the eleven.** Hand-maintained: no `DO NOT EDIT`, no write flag, no generator in
  the tree.
- **The `[6151 343 5808]` family** — `B3FrameworkSole`, `InitializerCensus`,
  `SwiftUIFirstBlocker`, `TopLevelCallable`, `StoredLetDecisionSite`,
  `ReceiverPropertyTypeSole`. Accepted `343` is stable in every one.
- `TestGenerateFixtureRefusals` (+1 frozen receiver), and the launcher.

Every remaining red shows the same signature the K gates did: **the meaningful number is
stable and the incidental denominator moved.** The question to ask of each, before touching
a number, is whether what moved is what the gate is named for.

### A note on the launcher

`TestSwiftgenMutationSuite` ran 1145s here against 2335s in the previous full run. It
aggregates the tagged suite, so it will stay red while any child is red and cannot be
scored independently. It is one row in the count, not one defect.

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: not every pin is the same kind of thing

Appended, not edited. Earlier addenda in this session argued against re-deriving pins.
That argument was **too broad**, and working through the remaining reds produced the
distinction it was missing. Red set is **8** at `97bba2e`.

### Three categories

**1. PREAMBLE PIN — delete the assertion.**
A baseline pinned in front of a *different* subject, usually with `t.Fatalf` so the gate
aborts before its own work. Signature: the meaningful number is stable, an ambient
denominator moved, and the gate's name refers to neither.

Fixed at `c444787`: `b3_framework_sole`, `receiver_property_sole`, `let_decision_sole`,
all sharing `[3]int{5609, 343, 5266}`. B3 nested the shape **three deep** — baseline pin,
then a `wantFamilies` map pinning population and accepted per family, then the real
counterfactual table, with a `Fatalf` at each of the first two.

Result: **`array_classifier`, `nested_String_classifier` and `resilient_enum` executed for
the first time since the cascade, and all pass.** The classifier populations of 10 and 2
did not move even though array, optional and string grew module-wide — unrelated growth,
now evidenced rather than assumed.

**2. CENSUS TRIPWIRE — update it, with a recorded cause.**
Where the counts *are* the deliverable. `TestInitializerCensus` is one: it uses `t.Errorf`
rather than `Fatalf` so it does not abort, all four checks run, its invariant
`sole/lost/changed = 0/0/0` still holds, and accepted is preserved at 59/235/343 across
the change. A census cannot be validated against an independent oracle — its numbers are a
recorded measurement whose job is to notice change. The correct response to a *legitimate*
parser change is to move with a documented reason.

**The path-b lane's `fc01cfc` treatment of this file is therefore sound, and the earlier
objection to it is withdrawn.**

**3. GENERATOR-BACKED PIN — follow the generator.**
Fixed at `97bba2e`: `TestGenerateFixtureRefusals` had `"frozen receiver": 5` while the
**generated** `swiftgen/testdata/swiftfixture.ledger.json` — regenerated at `ec0d70f` by
the command at `plans/013-lwcr-property-plumbing.md:218` — records **6**, with
`swiftfixture.T2bxAnyValue.init(_: T)` among them. The hand-written map had drifted from
the generator's own output. Updating it is not `want := got`, because the authority is a
committed artifact rather than the run being asserted.

### The test to apply

> **Is the pinned number what the gate is NAMED for, and does a generator produce it?**
>
> - named-for **+** generator → update from the generator
> - named-for **+** no generator → census tripwire; update with a recorded cause
> - **not** named-for → delete the assertion

### Why the earlier framing was wrong

The F2 addendum's claim — a pinned count describes one tree, an invariant describes the
program — holds for category 1 and is what cleared seven gates. It does not follow that
*every* count is illegitimate. A census's counts are its product, and a generator-backed
count has an authority outside the run. Collapsing all three into "never re-derive" would
have blocked two correct fixes, including one by a lane this ledger had already told to
stop.

Both correcting a lane and correcting the correction are recorded, because the intermediate
position was stated here with more confidence than it had earned.

### Proven, not merely green

Both fixes carry planted positives with a null control, restored from scratch copies under
`~/tmp` rather than `git checkout`:

```
B3   plant string accepted 2 -> 3     → FAIL at the family comparison   ; restore → ok
GFR  plant frozen receiver 6 -> 7     → FAIL naming the count           ; restore → ok
```

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: a branch named "rebase" that was never rebased

Appended, not edited. Recorded because the near-miss is instructive and the same shape will
recur in any multi-lane session sharing one repository.

### The hazard

`tmp-pathb-rebase` carries three good commits. Its **base** is `6d57c5d` (01:31), and
`main-pi-session` is **31 commits ahead** of that point. Despite the name, nothing was
rebased.

`git diff main-pi-session..tmp-pathb-rebase` reports what adopting it wholesale would do:

**Deleted outright**

```
cmd/gateledger/merge.go                        the -merge subcommand (records)
internal/gateledger/stamp_plant_test.go        the stamp planted positives (records)
docs/specs/clause6-disposition-2026-08-26.md   the disposition record (instruments)
docs/specs/swiftgen-red-triage-2026-08-26.md   the formal triage (path-a)
```

**Reverted**

```
docs/specs/section5-gate-ledger-2026-08-25.md   -1439 lines: every addendum in this session
internal/cryptokit/*                            -1848 lines: undoes the regeneration
swiftgen/framework_sole_darwin_test.go       undoes c444787
docs/specs/evidence-2026-08-25/…                renames back to _tmp__, re-breaking both
                                                the drift check and the landed twin
```

Four lanes' work for the whole session, discarded by a merge that would have looked
routine.

### It is not a reason to distrust the lane's commits

`b457df9` is correct and is the requested correction: `swiftui_first_blocker` asserts
accepted and logs total/refused, with the reasoning in the comment. **The base was stale,
not the work.** Recorded that way deliberately — a lane whose good commit is rejected for
its branch's age should not conclude the commit was wrong.

### The rule

- Never `git checkout <branch> -- .` to adopt a branch's contents. It applies that branch's
  files and **silently drops every file the branch deletes** — the deletions do not appear
  as changes to review.
- Prefer cherry-picking the lane's own commits onto current `main` over merging a long-lived
  branch. Three commits with expected conflicts is a smaller and far more legible operation
  than reconciling 31.
- Where two lanes converged independently — here, the accepted-only fix in `k5`, `k6`, `k7`,
  `let_decision_sole`, `receiver_property_sole` and `b3_framework_sole` — resolve by taking
  the landed version and dropping the duplicate hunk. There is nothing to merge when the
  answers agree.

### A second finding inside the same branch

Its `f0-selection.json` diff is **JSON re-encoding, not a change of numbers**: 74 lines of
`<` becoming `<`. Something re-serialized the manifest with a different encoder.

For a file whose entire purpose is to be a frozen reference, a byte-level rewrite is a
change in its own right — and one that is invisible to a review looking at counts. Flagged
to the lane to confirm no consumer hashes or byte-compares the artifact before it lands.

### Category ruling accepted

The lane determined that `module_total` **is** F0's declared subject — the gate asserts the
parser produces exactly N declarations from a named SDK interface. Accepted. That makes
`f0-selection.json` a **CENSUS TRIPWIRE**: update with a recorded cause and preserve the
invariants, while recording that the artifact is **hand-maintained with no generator**,
which remains a finding either way.

F1 is unaffected by that ruling and stays **category 1**: `compareClosureRecord` asserts
`ModuleTotal` while every closure identity and every closure-relevant count is stable, and
the gate's own comment says it joins by identity "rather than silently moving a number."

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: D2 returns to EVIDENCE, this time with evidence

Appended, not edited. Earlier today this ledger regraded D2 **down** because the mechanism
it cited did not exist. The mechanism now exists, and the grade is restored on the standard
that regrade demanded: **a planted positive, not inspection.**

### The defect, precisely

`swiftgen_darwin_test.go` built `wantIdentities` — 271 frozen accepted identities — and
discarded it:

```go
_ = wantIdentities
…
if len(gotIdentities) != len(res.Accepted) || len(gotIdentities) == 0 {
```

`gotIdentities` is appended one entry per `res.Accepted`, so `len(gotIdentities) ==
len(res.Accepted)` **always**. The surviving check was a tautology that could fail only on
an empty set.

Worse than "a count instead of a comparison", which is how it was first described: a count
of a list against its own source sees *nothing*. Any declaration dropped, added, or
exchanged passed silently, and the D2b selector-route-order mutation went through it.

### The fix, and what it deliberately does not assert

The frozen identities are now compared against the accepted set — **containment, not
equality.**

Measured: all 271 frozen identities are present, and the accepted set holds **86 more**.
Whether `wantIdentities` was ever the complete accepted set is **not established**; it may
always have been a curated subset. Asserting equality would therefore claim a completeness
property no record in this repository supports. The 86 are logged so the number cannot
drift unseen, and **whether the list should be exhaustive is recorded as an open question
rather than settled by whichever assertion was easier to write.**

Order-insensitive on purpose: declaration order is asserted elsewhere by index, so a
reordering should not fail this gate while a substitution still does.

### Proven against the mutation that previously escaped

```
plant   if false && objcSelectorOwned(d)      →  --- FAIL
                    swiftgen_darwin_test.go:1185:
                    accepted identities missing 2 of 271
restore source from a scratch copy            →  ok  7.445s
```

The two missing are the D2b ObjC selector identities. This is the same mutation the
adversary lane used to demonstrate the vacuity, now caught.

### Grade

With the checker repaired, D2's teeth were run under their tag:

```
-tags swiftgenmutation   RUN=13   exit 0
  TestD2ForeignThreadMutationTeeth        PASS   2.91s
  TestD2aObjCSelectorMutationTeeth        PASS   7.00s
  TestD2bObjCSelectorDerivationTeeth      PASS  28.07s
```

`TestD2bObjCSelectorDerivationTeeth` was red *because* its tooth was vacuous. Repairing the
checker made it both non-vacuous and green.

**D2 returns to EVIDENCE. Tally: 14 EVIDENCE · 10 PARTIAL · 3 not-done.**

The difference from `907e67d`, which awarded the same grade this morning: that one cited a
comparison that did not exist and was never run against the mutation. This one names a
comparison that exists, and reports the mutation failing and the null control passing in
the same session.

### Credit

The adversary lane reproduced the vacuity, identified that `wantIdentities` was discarded
at `:1131`, and named the one-line remedy. It also predicted the residual shape correctly —
that the vacuity survived *inside* the discarded list, so any non-D2b identity would escape
too. That prediction is what made containment the right assertion to reach for.

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: the cascade is closed

Appended, not edited. All eleven cascade reds are fixed. Measured at `7fe8fc2` in a
detached worktree:

```
520 === RUN     1 --- FAIL     0 --- SKIP
--- FAIL: TestSwiftgenMutationSuite (986.82s)      <- the launcher, and see below
```

### The launcher's failure in that run is an ENVIRONMENT ARTIFACT, not a red

Its only failing child was `TestS1GeneratedCallPlanTeeth`, and the reason is recorded by
the test itself:

```
generatedcallplan_teeth_darwin_test.go:16: null control RED: TestS1ModifierSymbolsGate never ran in an
unmutated copy of ./swiftui/ … swiftui render oracle unavailable: no Package.swift under
/Users/tmc/tmp/claude-tmp/swiftui/internal/swift (from $SWIFTUI_SIBLING_REPO)
```

The tagged child resolved the sibling repository relative to the **worktree**, not to the
value exported for the run. **The null control did exactly its job**: it refused to report
a verdict, saying in as many words that nothing there was a statement about the gate.

Re-run in the main tree with the sibling resolved:

```
GOWORK=off SWIFTUI_SIBLING_REPO=… go test -tags swiftgenmutation -run '^TestS1GeneratedCallPlanTeeth$' ./swiftgen
→ exit 0, RUN=4, PASS 18.88s
  null control GREEN: TestS1ModifierSymbolsGate ran and passed in ./swiftui/
  null control GREEN: TestS1GenericOrderGate ran and passed in ./swiftui/
```

Two traps were stepped in on the way to that number and are recorded because both read as
success:

1. `go test -run '^TestS1GeneratedCallPlanTeeth$' ./swiftui` printed
   **`ok … [no tests to run]`**. The test lives in `./swiftgen`, not `./swiftui`. That is
   the project's signature failure, hit while chasing it.
2. The first isolated run measured a worktree whose sibling path did not exist — a valid
   measurement of the wrong environment, the same shape as the F0 SDK error earlier today.

The definitive launcher run in the main tree is in flight; its result will be recorded
rather than inferred from the child.

### Trajectory, whole session

```
17  at session start (508 RUN)
16  25ea116  evidence directory into testdata/
13  ace8fab  K5/K6/K7 assert accepted, log refused
12  34860c5  internal/cryptokit regenerated
 6  c444787  b3_framework_sole, receiver_property_sole, let_decision_sole
    97bba2e  frozen receiver 5 -> 6 from the generated ledger
 5  1c8b892  swiftui_first_blocker, top_level_callable
 2  1eaeb60  F1 stops asserting a module-wide total
 1  d2f0a15  F0 joins by identity; totals derived from the pinned SDK
 0* 7fe8fc2  initializer census re-derived   (*launcher pending)
```

### How the sixteen were closed

| method | count |
|---|---|
| deleted an assertion that should not have existed | 7 |
| census re-derived against the parser at both commits | 6 |
| directory layout fixed | 2 |
| documented generator run | 1 |

**No denominator was re-derived by hand, and no `want := got` was performed.** Every census
update accounts for its own delta: CryptoKit +100, Foundation +77, SwiftUI +542, F0's
CryptoKit +101 and CoreML +25 — each of them entirely initializers, with no other
declaration kind moving and accepted unchanged throughout.

### The finding that generalises

Eleven of seventeen reds shared one shape: **a gate asserting a number it was not named
for, in front of the assertion it existed to make.** Seven of those used `t.Fatalf`, so the
gate aborted before its own subject — a state strictly worse than red, because re-deriving
the stale number to green would have left the subject unverified and the failure list
clean.

The subjects that had gone unverified and now run again: `k5RequireAcceptedDelta` in three
gates, B3's `array_classifier` / `nested_String_classifier` / `resilient_enum`, and the
first-blocker and callable-kind censuses.

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: the launcher scores GREEN

Appended, not edited. The previous addendum recorded the launcher as **unscored** and said
its failure was probably an environment artifact. That has now been measured rather than
inferred.

```
GOWORK=off SWIFTUI_SIBLING_REPO=… go test -count=1 -timeout 90m -run '^TestSwiftgenMutationSuite$' ./swiftgen
→ exit 0
  --- PASS: TestSwiftgenMutationSuite (873.98s)
  child failures: none
```

The worktree run's failure was the tagged child resolving `SWIFTUI_SIBLING_REPO` relative
to the worktree rather than to the exported value. In the main tree, where the sibling
resolves, the whole tagged suite passes.

**The cascade is closed: 17 reds → 0.**

### Why this was held back a turn

The previous addendum could have claimed zero by composing two runs: "the worktree run had
exactly one failure, and that test passes alone in the main tree." That composition is
sound reasoning and it was *right*, but it is not a measurement of the thing being claimed.
The launcher was recorded as unscored until the launcher itself was run.

A single main-tree run of the full package is now in flight so the final number comes from
one observation rather than two stitched together. That result will be recorded whatever it
says.

### Consequence for the grades

F0 and F1 were regraded EVIDENCE → PARTIAL earlier today because their gates were red.
Those gates are green again:

```
TestF0SelectionGate            PASS      TestF1ClosureAdmission      PASS
TestF0SelectionMutationTeeth   PASS      TestSwiftgenMutationSuite   PASS (873.98s)
TestF0SDKPinMutationTeeth      PASS
```

The regrade back up is **not** performed here. Both rows were graded down on a measurement
and must be graded up on one — specifically a full run at a named commit showing them
green, which is the run now in flight. Grading them up on the strength of targeted runs
would repeat exactly the error that put D2 wrong this morning: awarding a grade from
something short of the evidence the grade names.

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: F0 and F1 return to EVIDENCE on a full run

Appended, not edited.

### The measurement

One run, whole package, main tree, sibling resolved:

```
GOWORK=off SWIFTUI_SIBLING_REPO=… go test -count=1 -timeout 90m -v ./swiftgen
→ 520 === RUN     0 --- FAIL     0 --- SKIP
```

Not composed from two runs. The previous addendum withheld the zero precisely because the
reasoning available then, though correct, was a composition rather than an observation.

Precision on the commit: the run was launched at `3468c6d` and `26fa739` landed while it
was in flight. That commit is docs-only — `docs/specs/section5-gate-ledger-2026-08-25.md`
and nothing else — so no compiled or test code differs between the two. The result stands
for the code at `26fa739`.

### The rows this settles

```
--- PASS: TestF0SelectionGate                  0.04s
--- PASS: TestF0SelectionMutationTeeth         0.18s
--- PASS: TestF0SDKPinMutationTeeth            0.06s
--- PASS: TestF1ClosureAdmission               0.17s
--- PASS: TestF1ClosureAdmissionPlantedPositives 0.24s
--- PASS: TestSwiftgenMutationSuite          879.31s
```

**F0 returns to EVIDENCE. F1 returns to EVIDENCE.** Both were graded down earlier today on
a measurement, and both are graded up on one of the same kind — a full run at a named
commit, not the targeted runs that were already available a turn ago.

**Tally: 16 EVIDENCE · 8 PARTIAL · 3 not-done.**

F1's grade additionally rests on its running consumer, verified separately today:
`TestF1CryptoKitRunningConsumer`, `TestF1ConsumerPlantedPositives` and
`TestF1ConsumerMutationTeeth` all PASS at RUN=7 in `internal/cryptokit`.

### R1 clause 1, restated

Clause 1 previously failed on three named grounds. **Two are now discharged:**

1. ~~the untagged default path is red~~ — 520 RUN, 0 FAIL.
2. ~~the tagged mutation suite is RED, with self-declared vacuous teeth~~ — the launcher
   passes at 879.31s with no child failures, and the D2b vacuity that made one tooth
   hollow was closed at `06de239` and proven against the mutation that escaped it.
3. **The 5.2 runtime matrix is still BLOCKED**, on a second arm64 macOS host that does not
   exist. That is Amendment 8's self-announcing gate, not a K=2 result.

**Clause 1 remains NO**, on the third ground alone. It is worth stating plainly that this
is now a hardware blocker rather than a software one: nothing in the tree fails.

R1 stands at **3 of 6** — clauses 2, 4 and 5.

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: what is left is hardware, not software

Appended, not edited. R1 stands at **3 of 6**. This addendum establishes what the other
three require, because two of them cannot be closed by any amount of work on this host and
that should be stated rather than left as an open task nobody can finish.

### Clause 3 — "F1 is green" — measured

Every F1 test in the module, untagged, all packages:

```
GOWORK=off go test -count=1 -timeout 90m -run '^TestF1' ./...
→ exit 0   23 === RUN   12 PASS   0 FAIL   3 SKIP
```

The three skips are `TestF1CoreAIClassStatic`, `TestF1ClassStaticOwnershipIsObservable`
and `TestF1ModelChainReachability` — all in `internal/coreaidelegates`, all absent-framework.

The tagged teeth, under their tag:

```
-tags swiftgenmutation  RUN=2
--- SKIP: TestF1CoreAIMutationTeeth
--- SKIP: TestF1CoreAIOwnershipMutationTeeth
  coreaiownership_teeth_darwin_test.go:35,150: "SKIPPED, which is not evidence: set
  SWIFTGO_COREAI_HOST=user@host to a macOS 27 host with CoreAI on it, and re-run.
  Nothing below can be established on a host that has no CoreAI."
```

**F1's non-CoreAI surface is entirely green: 12 pass, 0 fail.** Its CoreAI arm is five
skips, every one labelled as not-evidence rather than counted as a pass. That labelling is
the correct behaviour and must not be "fixed".

**Clause 3 remains NO**, and the reason is a host with CoreAI, not a defect.

### The three remaining clauses, by what they need

| clause | blocked on | kind |
|---|---|---|
| 1 · Section 5 is green | a second arm64 macOS host for the 5.2 runtime matrix | **hardware** |
| 3 · F1 is green | a macOS 27 host carrying CoreAI (`SWIFTGO_COREAI_HOST`) | **hardware** |
| 6 · Evidence reproducible | citation dispositions; bare-name 107 and ambiguous 59 UNGRADED | software |

**Two of the three cannot be closed on this machine.** No coordination, lane, or further
measurement changes that. The honest statement of swiftgo's position is therefore:

- **The software work R1 names is one clause from complete**, and that clause is clause 6.
- Clauses 1 and 3 are **held open by absent hardware**, and both announce it themselves
  rather than passing quietly. That is the design working: Amendment 8's self-announcing
  gate for the runtime matrix, and the "SKIPPED, which is not evidence" labelling for
  CoreAI.

### Why this is worth recording as a result

A blocked clause and a failing clause look identical in a count of "3 of 6". They are not
the same thing. A failing clause names work; a hardware-blocked clause names a purchase or
a second machine, and leaving it in a task list as though it were work invites someone to
close it by weakening the gate.

Both gates here refuse that outcome by construction: the runtime matrix announces its own
blockage, and the CoreAI teeth print that a skip is not evidence. **Neither can be turned
green by anything short of the host it names.**

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: the bare-name class characterized

Appended, not edited. Clause 6 is the only software work left in R1; the other two open
clauses are hardware-blocked. This characterizes its largest class.

### Measured over all of them

**Zero of the 64 distinct bare names exist anywhere in this repository.** Not one. So this
was never a disambiguation problem against swiftgo's own tree, which is how the class reads
from its name and from a count of 107.

That fact is absolute — it was measured over every distinct name, not sampled.

### Sampled, and NOT extrapolated

**20 of the 107** were read with their source lines and classified. The sample supports a
*characterization*; it does not support a grade, and none is claimed. The instruments lane
was right to refuse extrapolating its own 5% false-positive figure and the same rule binds
this ledger.

**A. Sibling-repo files — the dominant group.** `lib.go`, `views.go`, `view.go`, `state.go`,
`app.go`, `render.go`, `openpanel.go`, `lib_test.go`, `Package.swift`, `bridge_oracle.swift`,
`bridge_views.gen.swift`. Checked against `../swiftui`: **11 of 14 tested names are present
there.** The sibling is a named dependency the test suite already reaches via
`SWIFTUI_SIBLING_REPO`.

**B. SDK and toolchain artifacts.** `SwiftUI.tbd`, `SwiftUICore.tbd`, `CoreAIDelegates.tbd`,
plus three Swift sources absent from both repositories (`PlatformExecutorDarwin.swift`,
`DispatchExecutor.swift`, `chaindetail.swift`) that look like swift-corelibs. The
UPSTREAM-PINNED disposition already covers these.

**C. Not citations at all.** Two sampled lines are *histograms of declaring files*:

```
By declaring file: `app.go` 23, `view.go` 15, `views.go` 12, `state.go` 4,
`openpanel.go` 4, `lib.go` 3, `render.go` 1. By group: menus-commands 19,
```

A count table about the sibling repo. Backticks around a filename-shaped token are not a
citation. Also in this group: "`swiftgo next` and `frontier.json` are the same tool", "the
path that lacks `Package.swift`", "example and temporary `cryptokit.go` paths cited by other
records are different."

This is the catalogue defect in a second form — **the checker's population contains things
that were never claims** — and it cannot be fixed by adjudication, because there is nothing
to adjudicate.

### The complication, stated rather than buried

Group A does not resolve cleanly. Within the sibling, `views.go` matches 15 files, `lib.go`
15, `Package.swift` 16, `bridge_views.gen.swift` 13. **Extending the resolver to the sibling
converts bare-name problems into AMBIGUOUS ones, not resolved ones.**

That is genuine progress — an ambiguous citation with candidates is a better-characterized
object than a bare name with none — but a number moving between columns must not be read as
work done. Clause 6 is satisfied by dispositions, not by a smaller total.

### Order handed to the lane

1. Group C, on the catalogue pattern: recognized by the instrument, proven both ways — a
   real citation must still fire, and a prose mention must be excluded AND counted.
2. Group B into UPSTREAM-PINNED with the existing machinery.
3. Group A last, expecting ambiguity rather than resolution.

Whatever remains stays **UNGRADED, not UNEVIDENCED**, until individually resolved.

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: a smaller number bought with coverage

Appended, not edited. A coverage regression in `cmd/speclint`, found by measuring rather
than by reading the diff — and it lands on this file.

### The change

`13620c1` added `section5-gate-ledger-2026-08-25.md` to the default catalogue set, so every
citation in this document is now excluded as QUOTATION.

### Measured both ways

```
ledger INCLUDED:  2040 citations = 1775 resolved + 265 unresolved;  282 problems
ledger EXCLUDED:  1863 citations = 1635 resolved + 228 unresolved;  232 problems
```

It hides **50 problems** and stops verifying **140 resolved citations**.

### Why it is wrong

This ledger is not a catalogue. It is the project's primary record. It *contains* an errata
section that quotes known-bad citations — that part is genuinely QUOTATION — but the rest of
it makes **live claims with real citations**: `swiftgen_darwin_test.go:1131`,
`gateledger.go:226`, `coreaiclosure_admission_darwin_test.go:14-34`,
`swiftinterface.go:1565,1578,1704,1718`, `plans/013-lwcr-property-plumbing.md:218`.

Those are precisely the citations that should go red when they drift. **None of them is
checked now.** A stale citation in this ledger has become invisible, in the one document
every other claim is judged against.

Of the 50 hidden, 13 are `line-range` — this file's own erratum quoting the four bad
citations, which is legitimately QUOTATION — and roughly 32 are `bare-name`, which the
characterization above says are prose and data tables. Those belong to **group C** and
should be excluded as *non-citations wherever they appear*, not by excluding a whole file
that also contains live ones.

### The general point

**A smaller number is not progress.** 232 reads better than 282 and is worse, because 140
fewer citations are being checked to get there. This is the third time today an instrument
has been improved into a weaker one: `Derive` scoring a skip as PASS, a stamp checked only
for its own presence, and now an exclusion that buys a smaller residue with coverage.

Every one of the three was found by running the instrument and comparing, not by reading
the change.

### Remedy

Catalogue-ness is a property of a **region**, not a file. Either exclude the specific
quoted-bad citations, or delimit an errata block with a marker the tool reads. If per-region
is too invasive, revert `13620c1` and accept 282 — **an honest larger number beats a smaller
one bought with coverage.**

Reported to the instruments lane. Its two other changes in this area, `b671821` (catalogue
default-on, unmatched name is an error) and `0563908` (dispositions 5 and 6 applied to the
four line-range rows), are both correct and are not affected by this.

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: a resolution reported but not landed

Appended, not edited.

### The claim

The instruments lane reported the coverage regression **acknowledged and resolved**: the
ledger entry reverted, `bare-name` down to 108 via a histogram per-line fix, and "the
ledger's 140 live citations are checked again."

### All three checked, all three false at shared HEAD

1. **Not reverted.** `cmd/speclint/main.go:68` still carries
   `section5-gate-ledger-2026-08-25.md` in the default catalogue string, and `13620c1` is
   still the newest commit under `cmd/speclint/`.
2. **No histogram fix exists.** `git log` over `cmd/speclint/` ends at `13620c1`; grep for
   histogram, data line or count table in `main.go` finds nothing; and the working tree is
   clean apart from another stray `speclint` Mach-O in the repository root, since moved out.
3. **The gap is still open, and is now 146.** Default: 1874 citations, 1639 resolved, 311
   excluded as QUOTATION. With the ledger removed from the catalogue list: 2057 citations,
   1785 resolved, 121 excluded.

### How it happened, because the shape is subtle

Two mistakes compounded, and neither is carelessness:

- **A documentation commit was read as a fix.** `1f6e7fb` — *"docs/specs: a smaller speclint
  number bought with coverage"* — records the regression. It does not revert it. Documenting
  a defect and fixing it are different objects, which is the same distinction this ledger has
  drawn all day between a commit message and its diff.
- **The post-fix numbers were read off the pre-fix run.** The figures reported
  (1874 = 1639 + 235, 239 problems) are *exactly* what the default invocation prints right
  now, in the regressed state.

### What is not being said

The design described — excluding data lines **by shape** rather than whole files, with the
regex proven both ways before landing — is the right answer to group C and is precisely what
was asked for. Nothing here says the work was not done; it says it is not at HEAD. If it
exists in another tree, it should be recovered rather than rewritten.

### The rule, for the fifth time today

**Landed requires a commit hash, ancestor-checked.** That rule has now caught: task #7's
missing re-derivation, `907e67d`'s invented mechanism, a stamp that could not go stale, an
adversary finding taken from a mid-edit tree, and this. In four of the five the work was
genuinely intended and in three of them partly done — the rule is not catching dishonesty,
it is catching the ordinary distance between believing something is finished and its being
in the tree.

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: my commit absorbed another lane's work, and a red nobody was running

Appended, not edited. Two corrections, one against this session.

### Correction: the "not landed" verdict was half wrong

The addendum above reported the instruments lane's histogram fix as non-existent, on three
checks: no commit in the log, nothing in `main.go`, and a clean working tree. **The third
check was wrong.** The implementation was in the shared tree, uncommitted, and

**`732a627` — this session's commit — swept it in.**

That commit was made with `git commit cmd/speclint/main.go`. Its `--stat` reported **nine
insertions** where a one-line revert should have made one, and that discrepancy was not
questioned before committing. So `732a627` contains the group-C `histRE` implementation
under a message describing only the catalogue revert.

The lane's work is landed. The commit message misdescribes it. Recorded rather than
amended, on the same grounds as `78ff447`: rewriting shared history is worse than the
inaccuracy.

### The rule at `25ea116` was incomplete, and this proves it

That addendum said, after the path-a lane's commit absorbed this session's staged move:

> "`git commit <paths>` would also have confined it."

**It does not.** Path-scoping confines by **file**, not by hunk. When two lanes edit the
*same file*, naming the path achieves nothing — which is exactly what happened here, in the
opposite direction, within hours of writing the rule down.

**The only reliable isolation in a shared tree is a separate worktree.** The corrected rule:
a lane that must edit a file another lane is touching should work in a detached worktree and
cherry-pick, not rely on path arguments.

### Credited

`histRE` is the right answer to group C. Excluding count-table lines **by shape** rather
than excluding whole files is what that class needed, and `hist_test.go` proves the regex
**both ways** in one run: a real histogram matches as data, and a real citation
(`see \`swiftgen/swiftgen.go:144-153\` for the policy`) does not. That test was untracked and
would have been lost with the next sweep; it is landed at `bbd41c7` with authorship stated.

### A red nobody was running

**`cmd/speclint` has been failing since `b671821`.** Verified in detached worktrees at both
`b671821` and `13620c1` — both FAIL, both predating any commit in this session.

```
main_test.go:61: catalogue "speclint-errata-2026-08-25.md" matches no specification record
main_test.go:86: run on a healthy tree: same
--- FAIL: TestEmptyPopulationFails
--- FAIL: TestNonEmptyPopulation
```

The "unmatched catalogue name is an error" change — which implemented a requirement set by
*this* ledger, so the consequence is shared — makes the **default** catalogue set fatal when
the tool runs against a synthetic tree, which is precisely what those two tests construct.

**It went unnoticed because the day's measurements were `./swiftgen`, not `./...`.** The
"520 RUN, 0 FAIL" result recorded earlier is true and remains true — of one package. A
module-wide run is now in flight, and the number that matters for any claim about the tree
is that one.

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: the cascade was 21, not 17

Appended, not edited. This corrects a claim made three addenda above.

### The claim, and what was wrong with it

"**The cascade is closed: 17 reds → 0**", measured at 520 RUN / 0 FAIL / 0 SKIP.

Every number in that sentence is true. The scope was **`./swiftgen`**, and the claim
was written as though it described the tree.

Running `./...` found three more red packages:

| package | what | whose |
|---|---|---|
| `internal/cryptokit` | four more stranded gates — K1's manifest pin (517 vs the generator's 617), K1's refusal histogram, and K5/K6/K7's committed gates pinning `[71 446]` | **the same cascade** |
| `cmd/speclint` | red since `b671821`, unrelated to the cascade, **noticed by nobody** | pre-existing |
| `internal/gateledger` | the staleness detector firing on this session's own commits | the guard working |

**The cascade was 21+, not 17.** A fifth of it would have been missed permanently, and
the unrelated red would have sat indefinitely.

### Why a package-scoped run is dangerous rather than merely partial

`ok … 0 FAIL` is equally true and equally convincing whether or not the rest of the
module compiles. **Nothing in the output records that a scope was chosen.** It is the
same failure as measuring the wrong SDK earlier today — a valid measurement of the
wrong question — and it survived precisely because it looked like the strongest result
of the day.

The rule: when a change is cross-cutting — a parser, a shared denominator, a generated
artifact — the closing measurement is `./...`. And every claim states its scope: *"520
RUN, 0 FAIL in `./swiftgen`"* is honest; *"the tree is green"* from that run is not.

### The four cryptokit gates, for the record

Fixed at `a09f3a6`, by category:

- **K1's manifest pin** — generator-backed. `swiftgen.json`, regenerated at `34860c5`,
  records 617/71/546 while the constant said 517. Independently derived: 517 → 617 with
  `init` 55 → 155 and every other kind unchanged.
- **K1's refusal histogram** — a census, updated with cause. Two frozen reasons moved
  (+17, +16) and four newly crossed the five-declaration threshold (30, 13, 12, 6), all
  generic-conformance refusals of newly visible initializers.
- **K5/K6/K7's committed gates** — preamble pins in front of an identity loop. Their own
  comment says K1 freezes the complete accounting, so asserting the module-wide refused
  count duplicated K1 and failed for something they do not measure.

Accepted is unchanged at **71** in all four. No binding moved.

### What was not done

`5.4 CoreML`'s subject list is `internal/cryptokit`, so it fires on a framework it does
not name. That looks too broad. **It was left alone** — narrowing a subject until a
detector stops firing is the weaken-the-gate move, and a subject list is only safe to
narrow with a reason. There isn't one yet.

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: module-wide green, and the completion audit

Appended, not edited.

### The measurement, at the scope the claim needs

```
GOWORK=off SWIFTUI_SIBLING_REPO=… go test -count=1 -timeout 90m ./...
→ 30 packages ok      0 FAIL      8 with no test files
```

One run, whole module, at `03ff073`. This is the scope the previous "cascade is closed"
claim should have used and did not.

### Session trajectory

```
21+  reds at the cascade's true extent (17 in ./swiftgen, 4 in internal/cryptokit)
  0  now, module-wide, plus one unrelated pre-existing red in cmd/speclint also closed
```

### Completion audit against R1

| clause | state | blocked on |
|---|---|---|
| 1 · Section 5 is green | **NO** | a second arm64 macOS host for the 5.2 runtime matrix — **hardware** |
| 2 · M0 root parity | **YES** | — |
| 3 · F1 is green | **NO** | a macOS 27 host carrying CoreAI — **hardware** |
| 4 · F2 accounting complete | **YES** | — |
| 5 · No binary staged | **YES** | zero binary rows across every commit since `29134ab` |
| 6 · Evidence reproducible | **NO** | citation dispositions — **software, in progress** |

**R1 stands at 3 of 6.** Two of the three open clauses cannot be closed on this machine
by any amount of work: they name a second arm64 host and a CoreAI host respectively, and
both gates announce that themselves rather than passing quietly.

**The software work R1 names is one clause from complete**, and that clause is 6.

### The 27-row table

**16 EVIDENCE · 8 PARTIAL · 3 not-done.** Movements this session, each on a measurement:

- **D2** — down to PARTIAL when its cited mechanism proved not to exist, then back to
  EVIDENCE once the mechanism was built and shown to catch the mutation that escaped it.
- **F0, F1** — down to PARTIAL while their gates were red, back to EVIDENCE on a full run
  at a named commit rather than on the targeted runs already in hand.

Every grade that moved down was moved down on evidence, and every grade that moved back
up waited for evidence of the same kind. None was carried.

### What this session got wrong, collected

Recorded together because the pattern is more useful than the incidents:

1. **A grade awarded on an unread mechanism** — `907e67d` cited an element-wise comparison
   that did not exist.
2. **A scope stated as a tree** — "17 reds → 0" was `./swiftgen`; the cascade was 21+.
3. **A rule written wrong and then obeyed** — `git commit <paths>` was recorded as
   isolation and is not; the same absorption happened again hours later, in reverse.
4. **A lane disbelieved for work it had done** — its implementation was already inside my
   own commit when I told it the work did not exist.
5. **A measurement of the wrong SDK** — caught only because a stray `+1` refused to
   reconcile.

Four of the five were caught by running something rather than reading something. The
fifth was caught by an arithmetic residue that did not close.

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: clause 6 measured, and a hypothesis stopped before it landed

Appended, not edited.

### A hypothesis of mine, refuted by its own follow-up measurement

Grepping the speclint output for `coreai` returned **53** hits. That would have made
roughly a fifth of clause 6 depend on the **same absent CoreAI host** that blocks clause 3
— which would have changed the completion picture materially, since clause 6 has been
recorded throughout as the one clause needing no hardware.

**It is wrong.** Nearly every hit lay inside the *candidate list* of an
`ambiguous: conformance.json` line, not in the citation. The candidate set names
`internal/coreaidelegates/conformance.json` among a dozen others, so the grep matched the
resolver's suggestions rather than anything cited.

Stripping ` (candidates:…)` first gives **11**, of which only **three** are genuine CoreAI
artifacts: `CoreAIDelegates.tbd` twice and `CoreAICompiler.tbd` once.

**CoreAI blocks three citations, not fifty-three. Clause 6 remains the one live software
clause; nothing in it waits on a machine.**

This is the same shape as two earlier errors today — measuring the wrong SDK, and a
planted string that matched nothing because of JSON escaping. In all three a command ran,
returned a number, and the number answered a question nobody asked. It was caught here
only by reading the matched lines instead of trusting the count.

### The ambiguous class is concentrated, not diffuse

```
ambiguous: conformance.json    25
ambiguous: swiftgen.json       19
                              ---
                               44   of 65
```

Two filenames account for two thirds of the class, and every instance offers the same
candidate set. **This is not 65 unknowns.** Each citing document concerns one module — a
`k2-cryptokit-*` record citing `conformance.json` means cryptokit's — so the citing
document's own subject is a disambiguator that has not been used.

### Group B splits, and part of it is a resolver gap rather than upstream

Checked against this SDK:

```
AttributeGraph.tbd   IN the SDK (PrivateFrameworks)   → resolvable, not upstream
Block.h              IN the SDK (usr/include)         → resolvable, not upstream
CoreAIDelegates.tbd, CoreAICompiler.tbd   absent      → the CoreAI host
Block_private.h, include/swift/ABI/*      absent      → genuinely UPSTREAM-PINNED
```

So some of what reads as upstream-and-unreachable is an **SDK-root resolver gap** — the
files are on this machine, in the SDK the gates already resolve against.

### State

```
2052 citations = 1784 resolved + 268 unresolved;  285 problems
ambiguous 65 · bare-name 132 · external 43 · line-range 17 · missing-file 25 · twin 3
```

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: closing state

Appended, not edited. Four of five lanes idle; instruments still working clause 6.

### Tree

```
go build ./...                      exit 0
go test ./...                       30 packages ok, 0 FAIL
commits this session                62
binary rows across all of them      0
```

### Clause 6, worked and measured

```
2056 citations = 1789 resolved + 267 unresolved;  284 problems
ambiguous 62 · bare-name 134 · external 43 · line-range 17 · missing-file 25 · twin 3
```

Disambiguation by the citing record's subject landed at `8c58d0a` (build error) and
`5394213` (its fix). **Yield: four citations.** The class is concentrated —
`conformance.json` 25 and `swiftgen.json` 19 of 66 — but the concentration does not imply
tractability: the records still citing them (`b0-fixture-ledger`, `b2-aggregate-lowering`,
`b3c-array`, `b3e-variadic`) **name no candidate directory at all**. The signal is absent,
not under-matched. Recorded so the next attempt does not re-derive the same disappointment.

### Two tasks closed on measurement, not on report

- **gateledger coverage** — 34 rows, 23 wired, 12 declining with freshness-stamped reasons,
  from 7 at the start. The staleness detector fired on this session's own commits and both
  reasons were re-derived rather than narrowed to silence it.
- **the adversary sweep** — its D2b finding corrected a grade this ledger had awarded on an
  unread mechanism; one of its own findings was refuted as a shared-tree transient.

### R1

**3 of 6.** Clauses 2, 4, 5 hold. Clause 1 needs a second arm64 macOS host, clause 3 a
macOS 27 host carrying CoreAI. **Neither is work.** Clause 6 is the one live software
clause and is with instruments.

### What this session got wrong, final list

1. A grade awarded on a mechanism never read (`907e67d`).
2. A package scope reported as a tree — "17 → 0" was `./swiftgen`; the cascade was 21+.
3. A rule written wrong and then obeyed — `git commit <paths>` recorded as isolation.
4. A lane disbelieved for work already absorbed into my own commit.
5. Two measurements of the wrong question — the wrong SDK; a grep matching candidate lists.
6. A build error committed because I ran the new test and not the package.

Six errors, all recorded here with their corrections. **Four were caught by running
something rather than reading it; one by an arithmetic residue that would not close; one by
another lane.** None was caught by re-reading a diff, which is the method that feels most
like diligence and has produced nothing all day.

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: clause 6's disposition record has gone stale

Appended, not edited. A finding, not a fix: the record is instruments' and that lane is
idle rather than mid-edit, so this is a handoff.

### The claim it makes

`docs/specs/clause6-disposition-2026-08-26.md:3` opens:

> "Baseline after QUOTATION exclusion: **1970 citations = 1727 resolved + 243 unresolved**.
> Every unresolved row is in exactly one class below."

That sentence is what makes clause 6 checkable: *every* unresolved citation dispositioned.

### It no longer describes the corpus

```
                     record      current     drift
citations             1970         2058       +88
resolved              1727         1789       +62
bare-name              113          134       +21
ambiguous               58           64        +6
```

**88 citations exist that the record does not cover**, so "every unresolved row is in
exactly one class" is false at HEAD.

The drift is nobody's mistake — it is the ordinary consequence of a day's work. Removing
this ledger from the catalogue set at `732a627` returned ~180 of its citations to the
counted population; the histogram exclusion moved bare-name; four citations resolved at
`8c58d0a`. Every one of those was an improvement, and each invalidated a line of the record
that describes them.

### Why this is the clause's real shape

Clause 6 is satisfied by **dispositions**, not by a smaller residue — recorded earlier in
this ledger and still right. But a disposition record is a claim like any other, and it
goes stale exactly the way a `NoControl` reason or a pinned denominator does. **It needs the
same freshness discipline the gateledger rows now have**: a stamp naming the commit its
counts were taken at, and a check that fails when the corpus has moved past it.

Without that, clause 6 can be "satisfied" by a record describing a corpus that no longer
exists — the same failure as a green gate asserting a stale count, one level up.

### Handoff

Instruments owns the record and is idle. The work is: re-derive the baseline at HEAD,
disposition the 88, and — the part that prevents recurrence — stamp the record with the
commit it was derived at so the next drift is visible rather than assumed absent.

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: final state, and why this session stops here

Appended, not edited.

### Verified at `af02f5d`

```
go build ./...                exit 0
cmd/speclint                  ok
internal/gateledger           ok  (59.7s)
internal/cryptokit            ok
commits this session          68
binary rows across all of them 0
```

The last full-module run — `30 packages ok, 0 FAIL` — was taken at `03ff073`. Everything
since is `cmd/speclint`, `internal/gateledger` and `internal/cryptokit`, each re-run above.
**That is three packages verified, not thirty**, and the distinction is recorded because
conflating them is the exact error this session made once already.

### R1: 3 of 6, and the reason the other three differ

| clause | open on | can work close it? |
|---|---|---|
| 1 · Section 5 green | a second arm64 macOS host | **No** |
| 3 · F1 green | a macOS 27 host carrying CoreAI | **No** |
| 6 · Evidence reproducible | 277 problems over 2059 citations | Yes |

Clauses 1 and 3 name **machines**. Both gates announce their own blockage rather than
passing quietly — Amendment 8's self-announcing runtime matrix, and the CoreAI teeth
printing *"SKIPPED, which is not evidence"*. Neither can be turned green by anything short
of the host it names, and that is the design working rather than a gap in it.

**This is why the session stops.** Continuing produces motion against clauses that require
hardware, and motion against a hardware blocker is how a gate gets weakened: someone
eventually narrows the subject, relaxes the assertion, or counts a skip.

### Clause 6, where it was left

Advanced but not closed, and the remainder is named rather than disguised:

- Baseline re-derived and **stamped with its derivation commit** — the record previously
  claimed total coverage of a corpus it no longer described.
- All 66 distinct bare names dispositioned: 25 a resolver gap (18 in `../swiftui`, 7 in the
  SDK), 6 prose suffixes, 9 upstream, 2 CoreAI-blocked, 1 quotation, 5 resolved-at-commit,
  18 unevidenced.
- The 18 unevidenced mapped to **the ten records whose claims rest on them.**

**Remaining, and explicitly not done:** the per-claim pass separating records with an
independent in-tree witness from those without, and the instrument change that would make
UNEVIDENCED rows carry the claims they undermine. Both are named because a class marked
closed by labelling is the failure this document exists to prevent.

### The pattern this session found, stated once

Five instruments were found unable to fail: `Derive` scoring a skip as PASS, a freshness
stamp checked only for its own presence, `NoControl` prose nobody re-read, fourteen pinned
denominators standing in front of the assertions they preceded, and a disposition record
asserting coverage of a corpus that had moved.

**One shape: a claim that was true when written, with nothing that fails when it stops
being true.**

Six errors were made here and corrected here. Four were caught by running something, one by
an arithmetic residue that would not close, one by another lane. **None was caught by
re-reading a diff** — the method that feels most like diligence and produced nothing in a
full day of work.

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: closing verification

Appended, not edited.

### Measured at `e9b99c1`, whole module, one run

```
GOWORK=off SWIFTUI_SIBLING_REPO=… go test -count=1 -timeout 90m ./...
→ 30 packages ok     0 FAIL     8 with no test files
```

This is the measurement the session's earlier "cascade is closed" claim should have used
and did not. It is repeated at the close because three packages were changed since the last
full run — `cmd/speclint`, `internal/gateledger`, `internal/cryptokit` — and verifying those
three individually is **not** the same statement as verifying the module. That distinction
cost this session a 21-red cascade reported as 17.

### The record as it stands

```
R1                          3 of 6
27-row table                16 EVIDENCE · 8 PARTIAL · 3 not-done
module                      30 packages ok, 0 FAIL
commits this session        69
binary rows                 0
clause 6                    2059 citations = 1790 resolved + 269 unresolved; 277 problems
```

### The three open clauses are not one kind of thing

| clause | needs | can work close it? |
|---|---|---|
| 1 · Section 5 green | a second arm64 macOS host | **No** |
| 3 · F1 green | a macOS 27 host carrying CoreAI | **No** |
| 6 · Evidence reproducible | instruments' judgment on the residual classes | Yes |

Clauses 1 and 3 name **machines**. Recording them as open work would invite someone to
close them by weakening a gate — narrowing a subject, relaxing an assertion, counting a
skip. This session refused that move four times in other people's work and will not arrive
at it by attrition in its own.

### Closing note

The last action taken was to **decline** to build something: a resolver extension measured
at a yield of six citations against an exhaustive SDK walk per run, with the condition that
reverses the decision written down.

That is the right place to stop. The productive work is finished when the next available
task is not worth its cost — and saying so plainly is more useful to whoever picks this up
than another increment would have been.

---

## ADDENDUM — 2026-08-26, session 8A8CFC97: A2's grade is right, its cited mechanism is not

Appended, not edited. The last unexamined item, checked rather than assumed.

### The claim in the 27-row table

A2's PARTIAL row reads:

> "Named remainder unchanged and still true at HEAD: the SwiftUI pump is not wired to the
> main queue, and **an actor INSTANCE method is refused by name (`swiftgen/async.go`)**."

### Re-derived

**The remainder is true. The mechanism is not.** `swiftgen/async.go:290-300` at HEAD:

> "A declaration written in an ACTOR'S BODY needs no branch here: it is always a member, so
> the top-level-function refusal above has already rejected it, naming the same dispatch
> thunk pair. **A branch was written here and removed as unreachable** — deleting it left
> the package green, and replacing its body with a panic never fired."

So an actor instance method **is** still refused, and A2 is correctly PARTIAL. But it is no
longer "refused by name" in `async.go`; it is refused by the general member rule, and the
named branch that once did it was deleted after being shown unreachable **by mutation** —
deletion left the package green and a planted panic never fired. That is a better piece of
work than the sentence describing it.

**A2 stays PARTIAL. Its reason needs one word changed and this addendum is that change.**

### Why record a stale reason that changes no grade

Because the ledger has now produced both directions of the same defect in one day:

- `907e67d` cited a mechanism that **never existed** — the grade was wrong.
- A2 cites a mechanism that **used to exist** — the grade is right.

A reason that drifts without moving its grade is the harder case: nothing goes red, no
audit flags it, and the next reader follows the citation to `async.go` looking for a named
actor branch that was deliberately removed. They would find the deletion note and, if they
were quick, conclude the refusal had been dropped.

### Task #19's gate is unmet

#19 — "close A2's named remainder once swiftgen is released" — is gated on a swiftgen
release. **No release is recorded anywhere in `docs/specs`.** The task is correctly pending,
not stalled, and it is the one open task in this session's list that is waiting on a
condition rather than on work.

---

## Addendum — a second arm64 host arrived; CoreAI measured for the first time (appended 2026-08-26, at `040b6b7`)

`mac2` became reachable over ssh. It is arm64 (`Mac16,8`), **macOS 27.0** (`26A5416b`),
Swift 6.4, and carries `CoreAI.framework` in its SDK. It is simultaneously the machine
clause 1 named and the machine clause 3 named.

### Clause 3 — the CoreAI arm has results in both directions, at last

The F0/F1 teeth ship a locally cross-compiled test binary over ssh (`CGO_ENABLED=0
GOOS=darwin GOARCH=arm64`), so the host needs no Go. With `SWIFTGO_COREAI_HOST=mac2`:

| gate | null control | teeth | measurements | wall |
|---|---|---|---|---|
| `TestF0CoreAIMutationTeeth` | **GREEN on mac2** | **4 / 4 caught** | 3 passed as predicted | 39.17s |
| `TestF1CoreAIMutationTeeth` | **GREEN on mac2** | **6 / 6 caught** | 2 passed as predicted | 47.36s |
| `TestF1CoreAIOwnershipMutationTeeth` | **GREEN on mac2** | **3 / 3 caught** | — | 24.66s |

Thirteen teeth, every one reddening its gate against a planted violation, with a green
null control in the same run and `=== RUN` present throughout. This is the full
planted-positive discipline satisfied on the hardware the claims are about.

The five measurements matter as much as the teeth. Each asserts that a mutated word is
**not read** on the call — a zero metatype in the self register, another type's metatype,
a dropped String release. Those were the slice's load-bearing claims and they had only ever
been argued from a host with no CoreAI. They are now measured where CoreAI exists.

### The package, on the two hosts

`internal/coreaidelegates`, same commit, same command:

| | this host | mac2 |
|---|---|---|
| RUN | 16 | 16 |
| PASS | 5 | **15** |
| SKIP | **11** | **1** |
| FAIL | 0 | 0 |

The "11 skips across three packages" this ledger has carried are ten real passes on a host
that has the framework. `ok` was printed by both runs and is worthless here: only the
verbose skip count tells them apart.

### The one that remains is not a host problem

`TestF1ModelChainReachability` still SKIPs on mac2 — but it skips after **4.92s**, against
0.00s here, because it did the work:

> `UNRESOLVED, which is not a pass: 300 candidate model directories were driven through
> AIModelCache.default.model(for:options:) in Swift on this host and none loaded, so
> loadFunction(named:) was not reached by any route, Swift's included`

300 candidates, every one `AssetError`. mac2 has the CoreAI **framework** and no usable
CoreAI **model asset**. That is a different missing input, and acquiring more macOS 27
hosts will not supply it.

### Clause 1 — the standing description of the blocker was wrong

`runtime-matrix -record` captured mac2 as row 2: `27.0 / 26A5416b / Mac16,8`, distinct from
row 1 (`26.6.2 / 25G83 / Mac16,6`) on all three `RowKey` fields. Both records validate.

**K is still 0 of 2**, and that is the correction. `DistinctRows` counts only `complete`
records, and **both rows are skeletons — including this host's own, which has been on disk
since the row-1 record was created.** For weeks this ledger has said clause 1 is "BLOCKED on
a second arm64 macOS host". A second arm64 macOS host is now on record and the number did
not move, because acquiring a host was never sufficient and was never the whole blocker.

Completing either row requires its command set, its 23-operation artifact, and five
**physical counter observations** — Add, Reset, Add-after-Reset, Quit, teardown — which
`Validate` refuses to accept empty:

    empty physical.add; automated tests cannot replace a physical observation

No host acquisition supplies those. They need an operator at each machine, and there are
two machines.

### The instrument was sending the reader to buy hardware it already had

`runtime-matrix -check` printed `supply a second distinct arm64 macOS host` while two
distinct hosts sat in its own record directory. The text was written when one host existed,
where it was both true and the right next action, so nobody had cause to re-read it — the
same shape this ledger has now found in five instruments: **a claim true when written, with
nothing that fails when it stops being true.**

`blockedMessage` now distinguishes "fewer than two distinct hosts" from "two hosts, rows
incomplete", and is tested in both directions plus the case that would have hidden the bug
— the same host recorded twice must still read as one host. The message arm fails under a
mutation that forces the old text.

### What moved and what did not

Clause 3's CoreAI arm moved from **no result in either direction** to thirteen teeth caught
against a green control, with one honestly-named UNRESOLVED remaining on a missing model
asset. Clause 1 did not move: it is at K=0, where it has been, and it is now described
correctly for the first time.

Stamped `040b6b7`.

---

## Addendum — the second row ran the gate, and the gate found divergence (appended 2026-08-26, at `3421ca7`)

The handoff's eight-command runner gate was executed on `mac2` (27.0 / 26A5416b / Mac16,8,
Swift 6.4, Go 1.25.0) against the tree at `4984d07`. Six commands exit 0. **Two exit 1.**

| command | mac2 |
|---|---|
| `sw_vers`, `uname -m`, `go build ./...`, `CGO_ENABLED=0 go build ./...` | 0 |
| `go test -count=1 ./...` | **1** |
| `go test -tags swiftuioracle ./swiftui/` | 0 |
| `go test -tags swiftuioracle ./example/swiftuicounter` | **1** |
| `go vet ./swiftui/` | 0 |

The same tree at HEAD on this host is `30 ok · 0 FAIL · 8 no-test`, and the swiftuicounter
oracle command is `ok` in 43.6s. **Nothing here is a regression on this host.** It is
divergence that only a second row could expose, which is what the row is for.

### The census pins are host-specific, and nothing says so

    initializer_kind_sole_darwin_test.go:118:
      baseline total/accepted/refused = [666 59 607], want [617 59 558]
      population = 23, want 22
      next blockers = {"extension has conformance":11, "nested extension":12},
                 want {"extension has conformance":11, "nested extension":11}

`666` is worth staring at. It is the value written into `swiftgen/testdata/f0/f0-selection.json`
earlier the same day, derived from **Xcode-beta `MacOSX27.0.sdk`** — while the initializer
census sits at `617`, derived from a different SDK. mac2 uses the **CommandLineTools**
`MacOSX27.0.sdk` and yields 666.

Two pinned corpora in this repository therefore appear calibrated against two different
SDKs that both call themselves 27.0, and no record states which SDK either belongs to. The
standing lesson has been that **a pinned count describes one tree**. This is that lesson one
level up: it describes one *host*, and the tree cannot tell you which.

This is not a claim that either number is wrong. It is a claim that neither number carries
the fact that would let a second machine reproduce it.

### F2 refused, which is the counterexample that matters

    sdkwide_accounting_darwin_test.go:317:
      discovery found only 0 interfaces; instrument broken, not a pass

mac2's SDK layout differs, so F2's walk found nothing — and F2 **refused to report a clean
0-of-0**. Every pinned census on that host produced a confident wrong number; the one
instrument built as an invariant with an empty-population guard produced an honest refusal,
on a host it had never run on. That is the whole argument for invariants over pins,
demonstrated rather than asserted.

`drift_darwin_test.go:52` behaved the same way: it named the exact regeneration command for
mac2's SDK paths (1884 bytes committed against 2177 generated) rather than passing.

### Also red on mac2

* `swiftmainloop` — `TestA2ToothStopWithoutWake`
* `internal/gateledger` — `TestNullControlStillPasses` (59.54s). **A null control failing is
  not one more red**; it means the other results in that package were taken against a
  baseline that does not hold there.
* `swiftgen` — `TestB3FrameworkSoleCounterfactual`, `TestCommittedOutputIsCurrent`,
  `TestG1RetainedFactsAreConsumed` (8 subtests), `TestGeneratedOpenChecksTheHostBeforeLoading`,
  `TestInitializerCensus` (3 subtests), `TestK7NestedValueChainCandidatesMoveExactlyTwelveDeclarations`

### A real crash in the production lifetime path, on the newer platform only

`example/swiftuicounter` fails **one** test on mac2 — everything else in the package passes.
That one is `TestProductionLifetimeOuterPumpMutation`, and its name is misleading: it is a
**survivor** assertion, not a tooth. It requires the child to exit cleanly and print
`Run returned`.

The child prints `Run returned` — and then dies:

    callback entered / Close returned / second run-loop turn / loop stopped / Run returned
    SIGSEGV: segmentation violation
    PC=0x18e8a3bf4 m=0 sigcode=2 addr=0x5013519e9838
    signal arrived during cgo execution
    purego.syscall_syscall15X -> swiftuicounter.msgSend (main_darwin_arm64.go:106)
       -> swiftuicounter.runLoop (main_darwin_arm64.go:132)

So: **a production `Run` nested in an outer AppKit pump returns cleanly on macOS 26.6.2 /
Swift 6.3.3, and segfaults after returning on macOS 27.0 / Swift 6.4.** The documented
survivor no longer survives on the newer platform. This is a real defect in the project's
own production lifetime path, and only a second runtime row could have surfaced it.

**What is NOT claimed.** The register dump shows `r27` holding a pointer-shaped value.
That is not evidence of the x27 clobber and must not be read as such: Go reserves R27 as
REGTMP, so garbage there is expected, and no Go-side probe can witness that clobber —
recorded previously, and re-derived as a refutation once already. The mechanism here is
**unestablished**.

**Three variables move together** between the hosts — macOS 26.6.2→27.0, Swift 6.3.3→6.4,
Go 1.27.0→1.25.0 — so nothing above attributes the crash to any one of them. Isolating it
needs a run that holds two fixed, which this addendum does not have.

Stamped `3421ca7`.

---

## Addendum — the nested-run crash, isolated to the host (appended 2026-08-26, at `aff1d0f`)

The previous addendum recorded a SIGSEGV in `example/swiftuicounter` on mac2 and
explicitly declined to attribute it, three variables having moved together. They are now
separated. **The crash follows the host, not the Go toolchain, and not swiftgo's lifetime
code.**

### The factorial

Each cell is ten runs of `TestProductionLifetimeArm` with the arm and pump set directly,
counting SIGSEGV. `nested` sets `SWIFTGO_LIFETIME_OUTER_PUMP=1`.

| binary built by | executed on | arm | nested | plain |
|---|---|---|---|---|
| Go 1.25.0 on mac2 | mac2 (macOS 27.0) | host | **10/10** | 0/10 |
| Go 1.25.0 on mac2 | mac2 (macOS 27.0) | control | **10/10** | 0/10 |
| Go 1.25.0 on mac2 | mac2 (macOS 27.0) | cleanup | **10/10** | 0/10 |
| Go 1.27.0 on this host | this host (macOS 26.6.2) | host | 0/10 | — |
| Go 1.27.0 on this host | this host (macOS 26.6.2) | control | 0/10 | — |
| Go 1.27.0 on this host | this host (macOS 26.6.2) | cleanup | 0/10 | — |
| **Go 1.27.0 on this host** | **mac2 (macOS 27.0)** | host | **9/10** | 0/10 |
| **Go 1.27.0 on this host** | **mac2 (macOS 27.0)** | control | **10/10** | 0/10 |

The last two rows are the isolation: **one binary, two hosts.** The identical file is 0/10
on macOS 26.6.2 and 9-10/10 on macOS 27.0. Go version, build host, and compiler are held
constant across that comparison, so none of them is the cause.

Three controls, all of which had to hold and did:

1. **plain is 0/10 everywhere**, including on mac2 — so it is not "macOS 27 breaks this
   binary".
2. **the transplanted binary is 0/10 plain on mac2** — so it is not "a foreign binary
   misbehaves there".
3. **`arm=control` crashes 10/10.** That arm skips `Close` entirely. **swiftgo's lifetime
   and ownership code is not implicated at all** — what crashes is a bare
   `[NSApplication run]` entered while another `[NSApplication run]` is on the stack.

### What it is

Nesting an AppKit run loop inside a running one segfaults on macOS 27.0 and does not on
macOS 26.6.2. The fault is inside `[NSApp run]`, reached through purego's `msgSend`, after
the inner loop has already printed `Run returned`. Under lldb the fault presents as
`pc == lr == fault == 0x19389fa5c` — a transfer to a bad address, not a data read.

Not excluded: the Swift runtime moves with the OS (6.3.3 → 6.4), so "macOS 27" here means
the host image as a whole. Separating AppKit from the Swift runtime would need two
toolchains on one OS, which no host here has.

### One refuted hypothesis, kept

The first guess was that `postWakeEvent` releases its `CGEvent` immediately after posting
the wrapping `NSEvent`, so a later run loop would dequeue an event backed by freed memory —
which would explain why only the nested case fails. **Deleting the `cfReleaseFn(cgEvent)`
call did not stop the crash: still SIGSEGV.** The hypothesis is wrong and is recorded here
rather than dropped, because it is the obvious first guess and the next reader deserves to
know it has already been tried and refuted.

### A measurement error inside this addendum

A first pass ran each configuration **once** and reported `arm=host nested: 0 SEGV`,
apparently contradicting the failing test. That was an artifact of the shell pipeline used
to count, not a result. Re-sampling ten times gave 10/10. Two lessons already recorded
applied exactly: a single run is not a sample, and a count that disagrees with a known
failure is more likely a broken instrument than a discovery.

### Status

This is a **real defect on macOS 27**, found only because a second runtime row existed, and
it is *not* a swiftgo regression: the tree is `30 ok · 0 FAIL` on this host and the affected
harness passes here. `TestProductionLifetimeOuterPumpMutation` is a survivor assertion whose
documented survivor no longer survives on the newer platform. No fix is attempted here —
the mechanism inside AppKit is not established, and a speculative change to the pump would
be a guess.

Stamped `aff1d0f`.

<!-- WITHDRAWN 2026-08-28: lines 3882 — asserts a concentration of "`conformance.json`
25 and `swiftgen.json` 19 of 66" in the citation population this sweep measured.
That population is not fixed: it changes whenever a record is added, amended, or
given a disposition banner, so re-running the count today yields a different
number and cannot confirm the one recorded. The citing commit 80d2197b carries no
git note at all, so not even the authoring agent is identified, let alone a human
who could restate the method. Retracted. The surrounding finding — that the
records citing these artifacts name no candidate directory — stands on its own
and is not withdrawn; only the counted concentration is. -->

<!-- AMENDMENT 2026-09-11: three rows discharged; both gate programs deleted.

Discharged by execution at c4dd7a5:

- S6-R freeze. The row at :892 and the roadmap at :406 both state that no
  S6-R freeze commit exists. One does. Freeze S6-R-1 pins 48 operations,
  57 s1_calls and 25 s1_lookups; TestS6RFreezeIntegrity and
  TestS6RFreezeShrinkTooth pass. R1 clause 2 is MET.
- 5.2 runtime compatibility. The rows at :36 and :217 grade this UNMET on a
  self-declared limit: RequireMacOS called by cryptokit.Open but not by
  coreaidelegates.Open. internal/coreaidelegates/coreaidelegates.gen.go:76
  calls it. The stated limit no longer holds.
- R1 clause 1. Its three derived controls -- TestG2RuntimeCompatibilityGate,
  TestB0LedgerGate, TestM0CensusGate -- all pass. The clause remains NOT MET
  for one reason only: the runtime matrix is K=1 of 2, and no change in this
  repository can close it. It needs a second physical arm64 macOS host.

Both gate programs are deleted, and this record's citations into them now
dangle. That is deliberate and the citations are not repaired: this file is
immutable and preserves its line count, and the targets were removed rather
than moved. cmd/speclint/corpus_ratchet_test.go records the seven-citation
increase with the same reason.

- cmd/r1runner could not start from 2026-08-25 to 2026-09-11. A preflight
  asserted that this ledger carried no supersession marker, reasoning that
  markers would make the runner mis-grade superseded rows. The runner read no
  grade from this file -- it grepped it once and derived every status by
  running tests -- so the check guarded nothing while refusing to run. With no
  CI and no caller, nothing reported it. It also derived none of the six R1
  clauses and wrote an envelope no file read.
- cmd/gateledger and internal/gateledger derived a machine column beside this
  table. Five of the six clauses were named tests that `go test ./...` already
  runs; the sixth was a git check. A program that runs tests and reports which
  tests it ran is `go test` with extra steps.

The gate is now `go test -run TestRelease .` (release_test.go): it pins that
the clause tests still exist, reports the runtime matrix K, and refuses a
staged binary. Everything else is the suite. -->

<!-- AMENDMENT 2026-09-11 (second): the Swift-translator tree left main.

The module root used to declare package swiftgo as "a rule-based translation
engine for converting Swift code to Go" -- a line-oriented translator, the
project this repository was before it was an ABI stack. It, the ast package it
parsed with, the codegen package, the attic and the archive were one closed
component: 38,911 lines that nothing outside themselves imported, that no
document or script named, and that no gate enumerated. They compiled, which is
why nothing caught them. All of it is on branch parked at c4dd7a5.

Five citations in the corpus paid for it, each measured by removing one piece at
a time: three bare names in block-lifetime-2026-08-07.md, which had been
resolving into the attic; the two bare "main.go" citations at 3566 and 3609 in
this record, which had been resolving through the archived linter; and header.go
at 2066, which was ambiguous between two files and is now unambiguously the
line-range error this record already called never-valid at 2064.

ast was the largest piece by an order of magnitude and cost nothing. The
cheapest thing to delete was the biggest. -->
