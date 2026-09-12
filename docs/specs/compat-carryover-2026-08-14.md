# C5-C6-Q1 compat carryover — 2026-08-14

Status: complete. This document records the three carryover slices from the
superseded `completion-2026-08-14.md` contract that roadmap G2 and R1 still
depend on: named platform refusal, compatibility replay, and repository vet.
It supersedes nothing in the living roadmap; the milestone IDs here are the
superseded contract's, so they are written as "completion C5", "completion
C6", and "completion Q1" to avoid colliding with the roadmap's own C1/C2.
[INFERRED: ID disambiguation rule]

Evidence tags are **[PROVED]**, **[READ]**, and **[INFERRED]**. A technical
claim without one of those tags is unsupported.

## 1. completion C5 — named platform refusal

### Gate

The carrier must refuse every target except darwin/arm64 at build time with a
message naming the required platform, instead of surfacing undefined carrier
symbols. Native darwin/arm64 builds stay green. [READ:
`docs/specs/completion-2026-08-14.md:97-102`]

### Implementation

The precedent is `swiftstring/stdlib_unsupported.go`, a `//go:build
!(darwin && arm64)` file that names the platform it refuses. [READ:
`swiftstring/stdlib_unsupported.go:1-16`] The carrier `swiftcall` gets the
same shape in `swiftcall/swiftcall_unsupported.go`: a deliberate compile-time
conversion error whose message names the required platform. Every consumer of
the carrier (swiftruntime, swiftgen, cmd/swiftgo, generated packages) reports
that same error when cross-built, because the refusal happens in the package
they import. [READ: `swiftcall/swiftcall_unsupported.go@90055526c37c:1-11`]

Before this slice, cross-building a consumer failed obscurely:

```
# github.com/tmc/swiftgo/swiftruntime
swiftruntime/demangle.go:86:31: undefined: swiftcall.Call
swiftruntime/demangle.go:114:31: undefined: swiftcall.Call
swiftruntime/managed.go:173:12: undefined: swiftcall.Call
```
[PROVED: `GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build ./swiftruntime`]

After, the same build fails with the named refusal:

```
# github.com/tmc/swiftgo/swiftcall
swiftcall/swiftcall_unsupported.go:11:13: cannot convert "swiftcall requires
darwin/arm64" (untyped string constant) to type int
```
[PROVED: same command, and `GOOS=darwin GOARCH=amd64 CGO_ENABLED=0 go build
./swiftruntime`]

### Mutation tooth

`TestNamedPlatformRefusal` in `swiftcall/platform_refusal_darwin_arm64_test.go`
cross-builds a consumer for darwin/amd64 and linux/arm64 and requires both to
fail with output containing `requires darwin/arm64`; it then builds the same
consumer natively and requires the refusal text to be absent from both the
build and the linked binary. [READ: `swiftcall/platform_refusal_darwin_arm64_test.go`]

Observed output:

```
=== RUN   TestNamedPlatformRefusal
=== RUN   TestNamedPlatformRefusal/darwin/amd64
=== RUN   TestNamedPlatformRefusal/linux/arm64
--- PASS: TestNamedPlatformRefusal (0.18s)
    --- PASS: TestNamedPlatformRefusal/darwin/amd64 (0.06s)
    --- PASS: TestNamedPlatformRefusal/linux/arm64 (0.05s)
PASS
ok  	github.com/tmc/swiftgo/swiftcall	0.925s
```
[PROVED: `go test -count=1 ./swiftcall/ -run '^TestNamedPlatformRefusal$' -v`]

