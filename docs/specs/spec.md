# swiftgo: Direct Go Bindings for Swift Frameworks

Status: Draft.
Target: macOS arm64 (primary), amd64 (secondary, unmeasured).

---

## 1. Goal

Generate idiomatic, high-performance Go bindings that call Swift framework symbols directly from Go without requiring:

- Swift source compilation at user build time (`@_cdecl`, C wrappers, or bridge dylibs)
- `cgo` overhead or C toolchain dependencies
- Swift compiler or toolchain dependencies at run time

Users write pure Go, run standard `go build`, and link directly against system dynamic libraries mapped in the macOS shared cache.

### Non-Goals

- **Swift Source Compilation**: Compiling custom Swift code into user builds. If a symbol requires a Swift compiler shim, it is out of scope by construction, not by omission.
- **SwiftUI & Result Builders**: Declarative view trees and generic builder patterns (§12).
- **Swift Concurrency**: `async`/`await`, actor isolation, and `@MainActor` dispatch in v1 (§12).
- **Linux Swift**: The design supports ELF targets in principle, but initial focus is the macOS Darwin ABI.

---

## 1.1 Companion Documents

This document is the trunk. Each companion owns one subsystem, carries its own gates, and records its own open questions.

| Document | Owns |
|---|---|
| [`reachability.md`](reachability.md) | Which patterns are reachable without compiling Swift — the honest ceiling on coverage |
| [`abi-shapes.md`](abi-shapes.md) | Declaration shapes: tuples, `inout`, enums, `Optional`, existentials, `x8` indirect results, stack args |
| [`generics.md`](generics.md) | Exported specializations versus runtime metadata and witness tables |
| [`ownership.md`](ownership.md) | Class ARC, non-trivial value lifecycle, thrown-error ownership |
| [`stdlib-types.md`](stdlib-types.md) | `String`, `Array`, variadics |
| [`callbacks.md`](callbacks.md) | Inbound closures and outbound Go functions |
| [`concurrency.md`](concurrency.md) | `async` and actors; the `x22` task-context register |

Where a companion and this document disagree, the companion wins — it is closer to the measurements.

---

## 2. Theoretical Foundation

Swift's calling convention on arm64 is the AAPCS64 C convention plus dedicated register assignments and an ownership protocol. All of it is observable at run time.

| Register | Swift ABI Role | Plain `purego` Behavior | Required Bridge Action |
|---|---|---|---|
| `x20` | `swiftself` (instance pointer or type metadata) | Unset / clobbered | Move self/metatype into `x20` |
| `x21` | `swifterror` (error register for `throws`) | Unset / ignored | Zero `x21` before call; capture `x21` after |
| `x8` | Indirect return buffer pointer | Passed as a standard argument | Position buffer address in `x8` |

### 2.1 Empirical Verification Matrix (Darwin arm64)

Measured against both a fixture dylib and the system CryptoKit framework.

| Declaration Shape | Direct `purego` | Assembly Trampoline | Empirical Result |
|---|---|---|---|
| Top-level `func` (trivial args) | ✅ Pass | ✅ Pass | `addTop(3,4) == 7` |
| Small loadable `struct` return | ✅ Pass | ✅ Pass | `mkPoint(1,2) == {1,2}` |
| Method on loadable `struct` | ✅ Pass | ✅ Pass | `Point(3,4).sum() == 7` |
| Method on class | ❌ SIGSEGV | ✅ Pass | Class `self` must be in `x20` |
| Static method / metadata getter | ❌ Fault at `0x0` | ✅ Pass | Metatype in `x20`, result via `x8` |
| Resilient `struct` method | ❌ **Silent garbage** | ✅ Pass | Self passed indirectly via `x20` |
| Throwing function (`throws`) | ⚠️ Partial | ✅ Pass | Value correct; `x21` lost without capture |

Measured through the trampoline against real CryptoKit:

```
bits256 raw bytes         = [0 1 0 0 0 0 0 0]   (= 0x100, metatype in x20 + buffer in x8)
bitCount(self by pointer) = 256                 (correct)
bitCount(self in x0)      = 4377042492          (stock purego: wrong, and it does not crash)
```

### 2.2 The Differential Hazard

