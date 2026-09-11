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

---

## CORRECTION BANNER — 2026-08-25, appended after first landing (8c81a43)

The section above titled "Reproducing 1787/1327/464: NOT reproduced, and not
reproducible" is WRONG and is superseded by this banner. Its table and its
conclusion stand only as the record of my error.

I ran the tool against the wrong root. `docs/specs/section5-gate-ledger-2026-08-25.md`
names the exact command that produced the figure, at lines 507-508 (re-derived
with `grep -n`), and it points at the MAIN repo checkout, not at the spike
worktree I used. Run as written, with the landed binary:

    $ GOWORK=off go run ./cmd/speclint -root /Volumes/tmc/go/src/github.com/tmc/swiftgo
    # bare-name     348
    # external      73
    # line-range    4
    # missing-file  39
    # 1846 citations = 1386 resolved + 460 unresolved; 464 problems on 464 citations

**464 REPRODUCES EXACTLY**, and its class decomposition reproduces exactly the
breakdown independently recorded in commit 0a09a83 (bare-name 348, external 73,
missing-file 37+2, line-range 4; 348+73+39+4 = 464).

The two citation counts moved together and by the same amount: total
1787 -> 1846 (+59), resolved 1327 -> 1386 (+59), unresolved 460 -> 460
(unchanged), problems 464 -> 464 (unchanged). Fifty-nine citations were added
to docs/specs since the figure was taken and all fifty-nine resolve. The
problem set is untouched. This is not a drifted measurement; it is the same
measurement over a corpus that grew at its healthy end.

### The corrected figures — quote these

Original figure, restated so it partitions:

    1787 citations = 1327 resolved + 460 unresolved; 464 problems
    (464 = 460 unresolved + 4 line-range charged to citations that resolved)

1327 + 464 = 1791 is the arithmetic error. The right sum is 1327 + 460 = 1787.
Never add resolved to problems.

Today, same command, same tree:

    1846 citations = 1386 resolved + 460 unresolved; 464 problems

### Working-tree dependence — real, but NOT the cause here

speclint measures the working tree, not the commit. Demonstrated controlled, at
a pristine `ebbe131` checkout, adding one untracked file that a record cites:

    before: # 1846 citations = 1545 resolved + 301 unresolved; 305 problems
    after:  # 1846 citations = 1551 resolved + 295 unresolved; 299 problems

Six citations changed class with no commit and no edit to any record. So the
figure must always be quoted with the root it was taken against. But this is a
caveat on the instrument, not an explanation of the numbers above: against the
cited root the figure reproduces exactly.

### Classification of the 464 — final, against the reproducing root

| class | count |
|---|---:|
| bare-name | 348 |
| external | 73 |
| missing-file | 39 |
| line-range | 4 |
| **total** | **464** |

missing-file, 39 citations over 20 distinct paths, split by
`git log --all --diff-filter=A` and `git log --all -M --diff-filter=R`:

- **deleted doc/code, 12 paths** — `example/coreml/coreml.go`,
  `example/cryptokit/cryptokit.go`, `internal/cryptokit/cryptokit.go`,
  `internal/cryptokit/cryptokit_verify_test.go`,
  `internal/nlmaudit/questions/{code-execution,code-vs-spec,spec-vs-swift}.txt`,
  `internal/objcblock/{helper,synth}_darwin.go`,
  `swiftui/group_darwin_arm64.go`, `swiftui/s1_callplans_gen.go`,
  `swiftui/supported_gen.go`.
- **never existed at any commit on any ref, 8 paths** —
  `docs/specs/q2-observable-state-2026-08-23.md`,
  `internal/coreaidelegates/minimumos_darwin_test.go`,
  `swiftgen/frontier_test.go`, `swiftgen/swiftgen_darwin_arm64_test.go`,
  `swiftgen/testdata/frontier.json`,
  `swiftgen/testdata/gen{1253487484,173263601}/swiftfixture.go`,
  `swiftui/s2_spatial_init_probe_darwin_arm64_test.go`. Two are temp-directory
  paths, unresolvable by construction; the rest cite work named in a record but
  never landed.
- **renamed: ZERO.** `-M` rename detection finds no rename for any of the 20.

On the two systematic causes named in the brief:

- *"renames break [READ:] path tags"* — true as a mechanism, but **the data does
  not support it as a cause of this corpus's rot**. Every missing-file path is a
  deletion or a never-were. Reported as a measured negative.
