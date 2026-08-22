# Plan 002: Make `swiftgo verify` unable to pass without executing

> **Executor instructions**: Follow this plan step by step. Run every
> verification command and confirm the expected result before moving to the
> next step. If anything in the "STOP conditions" section occurs, stop and
> report — do not improvise. When done, update the status row for this plan
> in `plans/README.md`.
>
> **Drift check (run first)**: `git diff --stat 70bc4df..HEAD -- cmd/swiftgo/`
> If any in-scope file changed since this plan was written, compare the
> "Current state" excerpts against the live code before proceeding; on a
> mismatch, treat it as a STOP condition.

## Status

- **Priority**: P1
- **Effort**: S
- **Risk**: LOW
- **Depends on**: none
- **Category**: bug
- **Planned at**: commit `70bc4df`, 2026-08-21

## Why this matters

`swiftgo verify <dir>` is the project's one-command differential gate — the
command a user runs to prove a generated binding matches compiled Swift. Today
it can report success without executing anything, in two independent ways:

1. It runs `go test` without `-count=1`. Go's test cache keys on package
   inputs, not on the system framework the differential calls, so a test whose
   only changed input is the SDK/dylib is served from cache (`ok (cached)`).
2. It runs `go test -run TestDifferential`. If a generated package ever stops
   emitting a function matching that name, `go test` matches zero tests,
   prints `ok`, and exits 0 — a green gate that found nothing. (Today every
   generated package does emit it, so the gate is currently live — this plan
   keeps it that way.)

It also inherits the default 10m timeout, which dated records show is
insufficient for this package family.

## Current state

- `cmd/swiftgo/main.go:261-266`:

  ```go
  func goTest(dir, pattern string) error {
      cmd := exec.Command("go", "test", "-run", "TestDifferential", "-v", pattern)
      cmd.Dir = dir
      cmd.Stdout = os.Stdout
      cmd.Stderr = os.Stderr
      if err := cmd.Run(); err != nil {
  ```

- Contrast: every recorded verification run in the specs uses `-count=1`
  explicitly (e.g. `docs/specs/d2b1-objc-selector-generator-2026-08-18.md:14`,
  `docs/specs/k1-cryptokit-local-2026-08-18.md:261`).

- Conventions: `cmd/swiftgo` returns errors up to `run()`; error strings are
  lowercase, wrapped with `fmt.Errorf("verify: ...: %w", err)`. See the
  existing style throughout `cmd/swiftgo/main.go`.

## Commands you will need

| Purpose | Command | Expected on success |
|---------|---------|---------------------|
| Build | `go build ./cmd/swiftgo/` | exit 0 |
| Unit tests | `go test -count=1 ./cmd/swiftgo/` | ok |
| Manual check | `go run ./cmd/swiftgo verify <a generated dir>` | runs tests uncached |

## Scope

**In scope**:
- `cmd/swiftgo/main.go`
- `cmd/swiftgo/main_test.go` (create if absent; check for an existing test file first)

**Out of scope**:
- The generator's emission of `TestDifferential` (swiftgen) — do not rename
  the emitted test function.
- `docs/specs/**` — immutable dated records.

## Git workflow

- Work on the current branch; stage changes and stop — do not commit or push
  unless instructed.

## Steps

### Step 1: Add -count=1 and a timeout

Change `goTest` to:

```go
cmd := exec.Command("go", "test", "-count=1", "-timeout", "60m", "-run", "TestDifferential", "-v", pattern)
```

**Verify**: `go build ./cmd/swiftgo/` → exit 0.

### Step 2: Fail when -run matches nothing

`go test -run X -v` prints `testing: warning: no tests to run` (and lists no
`=== RUN TestDifferential` line) when the pattern matches zero tests, but still
exits 0. Capture output through an `io.MultiWriter` to both `os.Stdout` and a
buffer, and after a zero-exit run, require evidence the target ran:

```go
var buf bytes.Buffer
cmd.Stdout = io.MultiWriter(os.Stdout, &buf)
cmd.Stderr = io.MultiWriter(os.Stderr, &buf)
...
if !strings.Contains(buf.String(), "=== RUN   TestDifferential") {
    return fmt.Errorf("verify: no TestDifferential ran in %s; a gate that matches nothing is not a pass", pattern)
}
```

(The `-v` flag is already present and is what makes `=== RUN` reliable; keep
it. Match with a `strings.Contains` on `"=== RUN   TestDifferential"` — three
spaces, Go's test framework padding.)

**Verify**: create a throwaway module in the session scratch dir with a Go
test file containing only `func TestOther(t *testing.T) {}`; run
`go run ./cmd/swiftgo verify <that dir>` → must FAIL with the
"no TestDifferential ran" error. Then run it against a real generated package
dir (e.g. `internal/cryptokit`, invoked per the verify command's expected
layout) → must pass and show `=== RUN   TestDifferential` output.

### Step 3: Unit-test the guard

Add a test that exercises `goTest` (or the smallest testable seam around it)
against a temporary directory containing a test file with no
`TestDifferential`, asserting the returned error contains
"no TestDifferential ran". Use `t.TempDir()` and write a minimal
`go.mod` + `x_test.go` into it. Table-driven per repo style.

**Verify**: `go test -count=1 ./cmd/swiftgo/` → all pass, including the new test.

## Test plan

- New: guard test from Step 3 (zero-match ⇒ error; and, if cheap, a positive
  case with a trivial passing `TestDifferential`).
- Verification: `go test -count=1 ./cmd/swiftgo/` → pass.

## Done criteria

- [ ] `go build ./cmd/swiftgo/` exits 0
- [ ] `grep -n 'count=1' cmd/swiftgo/main.go` → ≥ 1 match inside `goTest`
- [ ] `grep -n 'no TestDifferential ran' cmd/swiftgo/main.go` → 1 match
- [ ] `go test -count=1 ./cmd/swiftgo/` exits 0 with the new guard test present
- [ ] No files outside the in-scope list modified (`git status`)
- [ ] `plans/README.md` status row updated

## STOP conditions

- `goTest` has more callers than the verify path and one of them depends on
  cached runs or a different `-run` pattern — report the call sites first.
- The `=== RUN` marker does not appear even for a genuinely-running
  `TestDifferential` (Go version changed the format) — report the actual
  output format; do not loosen the check to a substring that could match a
  skip.
- A real generated package fails Step 2's positive check — that is a real
  finding (a generated package without a differential); report it, do not
  weaken the guard to make it pass.

## Maintenance notes

- If the generator ever renames its emitted differential test, this guard is
  the tripwire that will catch it — that is intentional. Update both together.
- Reviewers: confirm the buffer capture does not swallow output ordering
  (MultiWriter preserves it).
- Related: plan 001 adds the same green-means-ran property to the test suite
  via `SWIFTGO_ALLOW_SKIP`.
