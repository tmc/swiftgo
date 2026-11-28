// Package swiftbind inspects exported Swift symbols in a [*swiftgo.Library]
// and binds ABI-unambiguous Swift functions to Go function variables without
// writing mangled symbol names or manual [swiftcall.Plan] layouts.
//
// Construct a [Binder] for an open [*swiftgo.Library] with [New], then query
// symbols, resolve concrete Swift types and protocols, derive validated plans,
// or bind Swift functions, class methods, and class property getters directly:
//
//	lib, err := swiftgo.Open("/path/to/libMyModule.dylib")
//	if err != nil {
//		return err
//	}
//	defer lib.Close()
//
//	b, err := swiftbind.New(lib)
//	if err != nil {
//		return err
//	}
//
//	add, err := swiftbind.Func[func(int, int) int](b, "MyModule.add(_:_:)")
//	if err != nil {
//		return err
//	}
//	fmt.Println(add(20, 22))
//
//	inc, err := swiftbind.Method[func(*swiftgo.Value, int) int](b, "MyModule.Counter", "add(_:)")
//	val, err := swiftbind.Get[int](b, counter, "value")
//
//	pointType, err := b.Type("MyModule.Point")
//	proto, err := b.Protocol("MyModule.Drawable")
//
// # Soundness Boundary
//
// Swift Mach-O export tries and libswiftCore demangling prove some ABI facts
// and omit others. Package swiftbind supports only the subset where both
// calling convention and ownership are 100% provable from the binary:
//
//   - Symbol enumeration and human-name lookup ([Binder.Symbols],
//     [Binder.Lookup]), including [SymbolAsyncFunc] discovery.
//   - Concrete non-generic Swift type metadata via exported metadata accessors
//     (...Ma verified non-generic via their ...Mn nominal type descriptor chain)
//     and standard-library scalar/string/void builtins ([Binder.Type]).
//   - Exported Swift protocol descriptors (...Mp) ([Binder.Protocol]).
//   - Synchronous top-level free Swift functions ([Binder.Bind], [Func],
//     [Binder.Plan]), Swift class instance methods ([Method], preferring
//     library-evolution ...Tj dispatch thunks), and Swift class property
//     getters ([Get], preferring ...vgTj dispatch thunks) whose parameters and
//     optional return value are:
//     - Trivial scalars or raw/opaque pointers (Int, UInt, Int8..Int64,
//       UInt8..UInt64, Bool, Float, Double, UnsafeRawPointer,
//       UnsafeMutableRawPointer, OpaquePointer, their Optional forms, and Void).
//       Non-optional pointer parameters reject nil at call time with
//       [ErrNilPointer] (returned when the bound function returns error, or
//       panicked otherwise); Optional pointer forms accept nil.
//     - Concrete Swift and @objc classes as [*swiftgo.Value] (passed as 1-word
//       object pointers in x0..x7 or x20, returned as +1 owned values in x0).
//       Runtime calls verify that class arguments and receivers hold class
//       metadata and reject nil with [ErrNilPointer].
//     - Non-generic structs and enums with Layout().Size > 32 bytes on
//       darwin/arm64 as [*swiftgo.Value] (provably indirect via pointer
//       argument in x0..x7 and indirect result buffer in x8). Runtime calls
//       verify exact type metadata equality and reject nil with [ErrNilPointer].
//   - Untyped Swift throws (mapped to a trailing Go error returning a wrapped
//     [*swiftruntime.SwiftError]).
//
// Overloaded or ambiguous lookups in swiftbind return an error wrapping
// [ErrAmbiguous] (analogous to [swiftgo.ErrAmbiguousSymbol] on
// [swiftgo.Library.Resolve]).
//
// Signatures outside this provably sound subset fail closed with an error
// wrapping [ErrUnsupportedSignature] rather than guessing register layouts or
// ARC ownership. Refused constructs include Swift async functions (Swift 6.2+
// SE-0461 nonisolated(nonsending) prepends a hidden isolated (any Actor)?
// parameter in x0, x1 while emitting identical ...YaFTu mangling,
// AsyncFunctionPointer layout, and demangled text to @concurrent async
// functions), structs and enums with Size <= 32 bytes (where @frozen direct vs
// resilient indirect ABI is not encoded in ContextDescriptorFlags), non-class
// instance methods, generic types and types nested inside generic contexts,
// Swift.String, Swift.Array, generic functions, inout and ownership-modified
// parameters, closures, tuples, typed throws, and variadic functions. For
// those APIs, construct an explicit [swiftcall.Plan] or [swiftasync.Plan], or
// generate build-time bindings with https://github.com/tmc/swiftgen.
//
// # Lifetimes and Concurrency
//
// The zero value of [Binder] is not usable; construct one with [New]. Export
// trie scanning and demangling run lazily on the first lookup and are cached
// for the lifetime of the [Binder]. All methods on [Binder] and all functions
// produced by [Binder.Bind] are safe for concurrent use.
//
// Closing the underlying [*swiftgo.Library] immediately invalidates the
// [Binder] and every function bound through it:
//   - All [Binder] methods fail with [swiftgo.ErrClosed].
//   - Bound functions with a trailing error return [swiftgo.ErrClosed].
//   - Bound functions without a trailing error panic with [swiftgo.ErrClosed].
//
// # Platforms
//
// Full support requires darwin/arm64. On darwin/amd64, symbol inspection, type
// and protocol lookup, and synchronous [Binder.Plan]/[Binder.Bind] calls work
// within [swiftcall]'s amd64 register envelope (sync, nonthrowing, up to two
// 64-bit integer arguments, word or void result); async calls and other shapes
// return [ErrUnsupportedSignature]. Other GOOS/GOARCH targets compile cleanly
// and fail closed at run time with [swiftcall.ErrUnsupportedPlatform].
package swiftbind
