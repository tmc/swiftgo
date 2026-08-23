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
