# Plan 003: Make swiftui's initBinding fail closed

> **Executor instructions**: Follow this plan step by step. Run every
> verification command and confirm the expected result before moving to the
> next step. If anything in the "STOP conditions" section occurs, stop and
> report — do not improvise. When done, update the status row for this plan
> in `plans/README.md`.
>
> **Drift check (run first)**: `git diff --stat 70bc4df..HEAD -- swiftui/binding_darwin_arm64.go`
> On any change, compare the "Current state" excerpts against the live code
> before proceeding; on a mismatch, treat it as a STOP condition.

## Status

- **Priority**: P1
- **Effort**: S
- **Risk**: LOW
- **Depends on**: none
- **Category**: bug
- **Planned at**: commit `70bc4df`, 2026-08-21

## Why this matters

Everywhere else in this repo, a capability that cannot be established becomes
a named refusal — the codebase is deliberately fail-closed. `initBinding` in
the swiftui package is the one place that fails open: it returns no error, it
silently returns half-initialized when `libSystem` can't be opened, and it
discards two more errors for `libswiftCore`. After a half-init, callers either
call a nil `callocFn` (panic) or — worse — hand the Swift runtime a metadata
record whose `kind` field is still zero, which Swift will then retain, release,
and dispatch `destroy` through. This plan converts the whole path to return
errors, matching the package's own free path (`bindingCellFree` already checks
`freeFn != nil`).

## Current state

- `swiftui/binding_darwin_arm64.go:52-70` (the fail-open init):

  ```go
  func initBinding() {
      bindingMu.Lock()
      defer bindingMu.Unlock()
      if bindingContextMetadata.kind != 0 {
          return
      }
      var err error
      if libSystem == 0 {
          libSystem, err = purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
          if err != nil {
              return                              // <- silent half-init
          }
      }
      purego.RegisterLibFunc(&callocFn, libSystem, "calloc")
      purego.RegisterLibFunc(&freeFn, libSystem, "free")

      libSwiftCore, _ := purego.Dlopen("/usr/lib/swift/libswiftCore.dylib", purego.RTLD_GLOBAL)  // <- discarded
      if libSwiftCore != 0 {
          bindingDeallocFn, _ = purego.Dlsym(libSwiftCore, "swift_deallocObject")               // <- discarded
  ```

- The `kind` field is set LAST (around line 82), so `bindingContextISA()`
  (~line 91) can publish `&bindingContextMetadata.kind` while kind is 0.
- Callers of `initBinding` are at approximately lines 90, 102, 142, 204 of the
  same file (`grep -n 'initBinding()' swiftui/binding_darwin_arm64.go` to
  confirm); none checks an outcome today.
- Convention to match: errors lowercase, wrapped —
  `fmt.Errorf("swiftui: binding init: %w", err)`; refusal messages name what
  was missing. See `swiftui/swiftui_darwin_arm64.go` error style.
- The package's own exemplar of the correct pattern:
  `bindingCellFree` (~line 113) checks `freeFn != nil` before calling.

## Commands you will need

| Purpose | Command | Expected on success |
|---------|---------|---------------------|
| Build | `go build ./swiftui/` | exit 0 |
| Package tests | `go test -count=1 -timeout 30m ./swiftui/` | ok |
| Oracle suite (optional, slow) | `go test -count=1 -tags swiftuioracle -timeout 60m ./swiftui/` | ok |

## Scope

**In scope**:
- `swiftui/binding_darwin_arm64.go`
- `swiftui/binding_darwin_arm64_test.go` (create or extend; check what exists)

**Out of scope**:
- The map-synchronization problem in the same package (`a.bindings[b] = true`
  etc.) — that is plan 004; do not fix it here even though you will see it.
- Any change to the Binding public API shape beyond error returns that already
  exist on the constructors.
- `swiftclosure/`, `swiftobjc/` — different packages, already correct.

## Git workflow

- Current branch; stage and stop — no commits or pushes unless instructed.

## Steps

### Step 1: Change initBinding to return error

New signature: `func initBinding() error`. Inside:
- `Dlopen` of libSystem failure → `return fmt.Errorf("swiftui: binding init: libSystem: %w", err)`.
- `Dlopen` of libswiftCore failure → same pattern with `libswiftCore`.
- `Dlsym` of `swift_deallocObject` failure → same pattern naming the symbol.
- Keep the `kind != 0` fast path returning nil.
- Keep the existing ordering that sets `kind` last — it is what makes the
  fast path correct.

### Step 2: Propagate at every caller

For each `initBinding()` call site, propagate: constructors return the error
to their caller (they already return `(*T, error)`); if `bindingContextISA`
calls it, `bindingContextISA` must refuse (return 0 plus error, or have its
caller check) rather than return a pointer to zero-kind metadata. Follow the
call chain and keep every path erroring before any value crosses into Swift.

**Verify**: `go build ./swiftui/` → exit 0; `go vet ./swiftui/` → exit 0.

### Step 3: Test the refusal

Testing a real Dlopen failure is awkward (libSystem always exists). Instead
test the guard property directly: a unit test that calls the constructor path
with the package's state manipulated so init cannot complete is fragile — so
test what is testable without faking dlopen:

- Assert `initBinding()` returns nil on this host and that after it,
  `callocFn != nil`, `freeFn != nil`, and `bindingContextMetadata.kind != 0`
  (a completeness invariant test — it pins "no half-init state is observable
  after a nil return").
- Add a mutation-style tooth if the package's existing test conventions
  support it; otherwise the invariant test above is sufficient for this plan.

**Verify**: `go test -count=1 -timeout 30m -run 'Binding' ./swiftui/` → pass.

## Test plan

- New: `TestInitBindingCompletes` invariant test as in Step 3.
- Existing: the package's Binding tests must still pass —
  `go test -count=1 -timeout 30m ./swiftui/`.

## Done criteria

- [ ] `initBinding` has signature `func initBinding() error` and contains no
      discarded errors: `grep -n ', _ :=\|, _ =' swiftui/binding_darwin_arm64.go`
      shows no dlopen/dlsym lines
- [ ] Every `initBinding()` caller checks the error (grep and eyeball)
- [ ] `go build ./swiftui/ && go vet ./swiftui/` exit 0
- [ ] `go test -count=1 -timeout 30m ./swiftui/` exits 0
- [ ] No files outside scope modified (`git status`)
- [ ] `plans/README.md` status row updated

## STOP conditions

- `bindingContextISA`'s callers cannot surface an error without changing an
  exported API signature — report the chain instead of changing public API.
- Any oracle-tagged test (`swiftuioracle`) depends on the old silent behavior
  — report which.
- The excerpts above don't match the live file (drift).

## Maintenance notes

- Reviewers: the risky edit is `bindingContextISA` — confirm no path can still
  publish `&bindingContextMetadata.kind` before `kind` is set.
- Plan 004 will add locking around this package's registries; it touches the
  same file. Land this first (smaller, independent).
