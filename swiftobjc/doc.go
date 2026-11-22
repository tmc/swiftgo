// Package swiftobjc provides Objective-C runtime interop for Swift @objc
// declarations on darwin/arm64 with CGO_ENABLED=0.
//
// A Swift declaration marked @objc exposes two entry points: a Swift mangled
// symbol taking its receiver in x20, and an Objective-C method reached through
// objc_msgSend with the receiver in x0 and the selector in x1. The two calling
// conventions are not interchangeable. A Swift class's Objective-C class object
// and its Swift type metadata share the same pointer, so an instance returned
// by a Swift allocating initializer can be used directly as an Objective-C
// message receiver.
//
// # Message dispatch
//
// [Plan] describes an Objective-C message send by class name, selector name,
// argument count (up to six integer-class arguments in x2..x7), and whether a
// result is returned. [Plan.Resolve] validates selector arity and resolves the
// class and selector; [Plan.Send] invokes objc_msgSend. Pure-Go naming helpers
// ([SwiftClassName], [ObjCProtocolName], and [SelectorName]) derive the
// Objective-C spellings that Swift infers for @objc declarations without an
// explicit @objc(...) name.
//
// # Go-realized delegates
//
// [DelegatePlan] dynamically registers an NSObject subclass implementing one
// or more Objective-C methods (0 to 3 explicit integer-class arguments) and
// optionally declaring conformance to an @objc protocol. [DelegatePlan.Realize]
// returns an owned [*Delegate] instance that Swift or Objective-C code can
// invoke; call [Delegate.Close] to remove the instance from the dispatch table
// and release its Objective-C reference. Panics in Go [Impl] callbacks are
// contained and return zero so Go panics never unwind through Objective-C or
// Swift frames.
//
// # Objective-C blocks
//
// [LendIntBlock] allocates a heap-resident Objective-C block wrapping a Go
// func(int) int with reference-counted lifetime. Call [IntBlock.Close] to
// revoke the block and release this package's reference. If Objective-C or
// Swift still holds a copy after Close, subsequent invocations are safely
// revoked (returning zero and recording [ErrBlockRevoked] on [IntBlock.Err])
// until the runtime frees the block and runs the dispose hook
// ([IntBlock.Disposed]).
//
// # Platforms
//
// Pure-Go naming and plan types ([SwiftClassName], [ObjCProtocolName],
// [SelectorName], [Plan], [Method], [Method.Encoding], and [DelegatePlan])
// work on all platforms. Runtime dispatch, delegate realization, and blocks
// require darwin/arm64; on other platforms this package compiles cleanly with
// fail-closed stubs that return an unsupported-platform error.
package swiftobjc
