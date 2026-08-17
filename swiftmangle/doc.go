// Package swiftmangle provides utilities for mangling and demangling
// Swift 5 ABI symbols (prefixed with "$s").
//
// Metadata symbols encode the nominal kind, so the manglers take it as a
// parameter: swiftinterface.Decl.Kind is the source. The demangler drops the
// kind, so a mangle-demangle round trip cannot catch a wrong one; only
// resolving the symbol against a real image can.
//
// Every mangler here takes the module as an explicit input, and the module it
// takes is the one the declaration mangles in. That is not always the module
// whose .swiftinterface declares it: @_originallyDefinedIn(module:) separates
// the declaring module, the mangling module and the shipping library into three
// independent facts. Nothing in this package infers any of them, because a
// mangling module inferred from the file a declaration was read from produces a
// well-formed symbol that dlsym answers with a null and no error. See
// [Func.Module] and docs/specs/coreai-feasibility-2026-08-17.md.
//
// Identifiers holding characters that cannot appear in a symbol - non-ASCII
// scalars, but also ASCII outside [$_A-Za-z0-9] - are punycoded. Swift's
// punycode is a variant of RFC 3492; see punycode.go for the differences.
// Invalid UTF-8 is refused.
package swiftmangle
