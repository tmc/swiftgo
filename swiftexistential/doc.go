// Package swiftexistential builds, reads and destroys Swift opaque
// existential containers: values of protocol type.
//
// A container is forty bytes on darwin/arm64 — a twenty-four byte inline
// buffer, the payload's type metadata, and one protocol witness table. Whether
// the payload lives in that buffer or in a separately allocated box the first
// word points at is decided by the payload's value witness table at run time,
// not by its size. [Value.Boxed] reports the runtime's answer and [Value.Payload]
// applies it; neither compares a size against a threshold, because two values
// of the same size land on opposite sides.
//
// Ownership follows the existential type's own value witnesses. A container
// obtained from Swift is owned by the caller and must be destroyed exactly
// once, with [Value.Destroy]. A copy is a second owned container that must be
// destroyed too, and a take moves the one obligation rather than duplicating
// it. Getting this wrong is silent in both directions: a leak returns every
// correct answer, and an over-release faults only sometimes.
//
// The zero value of every type here is not usable; call [NewBuilder] or
// [NewBuilderForProtocol]. Callers can receive containers written by Swift into
// [Builder.New], construct them from Go values with [Builder.Pack], inspect
// their ABI words with [Value.Words], and copy payloads out with [Value.Unpack].
package swiftexistential
