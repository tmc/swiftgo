# Zero-cgo plan

> **Historical plan.** Its outcome is recorded in
> [`docs/specs/zero-cgo-2026-08-11.md`](specs/zero-cgo-2026-08-11.md), which
> states this plan's status as of 2026-08-11 and cites it. Use
> [`docs/specs/generic-interop-roadmap-2026-08-14.md`](specs/generic-interop-roadmap-2026-08-14.md) for current status.

Goal: the full public `swiftui` surface (23 operations), its oracle and
mutation suites, and `example/swiftuicounter` build and pass with
`CGO_ENABLED=0`.

T37 already proved the outbound half: `runtime.asmcgocall`, reached by
`//go:linkname`, carries a C-ABI call from a cgo-free binary (its `getpid`
control agreed with Go, and the same carrier instantiated
`SwiftUI.Binding<Swift.Int>` via `swift_getGenericMetadata`). T37 also
refused the callback half as-linked: a cgo-free binary has no
`runtime.cgocallback` and no `crosscall2`/`_cgoexp` adapter. This plan is
organized around removing that refusal, not re-litigating the carrier.

purego (ebitengine/purego) is the existence proof for every phase below:
it dlopens libraries, calls foreign functions, and hands foreign code
Go callbacks, all under `CGO_ENABLED=0` on darwin/arm64. Its trick for
callbacks is `internal/fakecgo`: Go assembly that provides the `_cgo_*`
entry points and sets `runtime.iscgo`, so the real runtime links and uses
its genuine cgo machinery (`cgocallback`, `needm`/`dropm`) without any C
compiler in the build. We cannot simply adopt purego wholesale, because
`swiftcall` needs registers purego's `SyscallN` cannot set (`x20` self,
`x8` indirect result); but we can adopt its architecture.

## Phase 0 — Inventory and gate

Build everything with `CGO_ENABLED=0` and catalog every failure. Expected
categories:

1. `import "C"` blocks: swiftcall thunks, oracle helpers, the demo's
   AppKit code, Button/Toggle callback trampolines.
2. Linker-resolved symbols: every mangled Swift symbol today resolves via
   cgo `LDFLAGS`-linked frameworks. A cgo-free binary links no frameworks,
   so every symbol must instead come from runtime `dlsym`. The existing
   string constants (with their demangle comments) are already the right
   shape for this.
3. Callback entry: anything that lets Swift call Go.

Gate for the whole plan: one command,
`CGO_ENABLED=0 go test -count=1 -tags=swiftuioracle ./swiftui ./example/swiftuicounter`,
green, with the mutation suite intact.

## Phase 1 — Loader: dlopen/dlsym without cgo

Bootstrap problem: `dlsym` is itself a foreign function. Solution (purego's):
the carrier can call `dlopen`/`dlsym` in `libdyld` once their addresses are
known, and their addresses are obtainable because `libSystem` symbols can be
linked directly by Go's internal linker via assembly stubs, or resolved
through one hand-seeded lookup.

Deliverable: `internal/dyld` (name final at implementation) exposing
`Open(path)` and `Sym(handle, name)` built on the T37 carrier. Positive
control: `dlsym(getpid)` address calls back to the same pid. Then: dlopen
SwiftUICore/SwiftUI/AppKit frameworks and resolve one known mangled symbol,
comparing behavior against the linked build.

Kill criterion: if dyld refuses dlopen of system frameworks from a cgo-free
binary (it should not; purego does exactly this), stop and record.

## Phase 2 — Outbound generalization

Rebase `swiftcall.Invoke` onto the carrier: the existing naked C thunks
become Go assembly stubs invoked through `runtime.asmcgocall`, preserving
the measured conventions (`x0..x7` args, `x20` self, `x8` indirect result,
result registers back out). The frame struct grows from T37's
3-arg probe to the full swiftcall register file.

Verification is cheap and total: the entire existing oracle+mutation suite
re-run under the new carrier is the oracle. Any drift from the cgo build
is a red. Run both builds in the same CI job and diff nothing less than
full-suite pass/fail.

Kill criterion: any measured convention that cannot be expressed through
an asmcgocall-reachable stub (none known; the stub controls all registers).

## Phase 3 — Callbacks: fakecgo

The wall T37 recorded. Two candidate routes, decide by probe:

- **Route A (vendor fakecgo pattern):** minimal Go assembly providing the
  `_cgo_*` entry points (`_cgo_init`, `_cgo_thread_start`,
  `_cgo_notify_runtime_init_done`, TLS setup) plus `//go:linkname
  runtime.iscgo` set true, plus a hand-written `crosscall2`-equivalent that
  packages the foreign frame and enters `runtime.cgocallback`. This is what
  purego ships; the pattern is proven but runtime-version-coupled.
- **Route B (depend on purego):** import purego for its fakecgo side effect
  and `NewCallback`, keeping our own swiftcall registers for outbound.
  Fewer lines, but purego's callback ABI (standard args only) must be
  checked against our thunk needs — Button actions receive context in
  specific registers.

Probe order: first a positive control (foreign code calls a Go function
that increments a counter, via `qsort`-style callback), then the real
Button action path. Kill criterion for Route B: callback register
conventions it cannot express. Kill criterion for the phase: runtime
rejection of fakecgo (signal setup, needm TLS) not fixable in our stubs —
then the honest fallback is a documented hybrid: zero-cgo outbound,
one retained cgo shim solely for callback entry.

## Phase 4 — AppKit and main thread

The demo and visible-host tests use Objective-C via cgo today. Zero-cgo
replacement: `objc_msgSend` through the carrier (purego's `objc` package is
the existence proof; we need our own only if register conventions differ,
which for plain msgSend they do not).

Main-thread constraint: `[NSApplication run]` must run on thread 1. The Go
runtime starts the main goroutine on thread 1; `runtime.LockOSThread` in an
`init` of the demo (already the pattern) preserves this without cgo.

## Phase 5 — Cutover, matrix, docs

- CI/test matrix runs the full tagged suite under both `CGO_ENABLED=1` and
  `CGO_ENABLED=0` until the cgo path is deliberately retired (or kept as a
  permanent comparison oracle — cheap and valuable; recommend keeping it).
- `operations.json` gains no new entries; this changes carriers, not
  surface. The spec for this work records per-phase evidence.
- Known risks to record as they are probed, not assumed: Swift/ObjC
  exception unwinding across the boundary (already unsupported in the cgo
  build; keep the same rule), signal-handler coexistence once fakecgo
  claims cgo-ness, and Go runtime version coupling of the fakecgo stubs
  (pin and test per Go release).

## Order and independence

Phases 1 and 2 are independent of phase 3 and deliver value alone (a
zero-cgo build of everything except Button/Toggle callbacks). Phase 3 is
the only research-risk phase. Phase 4 depends on 1–2 only. Suggested
sequence: 0 → 1 → 2 → 3-probe (early, to de-risk) → 2-finish → 3 → 4 → 5.
