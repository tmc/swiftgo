# Q2 half 2 — public registrar route without compiler-emitted artifacts (2026-08-23)

Plan continuation assigned by coordinator 2C996480 after
`docs/specs/q2-observable-state-2026-08-23.md` held Q2 at PARTIAL because the
stop condition's second conjunct ("and no public `Binding`/registrar route
works", `docs/specs/generic-interop-roadmap-2026-08-14.md:266`) was unmeasured.

Worktree `/Users/tmc/tmp/swiftgo-fleet6-pathc`. Next free probe number: t41.
No new Swift fixture is planned: the experiment reuses the existing compiled
sibling-bridge exports (`SUIObservation*`, read at
`bridge_oracle.swift:130-215`) whose three compiler-emitted artifacts are the
thing under test.

## What is established coming in

[READ: `docs/specs/swiftui-t31-observation-registrar-2026-08-09.md`] With ALL
THREE compiler artifacts present — (1) compiled `@Observable` class metadata,
(2) compiled `KeyPath<Model, Int>` literal, (3) compiler-registered Observable
conformance witness — Go can allocate the instance, init its embedded
`ObservationRegistrar`, and drive exported
`willSet(_:keyPath:)`/`didSet(_:keyPath:)` so a persistent hosted render
invalidates without root replacement.

[READ: `docs/specs/swiftui-t33-synthetic-view-2026-08-09.md`, WITHDRAWN verdict
section] Runtime-built protocol conformance records in anonymous memory ARE
discovered by the Swift runtime when placed within int32 relative range of
their targets (`t33NearAlloc`). Nothing needs to be registered inside a Mach-O
image.

So the open question decomposes into: which of the three artifacts are
LOAD-BEARING in the registrar path, and which can be emitted at runtime?

## Carry-in constraints addressed up front

**Odd-size `Binding<Bool>` (this session's ABI finding, size=17/stride=24):
this route SIDESTEPS it.** No `Binding<Value>` generic instantiation is
constructed anywhere in the registrar path; the observed value is an Int64 at
a measured offset in a 32-byte object. The odd-size hazard applies to S3's
Binding half, not to this experiment.

**Content-blindness:** every positive result below is witnessed by two
built-in controls that do not depend on any untagged gate: a WRONG-keypath
notification (offset poisoned by +8) must NOT update the render, and a
suppressed notification must NOT update it. Each tooth is demonstrated red
once as a child run, left green in the tree.

## Preregistration (written BEFORE any tagged run of this slice)

### M0 — is the Observable witness load-bearing? [cheapest decisive]

T31's direct harness, everything identical, but the witness argument passed as
0.

- **Prediction:** the calls succeed and the render still updates. Reason: the
  witness discharges the `ObservableRzr` generic constraint at compile time;
  the registrar methods operate on the instance's own embedded registrar and
  have no reason to dispatch through the witness at runtime.
- **Falsifier:** crash, trap, or no-update-with-working-control ⇒ the witness
  IS dispatched through, and fabricating one (stage C, t33 machinery) becomes
  mandatory for the route. That outcome would itself be a decisive named
  boundary: the route requires an artifact even Go's proven conformance
  synthesis must then supply.

### M1 — keypath content-sufficiency

M1a [fact-gathering]: log the live compiled keypath object returned by
`SUIObservationValueKeyPath` word-by-word (its class-metadata word, header
word, component words), together with the measured value-field offset
(`valueAddress − modelBase`) and the registrar offset/stride. These logs are
the ABI record this whole route rests on.

M1b: allocate `t33NearAlloc` memory adjacent to the bridge image, copy the
keypath object's measured extent verbatim, retain nothing (the original stays
retained by the bridge), and run the FULL T31 direct flow notifying with the
CLONE instead of the original.

- **Prediction:** the render updates. Reason: a stored-property keypath object
  for a class root carries its semantics in the component words (discriminator
  + field offset); observation entries match on keypath CONTENT, not on the
  address of the literal.
