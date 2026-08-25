# swiftgen indirect-result predicate preregistration — keyed on frozenness + measured layout

Author: path-a (7A91760B). Base: shared main tip at time of preregistration
commit (re-derived at landing per A7). Assigned slice per HOLD-LIFTED brief.
Preregistration committed before any implementation; sha256 goes in the
landing commit message.

## The defect

swiftgen/swiftgen.go:2734-2741 decides indirect-result categorically:
class -> result in x0; every non-class -> IndirectResult:true. Correct today
only because (a) the sole generated consumer binds resilient types, where
sret(%swift.opaque) IS the ABI, and (b) @frozen structs are blanket-refused
as receivers ("frozen receiver", :1581-82; skip at :2409-11), so no frozen
plan is ever emitted. ~350 of ~962 SwiftUI/SwiftUICore types are @frozen —
the S-series surface — where the categorical rule would emit WRONG plans
(small POD frozen structs return directly in registers per documented
swiftcc; Divider's sret-opaque shape applies to resilient types only).

## Measured premises

P1. UnitPoint probe (this session, runtime VWT): size=16, stride=16,
    flags=0x7 (POD/loadable) — real 2-word frozen structs measure as plain
    POD. Font.Weight nested type did not resolve from mangled name alone.
P2. Divider counter-example retained: VWT size cannot decide indirect-result
    for resilient types (Divider measures size=0/stride=1 yet its ABI is
    sret-opaque). Therefore FROZENNESS (static interface fact, already
    parsed as ParentFrozen) is the discriminator between "layout known ->
    apply documented register rules" and "layout unknown -> opaque sret".
P3. Fixture corpus already carries the falsifier population:
    internal/fixture/fixture.swift:651-675 defines @frozen AccF1..AccF4
    (1..4 Int fields) with public inits.

## Change set

1. Predicate at :2734: class unchanged; non-class becomes:
   - resilient (not ParentFrozen): IndirectResult = true (unchanged);
   - @frozen with all-Int init params totaling <= 2 words (16 bytes):
     DIRECT Result{Int} — single word Reg0; two words via Count:2 if the
     executor supports multi-register results, else refuse by name;
   - @frozen exceeding measured limits: refuse by name ("frozen struct
     exceeds direct-return population"), never guess.
2. Relax the frozen-receiver refusal (:2409-11, :1581-82) ONLY for frozen
   structs admitted by the measurable predicate above; all other frozen
   refusals stand. This coupling is inherent: an indirect-result predicate
   for frozen types is untestable while frozen receivers are blanket-refused.
3. Test: bind AccF1.init(a:) (and optionally AccF2 for Count:2) through
   generate(t); assert emitted plan has IndirectResult=false and matches a
   live invocation (construct via bound plan, read back field bits).
   Include the red-under-old-rule assertion: old categorical rule would
   have set IndirectResult=true for this exact declaration.

## Falsifiers

F1. Bound AccF1 plan disagrees with runtime behavior (invocation yields
    wrong field bits / handle unusable).
F2. Old-rule case does NOT go red (mutation of the new predicate back to
    categorical must flip the AccF1 differential RED — proves discrimination).
F3. Resilient plans change (cryptokit population untouched: diff generated
    plans shows zero movement on resilient entries).
F4. Counts move without explicit pinned manifest change.

## Gate sequence

g1. Null PASS on base. g2. Scratch mutations -> RED both directions ->
precise restore. g3. Landed tree: full ./..., witness counts by grep,
merge-base --is-ancestor BEFORE reporting closed.
