# Plan 007: Add a drift gate for committed generated packages

> **Executor instructions**: Follow step by step; run every verification; on a
> STOP condition, stop and report. Update `plans/README.md` when done.
>
> **Drift check (run first)**: `git diff --stat 70bc4df..HEAD -- internal/cryptokit/ internal/coreaidelegates/ swiftgen/`
> Mismatch with the excerpts = STOP.

## Status

- **Priority**: P2
- **Effort**: S
- **Risk**: LOW
- **Depends on**: plans/001-verification-baseline.md (strict mode makes the gate honest)
- **Category**: tech-debt
- **Planned at**: commit `70bc4df`, 2026-08-21

## Why this matters

> **PREMISE REFUTED 2026-08-21.** The paragraph below is this plan's original
> "Why this matters" and it is **wrong**. It is kept visible rather than
> replaced, because the plan's own audit trail is the point: a plan authored
> from a stale audit is a failure mode this repo needs to be able to see.
>
> ~~"…but nothing checks that the committed output still matches what the
> generator produces from those inputs. …This plan adds a regenerate-and-compare
> gate."~~
>
> **The gate already exists and is committed.** `swiftgen/drift_darwin_test.go`
> was added on **2026-08-15 as `570aed4` "swiftgen: gate committed generator
> output"** — the plan's deliverable named in the commit subject — and refined
> across seven commits, most recently **`e3fe092` (2026-08-19) "swiftgen: a
> recorded input this host lacks is a skip, not drift"**. Both that file and
> its mutation teeth `swiftgen/drift_teeth_darwin_test.go` are tracked and
> committed, **four to six days before this plan's own `70bc4df` planning
> stamp**. See "Current state" for the mapping.
>
> Note on probing: searching for `swiftgen/generated_drift_darwin_test.go` —
> the filename this plan *proposes* — reports "not started". The capability is
> in `drift_darwin_test.go`. **Probe for the capability, not for the artifact a
> plan predicts.**

Two generated packages are committed (`internal/cryptokit`,
`internal/coreaidelegates`), each with its regeneration inputs in a
`swiftgen.json` beside it — but nothing checks that the committed output still
matches what the generator produces from those inputs. The drift is not
hypothetical: `coreaidelegates.Open` predates the generator's `RequireMacOS`
emission, so the roadmap's §5.2 "runtime compatibility" gate is unmet in the
one artifact representing a real Apple framework, and nothing went red. This
plan adds a regenerate-and-compare gate. It does NOT regenerate
coreaidelegates itself — that needs the macOS 27.0 SDK, which this host may
not have (the dated record `coreaidelegates-runtime-gate-2026-08-20.md` calls
that input external).

**What actually remains of this plan** is exactly one thing: the recorded
tension that is **owner-pending** and must not be implemented either way — see
"The unmet Done criterion" below. Step 1 is already done in the tree, Step 2 is
**withdrawn**, and Step 3 is **resolved without regenerating anything** (no
action for cryptokit, blocked for coreaidelegates); each is marked at its own
heading.

## Current state

### The gate that already exists

`swiftgen/drift_darwin_test.go`, `TestCommittedOutputIsCurrent` (`:40`). It
walks the repo for files carrying the generator banner, regenerates each
package into a temp dir from the manifest beside it, and byte-compares.
Step 1's four sub-items map onto it as follows:

| Step 1 item | where it already lives |
|---|---|
| 1. read `swiftgen.json`; skip naming the missing SDK | `fileRefFailures` skip channel; observed live at `drift_darwin_test.go:49` |
| 2. verify `interface_sha256`; mismatch = FAIL with both hashes | `fileRefFailures` (`:451-471`), which deliberately keeps *absent* and *present-but-different* in separate channels: *"The input changed under the freeze; regenerating would silently adopt it, so decide that deliberately"* |
| 3. invoke the generator with the recorded parameters | `genArgs` / `generatedDriftFailures` |
| 4. byte-compare, report the difference | plus `refreshCommand`, which prints the exact regeneration line |

Two things the gate does that this plan never asked for:

- **A missing manifest is a failure, not an omission** — *"output nobody can
  regenerate cannot be shown to be current."*
- **It logs `VACUOUS:` when it compared nothing**, so a pass over an empty
  population cannot be mistaken for evidence.

`TestCommittedOutputDriftTeeth` (`swiftgen/drift_teeth_darwin_test.go`, build
tag `darwin && swiftgenmutation`) is the gate's mutation gate: it perturbs a
scratch generated package and requires the gate to name what changed, **null
control first** — *"unmutated, the gate must pass over the same tree and must
have found a package to check, or nothing below is evidence."* It operates on a
generator-emitted scratch tree rather than a backup-and-restore of a committed
file, so no committed artifact is ever touched.

