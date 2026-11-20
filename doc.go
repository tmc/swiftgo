// Package swiftgo is a pure-Go Swift ABI interop runtime library for macOS
// arm64 (the Swift counterpart to github.com/tmc/apple/objc).
//
// Calls run from Go directly to exported Swift symbols with CGO_ENABLED=0
// through purego and hand-written Go assembly. No compiled Swift shim, bridge
// library, or cgo is required on the call path.
//
// Importing swiftgo performs no dynamic loading and starts no runtime work.
// Call [Open] to bind a dynamic library handle explicitly, [Library.Bind] or
// [Library.Resolve] to look up symbols scoped to that image, and
// [Library.NewValue] or [Library.Adopt] to tie owned Swift values to the
// handle's lifetime. Closing a [Library] bumps its generation so subsequent
// operations on the library, any [BoundPlan], or any [Value] obtained from it
// fail with [ErrClosed] before entering Swift. Passing a [Value] created by
// one [Library] to another fails with [ErrForeignLibrary].
//
// Lower-level runtime packages live in subdirectories:
//
//	swiftcall         register, stack, self, indirect-result, async, and error calls
//	swiftasync        async, async throws, actor, and @MainActor call orchestration
//	swiftruntime      type metadata, value witnesses, conformances, and owned values
//	swiftclosure      Go callbacks passed across the Swift closure ABI
//	swiftobjc         Objective-C bridging and @objc protocol objects
//	swiftarray        Swift.Array allocation, inspection, copy, take, and release
//	swiftstring       Swift.String UTF-8 construction, extraction, and release
//	swifthashed       Swift.Dictionary and Swift.Set construction and release
//	swiftkeypath      Swift key path inspection and invocation
//	swiftmainloop     macOS main-thread / main-actor dispatch helpers
//	swiftdispatch     direct, dispatch-thunk, and protocol-witness invocation
//	swiftopaque       opaque (some Protocol) return value handling
//	swiftexistential  existential container construction and unboxing
//
// Bindings generation, .swiftinterface parsing, and symbol mangling live in
// github.com/tmc/swiftgen.
package swiftgo
