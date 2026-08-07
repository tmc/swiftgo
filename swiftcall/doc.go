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
