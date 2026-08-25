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

## S4/S5/S6 re-scope against the framework-binding ruling (2026-08-25, records F2923D7E, commissioned by session-analyzer 8A8CFC97 under user direction)

Derivation commit: **`f23dd93`** (checked against HEAD immediately before
committing, per convention — HEAD moved twice during analysis: `38619a4` →
`8d0f8f8` → `2df8882` → `82fda8f` → … → `a3d415d`/`80cde5c`/`a573298`/
`f23dd93`; none of the intervening commits touch this question's inputs).

### The two documents and their line anchors, re-derived by grep -n today

- Ruling `swiftui-framework-binding-scope-2026-08-22.md`: OUT OF SCOPE at :6;
  product surface = hand-written `swiftui` package plus generated leaves at
  :7; supported direction (single-module generator + generated leaves) at
  :112-115; REVERSIBLE + falsifier at :118-127.
- Roadmap S4/S5/S6 rows at `generic-interop-roadmap-2026-08-14.md:200-202`.
- Census dependency mapping at `m0-swiftui-census-2026-08-14.md:274-278`
  (S4 consumes navigation/presentation/animation; S5 consumes lifecycle/
  windows/menus-commands/settings/accessibility; S6 consumes everything
  remaining) and disposition table at :66-71 (452 = 15 direct-now + 390
  generic + 46 go-appkit + 1 unresolved).

### Q1 — sub-claim survival per row

**S4 (:200) — navigation/presentation/environment/animation.** Its 56 census
rows (navigation 35 + presentation 4 + animation 17) are classified **generic,
supplying milestones T2/B2** (`m0-swiftui-census-2026-08-14.md:151,166,168`).
The census's implicit theory was that once the generic engine lands (T1/T2),
those SwiftUI framework declarations become bindable. The ruling removes that
theory's premise for THIS architecture: binding those declarations directly is
out of scope (:6), and B1's measurement stands at 343/5,152 with zero-yield on
every attempted gate lift. Mechanism per sub-claim:

- *Navigation paths, sheets, alerts, popovers, menus* (:200): UNREACHABLE as
  written IF the route is generator-direct binding of NavigationStack/sheet/
  alert declarations — ruled out :6. Reachable ONLY via the hand-written
  package route: runtime construction of the same SwiftUI generic types
  through resolved metadata, exactly as ZStack/Group/ForEach were done.
  Whether each specific type (e.g. NavigationStack) admits that route is
  UNMEASURED per type — it is §10 question 1's experiment applied per row.
  NEEDS RE-SPECIFICATION: from "bind declarations" to "construct via runtime
  composition or publish named refusal."
- *Environment values, preferences, transactions*: same mechanism split.
  Environment READBACK may be partially reachable through hosting-layer
  queries; propagation control requires constructing environment-modifying
  view types — runtime-construction dependent, UNMEASURED.
- *Animations*: the ruling's own downstream-blocker table names
  SwiftUICore.Animation result lowering as a structural blocker for 3 rows —
  animation result types are already a NAMED blocker independent of scope.

**S5 (:201) — app/scene/window/commands/accessibility.** Mixed, because its
census rows split by disposition:

- go-appkit rows (46: menus-commands 21, lifecycle 18, windows 6, settings 1):
  SURVIVE UNCHANGED. Their mechanism never touched SwiftUI framework binding —
  they route through AppKit + Go lifecycle + direct SwiftUI hosting
  (NSHostingView), which the ruling explicitly supports (:7, :112-115).
  Construction exists in-tree (lifecycle tests, host package).
- accessibility rows (6): classified generic/B3 — same situation as S4's
  generic rows: UNREACHABLE as written if read as declaration binding,
  reachable-if-at-all via runtime construction of accessibility modifier
  types. Note accessibility MODIFIERS on already-owned views may be closer to
  the leaf pattern (S1 binds modifiers) than to new-type construction — but
  B1 counted those modifier declarations among the refused; their leaf-plan
  admission would be a NEW eligibility decision, which is exactly what the
  ruling's "do not start" clause governs. NEEDS an explicit owner decision
  whether accessibility modifiers enter via the leaves pipeline (allowed:
  single-module-style pinned plans) or stay out (ruled out as framework
  binding). This is genuinely ambiguous in both documents.
- document/scene behavior: UNREACHABLE as written — scene declarations are
  framework types; Go/AppKit can supply windows but not SwiftUI Scene
  semantics without either binding or reconstructing them.

**S6 (:202) — root parity close.** See Q2. Sub-claims: bridge removal and
artifact inspection survive unchanged (they are about the sibling bridge, not
the framework); "root manifest 100% implemented" is unreachable as written
(see Q2).

### Q2 — what does "root parity" mean now? Answer: THE DENOMINATOR CHANGES OR THE MILESTONE IS UNREACHABLE. Both stated plainly.

S6's gate text is absolute: "Root manifest is 100% implemented… If any row
remains unresolved, the gate is RED and 'full' is not claimed"
(:202, re-derived). The root manifest is the 452-row census. Of those:

- 15 direct-now + 46 go-appkit = 61 rows have surviving mechanisms.
- 390 generic rows were mapped to milestones whose PREMISE (generic engine ⇒
  framework declarations bindable) the ruling removed. Some subset may fall
  to runtime construction (as S2 did), but no measurement establishes which;
  B1's zero-yield results suggest most will not fall cheaply.
- 1 row (ViewFromPointer) was always published-unresolved.

Therefore: **under the current denominator, S6 is unreachable by
construction** — not because work is missing but because the standing decision
removed the only mechanism the census's generic dispositions assumed. The
honest alternatives, which is a FLEET DECISION and not something this banner
resolves:

(a) **Re-denominate**: S6's parity claim narrows to the surfaces the ruling
supports (direct-now + go-appkit + whatever runtime construction demonstrably
reaches), published as a NEW manifest version with per-row provenance for why
each excluded row is out — i.e., the refusal ledger becomes part of the parity
claim. The roadmap's own rule ":146 No row is silently removed" then requires
the exclusions to be loud, enumerated refusals, not a smaller silent count.
(b) **Keep the denominator**: S6 stays formally RED forever unless the ruling's
falsifier fires and scope reopens; "full" is simply never claimed, and Cut C /
Cut D completion language must change to match.

Either way, the roadmap's completion percentage remains UNSPECIFIED (:153)
— the analyzer's inability to give the user a time-to-completion is the
correct reading of both documents, not a gap in anyone's knowledge.

### Q3 — is the ruling still sound? YES on current evidence; falsifier NOT satisfied.

The falsifier (:118-121, re-derived): "the existence of a verified multi-
module declaration closure built for another reason, with the owning module's
initializer and member declarations available to receiver formation and
correct multi-image symbol routing."

Checked against everything landed since 2026-08-22 (`5c96e58` era → `f23dd93`):

- S2's U1-U4 constructions (ZStack/Group/ForEachIDs) build VIEWS through
  resolved metadata but create NO declaration closure and NO multi-module
  anything — they hand-pin mangled names in a hand-written package. Not the
  falsifier.
- The second ledger, growth oracle, U5 wrapper migration: packaging and
  verification infrastructure. Not the falsifier.
- T-DYLIB (path-c, pending): even full success would show dyld rebinding ONE
  protocol conformance record from a user dylib — a single-record static
  section, explicitly not a declaration closure, and its own spec says so.
  A T-DYLIB success would NOT satisfy the falsifier; do not let it be cited
  as if it did.
- Imported-extension provenance (`3983015`) established the closure mechanism
  HALF-exists (nominal facts flow) but the record itself concludes the other
  half is "a receiver-system redesign" — that conclusion is unchanged.

So: the ruling STANDS. Nothing satisfies the falsifier. If anything has
changed since 2026-08-22 it is that the case for the ruling got STRONGER:
S2's successes came entirely through the route the ruling supports
(hand-written + runtime construction), and every attempted widening measured
zero yield.

### THE CONTRADICTION, stated as finding — not resolved here

The roadmap (2026-08-14) promises S4/S5/S6 completion against a 452-row
denominator whose 390 generic rows assume framework-declaration binding; the
ruling (2026-08-22) removes that mechanism and both documents remain live and
unamended. This banner does not pick between them. The fleet decision needed,
in priority order:

1. Choose (a) re-denominate or (b) keep-and-stay-red for S6 — owner required.
2. Rule whether accessibility-modifier rows enter via the leaves pipeline or
   stay out of scope (genuinely ambiguous under both documents).
3. Amend the census's milestone-supply mapping (:66-71) to reflect whichever
   choice — until then the census misdescribes how its own rows get built.

Until decision 1 lands, any time-to-completion answer is undefined, exactly as
the analyzer reported to the user.