Each subtest asserting the refusal text made its cross-build RED by assertion:
the test fails if the cross-build succeeds or if the message is absent.
[INFERRED: the test's assertions are the teeth]

## 2. completion C6 — compatibility replay

### Gate

The complete generation matrix must be reproducible from recorded inputs, and
a denominator change must require a reviewed parser or input change rather
than an adjusted expected number. [READ:
`docs/specs/completion-2026-08-14.md:103-106`]

### Frozen matrix

The fixture generation matrix is frozen by the B0 ledger at
`swiftgen/testdata/swiftfixture.ledger.json`, read back from disk: [PROVED:
`swiftgen/testdata/swiftfixture.ledger.json`]

| denominator | value |
| --- | --- |
| total | 246 |
| accepted | 58 |
| refused | 188 |
| refusal-reason buckets | 54 |

`go build ./...` and `go vet -unsafeptr=false ./...` are green against that
matrix. [PROVED: gate run]

### Implementation

`TestC6ReplayFromRecordedInputs` regenerates the fixture matrix twice and
requires the two `conformance.json` files to be byte-identical, then checks
the fresh conformance against the frozen ledger read back from disk. [READ:
`swiftgen/replay_darwin_test.go:46-76`]

Observed output:

```
=== RUN   TestC6ReplayFromRecordedInputs
--- PASS: TestC6ReplayFromRecordedInputs (0.01s)
```
[PROVED: `go test -count=1 ./swiftgen/ -run '^TestC6ReplayFromRecordedInputs$' -v`]

### Mutation teeth

`TestC6ReplayMutationTeeth` alters a recorded input and a recorded expectation
in separate mutations; replay must fail on both. [READ:
`swiftgen/replay_darwin_test.go:78-162`]

1. **altered recorded input** — one `func add` declaration is removed from a
   scratch copy of the fixture interface on disk, the mutated interface is
   read back, regenerated, and the ledger check must fail. The mutation
   target must be present for the tooth to have applied.
2. **altered recorded expectation** — the ledger's `total` field is
   incremented on a scratch copy, read back, and the check of the untouched
   fresh conformance against the mutated ledger must fail.

Observed output:

```
=== RUN   TestC6ReplayMutationTeeth
=== RUN   TestC6ReplayMutationTeeth/altered_recorded_input
=== RUN   TestC6ReplayMutationTeeth/altered_recorded_expectation
--- PASS: TestC6ReplayMutationTeeth (0.02s)
    --- PASS: TestC6ReplayMutationTeeth/altered_recorded_input (0.01s)
    --- PASS: TestC6ReplayMutationTeeth/altered_recorded_expectation (0.00s)
```
[PROVED: `go test -count=1 ./swiftgen/ -run '^TestC6ReplayMutationTeeth$' -v`]

Each tooth made its check RED: the altered input produced a conformance the
frozen ledger rejected, and the adjusted expectation rejected the true
conformance. A denominator change therefore cannot hide behind an edited
expected number. [INFERRED: the test's failure assertions are the teeth]

## 3. completion Q1 — repository vet

### Gates

`go vet -unsafeptr=false ./...` clean, `gofmt` clean across every package,
no dead exported API, no stray binary tracked. [READ:
`docs/specs/completion-2026-08-14.md:107-110`]

### Observed results

| gate | result |
| --- | --- |
| `go build ./...` | exit 0. [PROVED] |
| `go vet -unsafeptr=false ./...` | exit 0. [PROVED] |
| `gofmt -l cmd swiftgen swiftinterface swiftcall swiftruntime swiftmangle swiftarray swiftstring swiftui internal` | empty output. [PROVED] |
| tracked binaries | none: every tracked file is text (`file` classified no Mach-O, ELF, or other binary). [PROVED] |
| dead exported API | two exports removed (below). [PROVED: `git diff`] |

### What had to be fixed

Five pre-existing formatting findings, all whitespace-only, were corrected
with `gofmt -w`: `internal/objcblock/synth_darwin.go@379bdf074e5b`,
`internal/swiftuiprobe/callback_darwin.go`,
`internal/swiftuiprobe/binding_trampoline_darwin.go`,
`internal/swiftuiprobe/binding_darwin_test.go`, and
`internal/swiftuiprobe/foreach_keyed_trampoline_darwin.go`. [PROVED: `git diff --stat` shows
only alignment changes]

Two dead exported API symbols were removed:

- `swiftcall.SwiftSelf`, a `uintptr` alias for the x20 value, was declared in
  `swiftcall/call.go` and referenced nowhere, not even in tests or docs.
  [PROVED: `rg -n 'SwiftSelf'` before removal returned only the declaration]
- `swiftstring.ValidateUTF8`, a one-line `utf8.Valid` wrapper, was declared in
  `swiftstring/swiftstring.go` and called nowhere. [PROVED: `rg -n
  'ValidateUTF8'` before removal returned only the declaration]

All other exported symbols flagged by an automated scan were verified as used
in-package or by generated code: `swiftcall.SelfKind` is a field type of the
exported `Shape`; `swiftruntime.Demangler` is the return type of
`OpenDemangler`; `swiftmangle.EncodeType` is called by `function.go` and
`accessor.go`; `swiftinterface.ResolveExtensionProvenance` is called by
`swiftinterface.go`; `swiftgen.Case`, `swiftgen.Config`, and
`swiftgen.Reporter` are emitted by `emitVerify` into generated differential
tests. [PROVED: `rg` per symbol]

### Full gates after the slice

```
go build ./...            exit 0
go vet -unsafeptr=false ./...  exit 0
gofmt -l cmd swiftgen swiftinterface swiftcall swiftruntime swiftmangle swiftarray swiftstring swiftui internal  (empty)
go test -count=1 ./...    exit 0, every package ok
```
[PROVED: gate run on 2026-08-14]

## 4. Notes and handoff facts

- The untracked F0 session files (`cmd/swiftcensus/`, `internal/census/`,
  `internal/fixture/f0_*`, `swiftgen/selection_gate_test.go`,
  `swiftgen/testdata/f0/`) were left untouched; they are not part of this
  slice. [PROVED: `git status --short`]
- A stray untracked `swiftcensus` ELF binary exists at the repo root, created
  by that session's cross-build; it is not tracked and not staged. [PROVED:
  `file swiftcensus`; `git status --short`]
- The refusal text `requires darwin/arm64` is the stable string the C5 gate
  and tooth assert; the full message is `swiftcall requires darwin/arm64`.
  [PROVED: `swiftcall/swiftcall_unsupported.go:11`]
- The frozen fixture matrix is 246 total / 58 accepted / 188 refused, read
  from `swiftgen/testdata/swiftfixture.ledger.json`. [PROVED: ledger readback]
- Next slices (roadmap G2, R1) should assert the refusal on generated
  packages by importing `swiftcall` (the refusal propagates through the
  import), and should treat `swiftgen/replay_darwin_test.go` as the replay
  gate for any future parser or input change that moves a denominator.
  [INFERRED: handoff]
