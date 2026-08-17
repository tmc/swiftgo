// Package swiftdispatch reaches a Swift entry point by the route the compiler
// left for it, rather than by the route its declaration looks like it should
// have.
//
// A Swift member is reached one of three ways, and which one is a property of
// the symbol table, not of the spelling:
//
//   - Direct. The mangled symbol is exported and calling it is correct. Only a
//     final member of a class, and a member of a struct or enum, has one.
//   - Thunk. Under -enable-library-evolution the compiler emits a dispatch
//     thunk, <mangled>Tj, for every non-final class member — whether or not the
//     class is declared open, and whether or not any override exists — and
//     emits the direct body as a local symbol. Calling that local body on a
//     subclass returns the superclass's answer, with no fault and no
//     diagnostic, so the thunk is not an optimisation to skip.
//   - Witness. A protocol requirement exports a dispatch thunk and a method
//     descriptor and no direct entry at all; every conformance's witness is a
//     local symbol. The entry point is a word read out of the conforming type's
//     witness table.
//
// [Resolve] answers the first two from the symbol table. [Protocol] and
// [Conformance] answer the third.
//
// # The witness table index
//
// A witness table is positional and its positions are grouped: inherited
// protocol conformances, then associated conformances, then associated types,
// then the value requirements. A requirement's printed position in a
// .swiftinterface is therefore not its slot, and a slot moves when the
// protocol's owner inserts a requirement ahead of it — for a client binary
// that was compiled before the insertion. So no index is ever written down
// here. [Protocol.Slot] computes it at run time as
//
//	(<requirement>Tq - <protocol>TL) / 8
//
// from two symbols resolved out of the loaded image. The requirements base
// descriptor TL is emitted already biased by one entry, so no first-requirement
// offset is added.
//
// The printed requirement order is still retained, by swiftinterface, and this
// package refuses a protocol whose printed order swiftinterface could not
// recover. It is retained as a source fact and as the input to that refusal,
// never as an index.
//
// # The hidden arguments
//
// A witness has convention(witness_method): self is in the swiftself register,
// and Self type metadata and the Self witness table are ordinary arguments
// appended after every formal argument. They are not in fixed registers. Their
// placement is a function of how many integer-class registers the formals took,
// so they move with arity and they spill to the stack. [Conformance.Call]
// appends them and lets [swiftcall.Invoke] place them.
//
// # Platform
//
// darwin/arm64. Every claim above was measured there and nowhere else.
package swiftdispatch