- *"a dated banner at the TOP of a spec shifts every cited line below it"* — the
  data can neither confirm nor refute this, and that is the important finding.
  A shifted citation whose line is still inside the file RESOLVES and is counted
  clean. Only citations shifted past the END of a file appear, and there are 4.
  **The 4 line-range hits are a lower bound on line drift, not a measurement of
  it, and the 1386 "resolved" does not certify that any cited line is correct.**
  Bounding this needs the `-strict` quote-proximity pass, which was not run.

The four line-range citations, all shifted-line, none multi-span:

    docs/specs/compat-carryover-2026-08-14.md:32          swiftcall/swiftcall_unsupported.go:1-12  (11 lines)
    docs/specs/f0-apple-selection-2026-08-14.md:56        swiftinterface/header.go:122-180         (174 lines)
    docs/specs/generic-interop-roadmap-2026-08-14.md:77   swiftui/button_darwin_arm64.go:101-208   (197 lines)
    docs/specs/swiftui-empty-leaf-footprint-2026-08-23.md:71 swiftui/hstack_darwin_arm64.go:71     (68 lines)

bare-name (348) is not graded; external (73) is out of this tree's scope.

---

## SECOND CORRECTION BANNER — 2026-08-25, `-strict` pass and instrument contamination

Two findings, both of which change how the 464 should be read. Nothing above
is edited.

### 1. `-strict` DOES NOT BOUND THE BANNER-SHIFT CLASS. Reporting that plainly.

It was named as the instrument that would bound line drift. It cannot, and its
raw counts are not a measurement of anything. Four reasons, each measured:

**(a) Coverage is a minority, and the tool did not previously say so.** Of 1386
resolved citations, only 448 carry a line span at all. Of those spans, only 150
were adjudicated; 374 were skipped in silence because `checkQuote` returns
without a verdict when the spec line offers no backticked fragment. So at best
150 of 1386 citations — 11% — were checked for line correctness. A count of
failures over an unstated 11% denominator is the same error this whole record
exists to document. FIXED: the `-strict` summary now prints its coverage,

    # quote coverage: 448 of 1386 resolved citations carry a line span;
    #   of their spans 150 adjudicated, 374 skipped for want of a fragment

pinned by `TestQuoteCoverageIsReported`.

**(b) The failure count is a function of the window, with no plateau.** Sweeping
`-quote`: 0→91, 1→88, 3→83, 6→76, 12→69, 25→64, 50→54, 200→39, 5000→22. Smooth
and monotone; it never converges. No value of the parameter is "the" bound.

**(c) It is blind to exactly the shifts that matter, by construction.** A
fragment found anywhere within ±N lines passes. The banner-shift class moves
citations by roughly the height of a banner, and at the default window any
shift of 12 lines or fewer is invisible.

**(d) HAND-CHECKED FALSE POSITIVES, at a high rate.** Two spot-checks, two
false positives:

- `swiftmangle/function.go:550-560` reported failing on `Init.TypeKinds`. The
  citation is CORRECT — `TypeKinds` is at :556. `identRE` captured the dotted
  form `Init.TypeKinds` and searched for that literal, which the code never
  spells. 14 of the 69 failures (9 of the 22 at whole-file window) carry a
  dotted fragment and are suspect on this ground alone.
- `swiftui/hstack_darwin_arm64.go:33-49` reported failing on `stackS1`. The
  spec line reads "`swiftui/hstack_darwin_arm64.go:33-49`, generalized in
  `stackS1`" — two different referents in one sentence. `stackS1` lives in
  `internal/swiftuiprobe/s1gen/main.go` and was never claimed to be in the
  cited file. `checkQuote` requires every citation on a line to be near some
  identifier from that line, which prose does not obey.

**Conclusion: the banner-shift class remains UNBOUNDED and UNMEASURED.** The 4
line-range hits still bound line drift only from below. `-strict`'s 69 is not
an upper bound, not a lower bound, and not adjudicated. It is not carried
forward as a finding. Bounding this class needs a different instrument — one
that reads the cited span and the fragment's true location, rather than testing
proximity to any identifier that shares a line.

### 2. ROUGHLY A THIRD OF THE 464 IS INSTRUMENT CONTAMINATION.

