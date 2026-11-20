// Package swiftclosure lends a Go func to Swift as a native thick closure.
//
// A Swift function value is two words: the invocation function pointer and a
// context pointer. Measured on darwin/arm64 against resilient Swift builds, the
// two words are passed in consecutive integer registers (function pointer first,
// context second), and the invocation receives the context in x20, direct
// arguments in x0..x7 and d0..d7, and any indirect result buffer address in x8:
//
//	mov x8, x0    // x0 is the function pointer (or sret buffer when returning indirectly)
//	mov x20, x1   // x1 is the context, and the context register is x20
//	mov x0, x2    // the closure's own first argument
//	blr x8
//
// # Nonescaping closures
//
// A nonescaping closure -- [IntFunc] and [Loan] -- is lent with an integer
// token as its context: a nonescaping callee neither retains nor releases the
// context, so the context word need not be a Swift heap box and a token is
// never a Go pointer. A token is never reused: [Loan.Return] drops the lent
// func and everything it captured, but keeps the shape's zero value, so an
// invocation of a returned loan can still be answered with it however long
// afterwards it arrives.
//
// # Escaping closures and context lifetime
//
// An escaping closure -- [Escaping] -- is lent with a reference-counted Swift
// heap object because the callee retains the context past the installing call.
// The object holds a generation-stamped token naming a registry slot and its
// generation, so a revoked context is never confused with a later closure that
// reused its slot.
//
// The context object's metadata is a copy of libswiftCore's Box<Int> metadata
// with the destroy function in its header replaced by a Go hook. Copying an
// escaping closure retains that object, dropping one releases it, and when the
// last release frees it the Swift runtime invokes this package's destroy hook
// -- so [Escaping.Destroyed], [EscapingDestroyed], and [EscapingContextsLive]
// report exact context lifetime rather than guessing.
//
// [Escaping.Close] revokes the closure, immediately drops the lent Go func from
// the registry so captured Go values can be garbage-collected, and releases
// this package's reference to the context. Close never blocks on a callee that
// still holds a copy: invocations in that window are safely revoked, report
// [ErrRevoked], and answer the shape's zero value until the callee drops its
// last reference.
//
// Regular Swift functions borrow an escaping closure parameter (@guaranteed),
// so passing [Escaping.Context] directly is balanced. Swift initializers such
// as Binding.init(get:set:) take @owned closure parameters and consume one
// reference; call [Escaping.RetainContext] for those entry points.
//
// # Escaping value and indirect-result closures
//
// Escaping value-returning and value-taking closures share a single
// register-capturing trampoline (x0..x7, d0..d7, x8, x20) with explicit
// ownership and fallback contracts:
//
//   - Direct String shapes: [LendEscapingStringFunc],
//     [LendEscapingStringArgFunc], [LendEscapingStringArgFuncWithOwnership],
//     and [LendEscapingStringMapFunc].
//   - Indirect String shapes (matching generic Swift parameters such as
//     SwiftUI.Binding<String> getters and setters):
//     [LendEscapingIndirectStringFunc] (() -> @out String via x8) and
//     [LendEscapingIndirectStringArgFunc] ((@in_guaranteed/@in String) -> Void
//     via x0).
//   - General VWT-backed indirect value shapes for resilient or generic types:
//     [LendEscapingValueResultFunc] (() -> @out T via x8),
//     [LendEscapingValueArgFunc] ((@in_guaranteed/@in T) -> Void via x0), and
//     [LendEscapingValueFunc] ((@in_guaranteed/@in T) -> @out U via x0/x8).
//   - Low-level register-frame escape hatch: [LendEscapingFrameFunc].
//
// Value-taking constructors accept an [Ownership] argument ([Borrow] or
// [Consume]). Under [Borrow], Swift owns the argument and releases it after the
// callback returns. Under [Consume], Swift transfers ownership into the
// closure, and this package releases or destroys the argument exactly once on
// every path -- normal return, error, panic, and revocation.
//
// Indirect-result constructors require a valid owned fallback value for every
// non-trivial result type so Swift never runs a destroy witness over
// uninitialized stack memory after a panic, error, or revocation.
//
// # Containment and foreign threads
//
// Go panics never unwind through Swift frames: every escaping entrypoint
// recovers panics, records them on [Escaping.Err], releases any consumed input,
// and writes the shape's zero result. After the first failure, subsequent
// invocations answer zero without re-running the lent func.
//
// Callbacks and context destroy hooks run safely on whatever thread Swift uses,
// including foreign pthreads the Go runtime did not create, with no manual
// thread registration required.
package swiftclosure