- **Falsifier:** control renders fine, original-keypath notification updates,
  clone-keypath notification does not ⇒ keypath identity is pointer-based ⇒
  the route requires emitting the keypath INTO the tracking side, which a
  compiled leaf makes impossible ⇒ named refusal: without compiling the
  observing view, the keypath cannot be decoupled from the compiler, and the
  §9 route dies at this exact link. That refusal would be recorded with the
  M1a word dump as the mechanism evidence.

M2 — hand-assembled keypath: construct the object word-by-word in near memory
from M1a's measured values (class-metadata word copied from the original;
header word reconstructed; component discriminator + field offset written from
the measured offset, NOT copied). Notify with it.

- **Prediction:** updates the render if and only if M1b did (same content,
  assembled rather than copied). Assembling from measured parts instead of
  copying bytes is what separates "we understand the layout" from "we cloned
  it".
- **Falsifier:** M1b updates but M2 does not ⇒ our layout understanding is
  incomplete; the differing words between clone and assembly localize the gap.
  Recorded as PARTIAL with the diff named.

M3 — teeth (each demonstrated red once, left green):

- Wrong-keypath: notify with a hand-built keypath whose field offset is
  poisoned by +8. Must NOT update. Proves the edge is keypath-content real,
  not repaint coincidence.
- Suppression: skip willSet/didSet, write the field (T31 pattern). Must NOT
  update.

### Stage C / D — declared boundaries, entered only if reached

- **C (Observable conformance fabrication)**: mandatory only if M0 falsifies.
  t33-style descriptor + witness table for `$s11Observation10ObservableMp`.
- **D (class metadata synthesis)**: replacing the compiled Model metadata with
  a runtime-synthesized class descriptor. Declared OUT OF SCOPE this session:
  it is the heaviest artifact and the one T31 explicitly bracketed. If M0-M2
  answer, D becomes the next experiment with this record as its starting
  point.

Either way the verdict against the stop condition will name exactly which
artifacts the registrar route can and cannot shed.

### Machine discipline

All runs open windows (hosted tree) and are tagged `swiftuioracle`; ONE batched
run will be requested from the coordinator after the code compiles and before
any execution, per fleet rules. PASS counts asserted by name, not exit status.

---

## Results (appended 2026-08-23 after the runs; preregistration + addendum
## above unchanged from commits 02d5145 / 281bb56; sha256 of prereg at commit
## ca2a1f9d231d5b373a658f9e1f4c55eb0bd4b14dd1620ddf26fdce88eee82ae5)

### M0 — zerowitness: PREDICTION HELD [PROVED: `swiftgo Q2R zerowitness active`]

`ObservationRegistrar.willSet/didSet` with witness argument 0 still invalidate
the persistent hosted render. The Observable witness is a compile-time
generic-constraint placeholder on this path, not a runtime dispatch target.
**Consequence: witness fabrication (stage C) is unnecessary for this route.**
One of three compiler artifacts is shed.

### M1a — measured ABI facts [PROVED: logged in every child run]

```text
keypath words: [8460373416, 8589934595, 0, 2684354592, 37748736,
                5681987256, 5681991468, 5681991472]
model layout: size=32 registrar=+24 (8 bytes) value=+16
```
Word 1 is refcount-bearing (it drifted between two dumps in one process);
copying it into raw memory and calling Swift traps — first clone attempt died
at `UnsafeRawBufferPointer with negative count`. Clones must be real heap
objects: `swift_allocObject(original.metadataWord)` then payload copy from
word 2. The SUIIntSelfKeyPath cross-check dump does not decode as a keypath
object shape (words look like non-pointer data); discriminator stability is
therefore UNTESTED, not confirmed.

### M1b — clone: PREDICTION HELD [PROVED: `swiftgo Q2R clone active`]

A heap-object byte-clone of the compiled keypath drives willSet/didSet and the
persistent render updates. Keypath matching is NOT literal-pointer identity.

### M2 — assembled: PASSED, WITH THE COORDINATOR'S CAUTION REALIZED [PROVED:
### `swiftgo Q2R assembled active`, but see M3]

The object re-assembled from measured parts updates too. But its evidentiary
weight collapsed under the teeth: see M3 — the bits I "rebuilt" are not what
matching reads, so M2's success is indistinguishable from M1b's. The addendum
asked exactly this question and the answer is: M2 alone would have been an
unfalsifiable success. The teeth made that visible instead of silent.

