# Preregistration: post-plan013 receiver-fabrication probe — 2026-08-24

Author: records F2923D7E. Target claim:
`docs/specs/post-plan013-counterfactuals-2026-08-22.md:74-77`, marked
[PROVED]: "an owning receiver cannot be fabricated when the framework exposes
no public construction path." My evidence-class sweep
(`docs/specs/evidence-class-sweep-2026-08-23.md`) classified this class B —
established by interface reading only; no fabrication attempt exists in any
record. This preregistration puts the prediction on disk before any run, per
protocol §3.

## The prediction being tested

The 19 receiver types named in the source record (of 23 in the next receiver
stage) declare no public initializer in the parsed interface. The record
infers from that absence: owning receivers for them cannot be fabricated.

## Prediction (on disk before the run)

**P1:** For each of the 19 types, no exported symbol in the hosting framework
carries an initializer-shaped mangle (`…cfcC` / `…cfC` init patterns) that
`dlsym`/`nm -gU` can resolve — matching the interface reading.
**P2:** ObjC-exposed construction paths (`+new`, `init`-family selectors
visible via the Objective-C runtime where the type bridges) are absent for
the same 19.
**Falsifier shape:** resolving ANY callable initializer-shaped symbol or live
selector for one of the 19 refutes the "no public construction path" premise
and reopens the sole-gain arithmetic in the source record.

If P1 and P2 hold, the [PROVED] label upgrades from inferred-from-absence to
class-A-witnessed absence (enumerated, not grepped). If either fails, the
record gets a correction banner and the affected rows return to the refusal
population with a named construction route.

## Lane classification (stated, per protocol §4/Rule 1)

Symbol enumeration via `nm -gU` / `dlsym` / ObjC runtime introspection opens
NO window and spawns no tagged oracle child → **untagged, no lane required**.
Escalation clause: if a resolved symbol is actually CALLED to prove
constructibility (not just existence), that call goes through the existing
harness and may open a window depending on the type — the runner must
re-classify before calling, not assume.

## Execution notes

- Run log opens with command + `git rev-parse HEAD` (§8/A3).
- The 19-type list comes from the source record's census JSON, not from
  memory: regenerate the list at run time and assert count == 19 before
  sweeping.
- Any single refutation stops the sweep early and pages tab-wide — a
  constructible receiver changes Family-B/S3 arithmetic downstream.

Records does not hold the machine lane; this is offered to whichever session
next claims it. Instruments' dupkey verdict pattern applies: record what
actually happens, including "nothing happened".
