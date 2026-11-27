# swiftgo

[![Go Reference](https://pkg.go.dev/badge/github.com/tmc/swiftgo.svg)](https://pkg.go.dev/github.com/tmc/swiftgo)
[![CI](https://github.com/tmc/swiftgo/actions/workflows/ci.yml/badge.svg)](https://github.com/tmc/swiftgo/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

`swiftgo` is a pure-Go (`CGO_ENABLED=0`) Swift ABI interop runtime for macOS
arm64, with a narrow synchronous calling path on macOS amd64. It invokes
exported Swift symbols directly from Go via
[`purego`](https://github.com/ebitengine/purego) and hand-written Go assembly,
requiring no compiled Swift shim, bridge library, or cgo on the call path.

It is the Swift counterpart to [`github.com/tmc/apple/objc`](https://github.com/tmc/apple).
Bindings generation, `.swiftinterface` parsing, and symbol mangling live in
[`github.com/tmc/swiftgen`](https://github.com/tmc/swiftgen).

- API documentation: [pkg.go.dev/github.com/tmc/swiftgo](https://pkg.go.dev/github.com/tmc/swiftgo)
- Interactive darwin/arm64 ABI explorer: [docs/interop.html](docs/interop.html)

## Install

Requires Go 1.27.0 or later with `CGO_ENABLED=0` on macOS:

```sh
go get github.com/tmc/swiftgo
```

## Usage

Importing `swiftgo` performs no dynamic loading. Call `Open` to load a library
handle explicitly, `Bind` or `Resolve` to look up symbols in that image, and
`NewValue` to manage owned, pinned Swift values:

```go
package main

import (
	"fmt"
	"log"
	"unsafe"

	"github.com/tmc/swiftgo"
	"github.com/tmc/swiftgo/swiftcall"
)

func main() {
	lib, err := swiftgo.Open("/path/to/libMyModule.dylib", swiftgo.WithMinimumMacOS("14.0"))
	if err != nil {
		log.Fatal(err)
	}
	defer lib.Close()

	// Bind and invoke an exported Swift function: func add(_ a: Int, _ b: Int) -> Int.
	// Symbol accepts either an unmangled Swift name or a mangled "$s..." symbol.
	add, err := lib.Bind(swiftcall.Plan{
		Symbol: "MyModule.add(_:_:)",
		Args: []swiftcall.ArgSpec{
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},
		},
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	})
	if err != nil {
		log.Fatal(err)
	}
	res, err := add.Execute(0, 0, []swiftcall.Arg{swiftcall.Int(20), swiftcall.Int(22)})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(int(res.R1)) // 42

	// Manage an owned Swift value with deterministic cleanup and typed decoding.
	intType, err := lib.TypeByMangledName("Si")
	if err != nil {
		log.Fatal(err)
	}
	v, err := lib.NewValue(intType, func(dst unsafe.Pointer) error {
		*(*int64)(dst) = int64(res.R1)
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
	defer v.Close()

	n, err := v.As(func(ptr unsafe.Pointer) (int64, error) {
		return *(*int64)(ptr), nil
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(n, v) // 42 42
}
```

Closing a `Library` invalidates the handle and every `BoundPlan` and `Value`
obtained from it; subsequent calls fail with `ErrClosed` before entering Swift.
Passing a `Value` created by one `Library` to another fails with
`ErrForeignLibrary`. `Library` also provides `CallArg`-based executors
(`CallScalar`, `CallDirectValue`, `CallIndirectValue`, `CallValueOn`,
`CallDirectFloatValue`, `CallIndirectSelf`), `MacOSAtLeast` host version
checks, `ErrUnavailable` for minimum-OS refusals, and `ErrAmbiguousSymbol` when
an unmangled name matches multiple exports.

### Opt-in `swiftbind` ergonomics

For synchronous scalar, raw-pointer, class, `>32B` indirect nominal, and
throwing Swift functions, class methods, and property getters—or human-name
type and protocol lookups—without writing mangled symbol names or manual
`swiftcall.Plan` layouts, import the opt-in `swiftbind` package (`Bind`,
`Func`, `Method`, `Get`):

```go
b, err := swiftbind.New(lib)
if err != nil {
	log.Fatal(err)
}
var add func(int, int) int
if err := b.Bind("MyModule.add(_:_:)", &add); err != nil {
	log.Fatal(err)
}
fmt.Println(add(20, 22)) // 42
```

`swiftbind` fails closed with `ErrUnsupportedSignature` for any signature whose
calling convention, ownership, or value layout is not provable from Mach-O
exports alone—including `async` functions (Swift 6.2 SE-0461
`nonisolated(nonsending)` prepends a hidden actor parameter with identical
export mangling and demangled text to `@concurrent`), generic types,
`Swift.String`, `<=32B` structs/enums (where `@frozen` vs resilient ABI cannot
be proven from export descriptors), `inout`, and non-class instance methods.
Ambiguous unmangled names fail closed with `ErrAmbiguousSymbol`. Use explicit
`swiftcall.Plan` or `swiftasync.Plan` calls, or `github.com/tmc/swiftgen`, for
unsupported APIs.

## Architecture

`swiftgo` is organized in three layers:

1. **Root facade (`swiftgo`)** — Explicit, generation-tracked `Library` handles,
   validated `BoundPlan` calls, and owned `Value` storage with `Borrow`, generic
   `As[T]`, `fmt.Stringer` formatting, and self-referential `Equatable`,
   `Comparable`, and `Hashable` constraints.
2. **ABI carriers** — `swiftcall` provides the arm64 assembly trampoline and
   calling-convention engine; `swiftasync` drives `swifttailcc` async, throwing,
   actor, and `AsyncSequence` calls; `swiftclosure` lends Go functions as Swift
   thick closures (with `Close` revocation, Swift ARC-owned `Escaping.Detach`
   teardown, and SE-0431 `@isolated(any)` context isolation via `SetIsolation`,
   `SetMainActorIsolation`, and `Isolation`); `swiftdispatch` resolves direct,
   dispatch-thunk, and protocol-witness entries; and `swiftobjc` bridges
   Objective-C messaging and `@objc` protocols.
3. **Runtime metadata, synthesis, and value containers** — `swiftruntime`
   queries type metadata, value witness tables, conformances, and structured
   errors; `swiftproto` synthesizes nominal struct descriptors and registers
   resilient protocol conformances at run time; and focused value packages
   handle `Swift.String`, `Swift.Array`, hashed collections, opaque returns,
   existential containers, key paths, and the main run loop.

## Packages

| Package | Description |
| --- | --- |
| `swiftgo` | Root facade: `Library` handles, `BoundPlan` and `CallArg`/`Call*` invocation, `MacOSAtLeast`/`ErrUnavailable`/`ErrAmbiguousSymbol`, owned `Value` lifecycle, optional/array/enum helpers, and protocol constraints. |
| `swiftbind` | Opt-in Mach-O export-trie symbol lookup, concrete non-generic `Type`/`Protocol` resolution, and automatic `Plan`/`Bind`/`Func`/`Method`/`Get` for ABI-unambiguous synchronous scalar, pointer, class, `>32B` indirect nominal, and throwing calls (`ErrAmbiguousSymbol` on overload collisions; async binding fails closed due to Swift 6.2 SE-0461 hidden-actor ambiguity; use `swiftasync.Plan` or `swiftgen`). |
| `swiftcall` | Low-level Go-to-Swift ABI calls: register and packed stack-spill arguments, `swiftself`, indirect results, untyped and Swift 6 typed throws, yield-once coroutines (`_read`/`_modify`), and pure-data plan validation that compiles cross-GOOS with fail-closed runtime stubs (`ErrUnsupportedPlatform`). |
| `swiftasync` | Context-aware `async`, `async throws`, typed throws, actor/`@MainActor` calls, cooperative cancellation, and `Stream[T]` iteration over `AsyncSequence`/`AsyncStream`. |
| `swiftruntime` | Type metadata lookup, tuple (`Runtime.TupleType`) and generic instantiation, value witness operations, enum/`Optional` helpers, protocol conformances, `ManagedValue`, and `SwiftError`. |
| `swiftruntime/demangle` | Optional wrapper around toolchain `libswiftDemangle` for simplified names, module names, and calling-convention checks, kept separate so core `swiftruntime` does not import `os/exec`. |
| `swiftclosure` | Go callbacks passed across the Swift thick-closure ABI: nonescaping, escaping (with `Close` revocation, Swift ARC-owned `Escaping.Detach` teardown, and SE-0431 `@isolated(any)` closure context isolation via `SetIsolation`, `SetMainActorIsolation`, and `Isolation`), indirect-result, throwing, and `@Sendable async` closures (including `LendEscapingAsyncVoidFunc` and `LendEscapingAsyncThrowingVoidFunc`). |
| `swiftdispatch` | Direct symbol, library-evolution dispatch-thunk (`Tj`), and protocol witness-table dispatch. |
| `swiftproto` | Framework-agnostic runtime synthesis of Swift nominal struct descriptors/metadata (`DefineStruct`) and resilient protocol conformance registration (`RegisterConformance`) without cgo or Swift shims. |
| `swiftobjc` | Objective-C message sends (`objc_msgSend`), `@objc` class and protocol bridging, and Go-backed Objective-C blocks. |
| `swiftstring` | `Swift.String` UTF-8 construction, extraction, and release, implementing `fmt.Stringer`, `encoding.TextMarshaler`, and `io.WriterTo`. |
| `swiftarray` | `Swift.Array` header inspection, allocation, element access, copy/take/release, and `iter.Seq2` iteration (`All`, `Each`). |
| `swifthashed` | Metadata- and witness-driven `Swift.Dictionary` and `Swift.Set` construction and release, with Go-slice helpers for `Int`, `Double`, and `String`. |
| `swiftopaque` | Calling Swift functions with opaque (`some Protocol`) return types via compiler-emitted opaque type descriptors and indirect result buffers. |
| `swiftexistential` | Opaque existential container (`any Protocol`) allocation, packing (`Builder.Pack`), unboxing (`Value.Unpack`), word inspection, and destruction. |
| `swiftkeypath` | Constructing and applying `Swift.KeyPath` and `WritableKeyPath` objects for identity and struct stored properties. |
| `swiftmainloop` | Draining the main thread's `CFRunLoop` so `@MainActor`-isolated Swift work executes and shuts down cleanly without initializing `NSApplication`. |

## Platform Support & Scope

Requires Go 1.27.0 or later with `CGO_ENABLED=0`.

| Platform | Support |
| --- | --- |
| `darwin/arm64` | Full support across all packages. |
| `darwin/amd64` | Synchronous, nonthrowing register-only `swiftcall.Plan.Execute` calls (up to two integer argument words, no receiver, single-word or void result) plus `swiftstring` owned UTF-8 `String` construction and release; tested under Rosetta. |
| Other `GOOS`/`GOARCH` | Fail-closed runtime stubs. All packages compile and vet cleanly (`GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build ./...`); `swiftcall`'s pure-data plan types (`Plan`, `AsyncPlan`, `Shape`, `Validate`) work on every platform, while runtime execution and host-OS checks fail closed with `swiftcall.ErrUnsupportedPlatform` (or package-local unsupported errors). |

### Non-goals

Framework-agnostic runtime struct descriptors and resilient protocol conformance
registration are supported via `swiftproto`, and `@objc` protocols and blocks
are bridged via `swiftobjc`. The following remain out of scope:

- **`@_alwaysEmitIntoClient` (AEIC) and inlined-only APIs.** Declarations that
  emit no exported binary symbol are out of scope because `swiftgo` requires
  zero Swift or C shim libraries on the call path.
- **Other operating systems and architectures.** Only macOS arm64 (and the
  limited macOS amd64 path above) is supported.

### Related repositories

- [`github.com/tmc/swiftgen`](https://github.com/tmc/swiftgen) — Parses Apple SDK
  `.swiftinterface` files, validates ABI layouts with `swiftc`, and generates
  `CGO_ENABLED=0` Go bindings targeting `swiftgo`.
- [`github.com/tmc/apple`](https://github.com/tmc/apple) — Pure-Go Apple
  framework bindings (`objc` for Objective-C and `swiftgen`-generated Swift
  bindings backed by `swiftgo`).

## Building & Testing

Run verification with `GOWORK=off` and `SWIFTGO_ALLOW_SKIP` unset:

```sh
GOWORK=off CGO_ENABLED=0 go build ./...
GOWORK=off go vet ./...
env -u SWIFTGO_ALLOW_SKIP GOWORK=off go test -count=1 -timeout 60s ./...
env -u SWIFTGO_ALLOW_SKIP GOWORK=off go test -race -count=1 -timeout 90s ./...
```

The test suite builds a content-cached Swift fixture (`internal/fixture`) and
must pass with zero skipped tests on macOS arm64. Skips fail by default so a
missing Swift toolchain cannot produce a vacuous pass; set
`SWIFTGO_ALLOW_SKIP=1` only when intentionally testing without Xcode or Swift.

## License

MIT — see [LICENSE](LICENSE).