> [!CAUTION]
> **A wrong ABI decision does not reliably fault.** It returns a plausible integer. `bitCount(self in x0) = 4377042492` neither crashed nor warned.
>
> Any process that treats "the symbol resolved and the call returned" as evidence of correctness will emit bindings that are silently wrong.
>
> **`dlsym` resolution plus a non-crashing call is not a bridgeability gate. ABI shape is.**

This single fact shapes the whole design. Every correctness gate in this spec is therefore *differential* (§10): a generated binding is believed only when its result matches the same call made from real Swift.

---

## 3. Architecture & Package Topology

Six packages, each with one concern. Lower layers never import higher ones.

```mermaid
graph TD
    CLI[cmd/swiftgo] --> GEN[swiftgen]
    GEN --> IFACE[swiftinterface]
    GEN --> MANGLE[swiftmangle]
    GEN --> CALL[swiftcall]
    CALL --> RT[swiftruntime]

    style CALL fill:#1e4620,color:#fff
    style RT fill:#1e3a5f,color:#fff
```

### 3.1 `swiftruntime`

Binds `libswiftCore.dylib` through `purego` and exposes the Swift runtime's own introspection. A reference implementation exists at `tmc/appledocs/internal/swiftruntime` (commit `81ae0090dd`) and should be moved here and extended.

#### Core Responsibilities

- **Mirror layer isolation**: keep raw symbol bindings in `libswift.hand.go` (or generated `libswift.gen.go`), separate from the high-level Go API in `swiftruntime.go`.
- **Metadata inspection**: `TypeByMangledName`, `TypeBySymbol`, `TypeForObjCClass`.
- **Value witness table (VWT)**: size, stride, alignment, flags, and the copy/destroy/take operations.

Existing surface:

```go
rt, err := swiftruntime.Open()                    // libswiftCore from the shared cache
t,  err := rt.TypeByMangledName("SaySSG")         // metadata, no image required
p,  err := rt.ProtocolBySymbol("$sSHMp")          // protocol descriptor
witness, ok := t.Conformance(p)                   // swift_conformsToProtocol
name, err := rt.Demangle("$sSS5countSivg")        // no toolchain needed
rt.Load("/System/Library/Frameworks/X.framework/X")
```

Surface to add, in priority order:

```go
type Layout struct {
    Size, Stride, Alignment uintptr
    Trivial                 bool  // bitwise-copyable, no destroy needed
    BitwiseTakable          bool
    ExtraInhabitants        uint32
}

func (t Type) Layout() Layout
func (t Type) Copy(dst, src unsafe.Pointer)     // initializeWithCopy
func (t Type) Destroy(p unsafe.Pointer)         // destroy
func (t Type) Take(dst, src unsafe.Pointer)     // initializeWithTake
```

#### Value Witness Table Layout

The VWT pointer sits one 64-bit word **before** the metadata pointer, at `metadata[-1]`. All offsets below are from the VWT base: eight function pointers, then the layout numbers.

| Offset | Field |
|---|---|
| `0` | `initializeBufferWithCopyOfBuffer` |
| `8` | `destroy` |
| `16` | `initializeWithCopy` |
| `24` | `assignWithCopy` |
| `32` | `initializeWithTake` |
| `40` | `assignWithTake` |
| `48` | `getEnumTagSinglePayload` |
| `56` | `storeEnumTagSinglePayload` |
| `64` | `size` (uintptr) |
| `72` | `stride` (uintptr) |
| `80` | `flags` (uint32; bit `0x800000` = non-POD, i.e. not trivial) |
| `84` | `extraInhabitantCount` (uint32) |

> [!WARNING]
> A prior revision of this document listed these offsets shifted one word earlier, placing `size` at `56`. The table above matches the layout verified against `SymmetricKeySize`. Reading `size` eight bytes early returns a plausible number rather than faulting — the §2.2 hazard exactly. **P1's gate must re-confirm these offsets by measurement**, not by trusting either table.

> [!IMPORTANT]
> **The flags word is the authority on triviality. Never infer it from size.** `SymmetricKeySize` reports `size=8 stride=8` and is *still* passed indirectly, because CryptoKit is a resilient library. Small and scalar does not imply direct passing; the resilient ABI decides.

