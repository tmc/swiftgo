# Plan 004: Synchronize swiftui's App registries and runningApp global

> **Executor instructions**: Follow this plan step by step. Run every
> verification command and confirm the expected result before moving to the
> next step. If anything in the "STOP conditions" section occurs, stop and
> report — do not improvise. When done, update the status row for this plan
> in `plans/README.md`.
>
> **Drift check (run first)**: `git diff --stat 70bc4df..HEAD -- swiftui/`
> On any change to the files excerpted below, re-compare before proceeding;
> mismatch = STOP.

## Status

- **Priority**: P1
- **Effort**: M
- **Risk**: MED
- **Depends on**: plans/003-initbinding-fail-closed.md (same file; land 003 first)
- **Category**: bug
- **Planned at**: commit `70bc4df`, 2026-08-21

## Why this matters

The swiftui `App` keeps six registries as plain Go maps, and two of them are
mutated from inside `purego.NewCallback` bodies — code the Swift runtime
invokes, on whatever thread it pleases. A Swift-side context destroy arriving
concurrently with a Go-side registration is `fatal error: concurrent map
writes`: unrecoverable, not a catchable panic, landing in a SwiftUI frame.
`runningApp` is likewise a bare global written by `Run` and read by the
callbacks, so a destroy arriving during `Run` teardown races the `defer` that
nils it. Every sibling registry in this repo is already guarded
(`swiftclosure`'s destroy hook takes `escapings.Lock()`; `swiftobjc` guards
`blocks.live`); swiftui is the lone outlier. This plan brings it up to the
same standard and adds a thread-witness tooth so the assumption "callbacks
only arrive on the main thread" is measured instead of hoped.

## Current state

- The registries, `swiftui/swiftui_darwin_arm64.go:22-27`:

  ```go
  views          map[*View]bool
  hosts          map[*Host]bool
  bindings       map[*Binding]bool
  boolBindings   map[*BoolBinding]bool
  actions        map[uintptr]func()
  actionContexts map[uintptr]bool
  ```

- The bare global, `swiftui/swiftui_darwin_arm64.go:32-34` and its
  write/clear at `:62-63`:

  ```go
  // runningApp is non-nil only while Run owns the main-thread SwiftUI runtime.
  var runningApp *App
  ...
  runningApp = a
  defer func() { runningApp = nil }()
  ```

- The unsynchronized callback reads/writes,
  `swiftui/button_export_darwin_arm64.go:14-25`:

  ```go
  if runningApp == nil {
      return
  }
  if action := runningApp.actions[context]; action != nil {
      action()
  }
  ...
  buttonContextDestroyCb = purego.NewCallback(func(context uintptr) {
      if runningApp != nil {
          delete(runningApp.actions, context)
          delete(runningApp.actionContexts, context)
      }
  ```

- Go-side writes: `swiftui/button_darwin_arm64.go:108,169`
  (`a.actions[context] = ...`), plus registrations like `a.bindings[b] = true`
  in `binding_darwin_arm64.go` (~:194) and equivalents in
  `host_darwin_arm64.go`, `swiftui_darwin_arm64.go`.
- The only mutex in the package today: `bindingMu` at
  `swiftui/binding_darwin_arm64.go:39` (guards binding *metadata init*, not
  the registries).
- The exemplar to imitate — `swiftclosure/escaping_darwin_arm64.go:77-88`:
  a package-level `var escapings struct { sync.Mutex; ... }` whose destroy
  hook takes the lock, plus a thread witness in `swiftobjc/block_darwin.go`
  (`lastDisposeThread`) that records which thread a Swift-invoked hook ran on.
- Deadlock rule the exemplar follows: never hold the lock while calling into
  Swift. Look up under the lock, copy what you need, unlock, then call.

## Commands you will need

| Purpose | Command | Expected on success |
|---------|---------|---------------------|
| Build | `go build ./swiftui/` | exit 0 |
| Race-enabled tests | `go test -count=1 -race -timeout 30m ./swiftui/` | ok |
| Oracle suite | `go test -count=1 -tags swiftuioracle -timeout 60m ./swiftui/` | ok |
| Vet (recorded gate) | `go vet ./swiftui/` | exit 0 |

## Scope

**In scope**:
- `swiftui/swiftui_darwin_arm64.go`
- `swiftui/button_darwin_arm64.go`
- `swiftui/button_export_darwin_arm64.go`
- `swiftui/binding_darwin_arm64.go` (registry writes only)
- `swiftui/host_darwin_arm64.go` (registry writes only)
- `swiftui/foreach_darwin_arm64.go` (registry writes only, if any)
- a new test file, e.g. `swiftui/registry_lock_darwin_arm64_test.go`

**Out of scope**:
- `initBinding` error handling — that is plan 003.
- The raw `swiftcall.Invoke` → call-plan migration — that is plan 012.
- `swiftclosure/`, `swiftobjc/` — the exemplars; read, don't touch.
- Public API signatures — no exported function changes shape.

## Git workflow

- Current branch; stage and stop — no commits or pushes unless instructed.

## Steps

### Step 1: Add the mutex and convert runningApp to atomic.Pointer

