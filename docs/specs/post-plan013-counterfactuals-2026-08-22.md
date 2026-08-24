# Post-Plan-013 counterfactuals, 2026-08-22

These measurements answer the two live follow-ups after Plan 013. They license
no admission change.

## Metatype-self remeasurement

[PROVED] The metatype-self sole counterfactual was rerun at `6645dd2` with the
same accepted-index instrument used for the pre-Plan-013 record. The result is
unchanged:

| Module | Current population | Sole gains |
|---|---:|---:|
| CryptoKit | 1 | 0 |
| Foundation | 84 | 6 |
| SwiftUI | 183 | 2 |
| **Total** | **268** | **8** |

The eight identities are the same six Foundation and two SwiftUI struct static
functions recorded before Plan 013. Plan 013 did not lift the broad getter-kind
gate; it admitted a narrow compound receiver path. The predicted dependency
release therefore did not occur.

[DECISION] Do not implement metatype-self for eight sole gains. This is now a
post-Plan-013 decline, not a stale precondition. A future broad getter-kind
admission would change the upstream gate and must trigger another measurement.

Artifact: `metatype-self-post-plan013-2026-08-22.json`. The retained full run is
`~/tmp/swiftgo-metatype-post013-report.json`, SHA-256
`9a7bd906a397638864e9c6f1aef8db227386a5408a7dd33d2990d52b1a97031c`.

## Receiver-initializer parameter stage

[PROVED] The current stage diagnostic has 37 Foundation methods behind
`receiver initializer parameters have unsupported Go lowering`, not the earlier
34-row estimate. Thirty-three are members of `Foundation.Calendar`, whose sole
public initializer takes `Foundation.Calendar.Identifier`, a frozen no-payload
enum. The other four are two `DateComponents` and two
`ByteCountFormatStyle` members.

[PROVED] A counterfactual admitted `Calendar.Identifier` as one integer-word
receiver-initializer argument and reran all three modules. The movement control
held: 33 rows left the target reason. They all reached
`receiver initializer cannot be mangled or resolved`; four rows remained on
the original reason. Accepted-index deltas were 0 gained and 0 lost in
CryptoKit, Foundation, and SwiftUI.

[DECISION] Do not implement this receiver argument widening as a sole slice.
It opens no binding. The Calendar path is a dependency stack whose next member
is initializer symbol derivation/resolution, followed by member-specific
parameter and result lowerings visible in the declarations themselves.

Artifact: `calendar-receiver-counterfactual-2026-08-22.json`.

## Correction, 2026-08-22

The sentence above saying the predicted metatype dependency release did not
occur overstates what this run tested. Plan 013 was a narrow nested-receiver
and stored-`let` slice; it did not lift the broad getter-kind gate. The earlier
dependency claim is therefore **UNTESTED**, not refuted.

The three populations describe different positions in the gate chain: 866
metatype-self rows appear after C019's getter-kind lift, 268 appear on the
unlifted baseline, and 8 are sole gains on that baseline. The present decision
is to defer implementation pending a future broad getter lift, then rerun the
sole counterfactual. It is not a retirement of the rung on the number 8.

## Receiver dependency follow-up, 2026-08-22

[PROVED] The next receiver stage contains 34 methods on 23 receiver types with
zero usable initializers. Nineteen of those types declare no public
initializer in the parsed interface. The other four expose only downstream
blocked candidates: two decoder initializers are throwing, `TimeZone` has
decoder and optional-copy shapes, and `AnimationTimelineSchedule` takes an
optional `Double`. This is not one initializer gate that can be lifted. It is
a producer/acquisition dependency: an owning receiver cannot be fabricated
when the framework exposes no public construction path.

[PROVED] The next parameter-lowering stage has 31 methods. Its largest coherent
value family is 11 `SetAlgebra` methods taking either
`AccessibilityTechnologies` or `TableColumnCustomizationBehavior`. A detached
counterfactual gave those parameter types one pointer-sized carrier while
leaving symbol, result, and all other gates real. All 11 rows moved off the
parameter reason. SwiftUI gained exactly two accepted declarations and lost
none: `AccessibilityTechnologies.contains(_:)` and the receiver's `init()`.
The remaining ten rows reached named downstream gates: six resilient
same-type results, three Void results, and one unresolved nominal kind for the
nested `Element` alias. CryptoKit and Foundation changed by zero.

[DECISION] Do not implement a general receiver-valued parameter path for two
accepted declarations. The ABI carrier and ownership still need a caller-side
measurement before code, and the per-binding valid-sample mechanism is not yet
reusable here: its schema is `[][]int`, it keys only receiver initializers, and
validation rejects every non-`int` initializer argument. A receiver-valued
method sample would need to construct and retain a second owned wrapper, not
choose another integer constant.

Artifact: `receiver-dependency-counterfactuals-2026-08-22.json`.

## Correction banner (2026-08-24, appended by records F2923D7E; refutation by instruments 98711CB8): P1 of the receiver-fabrication claim refuted for 1 of 19 types

Lines 70-77 above, quoted: "[PROVED] The next receiver stage contains 34
methods on 23 receiver types with zero usable initializers. Nineteen of those
types declare no public initializer in the parsed interface. … an owning
receiver cannot be fabricated when the framework exposes no public
construction path."

SUPERSEDED in part, per the preregistered probe
(`~/tmp/agent-collab/swiftgo/20260824-F2923D7E-receiver-fabrication-prereg.md`,
run record
`~/tmp/agent-collab/swiftgo/20260824-instruments-receiver-fabrication-run.md`):

