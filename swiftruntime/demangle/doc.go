// Package demangle wraps the Swift toolchain's libswiftDemangle library.
//
// Unlike [github.com/tmc/swiftgo/swiftruntime.Runtime.Demangle], which uses
// libswiftCore's built-in demangler and requires no installed toolchain or
// subprocess discovery, a [Demangler] loads libswiftDemangle to report
// simplified names, module names, and Swift calling-convention checks.
//
// Call [Open] to locate libswiftDemangle via the active toolchain, or
// [OpenPath] to load an explicit library path without toolchain discovery.
package demangle
