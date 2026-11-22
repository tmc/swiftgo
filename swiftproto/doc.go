// Package swiftproto synthesizes Swift nominal struct types and registers
// resilient protocol conformances at run time without cgo or Swift source
// compilation.
//
// It is framework-agnostic: callers supply [swiftruntime.Type] values,
// [swiftruntime.Protocol] descriptors, and protocol requirement descriptor
// addresses obtained from any loaded Swift library or framework.
//
// # Synthesizing Struct Types
//
// [DefineStruct] allocates a complete Swift nominal struct in static memory:
// module context descriptor, struct descriptor, field descriptor, composite
// value witness table, and full struct metadata with a field-offset vector.
// The resulting [*StructType] exposes a real [swiftruntime.Type] that works
// with [swiftruntime.NewManagedValue], [swiftruntime.Type.FieldOffsets],
// [swiftruntime.Runtime.TupleType], [swiftruntime.Runtime.OptionalType],
// existential packing, and Swift runtime reflection (Mirror).
//
// Field layouts follow Swift's natural alignment rules. Value witness
// operations (copy, assign, take, destroy, buffer copy, and single-payload
// enum tagging) delegate to each non-trivial field's own value witness table
// so structs holding reference-counted or composite Swift fields participate
// safely in ARC and value semantics.
//
// # Registering Resilient Protocol Conformances
//
// [RegisterConformance] builds a resilient ProtocolConformanceDescriptor and
// registers it with libswiftCore's swift_registerProtocolConformances. Using
// resilient witness entries lets Swift populate protocol extension default
// implementations automatically and insulates callers from witness-table slot
// reordering across OS releases.
//
// Three kinds of resilient witness entries are supported:
//
//   - [MethodWitness] and [MethodWitnessWithFallback] bind Go callbacks to
//     method, getter, setter, or initializer requirement descriptors ("Tq"
//     symbols) through arm64 swiftcc assembly trampolines that capture x0..x7,
//     d0..d7, x8 (indirect result), x20 (self), and x21 (swifterror) in a
//     [Frame]. [ReadBytes] and [WriteBytes] read and write raw addresses from
//     [Frame.Self] or [Frame.Ret] safely under -race and checkptr whether the
//     storage lives in Swift memory or a pinned Go buffer.
//   - [AssociatedTypeWitness], [AssociatedTypeMangledWitness], and
//     [AssociatedTypeSymbolicWitness] bind associated type requirement
//     descriptors ("Tl" symbols) to concrete types or symbolic type references.
//   - [AssociatedConformanceWitness] and [AssociatedConformanceFuncWitness]
//     bind associated conformance requirement descriptors ("Tn" symbols) to
//     protocol witness tables.
//
// # Memory Reachability, Lifetime, and Concurrency
//
// On darwin/arm64, Swift's metadata and conformance descriptors encode
// internal links and code addresses as signed 32-bit relative offsets
// (within ±2 GiB). All synthesized descriptors live in a fixed-size static
// package buffer placed near the binary's __TEXT segment, and all code
// targets use ABI0 assembly trampolines rather than Go function values or
// heap allocations, keeping relative offsets in range and immune to garbage
// collection and -cover instrumentation.
//
// Swift caches registered type metadata and protocol conformances globally for
// the lifetime of the process and cannot unload them. Synthesized descriptors
// therefore remain allocated for process lifetime. Calling [Conformance.Close]
// revokes the conformance's Go method callbacks so their closures and captured
// state can be garbage-collected; any subsequent invocation from Swift
// increments [Revoked], records [ErrRevoked] on [Conformance.Err], and runs
// the witness fallback (or zeroes return registers). Panics inside Go witness
// callbacks are recovered and recorded on [Conformance.Err] so they never
// unwind across a Swift stack frame.
//
// All methods on [*StructType] and [*Conformance] are safe for concurrent use.
//
// # Platform Support
//
// Runtime struct and conformance synthesis runs on darwin/arm64. On
// darwin/amd64 the package compiles and all constructors fail closed with
// [ErrUnsupported]. Non-Darwin targets fail at compile time via swiftcall's
// platform guard.
package swiftproto
