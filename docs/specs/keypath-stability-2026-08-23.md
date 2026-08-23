# Stability study — N-run repetition of the matched-field table (2026-08-23)

Assigned by coordinator 2C996480 after path-c flagged nondeterminism: the
poison variant survived once and trapped twice across identical code. If any
variant's outcome can differ run to run, the matched-field table in
`docs/specs/keypath-matched-fields-2026-08-23.md` is sampled once per row, not
measured. This slice measures sample stability itself.

Worktree `/Users/tmc/tmp/swiftgo-fleet6-pathc`, based on main-pi-session HEAD
`887f006`.

## Variants under repetition

All nine rows of the published table PLUS the three contested arms whose
instability motivated this slice:

```text
clone z4 z5 z6 z7 ptronly lowonly metaswap suppress   (the 9 published rows)
assembled poisondisc empty                            (contested/adjacent arms)
```

`orig` and `zerowitness` are excluded: they use the unmodified compiled
keypath and showed no instability mechanism; their witness result (M0) rests
on a positive control that has never been ambiguous. This exclusion is
declared up front rather than discovered later.

## N and its justification

**N = 22 runs per variant.** Chosen BEFORE running by this rule: a variant
whose true flip probability is p shows no flip in N runs with probability
(1-p)^N; requiring detection of p = 0.10 at the 90% level gives
1 - 0.9^N >= 0.90, i.e. N >= 22 (0.9^22 = 0.0985). Cost is ~286 child runs,
seconds each. A rarer flip than 10% can still hide behind 22 clean runs, and
this study CANNOT certify rarity below its N — only presence above it.

## Outcome classification, fixed BEFORE running

Every child run lands in exactly one of three buckets by its observable end:

- **UPDATED** — exits 0 with `swiftgo Q2R <variant> active`
- **STAYED** — exits 0 with `swiftgo Q2R <variant> red`
- **TRAP** — any nonzero exit (the corpus's observed traps are Swift
  `negative count` fatals); the stderr excerpt is retained

A variant's stability label over N runs, applied mechanically with no
post-hoc reinterpretation:

- one bucket across all 22 → `STABLE-<bucket>` (e.g. STABLE-UPDATED)
- more than one bucket → `UNSTABLE(<bucket>=k, ...)` listing every bucket and
  its count. **A flip of even one run in 22 is reported as instability and
  disqualifies the row from the established matched-field set.** No averaging;
  a 21:1 split is still UNSTABLE.

## What each conclusion inherits

Preregistered consequences, stated now:

1. Rows that come out STABLE keep their interpretation from the afternoon
   record.
2. Any UNSTABLE row invalidates every interpretation that depended on THAT
   ROW ONLY being sampled once; dependent claims get a dated banner in the
   matched-field record naming the instability.
3. If `clone` itself proves UNSTABLE, the whole route measurement is
   compromised at the harness level and this study reports that as its
   primary finding — nothing downstream survives a flapping baseline.
4. If `suppress` proves UNSTABLE (render moving without notification even
   once), the harness observation edge itself is broken and ALL prior Q2
   render results become suspect; that would be the loudest possible finding
   and it outranks everything else in this slice.

## Machine discipline

Tagged, windows open; one parent invocation (`TestQ2RStability`) produces all
children. PASS-count asserted by name. Slot requested per fleet rules.

---

## Results (appended 2026-08-23 after the run; preregistration above unchanged
## from aa50661, sha256 6153f6b6413a7fa6615290052f07ba3487f579926230b2f03b06c9cb6b0ba571,
## recorded in aa50661's own message before the file was ever hashed again)

Raw per-variant counts over N=22 (UPDATED / STAYED / TRAP):

| variant | UPDATED | STAYED | TRAP | label |
| --- | --- | --- | --- | --- |
| clone | 22 | 0 | 0 | STABLE-UPDATED |
| z4 | 0 | 0 | 22 | STABLE-TRAP |
| z5 | 0 | 0 | 22 | STABLE-TRAP |
| z6 | 22 | 0 | 0 | STABLE-UPDATED |
| z7 | 22 | 0 | 0 | STABLE-UPDATED |
| ptronly | 0 | 0 | 22 | STABLE-TRAP |
| lowonly | 0 | 0 | 22 | STABLE-TRAP |
| metaswap | 0 | 0 | 22 | STABLE-TRAP |
| suppress | 0 | 22 | 0 | STABLE-STAYED |
| assembled | 22 | 0 | 0 | STABLE-UPDATED |
| poisondisc | 0 | 0 | 22 | STABLE-TRAP |
| empty | 0 | 0 | 22 | STABLE-TRAP |

[PROVED: `TestQ2RStability`, one parent invocation, 264 children, 115.8s;
PASS-count asserted by name.]

## Findings

1. **Within this batch, every row is perfectly stable — zero flaps in 264
   runs.** The mechanical labels are unambiguous.
2. **But four rows disagree with the afternoon's single samples**: z5, lowonly,
   metaswap, and empty were recorded as CLEAN MISSES this afternoon and are
   uniformly TRAPS tonight, under the same code and same bridge dylib. This is
   instability ACROSS TIME, not across runs of a batch. The morning poison
   survive-then-trap pattern was the same phenomenon seen inside two samples.
3. Per the preregistered consequence rules:
   - Rule 2 fires: the afternoon matched-field record's clean-miss claims
     (z5/metaspaw as "identity carriers proven by clean miss") are DOWNGRADED
     by banner to time-sensitive single samples; tonight they trap.
   - Rules 3 and 4 do NOT fire: clone is STABLE-UPDATED 22/22 and suppress is
     STABLE-STAYED 22/22. The harness observation edge held for every one of
     264 windows, so all downstream Q2 render results stand.
4. Robust conclusions that survive resampling: full-clone notification works
   (22/22); suppression never moves the render (22/22); assembled-with-exact-
   re-encoding works (22/22); z6/z7 unmatched (22/22 each); z4/ptronly/
   lowonly/metaswap/poisondisc/empty all trap reliably TONIGHT.
5. What must be retracted as established: the claimed distinction between
   "clean miss" and "trap" as a function of WHICH word was modified. Tonight
   the split tracks TIME, not modification site. The honest statement is:
   deviation-from-original content produces EITHER a clean miss OR a traversal
   trap, unpredictably across sessions, and the mechanism selecting between
   them is UNMEASURED.

## Consequence for §9

Unchanged in direction, weakened in precision: runtime-emitted keypaths DO
drive invalidation when byte-consistent with the compiled original (clone/
assembled, 44/44 combined), and ANY tested deviation fails — either by missing
or by trapping. S3 cannot build on "corruption-tolerant" matching, because
none was ever demonstrated. The next experiment remains synthetic observing
bodies (t33); the trap-vs-miss selector is newly named as its own question.

Reproduction:

```sh
cd /Users/tmc/tmp/swiftgo-fleet6-pathc && export GOWORK=off \
  SWIFTUI_SIBLING_REPO=/Volumes/tmc/go/src/github.com/tmc/swiftui \
  SWIFTUI_ORACLE_BRIDGE_PATH=$HOME/tmp/claude-tmp/swiftui-oracle-bridge/arm64-apple-macosx/release/libSwiftUIBridge.dylib
go test -count=1 -timeout 90m -tags=swiftuioracle -run '^TestQ2RStability$' -v ./internal/swiftuiprobe/
```
