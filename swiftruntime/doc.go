// Package swiftruntime queries the Swift runtime for type metadata, value
// witness tables, protocol conformances, generic instantiations, thrown errors,
// and demangled names.
//
// # Runtime, Types, and Conformances
//
// A [Runtime] represents a loaded libswiftCore image. Call [Open] to bind the
// system runtime or [OpenPath] for an explicit library path, and call
// [Runtime.Close] when done. Importing swiftruntime performs no dynamic loading
// or runtime work ([OpenCount] reports the process-wide open count).
//
// From a [Runtime], callers resolve a [Type] from a mangled name
// ([Runtime.TypeByMangledName]), metadata symbol ([Runtime.TypeBySymbol]),
// raw pointer ([Runtime.TypeFromPointer]), Objective-C class
// ([Runtime.TypeForObjCClass]), dynamic class instance ([Runtime.ObjectType]),
// opaque type descriptor ([Runtime.OpaqueType]), tuple element list
// ([Runtime.TupleType]), or generic metadata accessor
// ([Runtime.InstantiateGeneric], [Runtime.OptionalType]); resolve a [Protocol]
// from its descriptor symbol ([Runtime.ProtocolBySymbol]) or address
// ([ProtocolFromPointer]); and query protocol conformances
// ([Type.WitnessTable], [Type.Conformance], [Type.Conforms]), including
// conditional conformances instantiated on demand by the Swift runtime.
//
//	rt, err := swiftruntime.Open()
//	t, err := rt.TypeByMangledName("Si")    // Swift.Int
//	p, err := rt.ProtocolBySymbol("$sSHMp") // Swift.Hashable
//	wt, err := t.WitnessTable(p)
//
// Conformance queries call swift_conformsToProtocol2 (falling back to
// swift_conformsToProtocol), consulting every image loaded into the process. A
// conformance declared by an unloaded framework is reported as absent
// ([ErrNoConformance]) until [Runtime.Load] maps that image.
//
// # Value Witness Tables and Owned Values
//
// Value Witness Table ([VWT]) operations drive layout inspection
// ([Type.VWT], [Type.Layout], [Type.FieldOffsets], [Type.TupleElementOffsets]),
// value copying ([Type.Copy]), moving ([Type.Take]), destruction
// ([Type.Destroy]), and enum/Optional tag handling without assuming Go struct
// layouts:
//
//   - Single-payload enums and Optional<T>: [Runtime.OptionalType],
//     [Runtime.NewOptionalSome], [Runtime.NewOptionalSomeTake],
//     [Runtime.NewOptionalNone], [Type.SinglePayloadTag],
//     [Type.StoreSinglePayloadTag], [Type.OptionalPayload],
//     [ManagedValue.OptionalIsSome], [ManagedValue.OptionalCopy], and
//     [ManagedValue.OptionalTake].
//   - General and multi-payload enums: [Type.HasEnumWitnesses], [Type.EnumTag],
//     [Type.ProjectEnumData], [Type.InjectEnumTag], [EnumCaseTag],
//     [NewEnumEmpty], [NewEnumPayload], [NewEnumPayloadTake],
//     [ManagedValue.EnumTag], [ManagedValue.ProjectEnumData],
//     [ManagedValue.InjectEnumTag], [ManagedValue.CopyEnumPayload], and
//     [ManagedValue.TakeEnumPayload].
//   - Standard library iterators: [Runtime.IteratorProtocolWitness] and
//     [IteratorWitness].
//
// [ManagedValue] owns a pinned, alignment-honoring Go buffer and tracks
// initialization and in-place enum projection state so [ManagedValue.Destroy]
// always invokes the matching destroy witness before unpinning. Use
// [ManagedValue.Disown] after handing ownership to Swift and
// [ManagedValue.Discard] for uninitialized cleanup paths.
//
// # Errors, Reference Counting, and Concurrency
//
// [ExtractError] inspects a thrown Swift error pointer without consuming the
// caller's +1 ownership and returns a [*SwiftError] carrying type name,
// NSError domain/code/description, and any underlying error chain; callers
// still release the error box once with [Runtime.ErrorRelease]. Class and heap
// object references are managed with [Runtime.Retain], [Runtime.Release], and
// [Runtime.RetainCount]. [WithAutoreleasePool] runs a callback on a locked OS
// thread inside an Objective-C autorelease pool. [OpenConcurrency] resolves
// libswift_Concurrency entry points into a [Concurrency] handle.
//
// # Demangling
//
// [Runtime.Demangle] calls libswiftCore's built-in demangler and requires no
// installed toolchain or subprocesses, keeping core swiftruntime free of
// os/exec. For simplified names, module names, or Swift calling-convention
// checks via the toolchain's libswiftDemangle, use package
// [github.com/tmc/swiftgo/swiftruntime/demangle].
//
// # Concurrency and Platform Support
//
// A [Runtime] serializes calls into libswiftCore and is safe for concurrent
// use. Metadata pointers are process-global and permanent, so a [Type] or
// [Protocol] is an inert value carrying no ownership; callers must not use
// values derived from a [Runtime] after [Runtime.Close].
//
// All features are supported on darwin/arm64. On darwin/amd64, core metadata,
// VWT, conformance, generic instantiation, tuple, and demangling operations
// are supported via register-only calls, while [WithAutoreleasePool] returns
// an error, [ExtractError] records only [SwiftError.Ptr], and
// [IteratorWitness] is unavailable.
package swiftruntime
