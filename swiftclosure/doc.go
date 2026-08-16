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
// Only nonescaping closures are lent. A nonescaping callee neither retains
// nor releases the context, so the context word need not be a Swift heap box
// and this package passes an integer token that is never a Go pointer. An
// escaping closure is retained by the callee and is refused: see the C1a
// record in docs/specs.
package swiftclosure
