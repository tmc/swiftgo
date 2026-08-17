// Package swiftopaque calls Swift functions whose result is an opaque type.
//
// A function declared to return "some P" does not name its result. The
// underlying type is fixed at compile time and recorded in an opaque type
// descriptor the compiler emits beside the function; at run time the caller
// recovers it from that descriptor and from nothing else. The protocol in the
// signature says only which requirements the value satisfies, so a caller that
// reasoned from the spelling would answer a question the spelling does not ask.
//
// This is not type erasure. An erasing box — SwiftUI.AnyView, or the fixture's
// T2bxAnyValue — is an ordinary nominal struct holding a retained reference,
// and its child's type is genuinely unknown: there is no descriptor to read and
// no metadata word to recover. The two are different mechanisms and this
// package covers only the first.
//
// The call itself is an indirect return. An opaque result travels through the
// indirect-result register into a buffer the caller allocates from the
// underlying type's value witness table, whatever that type's size — measured
// on eight-byte and forty-byte underlying types alike. What the value witness
// table decides is the buffer's size and alignment and how the value is
// destroyed, not whether the return is indirect.
package swiftopaque
