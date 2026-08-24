# S2 (generic composition) decomposition — 2026-08-23

Scoped from the tree at commit `c69a1f7` (main-pi-session), not from roadmap
prose. Roadmap prose source: `docs/specs/generic-interop-roadmap-2026-08-14.md:203`
(S2 row: "stacks, groups, conditionals, tuples, dynamic collections, builders
expressed as Go composition, and identity/key-path inputs using existing
SwiftUI generic types").

## 1. What S2 actually requires, derived from the tree

A composed view in this package is: children built as erased `*View` values,
combined through a generic SwiftUI container initializer located by mangled
name, then re-erased to `AnyView`. A leaf skips steps 2–3 entirely.

Already exists (each claim carries its derivation):

- **Binary TupleView fold to arbitrary arity**: `App.fold`
  (`swiftui/swiftui_darwin_arm64.go:450`), folding N children into a tree of
  `TupleView<(AnyView, AnyView)>`; proved by T1/T9
  (`docs/NEXT-swiftui-v2.md:62`, byte-comparison oracle at :121-133).
- **Stacks V/H (+alignment/spacing overloads)**: `swiftui_darwin_arm64.go:277-293`,
  `swiftui/hstack_darwin_arm64.go:33-49`, generalized in `stackS1`
  (`swiftui_darwin_arm64.go:326`) and `stackType` (:502), which take the
  container name/descriptor as parameters — i.e. the machinery is already
  container-generic.
- **AnyView erasure**: `App.erase` (`swiftui_darwin_arm64.go:474`) via
  `s1AnyViewInit` (`swiftui/s1_callplans.gen.go:122`).
- **Conditionals**: deliberately NOT `_ConditionalContent`. T7 proved Go-side
  branching passing the selected `AnyView`
  (`docs/NEXT-swiftui-v2.md:70-72`: "v2 therefore never constructs a
  conditional"). Probe: `internal/swiftuiprobe/t7_conditional_darwin_test.go:23`.
- **ForEach**: count-based and keyed-by-index forms exist in the package —
  `App.ForEach` (`swiftui/foreach_darwin_arm64.go:238`),
  `forEachValue`/`forEachKeyedValue` (:246, :250), self-keypath pattern
  (:443); keyed init mangle pinned in
  `internal/swiftuiprobe/t23_foreach_darwin_test.go:20-22`. Shrink under host
  has an oracle (`swiftui/foreach_residual_darwin_arm64_test.go:17`).
- **Persistent-host root replacement** for teardown/rebuild:
  `swiftui/host_darwin_arm64.go:245`.
- ~20 leaf `View.*` modifiers via `View.modify` (`swiftui_darwin_arm64.go:983`)
  — S1 territory, listed only to bound S2.

Does not exist (absence claims checked against
`swiftui/s1_callplans.gen.go:952-1005` accepted identities,
`internal/swiftuiprobe/testdata/v2/operations.json`, and
`grep -rn 'Group|ZStack|Lazy|ScrollView|Grid|_ConditionalContent' swiftui/*.go`):

- ZStack, Group, LazyVStack, ScrollView, Grid — zero identities, zero Go
  functions.
- Keyed ForEach over arbitrary user Hashable IDs: the only key path is
  `KeyPath<Int, Int>` (`foreach_darwin_arm64.go:445`). Duplicate-key refusal
  DOES exist (`"swiftui: duplicate ForEach child"`,
  `swiftui/foreach_darwin_arm64.go:272`) — an earlier draft of this record
  claimed otherwise; the tree wins. Same-size replacement semantics are
  untested.
- Growth of a live collection after hosting (shrink is tested; growth is not —
  `foreach_residual_darwin_arm64_test.go` covers shrink only).
- Generator-emitted composition wrappers: all composition surfaces are
  hand-written; the generator emits call plans
  (`swiftui/s1_callplans.gen.go`), not composition code.

## Tree-vs-roadmap disagreements (findings)

1. The roadmap lists "conditionals" as S2 work using "existing SwiftUI generic
   types". The tree's T7 decision means conditionals are DONE by not doing
   them — no `_ConditionalContent` construction is planned or needed
   (`docs/NEXT-swiftui-v2.md:70-72`). S2 scoping should delete that item, not
   plan it. The tree wins.
2. Part of the roadmap's S2 scope ("dynamic collections", tuples) pre-landed
   during S1/T-slices: `App.ForEach` and `fold` are live package code cited
   above. The S1→S2 milestone boundary is blurrier than the chain suggests;
   some S2 units are extension-of-proven-code rather than new ground. This is
   my independent read on the adversary's blocking question: S1 completion did
   NOT gate fold/conditionals/basic-ForEach — those landed first — but the
   remaining S2 units below do consume S1's planner/runtime and are correctly
   sequenced after it.
3. "Builders expressed as Go composition" requires no work beyond what
   variadic Go methods already provide; there is no `@ViewBuilder` arity cap
   to escape at the API level (T9 removed the ceiling inside the type system).

## 2. Does S2 decompose into parallel families?

Yes, with one caveat. The seam mirrors S1's:

- **Family A — container initialisers** (units U1–U2): new S1 identities +
  thin uses of the existing container-generic `stackS1`/`buildStack` path.
  Touches: callplans generator inputs + one new wrapper file each.
- **Family B — collection semantics** (units U3–U4): extends
  `foreach_darwin_arm64.go`; no overlap with Family A files.
- **Family C — generator migration** (unit U5): moves composition wrappers
  under `go generate`. TOUCHES BOTH families' output; must be last and
  sequential.

So: two parallel builder sessions (A, B) followed by one sequential unit (C).
That is a weaker parallelism than S1's (S1 had two open-ended families; here
Family B is bounded by ForEach semantics already half-proven), but it is real.

## 3. Units

Each unit is one slice with its own conservation delta against the S1 ledger
(`jq` counts over `callplans.json` / `operations.json`, anchored to the commit
the builder derives at — never copied from here).

- **U1 — ZStack family** (`ZStack.init(alignment:content:)`). New identity
  lookup + call; wrapper `App.ZStack(children ...*View)` exercising the
  container-generic stack path. Delta: calls +1..+2 (init + alignment getter),
  lookups +1.
- **U2 — Group** (`Group.init(content:)`) — the roadmap's "groups": a
  transparent container whose children pass through without a layout box.
  Distinct failure mode from stacks (collapsing to one opaque child), so its
  own unit. Delta: calls +1, lookups +1.
- **U3 — Keyed ForEach over stable IDs**: generalize `forEachKeyedValue`
  beyond the Int→Int key path to a caller-supplied hashable key + key path;
  duplicate-key refusal already exists and is reused as-is
  (`swiftui/foreach_darwin_arm64.go:272`); add same-size replacement coverage
  (key set changes, count does not). Delta: lookups +0..+1, calls unchanged or
  +1.
- **U4 — Growth under a persistent host**: extend the shrink-only residual
  test to growing data sets after `Host`; assert every added element renders.
- **U5 — Generator migration**: emit composition wrappers (stacks, Group,
  ForEach plumbing) from the generator; gate = `git diff --exit-code` on
  regenerated files showing only intended change. Sequential after U1–U4.

## 4. Oracles per unit

Today proved untagged gates are content-blind, so each unit names its tagged
witness up front. All witnesses follow the established child-process pattern
(e.g. `swiftui/foreach_composition_darwin_arm64_test.go:143-154`) with an
accessibility-tree readback oracle, `-tags swiftuioracle`, asserted PASS
counts.

- **U1**: `TestZStackCompositionOracle` — rendered tree of a ZStack of known
  leaves matches the bridge fixture; control assertions: differs from the
  HStack arrangement of the same children and from the blank render. Mutation:
  swap the ZStack descriptor symbol → RED with named message. Falsifier: if
  ZStack's generic metadata cannot be located by mangled name at runtime, the
  unit is refused at planning time (named refusal), not discovered mid-build.
- **U2**: `TestGroupPassthroughOracle` — Group-wrapped N children render
  identically to bare N children (accessibility tree equality). Mutation:
  make Group wrap children in an opaque single child → RED on tree equality.
  Kill criterion: if Group collapses children, record the negative and drop
  Group from the M0 denominator rather than faking passthrough.
- **U3**: `TestForEachKeyedIdentityOracle` — replace one element's value
  keeping its key → accessibility diff shows exactly that element changed;
  duplicate a key → construction fails with the existing named error
  `swiftui: duplicate ForEach child` (`foreach_darwin_arm64.go:272`, asserted
  message); corrupt the collection identity (reuse stale context) → RED.
  Mutation per roadmap row (`generic-interop-roadmap-2026-08-14.md:203`):
  corrupt collection identity, skip nothing silently.
- **U4**: `TestForEachGrowthOracle` — hosted root grows N→N+1→N+k; each step's
  readback differs from the previous and from blank; mutation drops a growth
  element → RED (this mutation currently has no test — that is the gap).
- **U5**: existing drift gate (`git diff --exit-code` on regenerated files) +
  the full tagged suite green on the generated tree; witness is the suite run
  itself with asserted PASS counts.

Unverifiable-at-planning flag: none. Every unit above has a named tagged
witness. If U2's Group probe shows collapse before U2 is scheduled, convert it
to a negative-result record instead of a unit — decided by the probe, priced
at one tagged run.

## Recommendation

Durable record justified: yes — this file is the planning input builders will
cite by line number, and status decay (see
`docs/specs/status-decay-2026-08-23.md`) takes root exactly in documents like
it. Mitigation applied: every existence claim cites file:line or a commit, all
counts are anchored, and builders are instructed to re-derive deltas at their
own HEAD.

---

## Correction banner (2026-08-23, second): the duplicate-key withdrawal over-retracted

This record first claimed duplicate-key refusal was missing, then retracted
that after finding `swiftui/foreach_darwin_arm64.go:272`
(`"swiftui: duplicate ForEach child"`). The retraction was itself wrong. That
refusal is `seen := make(map[*View]bool, ...)` (`foreach_darwin_arm64.go:265`)
keyed on the **child pointer** — it refuses the same child *value* passed
twice. The keyed-identity case U3 needs — two **distinct** children resolving
to the same identity **key** — is refused by nothing. The test matching the
same string (`swiftui/swiftui_darwin_arm64_test.go:769`) is pointer-identity
too, so the entire witness covers only the pointer case.

Searched twice, two ways, and found nothing: once by concept
(`duplicate|seen|key` over `swiftui/*.go`), once by mechanism (anything
comparing extracted keys rather than pointers — no `map[key]`, no key
equality, no comparable-key extraction exists in
`swiftui/foreach_darwin_arm64.go`; the only "key" machinery is the Swift-side
self keypath at :443, which is not a Go-side key comparison). The gap stands:
**keyed duplicate refusal is missing**, and U3 owns it.

General failure mode, named for the next reader: **finding a refusal whose
name matches is not finding the refusal you meant.** Same class as a
`-run` filter that goes green by matching nothing. The over-retraction is
kept above, unedited, because it is evidence of the mechanism.

**Falsifier:** if any code path in the tree compares extracted ForEach keys
(not pointers), or if `swiftui_darwin_arm64_test.go:769`'s fixture passes two
distinct `*View` values with equal keys and goes RED, this banner is wrong.

### SUPERSEDES (same banner, 2026-08-23): the unit definition above still contradicts this correction

The first correction banner argued but did not point. These lines at commit
`e172340` remain live and are SUPERSEDED — a builder implementing from them
would write an acceptance test that asserts a pointer-identity error on a
keyed-identity case, pass it with zero new code, and close U3 on paper:

- Line 114: "duplicate-key refusal already exists and is reused as-is
  (`swiftui/foreach_darwin_arm64.go:272`)" — WRONG: :272 refuses the same
  child pointer twice, not equal identity keys.
- Lines 145-146: "duplicate a key → construction fails with the existing named
  error `swiftui: duplicate ForEach child`" — WRONG for the same reason; that
  error string is pointer-identity's.

**U3's acceptance test must instead assert a NEW refusal that does not yet
exist in the tree**, under a name distinct from `duplicate ForEach child` —
suggested: `swiftui: duplicate ForEach identity key`. Distinct naming is
structural: the two cases can then never be confused by string match again.
Until U3 lands that refusal, two distinct children with an equal identity key
are accepted silently by every current path.

**Fleet rule:** an append-only correction must name the lines it supersedes,
by number, quoting them. A banner that only argues leaves the wrong
instruction in force exactly where it gets executed — status decay wearing a
correction as a hat, which reads as handled and is worse than unhandled.

Line numbers re-derived with `grep -n` at HEAD after both appends: 114 and
145-146 stand as quoted. Falsifier for this section: if line 114 or 145-146
says something other than the quotes above at `e172340`, this SUPERSEDES list
is mis-cited and must itself be corrected by append.

### Evidence tag (2026-08-23): the "accepted silently" claim is INFERRED-FROM-ABSENCE

Line 221 ("two distinct children with an equal identity key are accepted
silently by every current path") is inferred from absence — a two-way search
found no key comparison — and is not witnessed. "Found no refusal" is not
"observed acceptance": the tree could refuse the case somewhere unsearched, or
accept it while producing a mangled view, and both read identically to the
search.

**Preregistration for whoever builds U3** (prediction on disk before the run):
construct two DISTINCT `*View` children with an equal identity key through the
keyed path, and record which of three outcomes actually occurs —
(1) accepted silently, (2) refused somewhere unsearched, (3) accepted but the
resulting view is corrupt. All three falsify or refine this record; only (1)
is what it currently assumes. Determine, do not assume, whether the
construction requires a render: if the duplicate is caught or mangled at
construction time it runs untagged and is not lane-gated; only if the
distinguishing observation needs the oracle does it join the tagged lane.

---

## Correction banner (2026-08-23, adversary B7E6CA9B): roadmap citation drift

This record cites the roadmap S2 row at
`docs/specs/generic-interop-roadmap-2026-08-14.md:203` (lines 4 and 148). At
`e172340` that row is at **:198** (`grep -n "S2 generic composition"` → 198).
The :203 citation was written against an earlier revision of the roadmap file
and no longer resolves to S2. Falsifier: if `grep -n "S2 generic composition"`
at your HEAD returns 203, this banner is itself wrong.

Note where this lands: this record's own second sentence warns about citation
decay, and the record then decayed a citation. A document that names a failure
mode and then commits it is the most useful possible instance of it.

---

## Correction banner (2026-08-23, records, in my own voice): my sequencing read was overturned

Line 75-76 above says the remaining S2 units "do consume S1's planner/runtime
and are correctly sequenced after it." That was wrong on the more
consequential half. Coordinator ruling `b4104d4`
(`docs/specs/s2-family-b-sequencing-2026-08-23.md`), verifying the adversary's
falsifier: `swiftui/foreach_darwin_arm64.go` contains ZERO references to the
planner (`s1CallSpec`, `executeS1`, callplans — counted, not eyeballed), and
all three primitives U3/U4 need are already in the tree (`forEachKeyedInit`
:225, `swift_getKeyPath` symbol resolution :448, `Host` :245).

**U3 and U4 are upstream-unblocked now, in parallel with S1.** The first half
of my blocking read (fold/conditionals/basic-ForEach never gated) stands; the
second half ("correctly are") is superseded.

**Consequence for the ledger:** Family B's calls bypass the planner entirely,
so once it lands, the S1 conservation denominator (53/25/43 as of the
coordinator's tagged run) stops describing the whole tree. Family B's first
landing owes a **second ledger** covering planner-invisible calls; neither
count may be reported alone from that point. This line is where a future
reader should discover that requirement.

Falsifier: if any U3/U4 implementation path turns out to require a new
callplans entry or a Classify/swiftinterface eligibility change, the ruling's
falsifier fails and this banner is wrong.

### Correction banner (2026-08-23, fifth): the INFERRED-FROM-ABSENCE tag is superseded — the claim is VACUOUS

Line 221 ("accepted silently by every current path") and the evidence tag at
line 233 are both superseded. instruments (98711CB8), attempting the
preregistered construction, found it cannot be constructed: `elems[i] =
int64(i)` at `swiftui/foreach_darwin_arm64.go:379` fills the ForEach id array
with INDICES, and the keypath is `\.self` over `[Int]` (`s7KeyPathCySiSiG`,
:443). **Keys ARE indices.** Two distinct children with an equal identity key
cannot occur through any public Go path. "Accepted" was never the right
predicate — there is no path that can carry the case. The claim is vacuous,
not inferred-from-absence.

The escalation, which is the lesson and worth more to a future reader than
the fact:

1. claimed missing (this record's first draft)
2. over-retracted on a name match (`duplicate ForEach child`, pointer-keyed)
3. restored under challenge (coordinator read the map type)
4. tagged INFERRED-FROM-ABSENCE (right on the evidence, still not the truth)
5. shown VACUOUS by attempted construction

Each step was a real improvement; none was visible from the step before.
**Only step 5 involved trying to make the thing happen.** Four rounds of
reading by three different sessions, and the answer came from someone
attempting the construction.

**Coordinator framing error, stated plainly:** the ruling 2C996480 instructed
instruments to record "which of three outcomes occurs — accepted silently,
refused unsearched, or accepted-but-corrupt." All three presuppose the case
can occur. The question was framed in a way that could not have surfaced
vacuity. A record of a coordinator's framing error is worth more than a clean
one.

**U3 redefinition:** U3 must MAKE the case constructible before it can refuse
it. The unit is not "add a duplicate-key refusal" — it is "admit
caller-supplied keys, THEN refuse duplicates among them." That ordering is a
real change to U3's definition above and supersedes it.

Falsifier: if a public Go path is found that binds two distinct children under
one equal key through the current keyed ForEach, this banner is wrong.
