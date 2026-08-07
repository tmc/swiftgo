// Package swiftgen turns classified declarations into a Go package that calls
// a Swift library's exported symbols directly.
//
// Generation is deliberately narrow. A declaration is bound only when it is a
// top-level function whose verdict is [swiftinterface.VerdictDirect], whose
// parameters and result are types this package can lower, whose symbol
// [swiftmangle.MangleFunc] can spell, and whose symbol resolves against the
// real library at generation time. Every other declaration is refused, and the
// refusal is written into the generated source as a comment naming the reason.
// Nothing is emitted for it.
//
// The symbol probe is the gate of record. A mangled symbol is a candidate, and
// the specification's section 3.2 is the reason: a wrong ABI decision returns a
// plausible integer rather than faulting, so "it looked like a symbol" is not
// evidence. Generate refuses to run without a [Generator.Probe].
package swiftgen
