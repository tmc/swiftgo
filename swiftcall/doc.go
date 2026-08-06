// Package swiftcall provides a low-level calling convention translation
// between Go and Swift on darwin/arm64.
//
// The package uses an assembly trampoline (swiftcall_darwin_arm64.s)
// executing on the g0 stack via runtime.cgocall to safely transition
// between Go and Swift. It uses runtime.Pinner to ensure that arguments
// are kept alive during the transition.
//
// The assembly trampoline handles assigning the self pointer to the x20
// register and zeroing the x21 register (used by Swift for error returns).
package swiftcall
