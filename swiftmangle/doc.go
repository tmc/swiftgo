// Package swiftmangle provides utilities for mangling and demangling
// Swift 5 ABI symbols (prefixed with "$s").
//
// Metadata symbols encode the nominal kind, so the manglers take it as a
// parameter: swiftinterface.Decl.Kind is the source. The demangler drops the
// kind, so a mangle-demangle round trip cannot catch a wrong one; only
// resolving the symbol against a real image can.
//
// Non-ASCII identifiers require punycode, which is not implemented. They are
// refused with an error rather than mangled wrongly.
package swiftmangle
