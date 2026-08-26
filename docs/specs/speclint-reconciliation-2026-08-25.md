# speclint population reconciliation — 2026-08-25 (instruments 98711CB8)

Analyzer's stop-condition held: my first landing saw 8.7% of citations and
1.5% of problems and called it "directionally identical." This record
reconciles the two populations as a NAMED SET per instruction. Nothing
deleted; my errata (764b5c5) stands.

## Measured, same corpus, same moment (shared HEAD, both tools run today)

| | original tool | mine |
|---|---:|---:|
| citations seen | 1787 | 155 |
| problems | 464 | 9 |

Problem classes in the original's 464: bare-name 348, external 73,
missing-file 37, line-range 4 (my regex counted none of these because it
required backticks AND a `path:N` shape AND skipped bare names).

## Named-set adjudication (hand-checked sample)

1. MISSING-FILE class is REAL rot my tool was blind to:
   - `internal/objcblock/synth_darwin.go`, `helper_darwin.go` — package
     deleted (cited by c1a/c2a specs). Confirmed: directory does not exist.
   - `swiftgen/testdata/gen173263601/swiftfixture.go` — temp-dir citation,
     unresolvable by construction.
2. LINE-RANGE class is REAL rot: `swiftui/button_darwin_arm64.go:101-208`
   cited but file has 197 lines; `hstack_darwin_arm64.go:71` cited, file
   has ~68-69 lines (already in my errata). Range-END checks are a distinct,
   stricter check than my single-line bound — the original is better here.
3. BARE-NAME class splits:
   - `swiftruntime.go:570-576` → resolves to swiftruntime package file,
     content plausible at those lines — REAL citation, my tool blind.
   - `managed.go:50-68` → exists (274 lines) — REAL, blind.
   - A tail of bare-name rows cite files with no path anchor at all; these
     need per-citation disambiguation and are listed, not graded.
4. EXTERNAL class (73): citations into SDK headers (include/swift/ABI/*)
   — not repo-resolvable by design; correctly a separate class, not "dead."

## Verdict on the two tools

The original's four-class separation (missing-file / line-range /
external / bare-name) is the correct structure; mine collapsed external
and bare-name out of existence. ACTION: adopt the original from
.claude/worktrees/agent-a74a8b47263b2cee3/cmd/speclint as the canonical
linter; my implementation is superseded by this record (kept for the
audit trail, not for use). My errata's seven findings remain valid — all
were independently confirmed against the original's output classes.

## What I did not establish

- Per-citation grading of all 348 bare-name rows (sampled 3, all real).
- Whether any of the 73 external citations are themselves stale (out of
  repo scope by definition).

---

## BAND — 2026-08-25, on landing to fin/speclint. Content VERBATIM above, unedited.

Landed from rescued commit `0a09a83` (tag `rescued/speclint-0a09a83`). This
record is the author's own retraction of the "directionally identical" claim
and it stands. Two updates, neither an edit to anything above.

**CORROBORATED INDEPENDENTLY.** Its problem-class decomposition — "bare-name
348, external 73, missing-file 37, line-range 4" — was reproduced today from a
clean re-run of the landed binary against the root named in
`docs/specs/section5-gate-ledger-2026-08-25.md:507`, giving 348 / 73 / 39 / 4
summing to 464. The `missing-file 37` above reads 39 today; the two-citation
difference is not adjudicated here.

**NEW, AND IT REVISES THE MEANING OF THE 348.** The bare-name class is
inflated by an artifact of the instrument, not by the corpus. `index` walked
into the four agent worktrees under `.claude/worktrees/`, each holding a full
second copy of the tree. That made nearly every basename ambiguous, so
bare-name citations that resolve uniquely in a clean checkout were demoted to
the ungradeable class. Measured, same commit `ebbe131`, same 1846 citations:

    main checkout, 4 nested worktrees present:  bare-name 348, 464 problems
    clean checkout, none present:               bare-name 176, 305 problems

190 problems are present in the first and absent in the second. `swiftui`'s
`header.go` is one file in a clean tree and five with the worktrees indexed.

FIXED in `cmd/speclint`: `index` no longer descends into a nested checkout
(a directory holding its own `.git`). Pinned by `TestNestedCheckoutNotIndexed`,
which reddens when the skip is removed. The same command that yielded 464
before the fix yields 280 after it, against the same commit.

**Consequence for the published figure: 464 is exactly reproducible AND
roughly a third of it is instrument contamination.** Both are true. Quote 464
only as "the 2026-08-25 measurement, taken from a checkout with four nested
agent worktrees"; do not quote it as a count of citation rot.

**Its "what I did not establish" section still stands**: the 348 (now 164) are
still ungraded, and this branch does not grade them. But see the band on
`docs/specs/speclint-errata-2026-08-25.md` — five hand-confirmed rots are known
to be sitting inside that bucket, so it is known-not-clean.
