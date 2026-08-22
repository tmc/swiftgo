# Plan 001: Establish an enforced verification baseline

> **Executor instructions**: Follow this plan step by step. Run every
> verification command and confirm the expected result before moving to the
> next step. If anything in the "STOP conditions" section occurs, stop and
> report — do not improvise. When done, update the status row for this plan
> in `plans/README.md`.
>
> **Drift check (run first)**: `git diff --stat 70bc4df..HEAD -- internal/fixture/build_darwin.go swiftinterface/dlsym_darwin_test.go README.md`
> If any in-scope file changed since this plan was written, compare the
> "Current state" excerpts against the live code before proceeding; on a
> mismatch, treat it as a STOP condition.

## Status

- **Priority**: P1
- **Effort**: S
- **Risk**: LOW
- **Depends on**: none
- **Category**: dx
- **Planned at**: commit `70bc4df`, 2026-08-21

## Why this matters

This repo's entire value proposition is measured evidence: ~1,121 test
functions, differential tests against compiled Swift, and mutation "teeth."
But `go test ./...` on a host without the Swift toolchain silently skips about
40 differential/mutation sites and still prints `ok` for every package — a
green run that proves nothing, indistinguishable from a real pass. There is
also no documented way to run the suite: the load-bearing `-timeout 90m` flag
exists only inside dated measurement records under `docs/specs/`. This plan
makes environment skips failures BY DEFAULT (opt out with `SWIFTGO_ALLOW_SKIP=1`), unifies
the two divergent SDK-discovery paths, and documents the verification commands
in the README. Every later refactoring plan depends on this being real.

## Current state

- `internal/fixture/build_darwin.go` — builds the Swift differential fixture;
  the root cause of the silent skips is that its error is treated as a skip by
  ~40 test call sites:

  ```go
  // internal/fixture/build_darwin.go:103-106
  func build(module, src string, extra []string) (string, error) {
      if _, err := exec.LookPath("swiftc"); err != nil {
          return "", fmt.Errorf("fixture: swiftc not installed: %w", err)
      }
  ```

  Callers do `if err != nil { t.Skipf(...) }` when this error is returned.

- `swiftinterface/dlsym_darwin_test.go:113-129` — hard-codes exactly two SDK
  roots and skips on miss:

  ```go
  roots := []string{
      "/Library/Developer/CommandLineTools/SDKs/MacOSX.sdk/System/Library/Frameworks",
      "/Applications/Xcode.app/Contents/Developer/Platforms/MacOSX.platform/Developer/SDKs/MacOSX.sdk/System/Library/Frameworks",
  }
  ...
  t.Skipf("%s.swiftinterface unavailable", module)
  ```

  A host with only a versioned SDK dir (e.g. `MacOSX26.5.sdk`, which
  `swiftinterface/corpus_test.go:10` documents as a real path) or an
  Xcode-beta never matches, and the test silently skips.

- The robust form already exists in the repo — glob-based discovery:

  ```go
  // swiftgen/f0_selection_gate_test.go:387-391
  var f0SDKSearchGlobs = []string{
      "/Applications/Xcode*.app/Contents/Developer/Platforms/MacOSX.platform/Developer/SDKs/*.sdk",
      "/Library/Developer/CommandLineTools/SDKs/*.sdk",
  }
  ```

- `README.md` (36 lines) contains zero occurrences of `go test`. The timeout
  facts live only in dated records: `docs/specs/c2b-context-lifetime-2026-08-15.md:288`
  ("The `-timeout 40m` is load-bearing"), `docs/specs/effort-model-2026-08-20.md:181`
  (`-timeout 90m ./...`), `docs/specs/k1-cryptokit-local-2026-08-18.md:362`
  (`-tags swiftgenmutation -timeout 60m`).

- Repo conventions: pure Go, stdlib only (one dep: purego). Error strings are
  lowercase, wrapped with `fmt.Errorf("context: %w", err)`. Doc comments follow
  https://go.dev/doc/comment. No Makefile exists and this plan does NOT add CI —
  a strict env var plus documentation is the deliberate first step (a
  self-hosted arm64 runner is a separate, owner-level decision).

## Commands you will need

| Purpose | Command | Expected on success |
|---------|---------|---------------------|
| Build | `go build ./...` | exit 0 |
| Default suite | `go test -count=1 -timeout 90m ./...` | all packages `ok` |
| Quick target check | `go test -count=1 -run TestName ./pkg/` | pass |
| Vet (recorded scoped gate) | `go vet ./swiftui/` | exit 0 |

## Scope

**In scope** (the only files you should modify):
- `internal/fixture/build_darwin.go` (or a new file in `internal/fixture/`)
- `internal/fixture/sdk.go` (create — shared SDK resolver)
- `swiftinterface/dlsym_darwin_test.go`
- `README.md`

