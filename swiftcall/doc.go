// Package swiftcall provides a low-level calling convention translation
// between Go and Swift on darwin/arm64.
//
// The package uses an assembly trampoline (swiftcall_darwin_arm64.s)
// executing on the g0 stack via runtime.cgocall to safely transition
// between Go and Swift.
//
// The assembly trampoline handles assigning the self pointer to the x20
// register and zeroing the x21 register (used by Swift for error returns).
//
// # Only the general-purpose registers are handled
//
// The trampoline moves up to seven argument words into x0 through x6, self
// into x20, the indirect result address into x8, and zeroes x21. On return it
// reads x0, x1, x2 and x21. It touches nothing else. So the calling path
// carries integers, pointers and other word-sized values, and nothing more.
//
// It does not touch v0 through v7. A Float, a Double, a CGFloat or a SIMD
// vector travels in those registers, so such an argument would arrive as
// whatever the register last held, and such a result would never be read.
// The failure is silent: the call returns a plausible number rather than
// faulting.
//
// It does not touch x22, the async task context. An async Swift function
// called through this path runs with no task context and does not suspend
// where the caller expects.
//
// These shapes are refused before they reach here.
// [github.com/tmc/swiftgo/swiftinterface.Classify] gives a declaration naming
// a float or vector type, in a parameter or a result, the verdict
// VerdictUnsupportedType, and an async or actor-isolated declaration the
// verdict VerdictAsync or VerdictActorIsolated. Only VerdictDirect and
// VerdictStub are bound. A caller reaching Call directly, without that
// classification, gets no such refusal.
//
// # Argument lifetimes are the caller's responsibility
//
// Arguments arrive as uintptr, which the garbage collector does not treat as
// a pointer. Call pins the argument block itself, but pinning a block of
// uintptr says nothing about the memory those words address: the collector
// cannot see through a uintptr to its referent. It follows that swiftcall
// cannot keep any argument alive, cannot keep any argument at a fixed
// address, and offers no guarantee about Go memory reached through an
// argument.
//
// A caller passing the address of Go memory must therefore, for the duration
// of the call, keep the object reachable with [runtime.KeepAlive] placed
// after the call returns, and hold its address fixed with a [runtime.Pinner].
// Pinning is what actually matters, and [runtime.KeepAlive] alone is not
// enough: Go memory that has not escaped may live on the goroutine stack, and
// a stack can be moved. Pinning also forces the object onto the heap, which
// is what makes its address stable. This applies equally to memory Swift only
// reads and to memory Swift writes into.
//
// Pointers into memory Swift owns need none of this.
package swiftcall