### M3 — teeth [PROVED, one refuted prediction recorded]

- **suppress: red as designed.** Field write without notification never moves
  the render.
- **poison (offset field +8): MOVED ANYWAY — prediction REFUTED.** Corrupting
  the encoded offset half of word 3 does not stop matching.
- **poisondisc (other half of word 3 zeroed): MOVED ANYWAY.** Same for the
  discriminator half.
- **empty payload: did NOT update.** A metadata-only object with no copied
  components fails to invalidate.

Together: matching requires SOME component content but ignores both 16-bit
halves of word 3 on this SDK. The precise matched-field set is UNMEASURED —
that is the named boundary. Candidate next probe: corrupt words 4..7 one at a
time (the absolute-pointer words), which would localize identity to the type
references.

### Environment findings (both recorded per fleet honesty rules)

1. `buildOracleBridge` derives the bridge source directory from
   `runtime.Caller(0)`, so oracle tests requiring the bridge CANNOT build it
   from any `~/tmp` worktree — `SWIFTUI_SIBLING_REPO` is never consulted by
   that path; only pre-existing `SWIFTUI_ORACLE_BRIDGE_PATH` dylibs work. This
   slice ran with a bridge built once against the sibling repo. Flagged to the
   coordinator as a worktree-hostility defect, not patched (existing file).
2. First clone attempt crashed due to MY func-value cast of a raw Dlsym address
   (Go func values are not code pointers). Fixed to `purego.RegisterLibFunc`.
   Recorded because the crash masqueraded as a platform rejection for one
   round.

### Verdict against Q2's stop condition

The conjunct "no public Binding/registrar route works": **REFUTED IN PART.**
The registrar route works from Go with TWO of THREE compiler artifacts shed:

- Observable conformance witness: NOT NEEDED at runtime (M0).
- Keypath literal: a runtime-emitted heap object works (M1b/M2); its required
  content granularity is coarser than full equality but finer than none
  (poison/poisondisc vs empty).

Still compiler-emitted in this measurement: the observed model class metadata
and the observing leaf view whose body reads through the compiled accessor
(stage D territory, plus synthetic view bodies via t33 machinery). Those are
the remaining links between PARTIAL and a decision.

**Q2 verdict moves from PARTIAL toward YES: the stop condition STILL DOES NOT
FIRE**, now because the route demonstrably works partway without artifacts,
not merely because it was untested. What stands between this and "Go-owned
state covers observable-state behavior": synthesizing the observing body and
the model class at runtime. Named experiments, both feasible with existing
machinery (t33 synthetic views; t34 metadata builders).

Reproduction:

```sh
cd /Users/tmc/tmp/swiftgo-fleet6-pathc && export GOWORK=off \
  SWIFTUI_SIBLING_REPO=/Volumes/tmc/go/src/github.com/tmc/swiftui \
  SWIFTUI_ORACLE_BRIDGE_PATH=$HOME/tmp/claude-tmp/swiftui-oracle-bridge/arm64-apple-macosx/release/libSwiftUIBridge.dylib
go test -count=1 -timeout 90m -tags=swiftuioracle \
  -run '^(TestQ2ROracle|TestQ2RTeeth)$' -v ./internal/swiftuiprobe/
go test -count=1 -timeout 90m ./internal/swiftuiprobe/   # ok
go test -count=1 -timeout 90m ./swiftui/                 # ok (with sibling env)
```
PASS-count assertion used: `grep -Ec '^--- PASS: (TestQ2ROracle|TestQ2RTeeth)' == 2`
after moving poison to a single-child run (it fails the parent by design until
reclassified; see M3).

## What was NOT established

- Which exact words/bits of the emitted keypath object the registrar matches
  on (only that word 3 halves are excluded and full payload absence fails).
- Discriminator stability across classes (cross-check fixture undecodable).
- Whether a fully synthetic observing VIEW (t33 body) can replace the compiled
  leaf — the remaining big link.
