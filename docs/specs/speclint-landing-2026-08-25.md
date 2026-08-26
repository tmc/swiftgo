# speclint landing and citation-population audit — 2026-08-25

The project published a spec-citation figure — "1787 citations, 1327
resolved, 464 problems" — from a tool that was in no commit reachable from
any ref. This record lands the tool, states what is and is not reproducible
about that figure, resolves the arithmetic defect in it, and classifies the
unresolved citations.

## Where the tool was

`find . -iname '*speclint*'` found exactly one working copy, untracked
(`?? cmd/speclint/`) inside the ephemeral spike worktree
`.claude/worktrees/agent-a74a8b47263b2cee3/`.

Four commits carrying speclint DO exist in the object store, and every one
of them is unreachable from any ref — `git for-each-ref` yields no ref that
has them as an ancestor. They survive only in the reflog and are one `git
gc` from gone:

    a83e3f2  cmd/speclint: lint file:line citations across docs/specs
    764b5c5  docs: speclint errata — 7 confirmed citation rots
    0a09a83  docs: speclint population reconciliation — named sets
    11ee736  cmd/speclint-original: land the canonical linter

`11ee736`'s `cmd/speclint-original/` is byte-identical to the untracked
working copy (verified by `diff` on both files). That is the canonical tool
and it is what this branch lands at `cmd/speclint`, under its obvious name.

## Reproducing 1787/1327/464: NOT reproduced, and not reproducible

Measured, canonical binary, three trees:

