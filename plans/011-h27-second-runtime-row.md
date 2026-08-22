# Plan 011: Qualify H27 as the second macOS runtime row (K=2)

> **Executor instructions**: This plan is mostly host qualification and
> record-writing, and it is BLOCKED at Step 1 on operator-supplied access.
> Do not attempt to reach the host without it. On a STOP condition, stop and
> report. Update `plans/README.md` when done.
>
> **Drift check (run first)**: `git diff --stat 70bc4df..HEAD -- docs/specs/completion.md docs/specs/generic-interop-roadmap-2026-08-14.md`

## Status

- **Priority**: P2
- **Effort**: S–M (mostly not code; requires operator host access)
- **Risk**: MED (a second OS row is designed to surface real disagreements)
- **Depends on**: operator supplying reachable H27 credentials/network
- **Category**: direction
- **Planned at**: commit `70bc4df`, 2026-08-21

## Why this matters

R1 — the release-candidate gate, the only thing between a finished Cut D and
a release — requires at least two named arm64 macOS runtime rows (K=2), and
the roadmap documents this as an unbounded external blocker, citing
`completion.md:81-90`'s 2026-08-14 state: "the three machine-name SSH hosts…
are all unreachable, so no second macOS runner exists." That premise is
stale: three days later, a second host was in active use — **H27**
(`tmc2@10.0.76.103`, macOS 27.0 build `26A5406e`, arm64 M4 Pro, swiftc 6.4)
— and two committed records DISAGREE about its Go toolchain:
`f1-coreai-receiver-chain-2026-08-17.md:8-9` says "no Go toolchain
(`which go` → …)" while `d2b2-objc-block-2026-08-18.md:394,402` records
"H27's `go` is 1.23.4, and `GOTOOLCHAIN=auto` resolved to the 1.25.0 in
~/sdk". Framed accurately, K=2 is roughly a half-day of host qualification
plus ongoing matrix runs — and running the matrix EARLY, as a shakedown on
the current surface, beats discovering macOS-27 disagreements all at once at
R1 (every slice landed before H27 qualifies will need re-running on it
anyway).

## Current state

