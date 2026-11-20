// Package swiftclosure lends a Go func to Swift as a native thick closure.
//
// A Swift function value is two words: the invocation function pointer and a
// context pointer. Measured on darwin/arm64 against resilient Swift builds, the
// two words are passed in consecutive integer registers (function pointer first,
// context second), and synchronous invocations receive the context in x20,
// direct arguments in x0..x7 and d0..d7, any indirect result buffer address in
// x8, and (for throwing closures) a zeroed error register in x21:
//
//	mov x8, x0    // x0 is the function pointer (or sret buffer when returning indirectly)
//	mov x20, x1   // x1 is the context, and the context register is x20
//	mov x21, #0   // throwing call sites zero x21 before the call and test it after
//	mov x0, x2    // the closure's own first argument
//	blr x8
//
// # Nonescaping closures
//
// A nonescaping closure -- [IntFunc] and [Loan] -- is lent with an integer
// token as its context: a nonescaping callee neither retains nor releases the
// context, so the context word need not be a Swift heap box and a token is
// never a Go pointer. A token is never reused: [Loan.Return] drops the lent
// func and everything it captured, but keeps the shape's fallback hooks, so an
// invocation of a returned loan can still be answered safely however long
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
// [ErrRevoked], and answer the shape's fallback (or throw [ErrRevoked] for
// throwing shapes) until the callee drops its last reference.
//
// Regular Swift functions borrow an escaping closure parameter (@guaranteed),
// so passing [Escaping.Context] directly is balanced. Swift initializers such
// as Binding.init(get:set:) take @owned closure parameters and consume one
// reference; call [Escaping.RetainContext] for those entry points.
//
// # Escaping value and indirect-result closures
//
// Escaping value-returning and value-taking closures share a single
// register-capturing trampoline (x0..x7, d0..d7, x8, x20, x21) with explicit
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
// every path -- normal return, thrown error, panic, and revocation.
//
// Non-throwing indirect-result constructors require a valid owned fallback
// value for every non-trivial result type so Swift never runs a destroy witness
// over uninitialized stack memory after a panic, error, or revocation.
//
// # Throwing closures
//
// Both nonescaping ([LendThrowingIntFunc], [LendThrowingIntArgFunc],
// [LendThrowingStringFunc], [LendThrowingStringMapFunc],
// [LendThrowingValueFunc], [LendThrowingFrameFunc]) and escaping
// ([LendEscapingThrowingIntFunc], [LendEscapingThrowingIntArgFunc],
// [LendEscapingThrowingStringFunc], [LendEscapingThrowingStringMapFunc],
// [LendEscapingThrowingValueFunc], [LendEscapingThrowingFrameFunc]) throwing
// closures share the same unified [Frame] trampolines.
//
// On darwin/arm64, Swift's swiftcc throwing ABI zeroes x21 before calling the
// closure and checks x21 on return. A non-nil Go error returned by a throwing
// closure is bridged into a +1 Objective-C NSError (with NSLocalizedDescriptionKey
// set to err.Error(), allocated via +1 alloc/init with no autorelease pool
// dependency) and returned in x21. On Darwin, NSError toll-free bridges
// directly as a Swift Error: Swift's catch reads error.localizedDescription and
// releases it once with swift_errorRelease, leaving zero leaks. On throw, direct
// return registers are cleared and indirect x8 result buffers are left
// uninitialized (Swift skips destroying them), while [Consume] inputs are still
// released or destroyed once. Normal Go errors returned by a throwing closure do
// not poison [Loan.Err] or [Escaping.Err]; panics and post-Close revocations
// record on Err and throw a Swift error. Non-throwing closures leave x21
// untouched, preserving the caller's callee-saved register.
//
// # Async closures
//
// Escaping (@Sendable) async closures -- [LendEscapingAsyncIntFunc],
// [LendEscapingAsyncIntArgFunc], [LendEscapingAsyncThrowingIntFunc],
// [LendEscapingAsyncThrowingIntArgFunc], [LendEscapingAsyncStringFunc],
// [LendEscapingAsyncThrowingStringFunc], and [LendEscapingAsyncFrameFunc] --
// implement Swift's swifttailcc async closure ABI.
//
// Measured on darwin/arm64, word 0 of an async closure value is not a direct
// code pointer: it points to a Swift AsyncFunctionPointer
// ({int32 relativeOffsetToEntry, uint32 contextSize}). Swift callers allocate
// the closure's context with swift_task_alloc(contextSize), write
// {Parent, ResumeParent} into [x22+0..15], place the heap-box context in x20,
// and tail-branch to the entry funclet. This package embeds a Swift
// ContinuationAsyncContext and a 152-byte [Frame] inside that 240-byte task
// frame, initializes it via swift_continuation_init, runs the Go func on a Go
// goroutine while suspending the Swift task via swift_continuation_await (never
// blocking Swift's cooperative thread pool), and resumes via
// swift_continuation_resume. On resume, results return in x0..x3 and d0..d3
// (or through x0 for indirect results) and thrown errors return in x20, which
// is swifttailcc's async error register.
//
// # Containment, foreign threads, and platforms
//
// Go panics never unwind through Swift frames: every entrypoint recovers
// panics, records them on [Loan.Err] or [Escaping.Err], releases any consumed
// input, and answers safely. Callbacks and destroy hooks run safely on foreign
// pthreads without manual thread registration.
//
// On platforms other than darwin/arm64, this package compiles cleanly with
// fail-closed stubs that report an unsupported-platform error.
package swiftclosure