### 3.2 `swiftcall`

Owns the calling convention. Two responsibilities.

#### Classify

Given a declaration, decide its call shape:

```go
type Shape struct {
    Self        SelfKind // none, instance value, instance pointer, metatype
    IndirectIn  []int    // parameter indices passed by address
    IndirectRet bool     // result returned through the x8 buffer
    Throws      bool
    Context     bool     // closure context in x20 (out of scope for v1)
    StackArgs   bool     // more ordinary integer arguments than registers allow
}
```

#### Build

The shape set is small and closed, so stubs are written **once, by hand, in a `.s` file** assembled into `.text` at build time. There is no stub builder and nothing is emitted at run time.

Calls run through a Go assembly trampoline (`swiftcall_darwin_arm64.s`) executed on `g0` via `runtime.cgocall`:

```go
type callArgs struct {
    fn   uintptr
    self uintptr
    a    [7]uintptr
    r1   uintptr
    r2   uintptr
    r3   uintptr
    err  uintptr
}
```

1. **Argument pinning**: arguments and the control block are pinned with `runtime.Pinner` for the duration of the call. Never `runtime.KeepAlive` — it is unsound for this pattern.
2. **Register setup**: load `a[0..6]` into `x0..x6`, move `self` into `x20`, zero `x21` (`MOVD ZR, R21`) immediately before the branch, then call `fn`.
3. **Return and error capture**: record `x0..x2` and `x21` back into `callArgs`.
4. **Assembly offsets**: derived from `#include "go_asm.h"`, never hardcoded, so adding or reordering a field cannot silently corrupt a call.
5. **Callee-saved registers**: every one the stub touches must be saved and restored, **including the link register** — `BL` clobbers it, and losing it corrupts the return path in a way that presents far from the cause.
6. **Symbol naming**: every global assembly symbol must carry a unique prefix. Colliding with purego's own globals is a link-time failure that reads as nonsense.

`runtime.cgocall` supplies the stack switch that calling an arbitrary C function pointer from Go assembly requires. This is the piece that makes a bare `.s` file insufficient on its own.

A reference implementation of exactly this shape exists and is verified: `tmc/apple`, `internal/swiftcall/swiftcall_darwin_arm64.s`.

#### Why not build stubs at run time

The first working version generated stubs as data — `mmap` RW, write instructions, `mprotect` to RX, `sys_icache_invalidate`, hand the page to purego as a C function pointer. It proved the register contract, and then it was replaced. Three reasons, in order:

1. **It does not survive codesigning.** A page mapped `MAP_PRIVATE|MAP_ANON` cannot legitimately transition W→X under the hardened runtime; that needs `MAP_JIT`, `pthread_jit_write_protect_np`, and the `com.apple.security.cs.allow-jit` entitlement, which App Store distribution will not grant for this. Unsigned probes pass, which is precisely the environment that hides the problem.
2. **Hand-emitted encodings are unreviewable.** The literal offset in `ldr x16, #imm` is measured in words from the `ldr` itself — not bytes, and not from the start of the stub. Encoding it against the wrong base produces a jump to a shifted address that faults far from the mistake. That bug was made once during the probes. The assembler computes these offsets and cannot get them wrong; `go tool objdump` then shows a reviewer the exact sequence.
3. **Two implementations drift.** Do not keep the runtime builder as an alternative path.

#### Measured boundaries

- **More than seven ordinary integer arguments is refused.** Stack-argument shifting was attempted and did not reproduce the Swift ABI: the ninth argument was lost. Until this is measured correctly, `StackArgs` shapes get the `unsupported-shape` verdict (§4) rather than a stub.
- **amd64 assignments — `r13` for self, `r12` for error, `rdi` for the indirect return — are not yet measured.** They must be verified against a fixture before any amd64 binding is generated, not assumed from the arm64 result. Refuse to emit until then.

#### Alternative: patching purego

A sibling project (`tmc/ffi`) reaches the same registers by patching purego's vendored assembly during an "eject" step, rather than owning a trampoline. That approach and this one were developed independently and agree on the register contract — self in `x20`, `x21` zeroed on entry and captured after, error object neither interpreted nor released. Independent agreement on the part most likely to be silently wrong is the strongest evidence available here. swiftgo prefers the owned trampoline: no fork, no patch, no dependency on a specific purego revision.

