# Plan 010: Probe Q2 — Go-owned state without compiler @Observable metadata

> **Executor instructions**: This is a MEASUREMENT plan. Its deliverable is a
> probe test plus a dated record answering a roadmap open question — not
> product code. On a STOP condition, stop and report. Update
> `plans/README.md` when done.
>
> **Drift check (run first)**: `git diff --stat 70bc4df..HEAD -- swiftui/ internal/swiftuiprobe/`
> Drift does not stop the plan; note it in the record header.

## Status

- **Priority**: P2
- **Effort**: M
- **Risk**: MED (novel ABI territory; the honest outcome may be "no")
- **Depends on**: none (probes live beside t1…t36; independent of plans 001–009)
- **Category**: direction
- **Planned at**: commit `70bc4df`, 2026-08-21

## Why this matters

Cut B of the roadmap (SwiftUI application core) requires milestone S3:
Go-owned typed state and generated `Binding<Value>` closures. The roadmap's
own open-question table gates it: §10 Q2 asks whether Go-owned state can
cover the sibling library's observable-state behavior **without
compiler-emitted `@Observable` metadata**, with the stop condition "If
SwiftUI does not observe updates without compiler-generated observation
artifacts and no public `Binding`/registrar route works, stop S3 and revise
the API or the no-bridge rule"
(`docs/specs/generic-interop-roadmap-2026-08-14.md:266`). Every other
S3-relevant question has been probed; Q2 has no probe and no spec record.
Meanwhile the recent conformance-emission amendment (§9) makes more machinery
buildable — but its own text says composing Apple types "remains the
preferred route wherever it suffices," and nothing has measured whether it
suffices here. This probe is the cheapest decisive next step toward Cut B.

## Current state

- The probe corpus and conventions: `internal/swiftuiprobe/` holds numbered
  probes t1…t36 with an established style — a `_darwin_test.go` per question,
  build-time Swift oracles compiled as test fixtures (development oracles are
  allowed; they must not ship), markers, and mutation teeth. Read
  `internal/swiftuiprobe/doc.go` and one recent probe (e.g.
  `t36_static_darwin_arm64_test.go` area) before writing anything.
- The package needs `-timeout 90m`; tests there are expensive by design.
- Existing state machinery to build on:
  - The direct swiftui package already creates `Binding` values through
    SwiftUI's public `Binding.init(get:set:)` with Go trampolines:
    `swiftui/binding_darwin_arm64.go:180-186` invokes the init with
    `bindingGetTrampolineAddr/getCtx`, `bindingSetTrampolineAddr/setCtx`.
  - An earlier narrow-scope measurement exists:
    `docs/specs/swiftui-t31-observation-registrar-2026-08-09.md` (predates
    the roadmap; its SCOPE is superseded, its MEASUREMENTS are not — per
    `docs/specs/README.md:50-53`). Read it first; do not re-measure what it
    settled, extend it.
- What "cover the sibling behavior" means: M0's census
  (`docs/specs/m0-swiftui-census-2026-08-14.md`) classifies the sibling
  library's state value classes; the probe targets the minimal behaviors Q2
  names: one `Binding<String>` and one selection-bearing text editor, with
  invalidation, editing, selection, replacement, and teardown.
- Evidence/record conventions: as in plan 005 (tags, immutability, host
  header). Record name: `docs/specs/q2-observable-state-<date>.md`.

## Commands you will need