Observed live, read-only, 2026-08-21:

```
$ go test -count=1 ./swiftgen/ -run TestCommittedOutputIsCurrent -v
generated packages outside testdata: 2
SKIPPED, which is not evidence: ../internal/coreaidelegates not regenerated:
  -imports CoreAIRuntime names /Library/.../MacOSX27.0.sdk/.../CoreAIRuntime.swiftinterface,
  which this host does not have, so this package was not checked for drift
--- PASS: TestCommittedOutputIsCurrent (0.72s)
```

### The unmet Done criterion — a recorded tension, OWNER-PENDING

Done criterion 2 ("under strict-by-default they fail") is unmet: the
coreaidelegates arm logs *"SKIPPED, which is not evidence"* and the test then
reports `--- PASS`. One of two packages goes unchecked and the suite is green.

**Do not fix this.** It does not merely differ from the plan; it **contradicts
a decision recorded in `e3fe092`'s commit message**, which considered this
exact proposal and ruled against it:

> "Absence is a statement about the host, not about the output. … Reporting the
> absent `-imports` interface as a failure would make the package red on every
> host without that SDK — which is exactly the state the interface skip exists
> to avoid."

The genuine tension is between two rules this project now holds at once:
plan 001's strict-by-default rule (a differential that did not run must not
report ok) and `e3fe092`'s rule (an absent recorded *input* is a host fact, not
drift). Both are principled in their own domain. **Reconciling them is an owner
decision and has been escalated; do not implement either side.**

### The stale artifact

- `internal/coreaidelegates/coreaidelegates.go:61-69`
  (`Open` goes straight to `swiftcall.Open`, no `RequireMacOS`):

  ```go
  func Open(path string) (*Handle, error) {
      image, err := swiftcall.Open(path)
      if err != nil {
          return nil, fmt.Errorf("coreaidelegates: open: %w", err)
      }
  ```

- The current generator output — `internal/cryptokit/cryptokit.go:113-116`:

  ```go
  func Open(path string) (*Handle, error) {
      if err := swiftcall.RequireMacOS(minimumMacOS); err != nil {
          return nil, fmt.Errorf("cryptokit: open: %w", err)
      }
  ```

  emitted by `swiftgen/swiftgen.go:3589`.

- Regeneration inputs: `internal/cryptokit/swiftgen.json` (module CryptoKit,
  `minimum_macos: "26.0"`, interface under
  `/Library/Developer/CommandLineTools/SDKs/MacOSX26.5.sdk/...`, plus
  `valuechains` and an `interface_sha256`);
  `internal/coreaidelegates/swiftgen.json` (module CoreAIDelegates,
  `minimum_macos: "27.0"`, interface under `MacOSX27.0.sdk`, plus an
  `imports` list with its own sha256).
- There is no `//go:generate` directive in either package today
  (`grep -rn 'go:generate' internal/cryptokit internal/coreaidelegates` → none).
- The gen command shape (from `cmd/swiftgo/main.go:155`):
  `swiftgo gen -macos <version> [-arch ...] [-imports list] [-select path]
  [-substitutions path] [-swiftflags list] [-swiftenv list] [-swiftimports list]
  [-valuechains list] <interface> <Module> <library> -o <dir>`.

## Commands you will need

| Purpose | Command | Expected |
|---------|---------|----------|
| Build | `go build ./...` | exit 0 |
| New gate | `go test -count=1 -run 'TestGeneratedDrift' -timeout 30m ./swiftgen/` | pass or honest skip |
| Full | `go test -count=1 -timeout 90m ./swiftgen/` | ok |

## Scope

