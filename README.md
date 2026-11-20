# swiftgo

`swiftgo` is a lean, `CGO_ENABLED=0` Go<->Swift interop runtime library for
macOS arm64 — the Swift counterpart to `../apple/objc`.

Calls go from Go directly to exported Swift symbols through
[`purego`](https://github.com/ebitengine/purego) and hand-written Go assembly.
No compiled Swift shim, bridge library, or cgo is required on the call path.

Bindings generation, `.swiftinterface` parsing, and symbol mangling live in the
separate [`github.com/tmc/swiftgen`](../swiftgen) repository.

For a self-contained interactive Swift<->Go darwin/arm64 ABI explorer covering
registers, ownership, closures, async/streams, coroutines, and typed throws,
see [docs/interop.html](docs/interop.html).

## Packages

- `swiftgo` (root): explicit `Library` (`Open`, `WithAutoClose`, `Resolve`,
  `Bind`, `TypeByMangledName`, generation-tracked `Close`), `BoundPlan`,
  `Value` (`Borrow`, generic `As[T]`, `fmt.Stringer` `String`/`Description`/
  `DebugDescription`), and Go 1.26+ self-referential protocol constraints
  (`Equatable[Self]`, `Comparable[Self]`, `Hashable[Self]`) for generated
  pure-Swift bindings
- `swiftcall`: register, packed sub-word/SIMD/`>8`-slot stack spill, `swiftself`,
  indirect-result, async, `swifterror`, yield-once coroutines (`_read`/`_modify`),
  and Swift 6 typed throws (`throws(ConcreteError)`) calls
- `swiftasync`: context-aware `async`, `async throws` (rich Swift/`NSError`
  extraction via structured `*swiftruntime.SwiftError` and `errors.AsType`),
  async Swift 6 typed throws, multi-word/float/`Swift.String` direct returns,
  actor (`TjTu`) and `@MainActor` execution, pre-enqueue and mid-flight
  cooperative cancellation (`swift_task_cancel`), `Stream[T]` iteration over
  `AsyncSequence`/`AsyncStream` (`iter.Seq2` `All`, generic `Stream.Map[U]`,
  `Chan`, and `io.ReadCloser` adapters `NewByteReader`/`NewChunkReader`), and
  clean shutdown
- `swiftruntime`: type metadata, value witness tables (general/multi-payload
  enums, `Optional<T>`, generic instantiation, protocol witness conformances),
  structured `SwiftError` (`TypeName`, `Domain`, `Code`, `Description`,
  `Unwrap`), and owned values (`swiftruntime/demangle` isolates optional
  toolchain `libswiftDemangle` discovery so core `swiftruntime` stays free of
  `os/exec`)
- `swiftclosure`: Go callbacks passed across the Swift closure ABI, including
  escaping value/indirect-result, throwing (`Error`/`NSError`-bridged), and
  `@Sendable async` (`swifttailcc`) closures
- `swiftobjc`: Objective-C bridging and `@objc` protocol objects
- `swiftarray`: `Swift.Array` allocation, element access (`Len`, `At`,
  zero-alloc `iter.Seq2` `All`, generic `Each[T]`), copy, take, and release
- `swiftstring`: `Swift.String` UTF-8 construction, extraction, release, and
  standard library interfaces (`fmt.Stringer`, `encoding.TextMarshaler`,
  `io.WriterTo`)
- `swifthashed`: `Swift.Dictionary` and `Swift.Set` construction and release
- `swiftkeypath`: Swift key path layout and invocation
- `swiftmainloop`: macOS main-thread / main-actor dispatch helpers
- `swiftdispatch`: direct, dispatch-thunk (`Tj`), and protocol-witness dispatch
- `swiftopaque`: opaque (`some Protocol`) return values
- `swiftexistential`: existential container construction and unboxing

## Support Envelope & Deliberate Non-Goals

- **Target platform & toolchain**: Go 1.27.0 (`go 1.27.0`, using generic struct
  methods, Go 1.26+ self-referential constraints, `runtime.AddCleanup`, and
  `errors.AsType`) on macOS arm64 (`darwin/arm64`) with `CGO_ENABLED=0`. Calling
  conventions, register placement, stack spills, and value witness layouts are
  measured on `darwin/arm64` only.
- **Cross-GOOS fail-closed policy**: builds targeting platforms other than
  `darwin/arm64` never guess ABI layouts and never fail with undefined-symbol
  errors. Packages independent of `swiftcall` compile cleanly with fail-closed
  `*_unsupported.go` stubs; packages that import `swiftcall` fail solely with
  `swiftcall`'s named compile-time refusal (`"swiftcall requires darwin/arm64"`).
- **Deliberate non-goals**:
  - `@_alwaysEmitIntoClient` (AEIC) and compiler-inlined-only Swift APIs that
    emit no exported binary symbol. Because `swiftgo` requires zero Swift/C
    bridge artifacts on the call path, declarations with no exported ABI entry
    point are explicitly out of scope.
  - Runtime synthesis of new Swift nominal types or new pure-Swift protocol
    conformances. Swift conformance records and witness tables are emitted by
    `swiftc` into binary sections; `swiftgo` queries and dispatches existing
    conformances (including conditional conformances) and realizes `@objc`
    protocols and blocks via the Objective-C runtime (`swiftobjc`), rather than
    synthesizing new pure-Swift conformances at runtime.
  - Unmeasured targets (non-`darwin/arm64` operating systems or architectures).
- **Downstream consumers**:
  - [`../swiftgen`](../swiftgen) (`github.com/tmc/swiftgen`): inspects Apple SDK
    `.swiftinterface` files, invokes a pinned `swiftc` to extract SIL and LLVM
    IR into validated `swiftcall.Plan` records, and emits `CGO_ENABLED=0` Go
    bindings targeting `swiftgo` packages directly.
  - [`../apple`](../apple) (`github.com/tmc/apple`): pure-Go Apple framework
    bindings (`objc` for Objective-C, with `applegen` consuming `swiftgen` to
    emit pure-Swift framework bindings backed by `swiftgo`).

## Verifying

```sh
GOWORK=off CGO_ENABLED=0 go build ./...
GOWORK=off go vet ./...
env -u SWIFTGO_ALLOW_SKIP GOWORK=off go test -count=1 -timeout 60s ./...
env -u SWIFTGO_ALLOW_SKIP GOWORK=off go test -race -count=1 -timeout 90s ./...
```

The full test suite builds a cached Swift fixture (`internal/fixture`) and runs
in under 60 seconds on macOS arm64.

Skips are failures by default: a missing Swift toolchain fails rather than
printing a vacuous `ok`. Set `SWIFTGO_ALLOW_SKIP=1` only when intentionally
testing on a host without Xcode/Swift.
