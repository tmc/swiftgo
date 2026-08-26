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

---

# 2026-08-25 LANDING RECORD — supersedes lines 30-45 (Change set) and refines line 36

sha256 of the preregistration as committed at 3ec80c1 (lines 1-67 above, i.e.
this file before this banner):
1b67ee10926396d1d38ad5f3da8db3bfd15ecf4d01e81dfb2398f81b7754e019

Branch finish/path-a, worktree /Users/tmc/tmp/swiftgo-finish-patha, base
31c867d (3ec80c1 verified an ancestor with `git merge-base --is-ancestor`).

## Measured, superseding the assumed limit

The preregistration (line 36) predicted the direct-return population as
"@frozen with all-Int init params totaling <= 2 words (16 bytes)". THAT LIMIT
IS REFUTED BY MEASUREMENT. The prediction is kept here beside its refutation
rather than edited. Caller-side LLVM declarations, emitted with
`swiftc -emit-module -enable-library-evolution` then `swiftc -emit-ir` from a
separate client module (Apple Swift 6.3.3), committed as
swiftgen/testdata/initresult/caller-decls.ll:

    declare swiftcc i64                         @"$s1m9FrozenOneV1aACSi_tcfC"(i64)
    declare swiftcc { i64, i64 }                @"$s1m10FrozenPairV1a1bACSi_SitcfC"(i64, i64)
    declare swiftcc { i64, i64, i64, i64 }      @"$s2m410FrozenFourV1a1b1c1dACSi_S3itcfC"(i64, i64, i64, i64)
    declare swiftcc void @"$s1m10FrozenFiveV1a1b1c1d1eACSi_S4itcfC"(ptr noalias sret(%T1m10FrozenFiveV) captures(none), i64, i64, i64, i64, i64)
    declare swiftcc void @"$s1m12ResilientOneV1aACSi_tcfC"(ptr noalias sret(%swift.opaque), i64)
    declare swiftcc void @"$s1m13ResilientPairV1a1bACSi_SitcfC"(ptr noalias sret(%swift.opaque), i64, i64)

The direct-return boundary is FOUR result registers, not two. P2 is confirmed
in the sharpest possible form: FrozenOne and ResilientOne are the same eight
bytes and have opposite conventions, so size cannot decide indirect return —
frozenness does.

## Site survey correction, superseding the brief's list of four sites

Of the four cited sites, only ONE was the isClass proxy. Line numbers
re-derived with grep -n; the proxy is cited at its BASE-TREE line (31c867d),
the untouched three at their landed lines (identical in both trees):

  - swiftgen/swiftgen.go:2734 at base 31c867d — the isClass proxy. REPLACED;
    the landed call site is swiftgen/swiftgen.go:2738
    (`result, indirect, refuse := initResult(gr.isClass, init.ParentFrozen, initParams)`).
  - swiftgen/static.go:143 — keyed on `owned.TypeName != ""`, and ownedValueFor
    already refuses frozen. Correct as written; not touched.
  - swiftgen/swiftgen.go:2055 — keyed on the result SHAPE (struct wider than
    four words / existential / opaque). Correct as written; not touched.
  - swiftgen/valuechain.go:213 — keyed on `owned != nil`, same refusal.
    Correct as written; not touched.

## What landed

1. swiftgen/initresult.go: `initResult(isClass, frozen bool, initParams
   []string)` returning (ResultSpec, indirect bool, refuse string). Class ->
   x0. Resilient -> x8 at every size. Frozen with 1..4 all-Int parameters ->
   direct, Count = len(params). Every other frozen case is REFUSED BY NAME
   (no parameters; a non-Int parameter, where the signature does not determine
   the stored layout; more than four words).
2. swiftgen/swiftgen.go: the receiver init plan is decided by initResult.
3. swiftgen/testdata/initresult/caller-decls.ll: the compiled evidence.
4. swiftgen/initresult_gate_test.go: the gate. Enumerates the IR corpus and
   checks the predicate against it, with a planted DECOY declaration the
   enumerator must find, a planted VIOLATION the checker must report, and a
   MUTATION TOOTH (`initResultIsClassProxy`, the replaced categorical rule)
   that must go RED on at least three frozen entries. Population assertions
   refuse a one-regime or one-convention corpus.
5. swiftgen/initresult_population_darwin_test.go: measures F3 rather than
   asserting it — every emitted receiver init plan is compared against what
   the categorical rule would have emitted. 10 classes, 40 structs, zero
   movement.

## What did NOT land — preregistration item 2 is NOT done

The frozen-receiver refusal (swiftgen/swiftgen.go:1581-1582 "frozen receiver"
and the `d.ParentFrozen` skip at swiftgen/swiftgen.go:2409) is UNCHANGED. Counts pinned at
swiftgen/swiftui_first_blocker_darwin_test.go:56 ("frozen receiver": 94) and
swiftgen/swiftgen_darwin_test.go:1474 (5) did not move, and no AccF1 receiver
binding was emitted.

Consequence, stated plainly: F1 is UNMEASURED. The frozen branch of the
predicate is validated against compiled DECLARATIONS, not against a live
invocation, because no frozen receiver reaches receiverBinding today. The
predicate is correct where it is measured and refuses where it is not, but
"a bound frozen struct initializer works at runtime" remains unevidenced.
Relaxing the admission is the follow-on slice; the population test in item 5
goes RED the moment it happens, which is the intended handoff signal.

## Gate results actually observed

  - Null PASS: `go test -count=1 -timeout 90m -run TestInitResult ./swiftgen/`
    -> ok.
  - Mutation A (frozen branch reverted to the categorical proxy) -> RED on
    FrozenOne, FrozenPair, FrozenFour plus three refusal cases.
  - Mutation B (never indirect) -> RED on ResilientOne, ResilientPair.
  - Precise restore from a scratch copy; `git diff` showed swiftgen.go only.
  - Full `go test -count=1 -timeout 90m ./...`: every package ok except
    ./swiftui, which fails IDENTICALLY on the unmodified base 31c867d
    (TestS1PlannedSymbolsAreGenerated, plus SWIFTUI_SIBLING_REPO chdir
    failures). Baseline, not a regression.