- The K=2 requirement: `generic-interop-roadmap-2026-08-14.md:137` (runtime
  matrix row) and `:271` (§10 Q7: "an additional SDK on the same host is not
  a second runtime").
- The stale blocker text: `docs/specs/completion.md:90` (S5 row) and `:81-90`
  region; also cited from the roadmap.
- H27 identity facts and the toolchain contradiction: records cited above.
- DEV (this host) identity for contrast:
  `f1-coreai-receiver-chain-2026-08-17.md:6-7` — macOS 26.6.1 (`25G76`),
  go1.26.3, swiftc 6.3.3.
- What a "row" must record (roadmap:137): product version, build, hardware,
  SDK, Swift runtime, Go version.
- **PREREQUISITE FOR HOST QUALIFICATION — the swiftui oracle suite needs an
  out-of-repo sibling checkout.** `swiftui/swiftui_darwin_arm64_test.go:360-380`
  (`oraclePath`) resolves the Swift bridge fixture as
  `filepath.Dir(runtime.Caller(0)) + "/../../swiftui/internal/swift"` — i.e.
  relative to the repo's location ON DISK, which points at a SEPARATE
  repository, `github.com/tmc/swiftui` (present on DEV; `internal/swift` is not
  tracked in swiftgo and no clone or `git archive` of this repo carries it).
  H27 will not have it either, so `-tags swiftuioracle` there will fail ~37
  tests with `swift build: chdir .../swiftui/internal/swift: no such file or
  directory` until the sibling repo is checked out beside swiftgo or
  `SWIFTUI_SIBLING_REPO` is set. Measured on DEV 2026-08-21 by running the
  suite from a relocated copy: 40 `--- FAIL` lines, 38 naming that chdir, the
  other two being S1 gates whose tagged child suites fail for the same reason.
  Budget this before qualifying H27; it is an environment prerequisite, not a
  finding about H27.
- The gates a row must eventually pass: the release-command set in
  `generic-interop-roadmap-2026-08-14.md:279-287` (build, CGO_ENABLED=0
  build, default suite, oracle suites, mutation gate, scoped vet). The
  physical/accessibility SwiftUI checklist additionally needs a LOCAL
  session on the host (`docs/specs/s5-local-reverify-2026-08-14.md` describes
  the checklist's nature).
- Known hazard from the record: H27's ssh "stopped accepting ssh" mid-slice
  once (`f1-coreai-receiver-chain-2026-08-17.md:26`); plan for reconnects.

## Commands you will need (on H27, once reachable)

| Purpose | Command | Expected |
|---------|---------|----------|
| Host identity | `sw_vers && uname -m && sysctl -n machdep.cpu.brand_string` | record verbatim |
| Toolchains | `which go; go version; xcode-select -p; swiftc --version` | record verbatim; resolves the contradiction |
| Sync repo | `git clone` or rsync of this repo at a pinned commit | working tree at a named SHA |
| Default suite | `go test -count=1 -timeout 90m ./...` | record full output |
| No-cgo build | `CGO_ENABLED=0 go build ./...` | exit 0 |
| Scoped vet | `go vet ./swiftui/` | exit 0 |

## Scope

**In scope**:
- A new record `docs/specs/h27-runtime-row-<date>.md`
- Line-preserving correction banners in `docs/specs/completion.md` (:81-90
  region) and, if the owner approves, roadmap `:137/:271` pointers to the new
  record
- Read-only execution of the existing suites on H27

**Out of scope**:
- Fixing anything that fails on H27 — a disagreement between rows is a
  FINDING to record, not a bug to hot-fix from this plan
- Installing toolchains on H27 beyond what `GOTOOLCHAIN=auto` provides,
  without operator approval
- The physical/accessibility checklist — it needs a local interactive
  session; record it as the named remaining item

## Git workflow

Nothing lands from H27; the record is written on DEV. docs/specs commit
policy per plan 009 Step 1's answer.

## Steps

### Step 1 (BLOCKING): obtain access

Ask the operator for reachable ssh to H27 (or an equivalent second arm64 Mac
— if a different host is supplied, substitute its identity throughout). If
unreachable, the plan's deliverable degrades to: a record stating the attempt,
the exact failure, and the corrected framing of the blocker (that a candidate
row EXISTS and needs connectivity — replacing "no second runner exists").
That degraded record is still worth writing.

### Step 2: Resolve the toolchain contradiction

Run the identity commands; the record must state which of the two prior
records was right about Go on H27 and why the other read differently (e.g.
PATH differences between ssh modes — `d2b2-objc-block-2026-08-18.md:394`
hints at `~/sdk` + GOTOOLCHAIN). Repo rule: two committed records in
disagreement stay immutable; the NEW record adjudicates with fresh evidence.

### Step 3: Run the current gates

At a pinned commit (record the SHA), run the command table's suite. Expected
reality: some differentials MAY disagree on macOS 27 — that is the point of
K=2. For each failure: record test name, output excerpt, and classify
(environment gap vs genuine OS-behavior disagreement) WITHOUT fixing.

### Step 4: Write the row record and correct the stale blocker

`docs/specs/h27-runtime-row-<date>.md`: full row identity per roadmap:137's
field list, suite results, failure classifications, the named remaining items
(physical checklist needs local session; mutation/oracle gates if not run for
time reasons — say so explicitly). Then add a dated, line-count-preserving
correction banner note in `completion.md`'s :81-90 region pointing at it.

**Verify**: `wc -l docs/specs/completion.md` unchanged; the new record names
every roadmap:137 field.

## Test plan

The suite runs ON H27 are the test. On DEV, only doc edits: `go build ./...`
to confirm no accidental code change.

## Done criteria

- [ ] H27 (or substitute) identity recorded with all roadmap:137 fields, or
      the degraded unreachable-attempt record written
- [ ] The Go-toolchain contradiction between the two 2026-08-17/18 records is
      adjudicated with fresh command output
- [ ] Suite results (or the named subset run) recorded with failures
      classified, zero fixes applied
- [ ] `completion.md` correction banner added, line count preserved
- [ ] `plans/README.md` updated

## STOP conditions

- Any suite failure on H27 tempts a code fix — record it; fixing is a new
  plan per failure class.
- ssh drops mid-suite (it has before): re-run the interrupted package rather
  than splicing partial output; if it drops repeatedly, record the pattern
  and stop.
- The host offered is the same physical machine with a different SDK — that
  is explicitly NOT a second runtime row (roadmap:271); decline and report.

## Maintenance notes

- Once H27 qualifies, every future slice's gate should note whether it ran on
  one row or two; R1 requires two.
- The 27.0 SDK on H27 also unblocks plan 007's coreaidelegates regeneration
  arm — coordinate.
