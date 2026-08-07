// Package swiftmangle provides utilities for mangling and demangling
// Swift 5 ABI symbols (prefixed with "$s").
//
// Metadata symbols encode the nominal kind, so the manglers take it as a
// parameter: swiftinterface.Decl.Kind is the source. The demangler drops the
// kind, so a mangle-demangle round trip cannot catch a wrong one; only
// resolving the symbol against a real image can.
//
// Identifiers holding characters that cannot appear in a symbol - non-ASCII
// scalars, but also ASCII outside [$_A-Za-z0-9] - are punycoded. Swift's
// punycode is a variant of RFC 3492; see punycode.go for the differences.
// Invalid UTF-8 is refused.
package swiftmangle
