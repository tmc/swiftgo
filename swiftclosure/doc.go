// Package swiftclosure lends a Go func to Swift as a native thick closure.
//
// A Swift function value is two words: the invocation function pointer and a
// context pointer. Measured on darwin/arm64 against a resilient build of
//
//	public func c1aApplyInt(_ f: (Int) -> Int, _ v: Int) -> Int { f(v) &+ 1 }
//
// the two words are passed in consecutive integer registers, the function
// pointer first, and the invocation reads the context from x20:
//
//	mov x8, x0    // x0 is the function pointer
//	mov x20, x1   // x1 is the context, and the context register is x20
//	mov x0, x2    // the closure's own first argument
//	blr x8
//
// A nonescaping closure -- [IntFunc] and [Loan] -- is lent with an integer
// token as its context: a nonescaping callee neither retains nor releases the
// context, so the context word need not be a Swift heap box and a token is
// never a Go pointer. A token is never reused: [Loan.Return] drops the lent
// func and everything it captured, but keeps the shape's zero value, so an
// invocation of a returned loan can still be answered with it however long
// afterwards it arrives. The cost is a small registry entry per loan the
// process ever makes, never reclaimed; see the C2a record in docs/specs.
//
// An escaping closure -- [Escaping] -- is the other case, and it is lent with
// a reference-counted heap object, because the callee retains the context
// past the call. The object holds the closure's token, which names a registry
// slot and that slot's generation, so a revoked context is never confused
// with the closure that reused its slot. See the C2a record in docs/specs.
//
// The context object's metadata is this package's own: a copy of the metadata
// libswiftCore gives a Box<Int>, with the destroy function in its header
// replaced. Copying an escaping closure retains that object and dropping one
// releases it, and when the last release frees it the Swift runtime calls
// this package's destroy function -- so [Escaping.Destroyed] and
// [EscapingContextsLive] report the context's lifetime rather than guess at
// it. There is no copy hook to replace: a copy is a retain and nothing else.
//
// [Escaping.Close] revokes the closure and gives up this package's reference.
// It succeeds with a context the callee still holds; it does not block and
// does not fail, because nothing here can make a callee drop a closure it
// stored. An invocation in that window is revoked, not a use after free, and
// the context is not freed until the callee lets go. See the C2b record in
// docs/specs.
//
// Generated bindings still refuse an escaping closure parameter: this package
// is the runtime layer, and widening the generator is a later slice.
package swiftclosure