**Out of scope** (do NOT touch):
- `swiftgen/f0_selection_gate_test.go` — its glob resolver has extra
  build-pinning semantics this plan must not disturb; copy the glob idea, do
  not refactor that file.
- Any `.github/` CI config — not this plan.
- `docs/specs/**` — dated records are immutable; their line counts are
  load-bearing (cited by line range elsewhere).
- Any test's actual assertions.

## Git workflow

- Work on the current branch unless the operator says otherwise; do not push.
- The repo owner uses `~/bin/git-auto-commit-message --auto` after staging;
  as an executor, stage changes and stop — do not commit unless instructed.

## Steps

### Step 1: Add a strict-mode gate to internal/fixture

In `internal/fixture`, add an exported helper (new file or beside `build`):

**AMENDED 2026-08-21 (peer review): strict is the DEFAULT, opt-out only.**
An opt-in strict flag reproduces the very defect this plan exists to fix — it
answers "a green run proves nothing" with a switch nothing forces anyone to
throw, so the default `go test ./...` stays exactly as uninformative as it is
today. Skipping must be the thing you opt INTO. On darwin/arm64, where the
Swift toolchain is expected, a missing toolchain or SDK is a FAILURE unless
the operator explicitly sets `SWIFTGO_ALLOW_SKIP=1` (for a bare checkout, a
non-darwin host, or a machine without Xcode). This costs nothing on the
primary host, which has `swiftc`.

```go
// Strict reports whether missing-toolchain conditions are failures rather
// than skips. It is true by default: a green run must mean the differentials
// executed. Set SWIFTGO_ALLOW_SKIP=1 to permit environment skips on a host
// without the Swift toolchain.
func Strict() bool { return os.Getenv("SWIFTGO_ALLOW_SKIP") == "" }

// SkipOrFail fails t when strict mode is on and skips t when it is off.
// Reason must name what was missing and where it was searched.
func SkipOrFail(t testing.TB, format string, args ...any) {
    t.Helper()
    if Strict() {
        t.Fatalf("swiftgo strict verification (set SWIFTGO_ALLOW_SKIP=1 to permit): "+format, args...)
    }
    t.Skipf(format, args...)
}
```

Then find the skip sites that guard on the fixture build error and convert
them to `fixture.SkipOrFail`. Locate them with:
`grep -rn "swiftc not installed" --include='*_test.go' .`
Convert the sites in `swiftgen/`, `swiftcall/`, `swiftruntime/`,
`swiftinterface/`, and the `swift*` value packages. If a site is in a package
that cannot import `internal/fixture` without an import cycle, replicate the
two-line check inline rather than restructuring packages.

**Verify**: `go build ./...` → exit 0, then on this host (which has swiftc)
`go test -count=1 -timeout 90m ./swiftgen/ ./swiftinterface/` → `ok` under the
new default (strict), and `SWIFTGO_ALLOW_SKIP=1 go test …` → also `ok`.

**AMENDED 2026-08-21 (peer review): that verification cannot fail.** On a host
with the toolchain, both runs pass no matter what `SkipOrFail` does — including
if its strict branch is dead code. Testing that `Strict()` reads an env var
tests the getter, not the behavior. A POSITIVE CONTROL is required: prove the
failure branch actually fires. Because `SkipOrFail` takes a `testing.TB`, it
can be driven with a synthetic implementation:

```go
// stubTB records whether Fatalf or Skipf was called.
type stubTB struct {
    testing.TB
    fatal, skip bool
}
func (s *stubTB) Helper() {}
func (s *stubTB) Fatalf(string, ...any) { s.fatal = true }
func (s *stubTB) Skipf(string, ...any)  { s.skip = true }
```

Assert BOTH directions in a table test: with `SWIFTGO_ALLOW_SKIP` unset,
`SkipOrFail` sets `fatal` and not `skip`; with it set to `1`, the reverse.
A test that only ever observes the skip branch is not evidence that strict
mode works. (Note: `t.Fatalf` normally calls `runtime.Goexit`; the stub does
not, so call it in a helper that returns immediately after.)

### Step 2: Unify SDK discovery in dlsym_darwin_test.go

Add to `internal/fixture/sdk.go` a resolver modeled on the globs at
`swiftgen/f0_selection_gate_test.go:387-391`:

```go
// FindInterface returns the path of module's macOS .swiftinterface inside
// any installed SDK, searching every Xcode and CommandLineTools SDK root.
// The bool reports whether one was found; searched lists the roots tried,
// so a skip can say where it looked.
func FindInterface(module string) (path string, searched []string, ok bool)
```

