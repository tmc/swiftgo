// Package swiftgen turns classified declarations into a Go package that calls
// a Swift library's exported symbols directly.
//
// Generation is deliberately narrow. It binds measured top-level scalar
// functions and selected owning nominal receivers, methods, and property
// accessors. Each candidate must have types this package can lower, a symbol
// [swiftmangle] can spell, and a symbol that resolves against the real library
// at generation time. Refused declarations are written into the generated
// source as comments naming the reason; no call is emitted for them. The
// completion roadmap tracks the separate gate that accounts for every input
// declaration exactly once.
//
// The symbol probe is the gate of record. A mangled symbol is a candidate, and
// the specification's section 3.2 is the reason: a wrong ABI decision returns a
// plausible integer rather than faulting, so "it looked like a symbol" is not
// evidence. Generate refuses to run without a [Generator.Probe].
package swiftgen