### 3.3 `swiftinterface`

Parses the textual `.swiftinterface` files the SDK ships — 456 of them in the measured macOS SDK, including SwiftUI. This is the declaration source; do not scrape documentation JSON for it.

The files are Swift source with bodies elided, so the parser needs declaration syntax only: `public struct`, `public class`, `public func`, availability, attributes, generic clauses, and conformance lists. It does not need statements or expressions.

Emit a neutral declaration IR recording, per declaration: module, parent type, name, argument labels, parameter and result types, `static`, `throws`, `mutating`, availability, and **every attribute verbatim**. Attributes are load-bearing: `@inlinable` and `@_alwaysEmitIntoClient` decide bridgeability (§4).

### 3.4 `swiftmangle`

Turns a declaration into the mangled symbol to `dlsym`, and back.

The reverse direction is available for free from `swiftruntime.Demangle`, which gives a cheap and strong self-check: **mangle, demangle the result, compare against the declaration.** A mismatch is a mangler bug, caught without running anything.

Mangling is the highest-risk mechanical component. Build it against a corpus: compile probe Swift files that reference declarations, run `nm -u` to collect the true symbols, and use those as golden tests. This is how the CryptoKit symbols were obtained, and it generalizes — it also sidesteps the shared cache entirely, since the *caller* is a local file even when the framework has no file on disk.

### 3.5 `swiftgen` & `cmd/swiftgo`

Generation is the last thing to build, not the first. It consumes the declaration IR plus a per-declaration verdict from §4 and emits Go.

```bash
swiftgo inspect CryptoKit       # declarations and their verdicts
swiftgo gen CryptoKit -o ./ck   # generate the Go binding package
swiftgo verify ./ck             # differential run against Swift (§10)
```

---

## 4. Bridgeability Gate

Every declaration gets exactly one verdict, and the reason is recorded in the generated source so a reader can see why something is missing.

| Verdict | Condition | Action |
|---|---|---|
| `direct` | Shape needs no stub | Bind through purego directly |
| `stub` | Needs `x20` / `x8` / `x21` | Bind through the shape's trampoline |
| `no-symbol` | `dlsym` fails | Skip; there is nothing to call |
| `inlinable` | `@inlinable` / `@_alwaysEmitIntoClient` | Skip; the body lives in the client, no symbol exists, ever |
| `generic` | Unsatisfied generic parameters | Skip in v1 (§12) |
| `async` | `async` or actor-isolated | Skip in v1 (§12) |
| `unsupported-type` | A parameter or result we cannot represent | Skip, naming the type |
| `unsupported-shape` | Stack arguments, or another unmeasured shape | Skip, naming the shape |

The `dlsym` probe is the gate of record. A declaration that parses, mangles, and looks reasonable but does not resolve is not bindable, and no amount of type mapping changes that. Run the probe at generation time and record the result; do not defer it to the user's run time.

Note the asymmetry with §2.2: `dlsym` failure is *conclusive* evidence a declaration is unbindable, while `dlsym` success is *not* evidence it is bindable.

---

## 5. Value Representation in Go

Two tiers, decided by the VWT flags word.

**Trivial types (POD)** — integers, floats, C-like structs — are copied bitwise and map to plain Go types. No runtime involvement. This should cover the large majority of calls and must not pay for the machinery the other tier needs.

**Non-trivial types** own a buffer sized by `stride` and are handled through the witness functions:

```go
type ManagedValue struct {
    typ swiftruntime.Type
    buf []byte      // stride bytes, kept alive by the value
}
```

- Construct by passing `&buf[0]` as the indirect return slot.
- Copy with `initializeWithCopy`, never with Go assignment.
- Release with `destroy`, wired to a `runtime.AddCleanup`.
- Never let a Go copy of the struct escape with the same buffer; the Go type must be a pointer type or contain a non-copyable marker.

> [!WARNING]
> `runtime.AddCleanup` and in-flight calls interact badly. A cleanup that runs `destroy` while a Swift callee still holds the buffer is a use-after-free. The buffer must be pinned with `runtime.Pinner` for the duration of any call it participates in — pinning, not `runtime.KeepAlive`.

