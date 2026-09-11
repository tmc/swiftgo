// Package swiftgo is the root of a Go implementation of a narrow, measured
// subset of the Swift ABI on macOS arm64. It declares no API of its own.
//
// Calls run from Go to exported Swift symbols through purego and hand-written
// Go assembly. No compiled Swift shim is permitted on the call path.
//
// The stack lives in the subdirectories:
//
//	swiftcall       register, stack, self, indirect-result, and error-register calls
//	swiftruntime    metadata, value witnesses, conformances, and owned values
//	swiftinterface  .swiftinterface parsing and refusal classification
//	swiftmangle     symbol mangling and demangling
//	swiftgen        generation plus Swift differential tests
//	swiftui         the separately gated direct-call SwiftUI product
//
// Command swiftgo drives them; see cmd/swiftgo.
//
// TestRelease, in this directory, is the release gate. It asserts what the rest
// of the suite cannot assert about itself: that the named clause tests still
// exist, that the runtime matrix validates, and that no binary is staged.
package swiftgo