| Purpose | Command | Expected |
|---------|---------|----------|
| Run the new probe | `go test -count=1 -timeout 90m -run 'TestQ2' ./internal/swiftuiprobe/` | pass, or a measured refusal |
| Whole probe package unaffected | `go test -count=1 -timeout 90m ./internal/swiftuiprobe/` | ok |
| Oracle build sanity | (whatever the probe package's existing fixture-build helper is — reuse it) | fixture builds |

## Scope

**In scope**:
- New files in `internal/swiftuiprobe/` (probe test(s) + any Swift oracle
  fixture the package's existing conventions use), numbered per the package's
  scheme (next free t-number)
- New record `docs/specs/q2-observable-state-<date>.md`

**Out of scope**:
- `swiftui/` production code — the probe proves feasibility; S3 product work
  is a later milestone.
- The roadmap file itself — if Q2's stop condition FIRES, that is an
  owner-level scope decision; the record states it, the roadmap edit is not
  yours.
- Any `_cdecl`/generated-Swift/dylib shortcut — the four invariants hold in
  probes destined to justify product paths (development oracles excepted, as
  the probe package already practices).

## Git workflow

Current branch; stage and stop. The docs/specs commit-policy question from
plan 009 Step 1 applies here too — follow whatever answer it produced.

## Steps

### Step 1: Read, then state the experiment

Read t31's record and the sibling behaviors Q2 names. In the record-to-be,
write the experiment design FIRST (preregistration style, as
`docs/specs/b3-over-release-2026-08-19.md` and the campaign records do):
what will be measured, what outcome means YES (Go-owned state + public
Binding/registrar routes drive SwiftUI updates), what means NO (the stop
condition), and the mutation teeth planned.

### Step 2: Build the probe — Binding<String> round trip

Using the probe package's conventions: host a minimal SwiftUI tree containing
a text view bound through a `Binding<String>` whose get/set closures are Go
trampolines over Go-owned storage (mirror the mechanism at
`swiftui/binding_darwin_arm64.go:180-186`, but inside the probe package).
Measure: (a) a Go-side store followed by invalidation produces the updated
text in the rendered/accessibility-readback tree; (b) a Swift-side edit (the
setter trampoline firing) lands in Go storage exactly once.

### Step 3: Extend to the selection-bearing editor

Per Q2's text: one selection-bearing text editor (TextField/TextEditor with
selection state). Measure editing, selection change, programmatic
replacement, and teardown (post-close rejection). If the selection API's
declaration closure requires a shape the engine refuses (check with the
generator/ledger tooling), record THAT as the measured blocker — a named
refusal is a valid probe outcome.

### Step 4: Teeth

Per probe-package practice, add at least: a mutation that suppresses the
invalidation call and asserts the readback does NOT update (proving the
observation edge is real, not a repaint coincidence), and a wrong-generation/
post-teardown invocation control. Remember the repo rule: a gate accepting
either of two markers can flip between runs — sample, don't trust one green.

### Step 5: Record and verdict

`docs/specs/q2-observable-state-<date>.md`: host header, commands, ordered
measurements, tagged claims, and a single verdict against Q2's stop
condition: ANSWERED-YES (routes named), ANSWERED-NO (stop condition fired —
state exactly which artifact SwiftUI required), or PARTIAL (name the exact
boundary). If NO or PARTIAL, list the §9-amendment option (runtime-emitted
observation conformances) as the candidate next experiment WITHOUT claiming
it works.

**Verify**: probe passes (or its refusal is the recorded outcome);
`go test -count=1 -timeout 90m ./internal/swiftuiprobe/` still green overall.

## Test plan

The probe IS the test. It must be in the default (untagged) build only if it
is fast and deterministic per package conventions — follow how t33–t36 gate
themselves (check their build tags/skips) and do the same.

## Done criteria

- [ ] New tNN probe files exist and follow the package's naming/oracle
      conventions
- [ ] Mutation teeth from Step 4 exist and go red when their mutation is
      applied (demonstrate once locally; leave the teeth green)
- [ ] `docs/specs/q2-observable-state-*.md` exists with a single explicit
      verdict tied to Q2's stop-condition text
- [ ] `go test -count=1 -timeout 90m ./internal/swiftuiprobe/` exits 0
- [ ] `plans/README.md` updated with the verdict
- [ ] No `swiftui/` production files modified (`git status`)

## STOP conditions

- The Binding init mechanism cannot be reproduced in the probe package
  without importing unexported swiftui internals — report; do not export
  symbols from swiftui for a probe.
- Any measurement requires installing a process-global hook (executor,
  observation registrar) — that is a §10 Q4-class owner decision; stop and
  report before installing it.
- The probe needs >2 new Swift oracle fixtures — the experiment has grown
  beyond Q2; report the design before building more.
- You catch yourself writing product S3 API — out of scope.

## Maintenance notes

- If the verdict is YES, S3's product plan starts from this probe's named
  routes; if NO, the roadmap's stop condition text says what happens (revise
  the API or the no-bridge rule) — an owner decision either way.
- The probe joins the t-corpus and inherits its retirement question (see
  plans/README.md deferred item on probe indexing).
