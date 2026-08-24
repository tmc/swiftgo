# Synthetic observing body — runtime-retroactive View conformance (2026-08-23)

Assigned by coordinator 2C996480: the remaining link between Q2 PARTIAL and a
decision is the compiler-emitted observing leaf body. Worktree
`/Users/tmc/tmp/swiftgo-fleet6-pathc`, detached at `c69a1f7` (oracle-verified
baseline: tagged suite PASS 124 SKIP 21 FAIL 0). Next free probe number: t42
(t33's name belongs to the withdrawn-record machinery this probe builds on).

## What already stands [READ: prior records]

- Runtime-built conformance records/witness tables in anonymous memory are
  discovered by Swift and dispatch into Go
  (`docs/specs/swiftui-t33-synthetic-view-2026-08-09.md`, current boundary;
  LIMIT: DEV host, probe scope).
- The registrar route works from Go: witness unnecessary (M0), keypath clone
  recipe stable (22/22), suppression never moves the render
  (`docs/specs/q2-registrar-route-2026-08-23.md`;
  `docs/specs/keypath-stability-2026-08-23.md`).
- Compiler-emitted artifacts still load-bearing: the observed model class
  (`SUIObservationModel`) and the compiled observing leaf whose body reads
  `model.value`.

## Carry-in constraints

- **Bistable offset field**: every keypath in this probe is either the
  ORIGINAL compiled literal or a FULL-PAYLOAD CLONE (both stable 22/22). No
  poison-style rewrite anywhere.
- **empty row**: remains named-unresolved; nothing here depends on it.

## What a synthetic body must DO to count (stated before building)

Per the coordinator's framing and the first Q2 slice's lesson: one firing is
nothing. The behavior that must SURVIVE is:

1. **Invalidation** — a Go-side store plus notification changes the persistent
   hosted render WITHOUT root replacement, repeatably, with the suppression
   control staying put.
2. **Teardown** — after the host is closed, further notification attempts are
   measurably rejected or benign (recorded, whichever way).
3. Editing/selection are DECLARED OUT OF SCOPE for this probe: the synthetic
   body renders `Text`, which is not user-editable. Q2's full behavior list
   therefore cannot be closed by this probe alone; stated now, not discovered
   later.

## Design

Conform the compiled fixture's OWN model type to `SwiftUI.View`
RETROACTIVELY at runtime via the proved t33 builder
(`t33BuildScratch`, anonymous memory within int32 range):

- TypeRef → `SUIObservationModel`'s context descriptor (already resolved today
  via `SUIObservationMetadata`; descriptor relationship measured, logged).
- Body associatedtype target: `SwiftUI.Text`, constructed per evaluation via
  the bridge's `SUIText` export from Go-owned content.
- `body` requirement slot → assembly trampoline that (a) calls a Go callback,
  which performs `ObservationRegistrar.access(model, keyPathClone)` and
  recomputes the Text words from the Go-owned cell, then (b) writes the Text
  value into the caller's buffer.

Hosted as `AnyView(instance)` through the runtime witness — no compiled leaf
in the loop. Notifications reuse the proved M0/M1b shape: `willSet/didSet`,
witness = 0, keyPath = full-payload clone.

### Stages, each gated on the previous

- **S1 — dispatch**: conformance registered; `swift_conformsToProtocol`-
  equivalent lookup returns OUR table; invoking the body requirement through
  the witness reaches Go. [Prediction: works — T33 proved exactly this
  mechanism for a different protocol.]
