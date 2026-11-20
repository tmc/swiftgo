# swiftgo

`swiftgo` is a lean, `CGO_ENABLED=0` Go<->Swift interop runtime library for
macOS arm64 — the Swift counterpart to `../apple/objc`.

Calls go from Go directly to exported Swift symbols through
[`purego`](https://github.com/ebitengine/purego) and hand-written Go assembly.
No compiled Swift shim, bridge library, or cgo is required on the call path.

Bindings generation, `.swiftinterface` parsing, and symbol mangling live in the
separate [`github.com/tmc/swiftgen`](../swiftgen) repository.

## Packages

- `swiftgo` (root): explicit `Library` (`Open`, `Resolve`, `Bind`,
  `TypeByMangledName`, generation-tracked `Close`), `BoundPlan`, and `Value`
  facade for generated pure-Swift bindings
- `swiftcall`: register, packed sub-word/SIMD/`>8`-slot stack spill, `swiftself`,
  indirect-result, async, and `swifterror` calls
- `swiftasync`: context-aware `async`, `async throws` (rich Swift/`NSError`
  extraction), multi-word/float/`Swift.String` direct returns, actor (`TjTu`),
  and `@MainActor` call execution, pre-enqueue cancellation, and clean shutdown
- `swiftruntime`: type metadata, value witness tables (general/multi-payload
  enums, `Optional<T>`, generic instantiation, protocol witness conformances),
  and owned values
- `swiftclosure`: Go callbacks passed across the Swift closure ABI, including
  escaping value and indirect-result trampolines
- `swiftobjc`: Objective-C bridging and `@objc` protocol objects
- `swiftarray`: `Swift.Array` allocation, element access, copy, take, and release
- `swiftstring`: `Swift.String` UTF-8 construction, extraction, and release
- `swifthashed`: `Swift.Dictionary` and `Swift.Set` construction and release
- `swiftkeypath`: Swift key path layout and invocation
- `swiftmainloop`: macOS main-thread / main-actor dispatch helpers
- `swiftdispatch`: direct, dispatch-thunk (`Tj`), and protocol-witness dispatch
- `swiftopaque`: opaque (`some Protocol`) return values
- `swiftexistential`: existential container construction and unboxing

## Verifying

```sh
GOWORK=off CGO_ENABLED=0 go build ./...
GOWORK=off go vet ./...
GOWORK=off go test -count=1 ./...
```

The full test suite builds a cached Swift fixture (`internal/fixture`) and runs
in under 60 seconds on macOS arm64.

Skips are failures by default: a missing Swift toolchain fails rather than
printing a vacuous `ok`. Set `SWIFTGO_ALLOW_SKIP=1` only when intentionally
testing on a host without Xcode/Swift.
