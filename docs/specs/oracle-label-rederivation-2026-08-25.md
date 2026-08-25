# Oracle-label re-derivation: roadmap rows against the tree as it is — 2026-08-25

Author: records F2923D7E. Commissioned by session-analyzer 8A8CFC97. HEAD at
re-derivation: main-pi-session `82fda8f`. No runs executed (no lane needed):
this is a re-derivation of LABELS from construction records that already
exist, each named as witness.

## The rule being applied

The evidence-class sweep (`evidence-class-sweep-2026-08-23.md`, finding 3,
commit `9e99ab0`) recorded that every roadmap row carrying `[INFERRED]` on its
behaviour-oracle columns means "no construction was attempted." That was true
at sweep time (tree `01f6653`). It is now stale where construction has since
happened. Per the sweep's own lesson, labels must carry their derivation
commit; per the analyzer's constraint, LANDING and BEING WITNESSED are
different, so a landed row whose witness is fabrication-class says so.

Label vocabulary used below:

- **[INFERRED]** — no construction attempted (original meaning).
- **[CONSTRUCTED: `<witness>` @ `<commit>`]** — construction attempted and
  passed, witness named.
- **[PARTIAL-CONSTRUCTED]** — some sub-claims constructed, others not; split
  stated.
- **[UNWITNESSABLE-PENDING `<experiment>`]** — construction blocked on a named
  experiment, not merely unscheduled.
- **[REFUSED-BY-CONSTRUCTION @ `<commit>`]** — construction attempted and
  refused/blocked by a measured mechanism.

## S-family rows (`generic-interop-roadmap-2026-08-14.md:197-202`)

### S1 generated leaves and erasure (:197) — was [INFERRED], now [CONSTRUCTED]

Witness: `docs/specs/s1-generated-leaves-2026-08-19.md` — "PROVED 2026-08-19
on DEV for the admitted S1 surface", 23 call identities + 11 lookups,
byte-stable regeneration, all symbols resolve. Gates:
`TestGeneratedS1CallPlans`, `TestS1PlannedSymbolsAreGenerated` — still green
at `82fda8f` (counts re-derived this session: 57/25/48). The row's oracle
column ("accepted SwiftUI identities are pinned") is exactly what the planner
ledger pins. **Label upgraded with named witness; landing long predates today,
so this is a re-affirmation at `82fda8f`, not news.**

### S2 generic composition (:198) — was [INFERRED] wholesale, now [PARTIAL-CONSTRUCTED]

Three of the row's sub-claims have constructions with teeth; the rest do not.
Sub-claim by sub-claim against "empty, one, many, mixed, growing, shrinking,
duplicate-key, and replacement trees":

| sub-claim | status | witness |
|---|---|---|
| stacks (many/mixed) | CONSTRUCTED | `TestZStackCompositionOracle/Mutation` @ `9f56184`; tagged witnesses 6/6 PASS verified independently by records + instruments |
| groups | CONSTRUCTED (content-class tooth) | `TestGroupPassthroughOracle/Mutation` @ `bb6bb21` via `9f56184`; adversary ruling: rarest tooth in repo — content mutation w/ null control + red proof (`20260824-B7E6CA9B-u1-u2-review.md`) |
| duplicate-key | CONSTRUCTED (negative result, preregistered) | instruments dupkey verdict: P1 confirmed / P2 refuted / P3 partial (`20260823-instruments-s2-dupkey-verdict.md`); distinct refusal exists in tree (`foreach_darwin_arm64.go:338`) |
| dynamic collections (keyed ids) | CONSTRUCTED | `TestForEachKeyedIDsOracle/Mutation` @ `eb69b4b` via `9f56184` |
| growing trees | CONSTRUCTED-ADJACENT, mechanism question CLOSED | T-U4 discriminating run (instruments, 2026-08-25): both arms PASS same-window → environment alone explains the earlier hang; eb69b4b carries no observed regression on growth path. The dedicated growth oracle itself remains unbuilt (U4's mutation gap stands) |
| shrinking trees | CONSTRUCTED (residual test only) | `foreach_residual_darwin_arm64_test.go` shrink controls |
| replacement (same-size, key set changes) | [INFERRED] still | open under T-U4 umbrella per path-a ledger line |
| conditionals | [INFERRED] still — no construction in tree |
| tuples | PARTIAL | TupleView type lookup + fold exist (`swiftui_darwin_arm64.go:404-461`) inside the S1-era composition path; no dedicated differential |
| teardown survival ("repeated teardown") | PARTIAL | lifecycle tests exercise close paths (`lifecycle_darwin_arm64_test.go`) but no repeated-teardown differential for composed trees |

Honesty note per analyzer instruction 3: U1 ZStack's mutation is
**fabrication-descriptor class** (adversary taxonomy — it cannot see identity),
acceptable there because no compatible-swap partner exists for a unique
container init, with content witness carried by the byte-identical composition
oracle. The S2 label upgrade therefore does NOT rest on ZStack's mutation;
it rests on Group's content-class tooth plus the composition oracles.

### S3 state and controls (:199) — remains gated; labels now carry the mechanism

The row stays [INFERRED] for its behaviour columns, but the surrounding labels
are now construction-derived:

- Q2 stop-condition probe: **BLOCKED — NOT MEASURED** (blind harness), honestly
  refused to record a fabricated negative (`q2-observable-state-2026-08-21.md`
  @ `70bcdf-tree`).
- Runtime-emission escape route: **REFUSED-BY-CONSTRUCTION @ `04b2bc3`** —
  synthetic-body t42 refused at stage 1 on address-space geometry (View
  descriptor shared-cache-resident; int32 relatives cannot bridge)
  (`synthetic-body-2026-08-23.md`).
- Ruling (ledgered, tick 9 era): S3 gate closed BOTH directions pending the
  high-base-dylib static-conformance experiment → assigned to path-c as
  T-DYLIB with preregistration required.
- Binding direct-resolution surface EXISTS in tree (`binding_darwin_arm64.go`,
  second-ledgered) but that is code presence, not an observation differential.

So S3's honest label: **[INFERRED — construction blocked pending T-DYLIB;
one route already REFUSED-BY-CONSTRUCTION @ `04b2bc3`]**. If T-DYLIB returns
a named refusal, S3 becomes permanently unwitnessable-as-specified and the
row should read that way rather than pending.

