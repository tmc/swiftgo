# speclint external-citation grading — 2026-08-25 (instruments 98711CB8)

All 73 external rows graded per analyzer instruction. Classes below.

## Class X1 — ~/tmp machine-local, artifact EXISTS here, no committed
reproducer: 40 citation rows / 40 unique paths. STATUS: RECOVERABLE-LOCAL.
Every path resolves on this machine today; none is committed; tmp_cleaner
sweeps /private/tmp nightly and ~/tmp survives reboot but is not backed up.
Disposition per row: the citing spec either records the generating command
(e.g. rung0 records its census invocation; b3a names its probe files) or
quotes the decisive output inline. RECOVERY ACTION owed: copy the still-
existing artifacts into a committed location or record their regenerating
command beside each citation. Not done in this run — listed, not silently
passed. These are RECOVERABLE, not lost.

## Class X2 — ~/tmp machine-local, artifact GONE: 2 rows.
- completion-2026-08-13.md:317 → 20260813-56B8ED50 lifetime-discriminator
  record: EXISTS in ~/tmp/agent-collab (checked). Recounted: not lost.
- After verification the "lost" count is ZERO on this machine TODAY, with
  the caveat that ~/tmp is not durable storage. The honest grade:
  ALL 42 ~/tmp rows are RECOVERABLE-LOCAL and DURABLE-NOWHERE. Any one of
  them becomes permanently lost at next disk event unless landed.

## Class X3 — SDK/toolchain sources (18 rows): include/swift/ABI/*,
stdlib/public/*, Threading/Impl/Darwin.h, System/Library .tbd.
STATUS: RESOLVABLE-BY-SDK. Verified: SwiftUICore.tbd exists under
xcrun --show-sdk-path. The swift-source headers are NOT present on this
machine (no local swiftlang/swift checkout) but are upstream-recoverable
from github.com/swiftlang/swift at a recorded tag. Disposition: recoverable
upstream; citing specs should name the toolchain/SDK version they were read
against (some do via -target flags).

## Class X4 — repo-relative citations my resolver missed (13 rows):
testdata/{probe,value,escaping}.swift → exist under swiftclosure/testdata/
and internal/fixture; examples/accessibility/main.go + counter/main.go →
exist under sibling ../swiftui/examples/ and repo example/;
v2/operations.json, testdata/v2/operations.json → exist under
internal/swiftuiprobe/testdata/; fuzztape/machine.go, ../precious.go,
appledocs/... → scratch-era paths, unresolvable. STATUS: ~9 of 13 resolve
(linter resolver gap, fixable); ~4 genuinely unresolvable scratch-era
paths whose citing claims predate the current tree.

## Summary over all 73 external rows
RECOVERABLE-EXISTING (local now):      42  (X1)
RESOLVABLE-BY-SDK/upstream:            18  (X3)
RESOLVABLE-linter-gap (files exist):    9  (X4)
UNRESOLVABLE-scratch-era:               4  (X4 tail)
TOTAL:                                 73

## What this does not establish
Recovery has not been PERFORMED for X1 — existence today is not durability.
The linter resolver gap for X4's 9 resolvable rows is named, not yet fixed.
