// Package swiftclosure lends Go functions to Swift as native thick closures
// on darwin/arm64 with CGO_ENABLED=0.
//
// A Swift function value consists of two words passed in consecutive integer
// registers: the invocation function pointer (or AsyncFunctionPointer for
// async closures) and a context pointer. Synchronous invocations receive the
// context in x20, direct arguments in x0..x7 and d0..d7, any indirect result
// buffer in x8, and (for throwing closures) a zeroed error register in x21.
//
// # Nonescaping closures
//
// Nonescaping closures ([IntFunc] from [LendIntMapFunc], and [Loan] from
// [LendStringMapFunc], [LendOpaqueFunc], [LendIntArrayFunc], and the
// LendThrowing* constructors) use a monotonically allocated integer token as
// their context word rather than a Swift heap object or Go pointer. Tokens are
// never reused. Calling [IntFunc.Return] or [Loan.Return] drops the lent Go
// func and its captures so they can be garbage-collected; invoking a returned
// loan is counted by [Revoked] and safely answers the shape's zero fallback
// (or throws [ErrRevoked] for throwing shapes).
//
// # Escaping closures and context lifetime
//
// Escaping closures ([Escaping]) use a reference-counted Swift heap box as
// their context so Swift callees can retain and copy the closure beyond the
// installing call. The box holds a generation-stamped registry token and uses
// a custom destroy hook so [Escaping.Destroyed], [EscapingDestroyed], and
// [EscapingContextsLive] report exact context deallocation.
//
// [Escaping.Close] immediately revokes the closure, drops the lent Go func
// from the registry, and releases this package's reference to the context
// without blocking on callees that still hold a copy. Invocations arriving
// after Close are counted by [EscapingRevoked], recorded as [ErrRevoked] on
// [Escaping.Err], and answered with the shape's fallback (or a thrown
// [ErrRevoked] for throwing shapes) until Swift drops its last reference.
//
// Most Swift functions borrow escaping closure parameters (@guaranteed), so
// passing [Escaping.Context] directly is balanced. Swift initializers taking
// @owned closure parameters (such as Binding.init(get:set:)) consume one
// reference; pass [Escaping.RetainContext] for those entry points, and call
// [Escaping.Detach] to transfer lifetime ownership to Swift ARC.
//
// # SE-0431 @isolated(any) closure contexts
//
// Every escaping closure context reserves its first 16-byte payload slot for
// Swift's SE-0431 Optional<any Actor> isolation existential (actor object
// pointer and Actor protocol witness table), initialized to (0, 0) so every
// escaping closure is a valid nonisolated @isolated(any) closure by default.
// Call [Escaping.SetMainActorIsolation] or [Escaping.SetIsolation] before
// transferring a closure to Swift when a callee inspects f.isolation or
// dispatches on the closure's actor executor. The context retains the
// configured actor and releases it automatically when replaced or destroyed.
//
// # Value, indirect, throwing, and async shapes
//
// Direct and indirect value shapes accept an explicit [Ownership] ([Borrow] or
// [Consume]):
//
//   - Direct String: [LendEscapingStringFunc], [LendEscapingStringArgFunc],
//     [LendEscapingStringArgFuncWithOwnership], [LendEscapingStringMapFunc].
//   - Indirect String (e.g. SwiftUI.Binding<String>):
//     [LendEscapingIndirectStringFunc] and [LendEscapingIndirectStringArgFunc].
//   - General VWT-backed indirect values: [LendEscapingValueResultFunc],
//     [LendEscapingValueArgFunc], [LendEscapingValueFunc].
//   - Low-level register-frame escape hatch: [LendEscapingFrameFunc].
//
// Under [Consume], this package releases or destroys the incoming argument
// exactly once on every exit path (normal return, throw, panic, and
// revocation). Non-throwing indirect-result constructors require a valid owned
// fallback initializer for non-trivial types so Swift never destroys
// uninitialized storage.
//
// Throwing closures (both nonescaping [LendThrowingFrameFunc],
// [LendThrowingIntFunc], [LendThrowingIntArgFunc], [LendThrowingStringFunc],
// [LendThrowingStringMapFunc], [LendThrowingValueFunc] and escaping
// [LendEscapingThrowingFrameFunc], [LendEscapingThrowingIntFunc],
// [LendEscapingThrowingIntArgFunc], [LendEscapingThrowingStringFunc],
// [LendEscapingThrowingStringMapFunc], [LendEscapingThrowingValueFunc]) bridge
// returned Go errors into a +1 Objective-C NSError in x21 (toll-free bridged
// as Swift Error) without failing [Loan.Err] or [Escaping.Err].
//
// Async (@Sendable) closures ([LendEscapingAsyncFrameFunc],
// [LendEscapingAsyncVoidFunc], [LendEscapingAsyncThrowingVoidFunc],
// [LendEscapingAsyncIntFunc], [LendEscapingAsyncIntArgFunc],
// [LendEscapingAsyncThrowingIntFunc], [LendEscapingAsyncThrowingIntArgFunc],
// [LendEscapingAsyncStringFunc], [LendEscapingAsyncThrowingStringFunc])
// implement Swift's swifttailcc continuation ABI: [Escaping.Function] returns
// a Swift AsyncFunctionPointer, the Go callback runs on a Go goroutine while
// the Swift task suspends via swift_continuation_await, and results (or x20
// errors) resume via swift_continuation_resume.
//
// # Containment and foreign threads
//
// Go panics never unwind through Swift frames: every entrypoint recovers
// panics, records them on [Loan.Err] or [Escaping.Err], releases any consumed
// input, and answers safely. Callbacks and destroy hooks are safe to invoke
// from foreign OS threads without manual thread registration.
//
// # Platforms
//
// Native closures require darwin/arm64. On all other platforms (including
// darwin/amd64 and non-darwin targets), this package compiles cleanly with
// fail-closed runtime stubs returning errors wrapping
// [github.com/tmc/swiftgo/swiftcall.ErrUnsupportedPlatform].
package swiftclosure
