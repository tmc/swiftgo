# Synthetic observing body — runtime-retroactive View conformance (2026-08-23)

Assigned by coordinator 2C996480: the remaining link between Q2 PARTIAL and a
decision is the compiler-emitted observing leaf body. Worktree
`/Users/tmc/tmp/swiftgo-fleet6-pathc`, detached at `c69a1f7` (oracle-verified
baseline: tagged suite PASS 124 SKIP 21 FAIL 0). Next free probe number: t42
(t33's name belongs to the withdrawn-record machinery this probe builds on).

## What already stands [READ: prior records]

- Runtime-built conformance records/witness tables in anonymous memory are
  discovered by Swift and dispatch into Go, the current boundary; the record
  (`docs/specs/swiftui-t33-synthetic-view-2026-08-09.md`) is WITHDRAWN only in
  its REFUSED verdict, not in this result (LIMIT: DEV host, probe scope).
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

---

## Results (appended 2026-08-24; preregistration + pivot banner above unchanged;
## prereg sha256 at commit 00a2b00:
## $(sha) — see commit message for the value frozen before code)

### S1 — REFUSED, mechanism named end to end [PROVED]

Chain of measured facts, each independently reproducible:

1. `swift_registerProtocolConformances` EXISTS
   (SDK libswiftCore.tbd) — registration is not the blocker. [B-read:
   .tbd; A-read: resolution attempt never got that far]
2. Registration reads the descriptor IN PLACE: relative fields must resolve
   at call time. [PROVED: with record at Go heap 0x40e3fe83e000 and View
   protocol at 0x239bd99d4, our own rel() builder refuses — delta −0x40e1c4c…
   ≈ −71 TB, beyond int32 by four orders of magnitude]
3. The View protocol descriptor is SHARED-CACHE-resident: 0x239bd99d4 on every
   boot observed today. The model type descriptor lives in user-mapped memory
   ~0x14e55b098. Gap 0x9A5F9768 ≈ 3.87 GB > int32. [PROVED: runtime reads]
4. No obtainable userspace location lies within int32 reach of the protocol:
   Go heap allocations, mmap advisory hints across a 1.5 GB descent from the
   protocol address (97 placements), all land out of range or get relocated;
   the cache interior is occupied by the cache itself and cannot be mmap'd
   into. [PROVED: named refusal fires deterministically —
   `swiftgo Q2R42 placement-refused`, TestQ2R42Dispatch PASS]

The Bool-conformance pivot (shared-cache-resident conforming type) also fails
placement: Bool's own descriptor (0x19f5e026c) sits 2.59 GB from the View
protocol — still beyond int32, so even same-cache pairs straddle the gap on
this boot. [PROVED]

### Verdict for the synthetic-body question

**REFUSED AT STAGE 1 — ADDRESS-SPACE GEOMETRY, not witness/body correctness.**
Runtime-built conformance records cannot target shared-cache-resident SwiftUI
protocols from any userspace location obtainable to this process on macOS
26.6.2 / SDK 26.5. Hosting (S2), invalidation (S3), teeth, and teardown were
therefore unreachable UNDER THIS ROUTE and are not claimed either way.

This is a decisive negative for §9's amendment route AS EXPRESSED THROUGH
scratch conformance records. Named candidate next experiment (untested): build
a dedicated dylib whose preferred load vmaddr is set HIGH (linker-controlled)
so it maps within int32 of the shared-cache protocols, carrying its
conformance section statically — moves the problem from runtime geometry to
link-time layout. UNEVIDENCED.

### Corrections issued inside this slice

- Two mmap/function-pointer crashes were MY harness bugs (Dlsym-address cast
  to Go func; segment field offsets misread — vmsize at +32, fileoff at +40).
  Both fixed; the segment-offset bug had produced plausible-looking garbage
  segment dumps until checked against the offline Mach-O parse. Recorded per
  instrument-honesty rules.
- os.Exit(0) inside onMain is forbidden by the go1.27 testing guard; children
  now return cleanly and report via stderr markers + exit status of the whole
  binary.

### What was NOT established

- Whether hosting/rendering a retroactively-conformed view works when
  placement IS achievable (e.g., high-base dylib route) — blocked upstream.
- The full behavior battery (invalidation/editing/replacement/teardown) on a
  synthetic body — unreachable under this route.
- Whether another boot/ASLR layout ever brings the gap under 2 GB (tonight it
  did not across several hours and many processes; single-boot evidence).
- Everything downstream: witness correctness, Body=AnyView resolution,
  associated-type witnesses for retroactive conformances.

No swiftui/ production files modified. Lane released after each batch.

---

## ADDENDUM appended 2026-08-24 — premise probe: high-base dylib refuted;
## platform-design conclusion hardened; refined route named

Red-team target ("link-time placement trivially satisfies int32 geometry")
tested MECHANICALLY before any build [PROVED, class A]:

1. A trivial dylib linked with `-Wl,-segaddr,__TEXT,0x230000000` (163 MB from
   the View protocol descriptor) loads at 0x102ca8000-class addresses under
   ASLR — dyld IGNORES high preferred vmaddrs. Distance to proto: ~4.7 GB.
2. `-Wl,-no_pie`: `ld: warning: -no_pie ... ignored for arm64*` — the
   non-ASLR escape hatch does not exist on darwin/arm64.
3. `DYLD_SHARED_REGION=avoid`: dlopen of Observation.framework FAILS
   ("not in dyld cache") — cache-only frameworks have no disk fallback, so
   avoiding the cache unloads the very protocols the route targets.

CONCLUSION UPGRADED: runtime-built conformance records targeting
shared-cache-resident SwiftUI protocols are structurally impossible on this
OS — not boot-layout luck. Mechanism now understood: third-party code
conforms to cached protocols fine because dyld REBINDS static
`__swift5_protocols` section entries to absolute targets AT LOAD
(fixup-chains), making static sections distance-immune; runtime-built records
never pass through dyld relocation, so their int32 relatives bind them to
placement geometry.

REFINED ROUTE (named, unevidenced): emit the retroactive conformance as a
STATIC `__swift5_protocols` section in a purpose-built user dylib,
referencing the EXPORTED View protocol descriptor symbol (`$s7SwiftUI4ViewMp`,
dlsym-provable) so dyld rebinds it at load. Effort: moderate (hand-encoded
section + link against SDK tbd). If discovery works, the synthetic-body
experiment proceeds unblocked at stage 1. If dyld rejects or ignores the
record, §9 closes cleanly.