### S4 navigation/presentation/environment/animation (:200) — [INFERRED], re-affirmed

No construction exists in the tree (no navigation/sheet/alert/menu files).
Re-derived at `82fda8f`: the original label holds.

### S5 app/scene/window/commands/accessibility (:201) — [PARTIAL-CONSTRUCTED]

Witnesses: hosting surface exists (`host_darwin_arm64.go`, NSHostingView
family, second-ledgered); lifecycle gates exist and are tagged-witnessed
(`lifecycle_darwin_arm64_test.go`: wrong-thread rejection, lifecycle
oracle/mutation); physical-input reverify record
(`s5-local-reverify-2026-08-14.md`, PROVED items incl. real interactive drive
of `example/swiftuicounter`). But the ROW demands menu commands, settings,
multi-window, accessibility actions/readback on an OS matrix — those remain
unconstructed. Partial, split as stated.

### S6 root parity close (:202) — [INFERRED], re-affirmed

Depends on everything above; M0 census is frozen and complete
(`m0-swiftui-census-2026-08-14.md`) which is inventory, not parity. No
construction. Label holds at `82fda8f`.

## Cross-cutting entries the analyzer asked folded in

1. **Adversary Family-A zero-size scoping (live)**: if their scoping returns a
   named refusal for witnessing zero-size initializers at all, affected rows
   should move to **[UNWITNESSABLE: named refusal @ commit]** rather than
   staying pending. Precedent for the shape exists: §9's new-nominal-types
   amendment is a construction-overturned inference with its LIMITs carried
   inline. This entry intentionally does NOT pre-judge their result.
2. **Falsifier-3 on the second ledger**: UNSETTLED-by-design — the corrected
   77-site partition covers all sites by construction of the sweep, but that
   is reading; no construction has probed the toolchain-derived sweep the way
   earlier probes did. It belongs in this inventory, so it is here.
3. **The sweep's finding #1** (post-plan013 receiver-fabrication): resolved
   since — attempted construction INVERTED then refined the claim
   (`f5d3175`, `cfbf524`); practical claim stands with both invocation
   conventions SIGSEGV. The narrow-set shrank by one through construction.

## Falsifiers

- If any witness cited above does not exist at its claimed commit or its test
  does not compile at `82fda8f`, the corresponding upgrade is void.
- If a tagged witness run at `82fda8f` fails, S2's CONSTRUCTED sub-rows revert
  to pending until re-run.
- If the adversary's Family-A scoping lands a refusal covering Group's or
  ForEachIDs' identities, this inventory's S2 partial-upgrade narrows again.

## What I did not establish

- Any new run: every PASS/RED cited is quoted from existing records; none was
  re-executed today (lane untouched, per assignment).
- Whether generate_test.go decoupling or T-U4's dedicated growth oracle have
  landed after `82fda8f` — this inventory speaks as of that hash.
- The outcome of the adversary's zero-size scoping or T-DYLIB; both left as
  named live inputs.

## Correction banner (2026-08-25, per session-analyzer 8A8CFC97): the "growing trees" row of the S2 table supersedes four claims

The analyzer verified this record's :197/:198/:199 citations by hand (no
banner drift) and corrected ONE row — growing trees — in four ways, accepted
in full; the row above is superseded by:

| field | was | now |
|---|---|---|
| attribution | T-U4 discriminating run (instruments) | **session-analyzer 8A8CFC97's run**. Instruments' run exercised the WRONG test on both arms (`TestForEachShrinkOracle`) and its both-PASS was off its own outcome matrix — crediting it credits the refuted run |
| run character | discriminating | **failure to reproduce** — both arms agreed, which discriminates nothing; weakest evidence shape |
| mechanism status | CLOSED / environment alone explains | **OPEN-BUT-UNREPRODUCIBLE**: no per-commit mechanism is currently REPRODUCIBLE; time-varying machine/AX state is the best-SUPPORTED explanation (path-a's shrink pre/post across restart), not a demonstrated one |
| dedicated oracle | remains unbuilt | **BUILT @ `2df8882`** (`TestForEachGrowthOracle` + `TestForEachGrowthMutation`, non-vacuous tooth: child must print marker AND fail). `2df8882` is an ancestor of this file's own derivation child `8d0f8f8` — the absence claim was stale at commit time |

Convention adopted from #4: state the derivation commit AND check it against
HEAD before committing — a doc committed later than its derivation point can
assert the absence of something already in its history.

Sub-claim label after correction: growing trees = **CONSTRUCTED @ `2df8882`**
(witness built and merged); the underlying hang mechanism = OPEN-BUT-
UNREPRODUCIBLE.