Search order: for each glob in
`/Applications/Xcode*.app/Contents/Developer/Platforms/MacOSX.platform/Developer/SDKs/*.sdk`
and `/Library/Developer/CommandLineTools/SDKs/*.sdk`, try both
`System/Library/Frameworks` and `System/Library/SubFrameworks` under it, path
`<module>.framework/Versions/A/Modules/<module>.swiftmodule/arm64e-apple-macos.swiftinterface`.

Rewrite `findInterface` in `swiftinterface/dlsym_darwin_test.go:113-129` to
call it, and change the skip to name the searched roots and to respect strict
mode:

```go
p, searched, ok := fixture.FindInterface(module)
if !ok {
    fixture.SkipOrFail(t, "%s.swiftinterface unavailable; searched %v", module, searched)
}
```

**Verify**: `go test -count=1 -run 'TestDlsym|TestEnum' ./swiftinterface/` →
same pass/skip outcome as before the change on this host (it should PASS here,
since this host has an SDK), and the test log on a skip names the roots.

### Step 3: Document verification in README.md

Add a `## Verifying` section to `README.md` after the `## Commands` section,
containing exactly these gates (they are the recorded ones — do not invent
new commands):

```text
go build ./... && CGO_ENABLED=0 go build ./...
go test -count=1 -timeout 90m ./...
go vet ./swiftui/
# release-adjacent tagged gates (slow):
go test -count=1 -tags swiftgenmutation -timeout 60m ./swiftgen/
go test -count=1 -tags swiftuioracle ./swiftui/ ./example/swiftuicounter
```

State the two facts a newcomer needs: (a) `-timeout 90m` is load-bearing —
the default 10m panics mid-suite; (b) without strict-by-default (no `SWIFTGO_ALLOW_SKIP`), a host
missing `swiftc` or an SDK silently skips the differential tests, so only a
strict green run is evidence.

**Verify**: `grep -c 'SWIFTGO_ALLOW_SKIP' README.md` → ≥ 1;
`grep -c 'timeout 90m' README.md` → ≥ 1.

## Test plan

- New test in `internal/fixture/` (e.g. `strict_test.go`), table-driven,
  asserting BOTH branches of `SkipOrFail` via the `stubTB` positive control
  described in Step 1 — not merely that `Strict()` reads the env var. With
  `SWIFTGO_ALLOW_SKIP` unset the stub must record `fatal` and not `skip`;
  with `t.Setenv("SWIFTGO_ALLOW_SKIP", "1")` the reverse. A test that only
  ever observes the skip branch is not evidence that strict mode works.
- New test for `FindInterface`: on this host it finds `CryptoKit` (a framework
  known present in every macOS SDK) and returns a non-empty searched list.
  Pattern: table-driven, matching the style of existing tests in
  `swiftinterface/dlsym_darwin_test.go`.
- Verification: `go test -count=1 ./internal/fixture/ ./swiftinterface/` → all pass.

## Done criteria

- [ ] `go build ./...` exits 0
- [ ] `go test -count=1 -timeout 90m ./...` exits 0 on this host
- [ ] `grep -rn "swiftc not installed" --include='*_test.go' . | grep -v SkipOrFail` shows only sites that inline the strict check (or none)
- [ ] `swiftinterface/dlsym_darwin_test.go` no longer contains the hard-coded two-element `roots := []string{` list
- [ ] README has a Verifying section naming `SWIFTGO_ALLOW_SKIP` and `-timeout 90m`
- [ ] No files outside the in-scope list are modified (`git status`)
- [ ] `plans/README.md` status row updated

## STOP conditions

Stop and report back (do not improvise) if:

- The skip-site count for "swiftc not installed" is far from ~40 (say, >80 or
  <10) — the sweep assumption is wrong; report the actual count first.
- Converting a site requires importing `internal/fixture` into a package where
  that creates an import cycle AND the inline fallback would need to be
  replicated more than 5 times in that package.
- Any test that passed before Step 2 fails after it on this host — the
  resolver changed which SDK a test binds to; report which SDK each run chose.
- You are tempted to add CI config — that is out of scope; note it and stop.

## Maintenance notes

- Future CI (self-hosted arm64 mac) should run the default suite with
  strict-by-default (no `SWIFTGO_ALLOW_SKIP`); that decision is the owner's, deferred from this plan.
- Reviewers: check that no `t.Skip` became `t.Fatal` unconditionally — the
  conversion must preserve skip behavior when `SWIFTGO_ALLOW_SKIP` is unset.
- Plan 002 (`swiftgo verify` hardening) adds the same "green must mean it ran"
  property to the CLI gate; they are complementary, not duplicates.
