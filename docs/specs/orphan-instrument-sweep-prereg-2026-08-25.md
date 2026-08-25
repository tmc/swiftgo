# Orphan-instrument sweep — preregistration (2026-08-25, instruments 98711CB8)

## Question

Are there instruments in the repo with no caller — scripts, generators,
checkers, validators whose failure could never reach a person?

Motivation: count-ledgers.sh sat uncalled AND printed a wrong number
(40 for a 77-site population). An uncalled instrument can be neither
trusted nor distrusted; it has never been exercised against anything.

## Population (structural definition, fixed before reading results)

All git-tracked files that are executable-shaped:
- `*.sh`, `*.py`, executables (perm +x)
- `package main` .go files outside _test.go
- `go:generate` targets
- standalone probe `.swift` files under docs/ and testdata/

Excluded from "instrument" (with reason): library packages whose gates run
under `go test ./...` (caller = go test by construction); example apps
(product, smoke-tested); archived measurement text in docs/specs/*.swift
where the paired spec records the already-taken measurement.

## Method (two passes, kept independent)

1. STRUCTURAL: enumerate population mechanically; for each candidate,
   grep the repo for its basename/path excluding itself.
2. READING: read each candidate and its plausible callers (docs, READMEs,
   go:generate directives, tests that exec binaries) to find callers a
   grep cannot express (variables, indirection, comment references).

## Zero-verification duty

Every "no uncalled instruments in X" must state how X was searched and
why a candidate there would have been found.

## Known limits (declared in advance)

- A caller referenced only in an untracked file or a human's memory is
  invisible to both passes.
- "Referenced somewhere" ≠ "exercised": a reference in a SKIP-if-missing
  test does not exercise an instrument.