- **S2 — hosting**: `AnyView(instance)` hosts; the render produces non-trivial
  bytes. [Prediction: works. Falsifier: SwiftUI refuses a retroactive
  conformance at render time (missing `_makeView`-class machinery) → named
  refusal "synthetic views are not hostable without compiler emission"; that
  is a decisive negative for §9's amendment route.]
- **S3 — invalidation**: persistent host over cell=0; render M1; Go stores 1 +
  `willSet/didSet`; render M2 differs; repeat store 0 → M3 differs back.
  Suppression control: store WITHOUT notification → render must stay.
- **S4 — teardown**: orderOut + releases; a further notification/store cycle
  is attempted; outcome recorded as rejection-or-benign (whichever occurs),
  never asserted in advance.

## Outcome buckets, each keyed on a DISTINCT observable

| bucket | distinct observable |
| --- | --- |
| UPDATED | child exits 0 printing `swiftgo Q2R42 active`, keyed on render-bytes DIFFERING after notification |
| STAYED | child exits 0 printing `swiftgo Q2R42 red`, keyed on render-bytes EQUAL while both positive controls (wrappedValue-style readback; fresh-host control) are green |
| TRAP | child exits nonzero AND stderr contains a Swift fatal signature (`negative count`/`fatal error`/`fault`) |
| HARNESS-FAIL | any positive control fails, OR a child exits nonzero WITHOUT a Swift fatal signature — always a separate marker, never folded into TRAP |

No two buckets share an observable: UPDATED vs STAYED differ in the byte
comparison; TRAP vs HARNESS-FAIL differ in the stderr signature; STAYED cannot
fire unless controls are green. (This is the classifier rule learned today.)

## Predictions and falsifiers

- **P-S1** dispatch works. Falsifier: lookup misses our record ⇒ registration
  shape wrong for View specifically ⇒ named refusal at S1.
- **P-S2** hosting renders. Falsifier: refusal named as above — this is the
  single most likely decisive negative in the slice.
- **P-S3** invalidation survives. Falsifier: STAYED with green controls ⇒
  tracking did not capture our access() call (wrong registrar instance, wrong
  tracking context, or access-keyPath pairing mismatch) ⇒ named refusal with
  the control evidence distinguishing it from P-S2's refusal.
- **P-teeth** suppression stays; demonstrated red once (notification forced
  while suppressed must move the render — i.e. the tooth proves renders CAN
  change on this host).

## What remains BEFORE anything moves (carry-in #3)

Even on FULL success: (a) the model class metadata is still compiler-emitted —
Q2's "without compiler-emitted @Observable metadata" remains unanswered until
stage-D class synthesis; (b) the keypath clone derives from a compiled
literal; (c) the bistable offset field is avoided, not explained; (d)
editing/selection are out of scope here. The correct best-case verdict is
therefore still PARTIAL-toward-YES with the artifact count reduced to ONE
(model class metadata), not YES.

## Machine discipline

Tagged oracle, windows open; slot requested before first run. PASS counts by
name. Zero new Swift fixtures planned (bridge exports suffice).

---

## PIVOT recorded 2026-08-24 before first successful registration

Stage-1 as originally designed (conform the MODEL type to View) is
GEOMETRICALLY IMPOSSIBLE on this host: the View protocol descriptor lives in
the dyld shared cache at 0x239bd99d4 while the bridge model's type context
descriptor sits at 0x14e55b098 — 3.87 GB apart, beyond the ±2 GB reach of the
int32 relative pointers in a conformance record. No single record location
reaches both. [PROVED: measured addresses + arithmetic; the near-allocator
refused placement after exhausting its window]

Pivot: conform a SHARED-CACHE-RESIDENT trivial type (`Swift.Bool`) to View
instead. Both TypeRef/Protocol targets then live in the same cache region;
the record places between them. The witness ignores Self entirely (M0
proved witness=0 works for registrar calls; the body reads globals), so the
choice of conforming type does not weaken the experiment: the observing BODY
is still Go-owned assembly, and the state is still Go-owned memory.

Placement tool: new two-target near-allocator (must satisfy |rec−proto|<2GB
AND |rec−typedesc|<2GB simultaneously); refusal if the OS grants no page in
the intersection — itself a §9-relevant boundary (retroactive conformance
against shared-cache protocols requires mappable holes in the cache region).