`index` walked into the four agent worktrees under `.claude/worktrees/`, each a
full second copy of the tree. Every duplicated basename became ambiguous, so
bare-name citations that resolve uniquely in a clean checkout were demoted into
the ungradeable class. Controlled, same commit `ebbe131`, same 1846 citations:

| tree | bare-name | resolved | problems |
|---|---:|---:|---:|
| main checkout, 4 nested worktrees present | 348 | 1386 | **464** |
| clean checkout, none present | 176 | 1545 | **305** |

190 problems appear in the first and not the second. `header.go` is one file in
a clean tree and five with the worktrees indexed.

FIXED: `index` no longer descends into a directory holding its own `.git`.
Pinned by `TestNestedCheckoutNotIndexed`, which reddens when the skip is
removed. Same command, same commit, after the fix: **280 problems**.

**Both statements about 464 are true and must be quoted together: it
reproduces exactly, and about a third of it is an artifact of which worktrees
happened to exist in the checkout that day.** It is a valid record of a
measurement and not a count of citation rot.

### 3. The bare-name class is known-not-clean.

`docs/specs/speclint-errata-2026-08-25.md`, landed on this branch from rescued
commit `764b5c5`, hand-verified seven citation rots. FIVE of them land in the
ungraded bare-name bucket today, because they are cited without a directory —
`shape.go:115` and `shape.go:802` against a 107-line `swiftcall/shape.go`,
plus three deleted `.swift` files. So the bare-name class is not merely
unadjudicated; it demonstrably contains rot no graded class reports.

### OPEN, carried forward deliberately

- **The 164 bare-name citations remain UNGRADED.** A 3-of-3 sample is not a
  basis for grading them, and five are already known rot. Honestly ungraded,
  not swept.
- **The banner-shift class is unbounded**, per section 1. This is the largest
  open hole in the citation corpus and no number in any record bounds it.
- **`missing-file` reads 39 here and 37 in `0a09a83`.** The two-citation
  difference is not adjudicated.

---

## THIRD BANNER — 2026-08-25, `-strict` matcher rebuilt on declaration resolution

The `quote 69` reported by the previous matcher was an unsorted mixture of
real rot and instrument noise. The matcher is rebuilt; this banner reports the
corrected count, the proof in both directions, and what remains unmeasured.

### The defect

The old check asked whether a backticked fragment from the spec line appeared
as a literal substring within ±N lines of the cited line. A record spells a
symbol the way prose does — `Loop.Run`, `swiftinterface.GlobalActorIsolation`,
`Init.TypeKinds` — while Go spells it `func (l *Loop) Run(`, `func
GlobalActorIsolation(`, and a struct field. The literal never appears, so every
qualified citation failed **regardless of whether its line was right**.

### The fix: resolution, not loosening

`cmd/speclint/decl.go` parses the cited Go file and maps each declaration to
the lines it occupies, under every name a record might use: bare (`Run`),
receiver-qualified (`Loop.Run`), package-qualified (`swiftmainloop.Run`), and
type-qualified struct fields and interface methods (`Init.TypeKinds`). A span
passes if the cited lines touch the declaration, or if the symbol's own
identifier occurs literally inside the cited lines (a citation may point at a
use). **The ±N window is gone**, and with it the arbitrary parameter whose
sweep never converged. Widening or dot-stripping was deliberately not used: it
would have traded false positives for silent false negatives.

A fragment NOT declared in the cited file yields **no verdict** and is counted
as skipped. Prose names several referents per sentence; requiring all of them
to live in one cited file manufactures failures.

### Proof, both directions — the three hand-adjudicated witnesses

| citation | before | after | truth |
|---|---|---|---|
| `swiftmainloop/mainloop_darwin.go:206` for `Loop.Run` | FAIL | **PASS** | correct — `func (l *Loop) Run()` is at 206 exactly |
| `swiftgen/shape.go:293` for `splitDictionary` | FAIL | **FAIL**, "declared at 658" | real rot — defined 658, used 596 |
| `swiftinterface/swiftinterface.go:3188` for `GlobalActorIsolation` | FAIL | **FAIL**, "declared at 3299" | real rot — off by 111 |

The report now names the symbol's true line, so each failure is actionable.
Pinned by `TestQuoteMatchesQualifiedNames` (4 qualified forms must pass AND be
adjudicated, not skipped), `TestQuoteStillFailsRealDrift` (must fail and must
name the true line), `TestQuoteSkipsForeignFragment`, and
`TestQuoteMultiSpanNeedsOnlyOneRange`. Mutating the matcher to pass everything
reddens `TestQuoteStillFailsRealDrift`.

