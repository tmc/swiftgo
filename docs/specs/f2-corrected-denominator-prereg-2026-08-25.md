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
