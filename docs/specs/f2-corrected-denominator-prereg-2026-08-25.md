# F2 accounting on the corrected denominator — scope + predictions (2026-08-25)

Brief: PATH-C slice from 8A8CFC97 HOLD-LIFTED briefs. "Your 884/deduped walk
plus path-b's init fix. Do not publish a count without both."

## Dependency state at prereg time

Path-b's brace-tracker fix (294 @_alwaysEmitIntoClient orphan inits with
Scope="unknown") has NOT landed on main-pi-session yet (tip e518811 is a docs
banner). This preregistration fixes MY scope and thresholds now; the run and
any published number wait until their fix is an ancestor of main-pi-session.

## Scope

Re-run TestF2SDKWideAccounting (my existing gate: 884-file SDK-wide walk,
deduped declaration totals, committed discovery baseline, five teeth) once
path-b's parser correction lands. Emit the per-module INIT denominator
correction for SwiftUI + SwiftUICore specifically (old vs new as a pair).

## Predictions (fixed before any corrected-parser run)

**P-TOTALS-STABLE**: total parsed declaration counts per module are UNCHANGED
by the fix — it re-HOMES 294 orphan inits into their enclosing types; it must
not add or delete declarations. Falsifier: any per-module total delta ⇒ the
parser fix altered population, not just attribution ⇒ stop and investigate
before publishing anything.

**P-ORPHAN-COLLAPSE**: Scope="unknown" init count drops from ~294 toward ~0
across the two modules (small residue acceptable if genuinely ambiguous;
residue must be named, not averaged).

**P-PAIR**: old and new init denominators publish together, per module,
labeled; no silent replacement.

## Rules

Accounting only (clause 1 still holds); untagged parse runs; usual landing
discipline (A6 ff-only-from-inside-shared-repo, append-only specs,
ancestor-check before reporting closed). If path-b's fix lands with different
semantics than assumed here, this prereg gets a dated addendum BEFORE the run.

## ADDENDUM (same day) — P-TOTALS-STABLE replaced; analyzer's correction INDEPENDENTLY REPRODUCED

I re-ran their 30-line probe myself against SwiftUI's shipped arm64e
interface via the repo parser: total=5495, unknown-scope=306 (294 init +
12 var). The 12 non-init invented decls, enumerated by name BEFORE path-b's
fix lands:

    predicted, animation, alignment, animation, i, copy,
    scene, root, value), value), value), widget

("value)" is a mid-token parse fragment — not a valid identifier.)

**P-TOTALS-STABLE IS WITHDRAWN** — it would have aborted on a correct fix.
Replaced by:

**P-TOTALS-FALL-BY-EXACTLY-THE-INVENTED-SET**: post-fix per-module totals
fall by exactly the decls whose Scope was ScopeUnknown AND Kind != init —
12 for SwiftUI on this SDK (SwiftUICore count to be enumerated at run time
by the same pre-fix probe). Any OTHER delta is the stop condition. The
post-fix diff is checked against this NAMED list, not a bare count.
P-ORPHAN-COLLAPSE and P-PAIR stand as written.

## ADDENDUM 3 — full PRE-FIX list pinned, both modules (8A8CFC97)

Enumerating SwiftUICore "at run time" would not be preregistration. Measured
NOW, pre-fix: SwiftUI total=5495 unknown=306 (294 init + 12 var);
SwiftUICore total=4387 unknown=198 (**135 init + 61 var + 2 FUNC**). The func
kind is NEW and absent from SwiftUI: `comparisonValue`, `areInNondecreasingOrder`
— fabricated PUBLIC FUNCTIONS with plausible-looking API names a reviewer
would not have caught by eye. Not a var-only phenomenon.