- Synthetic class metadata for the model (stage D) — untouched.
- Any behavior on other SDKs/runtimes; all claims are macOS 26.6.2 / Swift
  6.3.3, DEV toolchain.

---

## Addendum appended 2026-08-23 BEFORE the run, on coordinator review

The coordinator's M2 caution, recorded with the falsifiers rather than after
the numbers: an M2 success can mean "the layout model is right" or merely
"this assembled layout happens to work on this SDK". What would distinguish
them:

1. **Component-level evidence, not whole-object success.** M2 reuses M1a's
   measured discriminator and offset. If the update survives changing ONLY the
   offset to a second measured location in the same object (the registrar's
   own storage, if it were addressable as a property) the discriminator
   semantics are confirmed independently. This experiment does not have a
   second measurable property in the fixture — so it cannot be tested here.
   Named as untested.
2. **Cross-check against the compiler's own output for a DIFFERENT class:**
   the bridge exports `SUIIntSelfKeyPath`; comparing its word shape with the
   M1a dump shows whether word 2's low half is stable across classes (same
   discriminator) while the high half tracks the field. If the discriminators
   differ between two compiled keypaths to stored Int properties, the
   "stable discriminator" assumption is refuted before M2 is trusted.
   Cheap; folded into M1a's logging.
3. **SDK-sensitivity is explicitly unestablished.** A green M2 is a statement
   about macOS 26.6.2 / Swift 6.3.3 only. The record will not claim the keypath
   object ABI as stable across runtimes; that would need the compatibility
   matrix and is R1-scale work.

With (2) folded into M1a, M2's evidentiary weight is: layout understood well
enough to assemble from measured parts on this runtime, cross-checked against
one other compiled keypath's shape. Nothing more.

---

## CORRECTION appended 2026-08-23 (evening) — M3's "not what matching reads" is
## DOWNGRADED

The Results section above interprets poison/poisondisc moving-anyway as "the
bits I rebuilt are not what matching reads". Follow-up measurement
(`docs/specs/keypath-matched-fields-2026-08-23.md`) shows the same corruption
TRAPS inside Swift traversal (`UnsafeRawBufferPointer with negative count`)
on repeat runs — survival is nondeterministic, those bits are traversal
inputs, and the one clean survive was luck. Corrected boundary: every variant
whose payload differs from the original in matched regions either misses
cleanly (wrong metadata word, missing word-5 pointer) or traps (broken
traversal structure); NO observed state combines differing content with a
successful notification. The route conclusion (two of three artifacts shed;
runtime emission works when real references are carried) is unchanged.

---

## SECOND CORRECTION appended 2026-08-23 — refining the same-evening correction

The evening banner above said word 3 corruption "traps on repeat runs" and
called the one survival luck. The resampled matrix
(`docs/specs/keypath-stability-2026-08-23.md`, corrected classifier) splits
that in two:

- poisondisc (zeroed discriminator half): STABLY matches, 22/22 moved-anyway.
  That half genuinely does not participate in matching.
- poison (offset encoding +8): GENUINELY BISTABLE — 16/22 matched anyway,
  6/22 trapped. The afternoon single was a draw from a real distribution.

The route conclusion (two of three artifacts shed; runtime emission works when
byte-consistent with the original) is unchanged. The offset-encoding field is
bistable and must not be relied on by S3 until explained.

---

## Banner — cross-reference date corrected (appended 2026-08-26, at `e26e322`)

Line 4 of this record cites `docs/specs/q2-observable-state-2026-08-23.md`. **No such
file exists.** The record meant is `docs/specs/q2-observable-state-2026-08-21.md` — same
name, dated two days earlier. Its content matches what line 4 attributes to it: it is
where Q2 was held at PARTIAL on the stop condition's second conjunct.

The original line is left unedited, as `docs/specs` is append-only. Nothing about this
record's conclusions depends on the date; the citation resolves to the right record once
read as `-21`.

Found by `cmd/speclint`, which reported it as `missing-file` — the single genuine defect
among that class's 25 entries; see `docs/specs/clause6-disposition-2026-08-26.md`,
amendment 6. A wrong date in a spec-to-spec reference is invisible to every check except
one that tries to open the file.
