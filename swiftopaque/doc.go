// Package swiftopaque resolves and invokes Swift functions whose return type is
// an opaque type ("some P").
//
// # Opaque Types vs. Type Erasure
//
// A Swift function returning "some P" fixes a single underlying concrete type
// at compile time and records it in an opaque type descriptor emitted beside
// the function symbol ([DescriptorSymbol]). At run time, the caller recovers
// the concrete metadata from that descriptor via [Function.Underlying]. The
// protocol written in the signature states only which requirements the result
// satisfies and cannot predict the result's concrete layout.
//
// This mechanism is distinct from type erasure: an erasing wrapper such as
// SwiftUI.AnyView is an ordinary nominal struct holding an internal reference,
// with no opaque type descriptor to query. This package handles opaque return
// types only.
//
// # Calling Convention and Ownership
//
// An opaque return value always travels through the indirect-result register
// into a caller-allocated buffer sized and aligned from the underlying type's
// value witness table, regardless of whether the concrete type is small or
// large.
//
// Use [Open] to bind a [Function] and its opaque descriptor from a [Resolver]
// (such as [*swiftcall.Image] or [*swiftruntime.Runtime]), [Arguments] to
// assemble trailing generic type-metadata and witness-table arguments in ABI
// order, and [Function.Call] (or [Function.New] with [Value.SetInitialized]
// for custom call plans) to obtain an owned [*Value]. Call [Call] to invoke a
// generic function taking that value using the same hidden-argument order
// produced by [Value.Arguments].
//
// Every owned [*Value] arrives at +1 and must be destroyed exactly once with
// [Value.Destroy].
//
// # Platform Support
//
// Package swiftopaque targets darwin/arm64.
package swiftopaque
