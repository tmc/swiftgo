# Orphan-instrument sweep — RESULT (2026-08-25, instruments 98711CB8)

Prereg: orphan-instrument-sweep-prereg-2026-08-25.md
(sha256 1109bb4f7fdea4ce0fbdcb3136c01e3c62871d0a593840bf071ec98a5e3ae607).

## Population

Tracked executable-shaped files: 6 instruments
(cmd/swiftgo, cmd/swiftcensus, internal/swiftuiprobe/{s1gen,v2gen},
scripts/count-ledgers.sh, testdata/census/swiftui-nested-buckets.py).
scratch/ mains are NOT tracked (.git/info/exclude) — corrected mid-sweep;
the four scratch probes are deliberate uncommitted apparatus, out of scope.

## Findings by class

(a) INSTRUMENTS WITH NO CALLER:
1. **cmd/swiftcensus** — no automated caller anywhere (grep + reading pass).
   Mitigating: it is a thin CLI over internal/census, whose gate
   (TestM0CensusGate + mutation teeth) runs under go test. The GATED thing
   has a caller; the CLI is a manual convenience wrapper over gated logic.
   Risk: low. Action: none required; boundary worth stating.
2. **testdata/census/swiftui-nested-buckets.py** — callers are README
   instructions only; output CSVs have no automated consumer
   (swiftgen tests use synthetic CSV data). CORRECTED EXERCISED CHECK:
   my first run against the DIRTY sibling printed 300/119 vs committed
   299/118; analyzer caught that this discrepancy is already documented
   and explained in the file's own README (dirty tree carries probe-added
   wrappers) and is not new drift. Re-run per the README's pristine-
   checkout protocol reproduces the README exactly: 299/118, buckets
   39/56/23, reachable 135/299 = 45.2%. The instrument WORKS and agrees.
   The structural conclusion stands on the ABSENCE OF A CALLER alone: if
   its output drifted, nothing would fail. That needs no numeric witness.

(b) DELIBERATELY OUTSIDE AN AUTOMATED CHAIN (design, not defect):
- swiftui/s1_symbol_contract_pins.go (adversary, prereg 4540cef):
  expected-incoming at sweep time; hand-owned pin table whose value IS
  independence from the generation chain. Must never be "fixed" by
  generating it.
- scratch/* probe mains: throwaway probes per their own docs; excluded
  from tracking on purpose.
- docs/specs/*.swift archived probes: recorded measurements, not live
  instruments (each has a paired .md with results).

(c) CANNOT DETERMINE:
- Whether cmd/swiftgo subcommands beyond inspect/gen/census/ledger
  (verify?) are fully exercised — the drift test builds and execs the
  binary but I did not enumerate per-subcommand coverage.
- s1gen/v2gen: referenced by go:generate and their outputs are gated
  (drift gate), but I did not verify the directives run in CI-equivalent
  automation — no CI exists in this repo; go:generate runs only when a
  person runs it.

## Zero-verification

- cmd/: fully enumerated (2 entries), both read.
- scripts/: fully enumerated (1 entry), now called.
- Tracked executables by permission bit: same two files as pattern sweep.
- No other tracked .sh/.py/main.go exists (git ls-files cross-checked).

## The lesson, generalized

count-ledgers.sh was not unique: nested-buckets.py shares its exact
failure shape (works when run, wrong-capable, nothing watching). The
difference: count-ledgers printed a number people quote; buckets.py's
numbers are already frozen in docs. Both needed either a caller or an
explicit retired-instrument marker.
