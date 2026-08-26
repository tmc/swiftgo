# S3 executable gate — scope + predictions (2026-08-25 finishing run)

Lane: PATH-C. Do NOT touch swiftgen/. Planted-positive mandatory.

## What the gate is

`swiftui/s3_state_controls_gate_test.go` (untagged, fs.FS-pure):

1. ENUMERATOR (pure function of fs.FS over swiftui package sources,
   `_test.go` excluded): discovers S3 capability units —
   - state classes: types with paired direct-resolution get/set symbols
     (`s1Symbol*Get*`/`s1Symbol*Set*` or Binding plan pairs);
   - controls: leaf/control constructor symbols wired into leaves;
   - callback hooks: callback-registration symbols;
   - close/refusal machinery: registry Close + use-after-close refusal sites.
2. CHECKER: per enumerated unit, S3 clause mapping — two-way access for
   state, callback wiring for interactive controls, closed-entry refusal
   present for registries. Missing half of a pair = RED naming the unit.
3. PLANTED DECOY (enumerator polarity): same-run injected fs.FS file
   declaring a synthetic capability marker MUST be found; if the enumerator
   misses it, gate FAILS as vacuous — never PASS-by-finding-nothing.
4. PLANTED VIOLATION (checker polarity): same-run injected UNPAIRED state
   class (getter without setter) MUST turn checker RED naming it.
5. OUTPUT: JSON coverage table capability×clause + explicit UNMEASURED list
   (runtime-behavioral clauses: programmatic set, physical edit, callback
   delivery, focus, post-close rejection — these need the hosted runtime and
   are named, not claimed). Gate verdict vocabulary: COVERED-STATIC /
   RUNTIME-UNMEASURED; it may not claim S3 EVIDENCE.

## Predictions

**P-DECOY**: injected marker found in same run. Falsifier: missed ⇒ gate
reports its own vacuity and fails.
**P-VIOLATION**: injected unpaired class goes red with the unit named.
Falsifier: silent acceptance ⇒ checker blind, gate fails.
**P-REAL-POP**: on the real tree, ≥2 state classes (Bool via BoolBinding,
Int64 via Binding) enumerated with complete pairs, ≥1 callback hook, ≥1
close-refusal site; zero unpaired units on the REAL tree (falsifier: any
real unpaired unit = genuine S3 gap, reported as finding).
**P-RUNTIME-HONESTY**: runtime clauses appear ONLY in the UNMEASURED list
this run; no EVIDENCE claim is emitted without them.

Runtime-clause execution is explicitly OUT OF SCOPE this run (finishing-run
budget); the gate ships with the unmeasured list so the next run can fill it
without re-deriving the enumerator.
