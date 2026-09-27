# Orientation

Read this before measuring anything. The long form of every rule below, with
the measurements behind it, is
`docs/specs/claude-md-narratives-2026-09-26.md`; section names in quotes
refer to it. Read a section when the brief or the task names it, not by
default.

## Where the work is

`docs/specs/generic-interop-roadmap-2026-08-14.md` is the plan and wins over
any other document. Section 6 is the milestone table (each with its gate and
mutation tooth), section 7 the dependency graph and cut lines, section 9 the
shapes closed by policy. No cut before Cut D is project completion. Section 3
is dated 2026-08-14 and has rotted: read the four amendments below it first.

The method that works here is lift-and-diff, not read-and-reason. Before
proposing a lever, check "Levers already measured to be worth zero" and
append to it rather than re-mining an entry.

## Numbers: run the command, never quote the prose

A number in prose is a claim nothing re-checks, and this file's counts went
stale within a week. Get each one from its source:

- URL family, default policy: `swiftgen/testdata/url-family.json`, gated by
  `TestURLFamilyCensus`. The scope is `urlFamilyDecl`
  (`swiftgen/url_family_darwin_test.go:64`); read it before writing a filter.
- Shipped Foundation package: `example/localefacts/internal/foundation/conformance.json`
  and the `compatibility` block of
  `example/localefacts/internal/foundation/swiftgen.json`. It measures higher
  than url-family.json because that file opts identities in through
  `failableinits`, which `blockerGenerator`
  (`swiftgen/extension_property_blocker_darwin_test.go:189`) does not set.
  Say which of the two you mean.
- URL differential coverage (bound / compared / not): `TestURLDifferentialMemberCoverage`.

## Tools

- Regenerate Foundation: `go generate ./example/localefacts/` (about 7 min;
  must reproduce HEAD byte for byte on an unchanged tree).
- Refused URL rows for triage: `SWIFTGEN_REFUSAL_DUMP=<path> go test
  ./swiftgen -run '^TestURLFamilyRefusalDump$' -count=1` writes identity,
  first-reported reason, receiver reasons, boilerplate entry.
- Which tests cover which area: `swiftgen/testdata/gatemap.tsv`, checked by
  `TestGateMapResolves`. Run the area's `-run` alternation, not a suite.
- Dispatching a binding agent: `.claude/agents/swiftgo-binder.md` holds the
  fixed part of the brief.

## Test tiers

- Development: targeted `-run` from the gate map, plus the pin gates for the
  family. Mutants go in a scratch copy of the generated package under
  `scratch/` (inside the module), checked with `TestDifferential` there:
  seconds warm, about 325s with a cold oracle cache.
- Integration, once per tree: `go test ./swiftgen/` (about 45 min), the
  Foundation package (about 75 min; `-timeout 14400s` under load), and the
  tagged (`swiftgenmutation`) tests the change touches. Nobody runs a full
  suite twice on the same tree.

## Traps

- Census identities prefix extension members `Foundation.ext:`. A filter on
  `Foundation.URL` drops most of the modern API; a filter that returns zero
  rows is more often the wrong prefix than an empty population. ("Identities")
- A refusal reason is the first one reported, not the cause. Before sizing a
  lever off a reason string, lift the gate and diff accepted identities in
  both directions. ("Refusal reasons are first-reported, not causes")
- A lift with zero acceptance delta and zero reason delta has not been shown
  to have been applied; diff the reason histogram too, and choose a null
  control whose victim and field the lifted path actually reads. ("A lift
  needs a null control")
- Greens that mean nothing: `-run` matching no test exits 0; `(cached)`
  replays; `grep -c` exits 1 on zero; `CombinedOutput` splices stderr into a
  framed protocol; child gates in raw strings (`zz_*_test.go`) are invisible
  to the parent's `-run`. ("Greens that mean nothing")
- Footprint gates judge the smallest of eight windows against
  `footprintBound` (`swiftgen/verify.go:446`). Never answer a red by raising
  the bound. ("A footprint gate measures the host")
- A stale pin that aborts hides every check below it. After repinning, expect
  the next failure, and repin by diffing the population at both commits, not
  by editing the want. ("A stale pin hides every check below it")
- Prose is not gated. Carry the command that measured a claim so the next
  reader re-runs it instead of trusting it.

## Environment and git

- `export SWIFTUI_SIBLING_REPO=/Volumes/tmc/go/src/github.com/tmc/swiftui
  TMPDIR=$HOME/tmp`, and `GOWORK=off` in a worktree. Without the first,
  census gates skip silently; without the last, a worktree reports 0 tests.
- The checkout is shared with other agents. Commit with
  `git commit -o <paths>`, never a bare `git commit`.
- `docs/specs` and `.claude` are in `.git/info/exclude`. `git add` skips new
  files there silently; use `git add -f` and verify with `git show --stat`.
- Corrections in `docs/specs` are line-preserving: WITHDRAWN banners pin line
  numbers.
- Calibrate a new gate in a throwaway worktree: prove it red before trusting
  its green.