The complete pre-fix invented-decl list (both modules, sorted, 78 lines) is
pinned as TRACKED testdata: `swiftgen/testdata/invented-decls-prefix-20260825.txt`,
sha256 **6e8ddd4830e64b3ad0f05ddd119ffd53043398ab1b365b13e93da49d2e76cdb9**
(verified unchanged after copy; provenance witness for the pre-tracked authoring
order lives at ~/tmp/agent-collab/swiftgo/20260825-invented-decls-prefix.txt,
kept, never rm'd). The original external-only citation was itself citation rot —
caught by 8A8CFC97 before it cost anything.
P-TOTALS-FALL-BY-EXACTLY-THE-INVENTED-SET now checks the post-fix diff
against THAT pinned list+hash: expected fall = 12 (SwiftUI) + 63 (SwiftUICore:
61 var + 2 func) + any init-attribution movement per P-ORPHAN-COLLAPSE.
Any delta beyond those = stop condition.

## ADDENDUM 2026-08-25 (path-b, branch finish/path-b) — P-TOTALS-FALL-BY-EXACTLY-THE-INVENTED-SET IS **REFUTED**

This addendum supersedes lines 42-62 (the first ADDENDUM, added by 11d1b30) and
lines 78-83 of this file. Those lines stand as the record of a prediction that
was made before the fix existed and that the fix refuted. They are NOT edited.

The brace-tracker fix landed on branch finish/path-b. Measured with the fixed
parser against the same shipped arm64e interfaces (Xcode MacOSX.sdk):

    module        pre-fix total   post-fix total   delta   unknown-scope
    SwiftUI            5495            5609        +114    306 -> 0
    SwiftUICore        4387            4435         +48    198 -> 0
    CryptoKit (CLT)     522             517          -5      1 -> 0
    CryptoKit (Xcode)   570             565          -5
    Foundation         6784            6568        -216
    CoreML              433             432          -1
    swiftfixture        687             689          +2

**Totals did not fall by the invented set. Two of the six modules' totals ROSE.**

Why the prediction was wrong: it modelled the defect as ADDITION only — the
parser inventing declarations out of body text. The defect had a second half
the prediction did not model. An `@_alwaysEmitIntoClient` initializer prints
its attributes, its header and its body-opening brace on ONE line; that line
matched the attribute-only branch and was consumed as an attribute run, so the
real declaration was **swallowed**. Fixing the tracker therefore both REMOVES
invented declarations and RESTORES real ones, and the sign of the net delta is
whatever the module's mix happens to be. SwiftUI ships far more inline-bodied
declarations than it does invented body lines, so its total rose.

What DID hold, and is the stronger evidence:

  * **Accepted is unchanged in every module measured.** SwiftUI 343 -> 343,
    Foundation 235 -> 235, CryptoKit 71 -> 71 (and 59 -> 59 for the K5/K6/K7
    chain baselines). No binding moved; only denominators did.
  * **Every "scope unread: *" refusal bucket is now empty.** SwiftUI's were
    243 emit-into-client + 38 unsupported-shape + 8 actor-isolated + 5
    inlinable = 294, which is exactly the 294 orphan inits the prereg named.
    Foundation's were 49 + 27 + 14 = 90.
  * **The named invented decls are gone.** CryptoKit's five are identifiable
    by name: aesGCMOverhead, chachaPolyOverhead, hasher x2 and one unnamed
    init — all local `let`s and call fragments inside `@inlinable init<D>`
    bodies at CryptoKit.swiftinterface:360 and :460.
  * **The fixture ledger gained exactly two real declarations** and lost none:
    swiftfixture.ObjCBox.init() and swiftfixture.D2bxObjCBox.init().

The replacement property, which the landed gate enforces
(swiftinterface/brace_scope_gate_darwin_test.go):

**P-NO-UNKNOWN-SCOPE**: parsing a well-formed shipped .swiftinterface yields
ZERO declarations at ScopeUnknown, over a population of at least 3000 decls,
in the same run in which a planted decoy declaration is found and a planted
scope violation is caught. Reverting the fix reddens it at exactly 306 for
SwiftUI — the preregistered pre-fix number.

Consequence for F2: the corrected denominator is not a subtraction. Any F2
rerun must re-measure both halves per module; a run that assumes the total can
only fall is measuring the wrong thing.