`String` and `Array` are the two that matter most in practice and should be special-cased with explicit conversions rather than exposed as opaque values.

---

## 6. Errors

A throwing function needs `x21` cleared before the call and read after it. The trampoline stores the register into a caller-supplied slot. A non-zero slot means the error object is live and **owned by the caller**.

Map it to Go's `error` by extracting the message through the runtime, then releasing it with `swift_errorRelease`. The generated signature is the ordinary Go one:

```go
func (d Digest) Verify(sig []byte) (bool, error)
```

Until the ownership contract is proven by measurement, a lower layer may return the raw pointer without interpreting or releasing it, and say so. A wrong release is a use-after-free; leaking is the safer error, and it must be stated rather than silent.

The zero-on-entry requirement is not optional. Without it, a stale value from a previous call is indistinguishable from a fresh throw. The test for this must include a **non-throwing call after a throwing one**, asserting the slot returns to zero.

---

## 7. Callbacks and Closures

A binding generator that cannot pass a Go function to Swift cannot reach completion handlers, closure-shaped delegates, enumeration callbacks, or notification sinks. That is a large fraction of Apple's surface.

Full treatment: **[`callbacks.md`](callbacks.md)**. Summary of what it commits to:

| Direction / convention | Representation | Tier |
|---|---|---|
| Inbound (call a Swift closure) | Thick `(fn, context)`; context arrives in `x20` | v1, call-scoped only |
| Outbound `@convention(c)` | Bare C function pointer | v1 |
| Outbound `@convention(block)` | Objective-C block object | v1 or v2 |
| Outbound native Swift closure | Requires a **reverse** trampoline | v2 |
| `async` completion handlers | Task context and executor | Out of scope (§12) |

Three constraints that reach back into this document:

1. **The reverse trampoline is a separate artifact from §3.2's.** §3.2 *writes* `x20` before branching out; an inbound callback must *read* `x20` on entry. Different `.s` file, different tests.
2. **`@escaping` is load-bearing** and must be recorded by the `.swiftinterface` parser (§3.3). `purego.NewCallback` allocates from a fixed, non-reclaimable pool, so generated code registers once and reuses, or gets `unsupported-shape` (§4).
3. **Generated callback bodies must recover.** A Go panic unwinding into Swift frames is undefined behavior.

## 8. Repository Layout

```
swiftgo/
├── cmd/
│   └── swiftgo/             # CLI driver
├── swiftruntime/            # libswiftCore introspection & VWT
├── swiftcall/               # ABI shapes; hand-written .s trampolines per GOOS/GOARCH
├── swiftinterface/          # .swiftinterface parser
├── swiftmangle/             # symbol mangling & demangling
├── swiftgen/                # Go code generator
├── internal/fixture/        # Swift sources built into test dylibs
├── docs/
│   └── specs/
│       └── spec.md          # this document
└── go.mod
```

Package names follow the repo convention: explicit, lowercase, no abbreviations, scalable to siblings.

---

## 9. Build Order & Gates

Each phase has an exit gate that must pass before the next begins. **The gates are what make the phases meaningful; do not carry a failing one forward.**

**P1 — `swiftruntime` with VWT.**
Gate: for ten stdlib and framework types, report size/stride/trivial matching `MemoryLayout<T>` observed from a Swift program. This gate also re-confirms the §3.1 offset table by measurement.

**P2 — `swiftcall` on a fixture.**
Gate: class methods, static getters, resilient-struct getters, and throwing functions all return correct values through the trampoline, against a fixture dylib whose Swift source is in the tree. The fixture must be built with `-enable-library-evolution`; without it, small structs are exploded into argument registers and a *missing* `swiftself` returns the right answer by coincidence.
Include a **negative test** asserting the naive call returns something *wrong*, so the harness proves it can tell the difference.

**P3 — `swiftmangle`.**
Gate: round-trip through `Demangle` for every declaration in three frameworks, plus `nm -u` golden symbols for a probe corpus.

**P4 — `swiftinterface`.**
Gate: parse all SDK interfaces without error; produce verdict counts per framework. This number is the honest scope report for the project.

**P5 — `swiftgen`, one framework end to end.**
Gate: §10 differential verification passes for every generated binding in CryptoKit.