**In scope**:
- A new test file, `swiftgen/generated_drift_darwin_test.go` (or beside the
  packages if import direction prefers — executor's choice, but ONE file)
- `internal/cryptokit/cryptokit.go` and `internal/coreaidelegates/coreaidelegates.go`
  ONLY via regeneration by the swiftgen generator, and only if Step 3 applies
- Two `//go:generate` comment lines (one per package)

**Out of scope**:
- Hand-editing any `// Code generated by swiftgen. DO NOT EDIT.` file — if
  the gate finds drift, the fix is REGENERATION or a report, never a hand edit.
- `swiftgen.json` manifests — the recorded inputs are the spec; do not
  "update" them to make the gate pass.
- `docs/specs/**`.

## Git workflow

Current branch; stage and stop — no commits/pushes unless instructed.

## Steps

### Step 1: Write the drift test — ALREADY DONE, DO NOT REDO

**Superseded.** Every sub-item below already exists in
`swiftgen/drift_darwin_test.go` (`570aed4`, refined through `e3fe092`); see the
mapping table in "Current state". Writing
`swiftgen/generated_drift_darwin_test.go` would create a **second** drift gate
over the same two packages — two instruments to keep in sync, two places to
disagree, and a duplicate that would need its own teeth. Do not.

The original text is kept below for the audit trail.



For each of the two packages, the test:
1. Reads `swiftgen.json`; if the `interface` path does not exist on this host,
   skip via the plan-001 `SkipOrFail` helper with a message naming the missing
   SDK ("MacOSX27.0.sdk not installed") — an honest skip, fatal under
   strict-by-default (no `SWIFTGO_ALLOW_SKIP`).
2. Verifies the interface file's sha256 matches the manifest's
   `interface_sha256`; mismatch = FAIL with both hashes (the recorded input
   changed — that is a finding, not a skip).
3. Invokes the generator with the manifest's recorded parameters into
   `t.TempDir()`. Prefer calling the swiftgen package API directly (see how
   `cmd/swiftgo/main.go`'s gen subcommand drives it) over shelling out.
4. Byte-compares the generated `.go` files against the committed package
   files; any difference = FAIL, printing a unified diff of the first
   differing file.

**Verify**: `go test -count=1 -run 'TestGeneratedDrift' -timeout 30m ./swiftgen/`
→ on this host: cryptokit arm PASSES or FAILS-with-drift (see Step 3);
coreaidelegates arm SKIPS if the 27.0 SDK is absent, naming it.

### Step 2: Add go:generate lines — WITHDRAWN 2026-08-21

**Do not add these. Do not re-propose them.** The directives were written and
then removed; this section records why, so the next reader does not rediscover
the idea and land it.

A `//go:generate` line transcribing `minimum_macos`, `-arch`, `-valuechains`,
the interface path and the library path out of `swiftgen.json` **is a second
description of a generated package**, and the drift gate's own design comment
rules that out in as many words:

> "The gate reads the same document the generator wrote; there is no second
> description of a generated package for the two to disagree about."
> — `swiftgen/drift_darwin_test.go`

Adding a fresh, hand-maintained drift source inside a plan whose subject is
drift is self-refuting. The need the directive was meant to serve is already
met: `genArgs`/`refreshCommand` compute the canonical regeneration command
**from the manifest** and print it when the gate goes red, which is both more
accurate than a transcription and impossible to leave stale.

Two facts the withdrawn directives had surfaced, kept because they are worth
knowing and would otherwise be lost with them:

- `-imports` and `-swiftimports` are load-bearing for coreaidelegates, not
  decoration: without them the generator emits 11563 bytes where 13575 are
  committed, and the difference is one member of an extension of a foreign
  type. A regeneration that drops them reads as drift in the interface rather
  than as a flag the caller forgot.
- The coreaidelegates regeneration cannot run on a host without the macOS 27.0
  SDK — both its module interface and the `CoreAIRuntime` import it names live
  under `MacOSX27.0.sdk`.

The original text is kept below for the audit trail.



At the top of each generated package (in a small NON-generated doc file, e.g.
`internal/cryptokit/generate.go` with only the package clause and the
directive — do not edit the DO-NOT-EDIT file):

```go
//go:generate go run ../../cmd/swiftgo gen -macos 26.0 -valuechains SHA256,SHA384,SHA512 <interface> CryptoKit <library> -o .
```

with the exact values transcribed from each `swiftgen.json`.

**Verify**: `go build ./...` → exit 0.

### Step 3: Resolve what the gate finds — NO ACTION / BLOCKED, 2026-08-21

**Resolved without regenerating anything.** Both arms are answered:

- **`internal/cryptokit`: NO ACTION REQUIRED — the committed output is already
  current.** `TestCommittedOutputIsCurrent` regenerates from the manifest and
  byte-compares, so a green gate *is* the statement that regeneration produces
  identical bytes. Verified read-only by name (not by a regex that might miss
  it — that mistake was made once already in this plan's history):

  ```
  $ go test -count=1 -timeout 30m ./swiftgen/ -run TestCommittedOutputIsCurrent -v
  generated packages outside testdata: 2
  --- PASS: TestCommittedOutputIsCurrent (0.87s)
  ok
  ```

  Regenerating would either produce identical bytes (harmless and pointless) or
  different bytes — and the second case would mean **the gate is lying**, which
  is a finding to report, not a task to perform.

- **`internal/coreaidelegates`: BLOCKED**, on
  `/Library/Developer/CommandLineTools/SDKs/MacOSX27.0.sdk/System/Library/SubFrameworks/CoreAIRuntime.framework/Versions/A/Modules/CoreAIRuntime.swiftmodule/arm64e-apple-macos.swiftinterface`,
  absent on this host. It cannot be regenerated here at all. Its `RequireMacOS`
  staleness is verified **in content** and **not measured as drift** — see the
  Done criteria.

**A regeneration that is coming, and is not this plan's.** The plan 013 (b)
slice will take cryptokit 28 → 30 accepted and `cryptokit.go` 94805 → 98565 B.
That is a **deliberate recorded regeneration under owner authorization**, not
drift, and it belongs to 013. When it lands the gate goes red on
`internal/cryptokit`, and **the bytes cannot distinguish an intentional
generator improvement from a stale artifact** — so it must be called out
explicitly in the commit and in the dated record, or the next reader sees rot
where someone improved the generator on purpose.

The original text is kept below for the audit trail.



- If the cryptokit arm reports drift: regenerate cryptokit with the Step 2
  directive and stage the result; re-run the gate → pass. Also run
  `go test -count=1 -timeout 30m ./internal/cryptokit/` (its k1–k3 gates) →
  must stay green.
- The coreaidelegates arm: if the 27.0 SDK IS present on this host,
  regenerate, which is expected to ADD the `RequireMacOS` call — run its
  package tests; note that `RequireMacOS("27.0")` on a 26.x host makes
  `Open` refuse, so its runtime gates may legitimately skip. If the SDK is
  absent, leave the package as is; the skip plus this plan's report IS the
  deliverable for that arm (the regeneration is blocked on the same external
  input the dated record names).

**Verify**: gate + package tests as above.

## Test plan

- The drift test itself is the new coverage (two subtests, one per package).
- Full suite stays green: `go test -count=1 -timeout 90m ./swiftgen/ ./internal/cryptokit/`.

## Done criteria

- [x] ~~`TestGeneratedDrift` exists~~ → **already satisfied** by
      `TestCommittedOutputIsCurrent` (`570aed4`…`e3fe092`), which covers both
      packages; nothing was written for it
- [ ] ~~Skips are impossible to mistake for passes… under strict-by-default they
      fail~~ → **OWNER-PENDING, deliberately not implemented.** Contradicts
      `e3fe092`'s recorded decision; see "The unmet Done criterion"
- [ ] ~~`go:generate` directives exist for both packages~~ → **WITHDRAWN**: a
      transcribed directive is the second description of a generated package
      the gate's design forbids; `genArgs`/`refreshCommand` already compute the
      command from the manifest. See Step 2
- [x] Cryptokit arm passes on this host, and **Step 3 needs no action for it**:
      a green gate means regeneration produces identical bytes. Nothing was
      regenerated
- [x] No hand edits to DO-NOT-EDIT files
- [ ] Coreaidelegates arm: **BLOCKED** on
      `/Library/Developer/CommandLineTools/SDKs/MacOSX27.0.sdk/System/Library/SubFrameworks/CoreAIRuntime.framework/Versions/A/Modules/CoreAIRuntime.swiftmodule/arm64e-apple-macos.swiftinterface`,
      absent on this host. Its `RequireMacOS` staleness is confirmed **in
      content** (`coreaidelegates.go:61` calls `swiftcall.Open` directly) but is
      **not verified as drift**, because nobody here can regenerate it to see
      what the current generator emits
- [x] `plans/README.md` updated

## STOP conditions

- The generator cannot be invoked as a library without the CLI — report the
  seam you'd need rather than restructuring cmd/swiftgo.
- Regenerated cryptokit differs in MORE than the expected places (i.e. beyond
  additions like RequireMacOS emission-era changes) and its k-gates fail —
  the generator has moved semantically since generation; report the diff, do
  not stage.
- The manifest's interface_sha256 mismatches the on-disk interface — the SDK
  was updated in place; report, do not touch the manifest.

## Maintenance notes

- Every future committed generated package MUST get a subtest here — reviewers
  should reject a new `internal/<generated>` without one.
- When the 27.0 SDK becomes available (or on host H27), run the
  coreaidelegates arm and regenerate; that closes the roadmap §5.2 runtime-
  compatibility row (`generic-interop-roadmap-2026-08-14.md:136`).
