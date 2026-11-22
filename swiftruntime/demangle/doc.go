// Package demangle wraps the Swift toolchain's libswiftDemangle library.
//
// Unlike [github.com/tmc/swiftgo/swiftruntime.Runtime.Demangle], which uses
// libswiftCore's built-in demangler and requires no installed toolchain or
// subprocess discovery, a [Demangler] loads libswiftDemangle to report full
// names ([Demangler.Name]), simplified names ([Demangler.SimplifiedName]),
// module names ([Demangler.ModuleName]), and Swift calling-convention checks
// ([Demangler.IsSwiftSymbol]).
//
// Call [Open] to locate libswiftDemangle via the active toolchain (using xcrun
// on macOS), or [OpenPath] to load an explicit library path without spawning a
// subprocess. Call [Demangler.Close] when finished. Non-Swift inputs return an
// error wrapping [ErrNotSwiftSymbol].
package demangle