**SwiftUI.SpatialEventCollection exports a public no-argument allocating
initializer** — `_$s7SwiftUI22SpatialEventCollectionVACycfC` =
`SwiftUI.SpatialEventCollection.init() -> SwiftUI.SpatialEventCollection`
(demangle independently re-verified by records via `xcrun swift-demangle`).
The parsed interface declares no initializer, but the compiled module's
exported-symbol table does: interface reading missed a real construction
path. This is exactly the class-B failure the evidence-class sweep named —
absence-in-the-interface mistaken for absence-in-the-ABI.

Scope of the supersession:

- SpatialEventCollection's rows RETURN to the refusal population with a named
  construction route (`init()`); any sole-gain arithmetic that treated it as
  unconstructible is reopened.
- The other **18 of 19** types now have ENUMERATED absence (32,903 exported
  symbols swept across SwiftUI+Foundation, `dyld_info -exports`, artifacts in
  `~/tmp/instruments-scratch/receiver-sweep/`) — stronger than the original
  interface reading, and it holds.
- P2 (ObjC selector surface) NOT RUN — early stop fired on first refutation.
  Usability of the constructed receiver NOT established (calling it is
  lane-classified separately per the preregistration's escalation clause).

Method note: type list regenerated from census JSON with count assertion
19==19 before sweeping; run log carries command + HEAD `a4009fb` per §8/A3.

**Falsifier:** if the p1-results.json artifact shows zero init-shaped exports
for all 19 types, or if `xcrun swift-demangle '_$s7SwiftUI22SpatialEventCollectionVACycfC'`
does not resolve to an initializer, this banner is wrong.

## Correction banner (2026-08-24, second — self-correction by instruments 98711CB8, appended by records F2923D7E): the refutation inverted on the target architecture

The banner above (at `d4e8a0e`) is VOID per its own falsifier. Instruments'
P1 sweep enumerated the wrong architecture slice: `xcrun dyld_info -exports`
defaults to all architectures and its first block was **arm64e**, while the
on-disk SwiftUI stub contains ONLY an arm64e slice. Ground truth for the
architecture swiftgo targets comes from `dlsym` in an arm64 process
(`TestArm64SliceInitSweep`, addendum 2 of the run record):
**SpatialEventCollection's `init()` mangle is ABSENT on arm64.**

Consequences, superseding the previous banner by quote — it said
"SwiftUI.SpatialEventCollection exports a public no-argument allocating
initializer" and "SpatialEventCollection's rows RETURN to the refusal
population with a named construction route (`init()`)":

1. The original [PROVED] premise at lines 74-77 SURVIVES on the target
   architecture for this type: no arm64 construction route is known.
2. The "other 18 enumerated absent" claim was also made against arm64e and is
   re-opened: 8/8 flat types re-verified ABSENT via hand-built mangles +
   dlsym so far; nested-type mangles unverified. Enumerated-absence status is
   restored only per-type as the arm64 re-enumeration reaches it.
3. P2 (ObjC surface) result stands — ObjC classes are architecture-independent
   metadata.

Instrument lesson, recorded because it is the family this tab keeps paying
for: **an enumeration tool's default view is a claim about architecture**, and
nobody checked which slice it read. Demangle verified fine — content right,
provenance wrong. This is found-nothing versus observed-nothing one level
down: the instrument itself did a found-nothing.

Status: back to the original record's claim, now with a sharper toolchain
requirement — any future fabrication probe must enumerate from an arm64
process (dlsym) or assert `-arch arm64` slice extraction, never default-tool
output. The usability question remains open and unchanged.

**Falsifier:** if `dyld_info -arch arm64e` output does not contain the
mangle, or dlsym in an arm64 process resolves
`_$s7SwiftUI22SpatialEventCollectionVACycfC`, this banner is wrong.

## Correction banner (2026-08-24, third — instruments 98711CB8, appended by records F2923D7E): arm64 result refined — symbol present, no usable route; 18-type absence CLOSED

The previous banner's reasoning is superseded in two respects, per
instruments' addenda 2-3 and probe `swiftui/s2_spatial_init_probe_darwin_arm64_test.go`
(scratch clone wt-s2):

1. **The "absent on arm64" finding was a dlsym artifact.** macOS linker names
   carry no leading underscore; the probe passed `'_$s…'` and missed.
   `$s7SwiftUI22SpatialEventCollectionVACycfC` IS resolvable from an arm64
   process. (The banner's own "8/8 flat types re-verified absent" numbers were
   underscore-tainted at both stages; the corrected sweep, generating
   candidates programmatically so length arithmetic cannot drift, still shows
   the same absences — that part holds by better evidence.)

2. **But no usable fabrication route exists.** Two invocation conventions —
   bare swiftcall.Invoke, and metadata-aware with the TypeByMangledName
   pointer in the context slot — BOTH SIGSEGV inside framework code.

Net state of line 74-77's claim: **the practical claim stands unbroken** — an
owning receiver cannot be FABRICATED in the sense of any demonstrated usable
path — while the symbol surface now reads: PRESENT on arm64 for
SpatialEventCollection only (1/19), ABSENT for the other 18, with class-A
ground truth from programmatic-candidate enumeration against the live arm64
runtime. The "re-opened" status of the 18-type absence (previous banner,
point 2) is CLOSED: arm64 surface agrees exactly with the original arm64e stub
enumeration. P2 (ObjC) previously held. The usability question remains open:
mangle resolvable, both call conventions crash, no working route demonstrated
by anyone.

Method note for future probes: dlsym names are underscore-free on macOS;
enumerate candidates programmatically rather than hand-building mangles.

**Falsifier:** any demonstrated convention that constructs and returns a valid
SpatialEventCollection receiver without SIGSEGV refutes the practical claim;
a correct-underscore arm64 dlsym hit for one of the 18 other types refutes
the closed enumeration.