Two further defects found and fixed while proving it: a citation naming two
ranges (`swiftgen.go:18-51,286-295`) was judged against each range separately,
so a symbol sitting in the first failed against the second; and a fragment
repeated on a spec line was reported twice.

### Corrected count

    # quote 34        (was 69, then 80 after the nested-checkout fix)
    # quote coverage: 511 of 1579 resolved citations carry a line span;
    #   of their spans 80 adjudicated, 427 skipped for want of a fragment

Against the old matcher's set: 28 failures survive, 52 were cleared, and **6
are NEW** — real drift the window matcher missed because a short identifier
happened to fall within ±12 lines by chance. The rebuild did not only subtract.

### Hand adjudication of the 34 — 5 real, and a named false-positive class

Confirmed REAL by reading the source (2 by the reviewer, 3 by me):

    shape.go:293          splitDictionary declared 658, used 596
    swiftinterface.go:3188 GlobalActorIsolation declared 3299
    swiftinterface.go:1497-1501 unmeasuredStdlibType declared 3459, used 3137/3144;
                          the cited lines are prose about final-class dispatch
    corpus_test.go:820    TestCallbackTiers 844, swiftClosureParam 855;
                          820 is unrelated test scaffolding
    managed.go:191-220    SwiftError declared 258; the cited lines are RetainCount's doc

Confirmed FALSE POSITIVE, and the cause is structural: **20 of the 34 are cited
from a markdown TABLE ROW**, mechanically identified by a leading `|`. A table
row carries many citations and dozens of backticked identifiers in one "line",
and the matcher attributes every identifier to every citation on it. Example:
`completion-2026-08-13.md:216` is a single table cell of some 40 backticked
tokens and 4 citations, where `Classify` appears in a clause about a source
change unrelated to the `swiftinterface.go:904-907` citation beside it. The
remaining 14 come from ordinary prose and are the higher-confidence subset.

**So 34 is an UPPER BOUND on line-drift rot, not a measurement.** 5 of a
sample are confirmed real; 20 sit in a class with a known structural
false-positive mechanism. Fragment-to-citation attribution, not symbol
resolution, is now the limiting defect, and fixing it needs markdown-cell
parsing rather than line splitting. Not attempted here.

### STILL UNMEASURED — the majority

**427 of 511 spanned citations were skipped and remain unadjudicated.** No
change to the matcher touches them: they carry no backticked fragment the
check can resolve. Together with the 1068 resolved citations that carry no
line span at all, the honest position is that **line correctness is adjudicated
for 80 of 1579 resolved citations — 5%.** The banner-shift class is still not
bounded. What this work establishes is that the corpus does contain real,
previously unchecked line drift, that it is now detectable and actionable, and
that nobody has ever checked 95% of it.

---

## FOURTH BANNER — 2026-08-25, canonical phrasings and the declaration instrument's own limits

This banner fixes the wording of two figures so they cannot be misread, and
reports the declaration instrument against the conditions set for it. It
supersedes the phrasing — not the substance — of every earlier statement about
the bare-name class and about any bound on line drift.

### CANONICAL PHRASE for the bare-name class. Use this wording, not "unadjudicated".

> **164 bare-name citations: UNGRADED, AND KNOWN TO CONTAIN AT LEAST FIVE
> CONFIRMED ROTS.**

"Unadjudicated" and "not graded" read as "unknown, probably fine". This class
is known NOT fine. Five citations in it were hand-verified as rot in
`docs/specs/speclint-errata-2026-08-25.md`, including `shape.go:115` and
`shape.go:802` cited against a `swiftcall/shape.go` that is 107 lines. An
ungraded bucket containing confirmed rot is not the same thing as an ungraded
bucket. Every future statement about the 164 must carry the second clause.
This supersedes the wording at lines 293, 386-388 of this record and line 93
of `speclint-reconciliation-2026-08-25.md` (re-derived with `grep -n`); their
substance stands.

### THE BANNER-SHIFT CLASS IS UNBOUNDED. NO NUMBER IN ANY RECORD BOUNDS IT.

Explicitly banding every figure in these records that could be mistaken for
one:

| figure | what it is | what it is NOT |
|---|---|---|
| **4** (line-range) | citations shifted past the END of a file | not a bound; a shift that stays inside the file resolves and counts clean |
| **69** (old proximity quote count) | RETRACTED. A non-convergent function of `-quote` (91 at 0, 22 at whole-file). | not a bound of any kind, in either direction. Not carried forward. |
| **34** (declaration quote count) | an UPPER bound on line-drift rot among the 80 spans adjudicated | not a bound on the class: 20 of 34 come from markdown table rows with a known false-positive mechanism, and it says nothing about the 431 unadjudicated spans |
| **5** (hand-confirmed drifted citations) | a LOWER bound on real line drift | not a rate, and not a bound on the class |
| **1386 / 1579** (resolved) | citations whose PATH resolves | never a statement that a cited LINE is correct |

**No figure produced by this branch bounds the banner-shift class from above.
The class remains unmeasured.** What is established is only that real line
drift exists in this corpus, that five instances are confirmed by hand, and
that the great majority of cited lines have never been checked by anything.

### The declaration instrument against its conditions

**Both directions, four named cases.** Run against a tree holding the four
cited files, all four adjudicated (none skipped):

    Loop.Run at swiftmainloop/mainloop_darwin.go:206          PASS  (correct; proximity failed it)
    Init.TypeKinds at swiftmangle/function.go:550-560         PASS  (correct; TypeKinds at 558, Init at 544)
    splitDictionary at swiftgen/shape.go:293                  FAIL  "declared at 658"
    GlobalActorIsolation at swiftinterface/swiftinterface.go:3188  FAIL  "declared at 3299"

    # 4 citations = 4 resolved + 0 unresolved; 2 problems on 2 citations
    # quote coverage: 4 of 4 ... 4 ADJUDICATED, 0 skipped

**Empty-population guard, one level down.** `decls` now returns an error when a
Go file does not parse OR yields no declarations, and the citation is reported
as `unparseable` rather than skipped. A file this instrument cannot read must
never be indistinguishable from one it checked and liked. It immediately found
a real instance: `swiftui/doc.go:3-6` is a package-doc file with zero
declarations — the old proximity matcher FAILED it (a false positive), the
declaration matcher would have silently skipped it, and it is now honestly
reported as not adjudicated. Pinned by `TestUnparseableIsNotAPass`; removing
the zero-declaration guard reddens it with "a file with nothing to check
against was passed silently".

**The denominator, in the output and not in anyone's head.**

    # quote coverage: 511 of 1579 resolved citations carry a line span;
    #   of their spans 80 ADJUDICATED, 407 skipped for want of a resolvable
    #   fragment, 19 cite a non-Go file this instrument cannot parse,
    #   1 cite a Go file that yielded no declarations

**80 of 1579 resolved citations — 5% — have had their lines adjudicated by
anything, ever.** The 1068 resolved citations carrying no line span at all are
outside any line check by construction.

**It does not silently supersede the proximity pass.** Where the two verdicts
differ, the difference is counted and printed rather than resolved in the new
instrument's favour:

    # quote agreement: 15 spans where the declaration verdict and the
    #   superseded proximity verdict DIFFER

Those 15 are the cases where one of the two checks is wrong; the retained
`nearby` function exists only to keep that comparison possible.

**Does it bound the class? NO — and stopping here.** It removes the
qualified-name false-positive mechanism, and it makes each failure actionable
by naming the symbol's true line. It does not extend coverage: 5% adjudicated,
and the dominant remaining defect is fragment-to-citation attribution in
markdown table rows, not symbol resolution. A second non-bound reported as a
bound would be worse than the first for arriving with better machinery. It is
not a bound, and no further instrument is attempted on this branch.

---

## FIFTH BANNER — 2026-08-25, this record's own citation rotted, and a coverage hole it exposed

Appended after this branch merged to `main-pi-session` at `8bcc627`. It
corrects a citation in this record and names a limitation the correction
uncovered.

### The citation, superseded

Lines 431 and 542 (re-derived with `grep -n 'mainloop_darwin.go:206'`) both
cite `swiftmainloop/mainloop_darwin.go:206` for `Loop.Run`, describing it as
the proof case that the declaration matcher passes a correct citation the
proximity matcher wrongly failed.

**`Loop.Run` is now at line 215, not 206.** The verdict recorded at :431 and
:542 was true when measured and is false now.

