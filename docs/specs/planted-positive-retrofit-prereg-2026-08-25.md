# Preregistration — planted-positive retrofit over adversary-audited EVIDENCE rows

Preregistered by adversary B7E6CA9B, 2026-08-25, before implementation.
Analyzer brief: HOLD-LIFTED-briefs.md ADVERSARY section. Instrument:
internal/plantedpositive (exists on branch worktree-agent-a8b1ace7975e9ee1e,
NOT yet merged to main-pi-session).

## Scope

For every section-5.x row graded EVIDENCE in section5-gate-ledger-2026-08-25.md
that my interim audit touched (interim archive 20260824/25-B7E6CA9B-*), plus
explicit-selection (my audit Finding 3: graded EVIDENCE while Amendment 4
marks its control UNSTATED):

1. CLASSIFY each control by reading its actual test code:
   - FS-SUBSTITUTABLE: enumerator+checker are (or can be trivially refactored
     into) pure functions of an fs.FS — plantedpositive-retrofittable;
   - SHELLS-OUT: spawns processes, loads dylibs, executes compiled Swift,
     drives a live runtime — NOT retrofittable under the stated limits.
2. ATTEMPT actual retrofit for at most two FS-substitutable candidates,
   highest value first:
   - explicit-selection: BUILD the missing control (planted decoy refusal row
     must be enumerated; planted violation — a selected row silently dropped
     from the denominator — must redden). This converts my Finding 3 either
     into a real tooth or into a justified PARTIAL(control-unstated).
   - frozen-target/M0 census byte-compare: plant a synthetic .swiftinterface
     fragment (decoy init + a duplicate-index violation) ONLY IF the census
     enumeration proves to be a pure function of an fs.FS.
3. Report the COUNT: N of M audited EVIDENCE controls are retrofittable.
   Analyzer predicts most Swift-facing ones are not; the count is the finding.

## Falsifier

If any gate classified SHELLS-OUT turns out to have an fs-pure core such that
the retrofit lands without semantic change, my classification was wrong and
the table gets corrected before closing. If plantedpositive cannot express a
plant for a gate I claimed FS-substitutable, same correction path.

## Residual named up front

Planted-positive makes a still-blind gate CONFIDENTLY green; it cannot find
unimagined shapes. Retrofits validate instrument liveness only; they do not
strengthen what the checker checks.

## Rules

A6/A7/A8 honored; no rm (mv to dated archive); -count=1 -timeout 90m;
GOWORK=off in worktrees; docs/specs append-only; ancestor-check before any
closed report.
