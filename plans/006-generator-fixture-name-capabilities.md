# Plan 006: Select generator-emitted lifetime tests by capability, not fixture type name

> **Executor instructions**: Follow step by step; run every verification; on a
> STOP condition, stop and report. Update `plans/README.md` when done.
>
> **Drift check (run first)**: `git diff --stat 70bc4df..HEAD -- swiftgen/swiftgen.go swiftgen/swiftgen_darwin_test.go`
> Mismatch with the excerpt below = STOP.

## Status

- **Priority**: P2
- **Effort**: S
- **Risk**: LOW
- **Depends on**: plans/001-verification-baseline.md (run its strict gate to trust the result)
- **Category**: tech-debt
- **Planned at**: commit `70bc4df`, 2026-08-21

## Why this matters

The generator hardcodes the differential fixture's own type names to decide
whether to emit three lifetime test suites into generated verification
packages. Renaming those fixture types would silently delete the receiver
lifetime/setter/class-lifetime mutation teeth — coverage vanishing with zero
signal, the exact "deleted expectation" failure mode this project's rules
exist to prevent. It also contradicts the spirit of the roadmap's §5.2 "no
module exceptions" gate in the one package whose contract is name-neutrality.

## Current state

- `swiftgen/swiftgen.go:4679-4690`:

  ```go
  var hasAccS1, hasAccComputed, hasAccClass bool
  for _, receiver := range receivers {
      switch receiver.TypeName {
      case "AccS1":
          hasAccS1 = true
      case "AccComputed":
          hasAccComputed = true
      case "AccClass":
          hasAccClass = true
      }
  }
  if hasAccS1 {
      b.WriteString(`
  func TestReceiverLifetime(t *testing.T) {
  ```

  Note the emitted test body also references the concrete constructor
  (`lib.NewAccS1(7)`), so the emission is name-coupled in body as well as
  gate.

- `AccS1`, `AccComputed`, `AccClass` are declared in
  `internal/fixture/fixture.swift` (grep there to see their shapes: a
  resilient struct receiver with an owning init, a type with a settable
  computed property, and a class receiver).
- The receiver model available at that point in the code is the
  `receivers` slice; inspect its element type (likely `ReceiverBinding` or
  similar in `swiftgen/swiftgen.go` around the `propertyBinding`/binding
  structs near `:2933`) for the capability facts already recorded: is-class,
  has-init, properties with setters, methods.

## Commands you will need

| Purpose | Command | Expected |
|---------|---------|----------|
| Build | `go build ./swiftgen/` | exit 0 |
| Generator tests | `go test -count=1 -timeout 90m ./swiftgen/` | ok |
| Strict (post-001) | `go test -count=1 -timeout 90m ./swiftgen/` | ok |

## Scope

**In scope**:
- `swiftgen/swiftgen.go` (the emission gate + emitted test bodies)
- a new generator unit test file, e.g. `swiftgen/emit_lifetime_test.go`

**Out of scope**:
- `internal/fixture/fixture.swift` — do NOT rename the fixture types in this
  plan (the rename-immunity is proved by a test, not by performing a rename).
- The generated packages under `internal/` and any `testdata/`.
- Every other emission site in swiftgen.

## Git workflow

Current branch; stage and stop — no commits/pushes unless instructed.

## Steps

### Step 1: Define the capability predicates

Replace the name switch with predicates over the receiver model, e.g.:

- `hasOwnedStructReceiver`: a non-class receiver with an owning init and at
  least one scalar-returning method or property (what `TestReceiverLifetime`
  actually exercises).
- `hasSettableComputed`: any receiver with a property binding that has a
  setter plan.
- `hasClassReceiver`: any receiver with `IsClass` (or equivalent field).

Derive the exact predicate fields from what the emitted tests use — read the
three emitted test bodies below the switch first; each predicate must
guarantee the identifiers its test body references exist.

### Step 2: Make the emitted bodies name-generic

The bodies must be emitted against the FIRST receiver satisfying the
predicate, using its recorded name (e.g. `fmt.Fprintf(b, "lib.New%s(7)",
r.TypeName)`) instead of the literal `AccS1`. Where the body needs a known
argument/expected value, derive it from the binding model; if a value cannot
be derived generically, keep that sub-assertion only when the predicate can
guarantee it and note the constraint in a comment.

**Verify**: `go test -count=1 -timeout 90m ./swiftgen/` → ok, and the
generated output for the fixture is byte-identical for the three tests
(compare `git diff` on any checked-in generated files — expected: none change,
because the fixture still has these types and they are still first).

### Step 3: Pin rename-immunity with a test

Add a generator unit test that builds a declaration set identical to the
fixture's receiver shapes but with renamed types (e.g. `ZzS1`), runs the
emission function, and asserts the three lifetime tests ARE emitted (grep the
emitted source for `func TestReceiverLifetime`). Add the negative: a
declaration set lacking the capability emits none.

**Verify**: `go test -count=1 -run 'Lifetime' ./swiftgen/` → pass.

## Test plan

- Step 3's two tests (rename-immunity positive + capability-absent negative),
  table-driven, modeled on existing tests in `swiftgen/*_test.go`.
- Full: `go test -count=1 -timeout 90m ./swiftgen/`.

## Done criteria

- [ ] `grep -n '"AccS1"\|"AccComputed"\|"AccClass"' swiftgen/swiftgen.go` →
      no matches in non-test code
- [ ] `go test -count=1 -timeout 90m ./swiftgen/` exits 0
- [ ] Rename-immunity test exists and passes
- [ ] Emitted fixture output unchanged (`git status` on generated/testdata: clean)
- [ ] `plans/README.md` updated

## STOP conditions

- The receiver model lacks a field a predicate needs (e.g. no is-class flag) —
  report what is missing rather than adding model fields speculatively.
- Step 2 cannot make a body generic without weakening what it asserts —
  report which assertion, with the body excerpt; a weaker tooth needs owner
  sign-off (repo rule: a deleted expectation is a refutation).
- Generated fixture output changes byte-wise — the predicates selected a
  different receiver than before; report the diff.

## Maintenance notes

- Reviewers: verify the predicates are conjunctions of what the test bodies
  USE, not descriptions of what AccS1 IS.
- If the fixture later gains a second type satisfying a predicate, "first
  match" keeps emission deterministic — document that ordering assumption in
  the code comment.
