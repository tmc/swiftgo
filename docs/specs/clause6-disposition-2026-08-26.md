# Clause 6 disposition — all unresolved citations categorised (2026-08-26, instruments)

Baseline after QUOTATION exclusion: 1970 citations = 1727 resolved +
243 unresolved. Every unresolved row is in exactly one class below.

## 1 RESOLVED — 1727
Exists at HEAD, offsets re-derived by speclint against current file length.

## 2 QUOTATION — 121 (excluded BY THE INSTRUMENT)
Catalogue records (speclint-errata*, -landing, -reconciliation,
-external-grading) cite known-bad paths as their subject matter.
`speclint -catalogue ...` excludes them mechanically.

## 3 UPSTREAM-PINNED — 19 + 23 = 42
- SDK/toolchain sources (include/swift/ABI/*, stdlib/public/*, .tbd,
  Threading/Impl/Darwin.h): recoverable from github.com/swiftlang/swift /
  the Xcode SDK at a recorded toolchain version. Recovery command:
  `git -C <swift-checkout> show <tag>:<path>` or read from
  `$(xcrun --show-sdk-path)/...`.
- ~/tmp artifacts: ALL EXIST on this machine today; 19 landed verbatim in
  docs/specs/evidence-2026-08-25/ (committed); the rest have generating
  commands recorded in their citing specs.

Recovery PERFORMED and shown: evidence dir committed at b4e2607 lineage;
SDK paths verified present via xcrun during this grading run.

## 4 UNEVIDENCED — 3 + bare-name remainder

Scratch-era unresolvable (claims resting solely on these are DOWNGRADED):
- coreai-feasibility-2026-08-17.md:16 → appledocs/docs/design-coreai-bindings.md
- effort-model-2026-08-20.md:413 → fuzztape/machine.go:393,419-435
- g2m-manifests-2026-08-16.md:424 → ../precious.go

Bare-name (113) and ambiguous (58): UNGRADED, not unevidenced — they need
context resolution per-citation. The 20-row sample measured ~5% false
positives / 55% resolver-gap / rest upstream-or-adjudicated; extrapolation
is NOT a grade. These stay outside the clause-6 claim until individually
resolved.

## The load-bearing list (claims downgraded to unevidenced)
1. coreai-feasibility: the design-doc citation (redundant — analysis inline).
2. effort-model: fuzztape machine.go offsets (measurement text preserved inline? verify before relying).
3. g2m-manifests: ../precious.go registration example (example-only context).