**P6 — Breadth.**
Additional frameworks, chosen by their P4 verdict counts.

---

## 10. Verification

Generated bindings are checked against Swift itself, because the failure mode is a wrong answer rather than a crash.

For each bound declaration, emit two programs: a Go program calling the binding, and a Swift program calling the same declaration with the same inputs. Run both, compare output. **A binding is believed only on a match.**

This is the only gate that would have caught `bitCount(self in x0) = 4377042492`. Unit tests asserting "no panic" pass it.

Supporting checks:

- Run everything under a stress test that forces GC between calls, to catch buffers that are not kept alive.
- Assert the assembled trampoline sequence with `go tool objdump`, and keep an ordinary purego call in the same test binary as a control.
- Assert the error slot round-trip in three steps: non-throwing (zero), throwing (non-zero), non-throwing again (zero). Pre-fill the slot with a sentinel first, so a stub that fails to zero `x21` fails immediately rather than passing by luck.
- For stateful receivers, assert that state survives across calls — e.g. two increments producing a cumulative result. This distinguishes a working `self` from a coincidence.
- Record the SDK version in generated files. A resilient framework may change layout across OS versions, so bindings must be regenerable rather than assumed stable.

---

## 11. Risks

| Risk | Impact | Mitigation |
|---|---|---|
| Silent wrong answers | Severe; ships broken bindings | Differential verification (§10) |
| JIT entitlement under hardened runtime | Blocks distribution | Eliminated: trampolines assembled at build time (§3.2) |
| VWT offset error | Reads plausible garbage, no fault | P1 gate re-measures the table (§3.1) |
| Mangling divergence across toolchains | Bindings stop resolving | `nm` golden corpus; regenerate per SDK |
| Resilient layout changes across OS versions | Runtime corruption | Never cache layout; always read the VWT |
| amd64 assumptions | Wrong on Intel | Measure before generating; refuse to emit until then |
| Stack arguments beyond register capacity | Argument silently lost | `unsupported-shape` verdict until measured (§3.2) |
| Cleanup racing an in-flight call | Use-after-free | Pin for the call's duration (§5) |
| arm64e pointer authentication | Trampoline jumps rejected | macOS user code is arm64; revisit only if needed |

---

## 12. Deliberately Out of Scope, and Why

- **`@inlinable` / `@_alwaysEmitIntoClient`** — the body is emitted into the client by the compiler; no symbol exists in the dylib. Uncallable *in principle*, not merely unimplemented.
- **Generics** — callable in principle, since the ABI passes type metadata and witness tables as trailing arguments and `swiftruntime` can already produce both, but it is a subsystem of its own. Revisit after P6.
- **SwiftUI** — result builders, opaque result types, and generic view modifiers put nearly all of it behind the two items above. A `@_cdecl` generator is the right tool for SwiftUI; see `tmc/appledocs/internal/swiftbridge`.
- **`async` / actors** — requires a task context and an executor.
- **Stack arguments** — measured and refused (§3.2), not overlooked.

---

## 13. Provenance

Measurements were made on **2026-08-05**, macOS arm64 (Apple Silicon), Xcode-rc toolchain.

- Probe sources: `~/tmp/claude-tmp/swiftabi/` — fixture dylib and CryptoKit probes. These are scratch files, not a dependency; P2's fixture replaces them with tests in the tree.
- purego: the probes cited `v0.11.0-alpha.8`; the verified trampoline reference in `tmc/apple` pins `v0.11.0-alpha.6`. **Pin one deliberately before P2** — this work is sensitive enough to the purego revision that the difference must be a decision, not an accident.
- Related implementations, both verified against the same register contract:
  - `tmc/apple`, `internal/swiftcall` — owned `.s` trampoline (the model for §3.2).
  - `tmc/ffi`, `cmd/ffi-eject` and `swiftmeta` — purego-patching alternative, plus mangled-name parsing and VWT layout reading that overlap §3.1 and §3.4.
  - `tmc/appledocs`, `internal/swiftruntime` (`81ae0090dd`) — the `swiftruntime` starting point.

Four repositories now contain overlapping Swift-ABI code. Decide which is the source of truth before P1, rather than after.