- Add `mu sync.Mutex` to `App` (document: "mu guards the six registry maps;
  never held across a call into Swift").
- Replace `var runningApp *App` with `var runningApp atomic.Pointer[App]`;
  `Run` does `runningApp.Store(a)` / `defer runningApp.Store(nil)`; callbacks
  do `a := runningApp.Load(); if a == nil { return }`.

**Verify**: `go build ./swiftui/` → exit 0.

### Step 2: Guard every registry access

For each of the six maps, wrap reads/writes in `a.mu.Lock()/Unlock()`. In the
two callback bodies (`button_export_darwin_arm64.go`), follow the exemplar's
ordering: under the lock, fetch `action := a.actions[context]` (or perform the
deletes), unlock, THEN invoke `action()` — the user's action func may call
back into `App` methods that take the lock, so invoking it under the lock is
a self-deadlock.

Find all access sites:
`grep -n 'delete(' swiftui/*.go` together with
`grep -n '\.\(views\|hosts\|bindings\|boolBindings\|actions\|actionContexts\)\[' swiftui/*.go`
and the `runningApp` sites:
`grep -n 'runningApp' swiftui/*.go`

Do NOT use a receiver-qualified pattern such as
`grep -n 'a\.\(views\|hosts\|...\)\['`. It misses five real sites, because the
Close paths reach the map through a different receiver: `b.app.bindings`,
`b.app.boolBindings`, `h.app.hosts`, `v.app.views`, and `a.consume`'s
`delete(a.views, v)`. Those are precisely the paths that race the destroy
callback, so trusting that pattern leaves the bug in place while the grep
reports a clean sweep.

**Verify**: `go build ./swiftui/ && go vet ./swiftui/` → exit 0;
`go test -count=1 -race -timeout 30m ./swiftui/` → ok.

### Step 3: Add the thread-witness tooth

Model on `swiftobjc/block_darwin.go`'s `lastDisposeThread`: add
`var lastActionThread atomic.Uint64` (or store `pthread_self`-equivalent via
`runtime` — match whatever swiftobjc records) updated at the top of the action
and destroy callbacks. Add a test that, after driving a button action through
the package's existing test harness, reads the witness and asserts it is
nonzero. The witness's value is evidence, not an assertion of main-thread-ness
— its job is to make "which thread do these arrive on" measurable, per the
repo's rule that a claim needs a witness.

**Verify**: `go test -count=1 -race -timeout 30m -run 'Action|Button|Registry' ./swiftui/` → pass.

### Step 4: Race test

Add a test that hammers the seam this plan fixes without Swift: register and
unregister actions from one goroutine while a second goroutine calls the
destroy-callback *body's logic* (extract the body into a named function so the
test can call it directly — `purego.NewCallback` wraps the same func). Run
both for ~10k iterations under `-race`.

**Verify**: `go test -count=1 -race -run 'TestRegistryConcurrentDestroy' ./swiftui/` → pass
(and fails with a race report if you temporarily remove one lock — try it
once, then restore; do not commit the mutation).

## Test plan

- `TestRegistryConcurrentDestroy` (Step 4) — the regression test for the
  concurrent map write.
- Thread-witness test (Step 3).
- Existing suites: default + `-race` + `swiftuioracle` tag must stay green.

## Done criteria

- [ ] `grep -c 'mu \+sync.Mutex' swiftui/swiftui_darwin_arm64.go` ≥ 1 and
      `grep -n 'atomic.Pointer\[App\]' swiftui/swiftui_darwin_arm64.go` → 1
      (the single-space pattern `'mu sync.Mutex'` can NEVER match: gofmt aligns
      the struct field as `mu             sync.Mutex`. Match runs of spaces.)
- [ ] No unguarded access: every site from the Step 2 grep is inside a
      Lock/Unlock or documented as construction-time (before the App is shared)
- [ ] `go test -count=1 -race -timeout 30m ./swiftui/` exits 0
- [ ] `go test -count=1 -tags swiftuioracle -timeout 60m ./swiftui/` exits 0
- [ ] `go vet ./swiftui/` exits 0
- [ ] No files outside scope modified; `plans/README.md` updated

## STOP conditions

- Any oracle test deadlocks after Step 2 — you have a lock-ordering problem
  with a callback that reenters; report the goroutine dump, do not add a
  second mutex to escape it.
- The destroy callback body cannot be extracted without changing how
  `purego.NewCallback` captures it — report before restructuring.
- You find a seventh registry or a map shared between App instances — the
  inventory above is wrong; report the delta first.
- `-race` reports a race OUTSIDE swiftui (e.g. in swiftcall) — pre-existing;
  record it in your report, do not chase it here.

## Maintenance notes

- Future callback kinds (toggle, textfield — S3 milestone) must use the same
  lock + witness pattern; reviewers should reject a new bare map on `App`.
- The lock must never be held across `swiftcall.Invoke`/`executeS1` — that is
  the invariant a reviewer should check hardest.
- Deferred deliberately: enforcing a main-thread contract on public methods
  (the package documents main-thread use but doesn't enforce it). The witness
  from Step 3 provides the data to decide that later.