The finding those lines were making STANDS, and is if anything strengthened:
the matcher passed that citation while it was correct, and now fails it with

    docs/specs/speclint-landing-2026-08-25.md:431: quote:
      swiftmainloop/mainloop_darwin.go:206 (Loop.Run is declared at 215)

naming the true line. The same case exercised both directions against a real
transition rather than a fixture, within a day, unplanned.

### Cause: a merge between measurement and publication, not an authoring error

`3cc2e10` ("swiftmainloop: make the A2 gates' bounded wait actually bound")
inserted nine lines into `swiftmainloop/mainloop_darwin.go` above the
declaration. Nobody mis-cited anything: the author of
`docs/specs/a2-actors-and-main-actor-2026-08-25.md:118` verified :206 before
committing, and so did I.

**Two independent records rotted from one insertion, and that is the
generalisable fact.** A citation's correctness has a shelf life measured in
merges, not in review quality. Verifying a line before publishing does not keep
it true, and no amount of author care substitutes for a checker run after the
tree moves. This is the argument for running speclint as a gate rather than as
an audit.

### THE COVERAGE HOLE: a citation inside a fenced or indented block is invisible BY CONSTRUCTION

`:431` was flagged. **`:542` was not** — same file, same rotted citation, same
wrong line number. `:542` sits in an indented block and carries no backticks,
and `citeRE` requires backticks, so the instrument cannot see it. `checkFile`
additionally skips fenced blocks outright.

A live witness for the limitation in the same file as the limitation:

| line | form | seen by the instrument |
|---|---|---|
| 431 | backticked, in a markdown table row | YES — flagged, true line named |
| 542 | unbackticked, inside an indented block | **NO — invisible** |

**Why this hole is worse than its size suggests.** This project's records are
dense with pasted transcripts, run logs, command output, and quoted
disassembly — precisely where a `file:line` is written plainly without
backticks, and precisely the material a reader treats as verbatim evidence.
**The instrument is blindest in the region carrying the highest density of
verbatim claims.**

Sized, cheaply and as a LOWER bound. Scanning all 236 records for a
`path:line` pattern regardless of backticks:

    651  in ordinary prose      (reachable in principle)
    108  inside fenced blocks   (invisible)
     63  inside indented blocks (invisible)
    ---
    171  invisible by construction

A lower bound only: the probe's own regex is one spelling of a citation, and
citations written in other forms are counted by neither side.

**READ THIS BEFORE QUOTING A CLEAN RESULT.** "speclint reports no problems in
this file" means *no problem among the backticked citations outside fenced and
indented blocks*. It does NOT mean the file's citations are checked. Reading a
clean speclint result as "this record's citations are correct" is unsupported
on two independent grounds — this one, and the 5% line-adjudication coverage.

NOT FIXED. Extracting citations from fenced blocks is a different instrument,
and this branch has already stopped twice rather than half-build one. Flagged
and sized; deliberately not attempted.

### Consolidated limitations — all three, so none is read alone

1. **Line adjudication covers 80 of 1579 resolved citations (5%).** A resolved
   citation asserts the PATH exists, never that the LINE is right.
2. **Fragment-to-citation attribution is defective in markdown table rows.**
   20 of 34 quote failures come from table rows, where every backticked
   identifier in a cell is attributed to every citation in it.
3. **Citations inside fenced or indented blocks are invisible.** At least 171
   in the corpus, concentrated in pasted evidence.

And the sentence every conclusion from this instrument sits inside: `Loop.Run`
was caught because it fell in the adjudicated 5%. **Had it fallen in the other
95%, the rot would have landed silently and nobody would know.** That is why
the coverage line, and not the problem count, is this tool's important output.

<!-- AMENDMENT 2026-09-11: the superseded linter this record is about no longer
sits in the tree. It was kept under archive/2026-08-25 as the before-picture;
on 2026-09-11 it moved to branch parked at c4dd7a5, which holds it whole.

Removing it was not free, and the cost is worth recording because it was not
predicted. Two citations in section5-gate-ledger-2026-08-25.md read "main.go"
with no directory and had been resolving uniquely -- through this archived copy.
Without it they are ambiguous across ten candidates. An archived program is not
inert: while it is in the tree it is a resolution target like any other, and
citations can come to depend on it without anyone choosing that. -->