| tree | citations | resolved | problems |
|---|---:|---:|---:|
| published figure (2026-08-25, earlier) | 1787 | 1327 | 464 |
| `e518811` (the HEAD the figure was taken at), fresh worktree | 1786 | 1485 | 305 |
| the original spike worktree, today, unchanged | 1786 | 1485 | 305 |
| `ebbe131` (this branch's base) | 1846 | 1557 | 293 |

The figure is not reproducible even in its birthplace at its own HEAD. The
cause is that speclint measures the working tree, not the commit: `index`
walks the filesystem, and `resolve` consults the walk, so untracked files,
sibling directories, and any docs/specs edit move the numbers. The published
figure was a snapshot of a mutable tree, not of a revision. It should not be
cited again without the tree it was taken from.

What IS carried forward from the earlier run and confirmed today is the
class structure and the arithmetic below.

## The four-citation discrepancy: CAUSE FOUND, and it is not a double count

1327 + 464 = 1791, four more than 1787. The reported cause was that the
linter double-counts citations. It does not. `l.total` is incremented
exactly once per regex match in `checkCitation`; no citation is counted
twice.

The defect is in the summary line, which read

    # %d citations, %d resolved, %d problems

and invited the reader to treat `resolved` and `problems` as a partition of
the total. They are not disjoint. `checkCitation` increments `checked`
(reported as "resolved") as soon as the path resolves, and THEN checks the
line range; a citation whose file exists but whose cited line is past the
end of that file is counted in both columns. The overage is therefore
exactly the number of problems charged to citations that resolved.

Confirmed on three independent trees:

| tree | resolved+problems−total | line-range count |
|---|---:|---:|
| published figure | 4 | 4 |
| `e518811` | 4 | 4 |
| `ebbe131` | 4 | 4 |

FIX APPLIED (reporting only; no detection semantics changed). The summary
now reads

    # 1846 citations = 1557 resolved + 289 unresolved; 293 problems on 293 citations

so that the only sum presented is the one that partitions the population,
and prints a per-class histogram above it. Pinned by
`TestResolvedPlusUnresolvedPartitionsTotal`, which asserts both that
resolved+unresolved equals the total AND that resolved+problems overshoots
it by the overlap — the refuted reading is kept in the test, not deleted.

A SECOND, genuinely distinct way problems can exceed citations was found
while fixing this and is documented rather than changed: the span loop
appends one problem per failing comma-separated span, so `a.go:50,60-70`
is one citation and two problems. No citation in the current corpus
exercises it (all four line-range citations are single-span), so it does not
contribute to the 4. It is asserted by
`TestMultiSpanCitationYieldsOneProblemPerSpan`. NOT fixed: a citation with
two bad spans genuinely has two defects, and collapsing them would hide
one.

## Classification of the unresolved citations

At `ebbe131`: 293 problems on 293 citations, of 1846.

| class | count | what it means |
|---|---:|---|
| bare-name | 176 | path carries no directory and does not resolve to a unique file; ungradeable by construction |
| external | 74 | names something outside this tree |
| missing-file | 39 | a repo-relative path that does not resolve — this is the rot |
| line-range | 4 | file exists, cited line is past its end |

Adjudication of the two graded classes:

**missing-file (39 citations, 20 distinct paths).** Split by `git log --all
--diff-filter=A` on each path:

- *Deleted doc/code — the cited file existed and was removed* (12 paths):
  `example/coreml/coreml.go`, `example/cryptokit/cryptokit.go`,
  `internal/cryptokit/cryptokit.go`,
  `internal/cryptokit/cryptokit_verify_test.go`,
  `internal/nlmaudit/questions/{code-execution,code-vs-spec,spec-vs-swift}.txt`,
  `internal/objcblock/{helper,synth}_darwin.go`,
  `swiftui/group_darwin_arm64.go`, `swiftui/s1_callplans_gen.go`,
  `swiftui/supported_gen.go`.
- *Never existed at any commit on any ref* (8 paths):
  `docs/specs/q2-observable-state-2026-08-23.md`,
  `internal/coreaidelegates/minimumos_darwin_test.go`,
  `swiftgen/frontier_test.go`, `swiftgen/swiftgen_darwin_arm64_test.go`,
  `swiftgen/testdata/frontier.json`,
  `swiftgen/testdata/gen{1253487484,173263601}/swiftfixture.go`,
  `swiftui/s2_spatial_init_probe_darwin_arm64_test.go`. The two
  `testdata/gen*/` entries are temp-directory paths, unresolvable by
  construction. The rest are citations to work that was planned and named
  in a record but never landed.
- *Renamed*: NONE. `git log --all -M --diff-filter=R` detects no rename for
  any of the 12 deleted paths. The known "renames break [READ:] path tags"
  cause is real in general but is NOT what produced this corpus's
  missing-file class — these are deletions and never-weres. Reported as a
  measured negative, not assumed.

**line-range (4 citations).** All four are the shifted-line class: the file
still exists, the record's cited span now runs past its end.

    docs/specs/compat-carryover-2026-08-14.md:32   swiftcall/swiftcall_unsupported.go:1-12  (11 lines)
    docs/specs/f0-apple-selection-2026-08-14.md:56 swiftinterface/header.go:122-180        (174 lines)
    docs/specs/generic-interop-roadmap-2026-08-14.md:77 swiftui/button_darwin_arm64.go:101-208 (197 lines)
    docs/specs/swiftui-empty-leaf-footprint-2026-08-23.md:71 swiftui/hstack_darwin_arm64.go:71 (68 lines)

Note what this class CANNOT see, and what the 1557 "resolved" therefore
does not certify: the top-of-file dated-banner cause shifts every cited line
in a spec DOWNWARD, so a citation that was correct becomes a citation to the
wrong lines — still inside the file, still "resolved", silently wrong. Only
citations shifted past the END of a file surface here. The four above are a
lower bound on line drift, not a measurement of it. `-strict` (quote
proximity) is the check that would bound it; it was not run for this record.

**external (74)** — 42 into `~/tmp` scratch, 9 into `include/swift/ABI/*`
SDK headers, and the remainder into sibling checkouts and stdlib sources.
Out of this tree's scope to keep fresh; correctly a separate class, not rot.

**bare-name (176)** — not graded. A prior sample of 3 found all 3 to be real
citations the path index could not disambiguate. Grading the rest needs
per-citation work and is not attempted here.

## Empty-population guard

The dominant failure mode for a checker is finding nothing and exiting 0.
`run` now returns an error when `l.total == 0` — records present, zero
citations enumerated — rather than printing a clean summary.
`TestEmptyPopulationFails` pins it against a fixture of two records that
contain prose and a fenced-out citation but no live one;
`TestNonEmptyPopulation` is its positive control. Mutating the guard to
`if false` reddens `TestEmptyPopulationFails` with "run succeeded on a
zero-citation population"; restoring it returns the package to green.

## Archive naming

`archive/2026-08-25/speclint-superseded-a83e3f2/main.go` holds the
superseded reimplementation from `a83e3f2`, whose doc comment claimed
"Command speclint" while enumerating 155 citations to the canonical tool's
1787 — an 8.7% population reported at the time as "directionally
identical". Two things presented as the speclint command; the obvious path
now holds the real tool. The archived copy carries `//go:build ignore`
(matching how `cmd/speclint/ledger.go` is handled) and a doc comment that
names it as superseded and says what it lost. `GOWORK=off go list
./archive/...` matches no packages. Nothing was deleted.
