// Package swiftgo is a pure-Go (CGO_ENABLED=0) Swift ABI interop runtime for
// macOS arm64, with a narrow synchronous calling path and UTF-8 String support
// on macOS amd64.
//
// Calls run from Go directly to exported Swift symbols through purego and
// hand-written Go assembly. No compiled Swift shim, bridge library, or cgo is
// required on the call path.
//
// # Libraries, Plans, and Values
//
// Importing swiftgo performs no dynamic loading and starts no runtime work.
// Call [Open] to load a dynamic library explicitly (with optional
// [WithMinimumMacOS], [WithRuntime], and [WithAutoClose] options), then use
// the returned [Library] to resolve symbols, bind call plans, look up type
// metadata, and manage owned Swift values:
//
//	lib, err := swiftgo.Open("/usr/lib/swift/libswiftCore.dylib")
//	if err != nil {
//		return err
//	}
//	defer lib.Close()
//
//	intType, err := lib.TypeByMangledName("Si")
//	if err != nil {
//		return err
//	}
//	v, err := lib.NewValue(intType, func(dst unsafe.Pointer) error {
//		*(*int64)(dst) = 42
//		return nil
//	})
//	if err != nil {
//		return err
//	}
//	defer v.Close()
//
//	n, err := v.As(func(ptr unsafe.Pointer) (int64, error) {
//		return *(*int64)(ptr), nil
//	})
//
// [Library.Bind] validates a [swiftcall.Plan], resolves its symbol in that
// image, and returns a [BoundPlan] invoked with [BoundPlan.Execute] or
// [BoundPlan.ExecuteOn]. High-level [CallArg] helpers ([RawArg], [ValPtr],
// [ValDirect], [ValTakePtr], [ValTakeDirect]) and [Library] call methods
// ([Library.CallScalar], [Library.CallDirectValue], [Library.CallIndirectValue],
// [Library.CallValueOn], [Library.CallDirectFloatValue],
// [Library.CallIndirectSelf]) marshal values across cached plans with rollback
// on pre-entry error. [Library.Resolve], [Library.TypeByMangledName],
// [Library.TypeByAccessor], [Library.ArrayBuilder], and [Library.EnumCaseTag]
// cache per-handle lookups until [Library.Close]. [MacOSAtLeast] queries the
// cached host macOS version without spawning a subprocess.
//
// [Value] wraps owned, pinned Swift storage created by [Library.NewValue],
// [Library.NewOptionalValue], [Library.Adopt], or [Value.Clone]. Call
// [Value.Borrow] or [Value.BorrowFor] to access storage safely across Swift
// calls, [Value.As] for typed decoding, and [Value.String],
// [Value.Description], or [Value.DebugDescription] for [fmt.Stringer]
// formatting. [Library.WrapOptionalValue] builds Optional<T> buffers for
// outgoing calls. [Equatable], [Comparable], and [Hashable] provide
// self-referential type constraints mirroring the Swift standard library
// protocols.
//
// # Lifetimes, Concurrency, and Errors
//
// The zero values of [Library], [BoundPlan], and [Value] are closed and not
// usable. All exported methods on [Library], [BoundPlan], and [Value] are safe
// for concurrent use.
//
// Deterministic [Value.Close] is the recommended way to release Swift storage.
// Opening a library with [WithAutoClose] registers a [runtime.AddCleanup]
// safety net on each derived [Value]; calling [Value.Close] or [Value.Discard]
// cancels that cleanup immediately.
//
// Closing a [Library] invalidates its generation and clears its per-handle
// caches so subsequent operations on the library, any [BoundPlan] bound to it,
// or any [Value] owned by it fail with [ErrClosed] before entering Swift.
// Calling [Value.Close] after the owning [Library] has closed still safely
// runs the value's destroy witness and unpins its storage.
//
// Root sentinel errors:
//
//   - [ErrClosed]: receiver, handle, or owning [Library] is nil, zero, or closed.
//   - [ErrForeignLibrary]: a [Value] created by one [Library] was passed to another.
//   - [ErrInitFailed]: a failable Swift initializer (init?) returned nil.
//   - [ErrNotInitialized]: an uninitialized storage handle was adopted or inspected.
//   - [ErrNotStringConvertible]: a value's Swift type does not conform to
//     CustomStringConvertible or CustomDebugStringConvertible.
//   - [ErrAmbiguousSymbol]: an unmangled Swift symbol name matched multiple
//     exported symbols in a [Library].
//   - [ErrUnavailable]: the running macOS host is older than the minimum OS
//     version required by an operation or [Library].
//
// # Subpackages
//
// Higher-level typed binding lives in swiftbind (built on root swiftgo);
// lower-level ABI and runtime packages live in the remaining subdirectories:
//
//	swiftbind              opt-in Mach-O export inspection, concrete type/protocol lookup, and sync binding for scalars, pointers, classes, >32B indirect nominals, Func/Method/Get, and throwing calls (async refused; use swiftasync.Plan or swiftgen)
//	swiftcall              register, stack, self, indirect-result, error, coroutine, and typed-throws calls (pure-data plan types compile cross-GOOS; execution fails closed with ErrUnsupportedPlatform off Darwin)
//	swiftasync             async, async throws, typed throws, cancellation, AsyncSequence Stream[T], actor, and @MainActor calls
//	swiftruntime           type metadata, tuple/generic instantiation, value witnesses, conformances, ManagedValue, and SwiftError
//	swiftruntime/demangle  optional toolchain libswiftDemangle wrapper (isolates os/exec discovery)
//	swiftclosure           Go callbacks across the Swift thick-closure ABI (nonescaping, escaping with Close/Escaping.Detach and SE-0431 @isolated(any) isolation, throwing, @Sendable async including LendEscapingAsyncVoidFunc and LendEscapingAsyncThrowingVoidFunc)
//	swiftdispatch          direct, dispatch-thunk (Tj), and protocol-witness dispatch
//	swiftproto             runtime synthesis of Swift nominal struct descriptors and resilient protocol conformances
//	swiftobjc              Objective-C message sends, @objc bridging, and Go-backed blocks
//	swiftstring            Swift.String UTF-8 construction, extraction, and release
//	swiftarray             Swift.Array allocation, inspection, iteration, copy, take, and release
//	swifthashed            Swift.Dictionary and Swift.Set construction and release
//	swiftopaque            opaque (some Protocol) return value handling
//	swiftexistential       existential container (any Protocol) packing, unboxing, and destruction
//	swiftkeypath           Swift.KeyPath and WritableKeyPath construction and application
//	swiftmainloop          macOS main-thread CFRunLoop draining for @MainActor work
//
// Bindings generation, .swiftinterface parsing, and symbol mangling live in
// https://github.com/tmc/swiftgen.
package swiftgo
