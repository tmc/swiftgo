// Package swiftruntime queries the Swift runtime for type metadata, value
// witness tables, protocol conformances, generic instantiations, and demangled
// names.
//
// A [Runtime] is a loaded libswiftCore. From one, callers resolve a [Type]
// from a mangled name, metadata symbol, Objective-C class, opaque descriptor,
// tuple element list ([Runtime.TupleType]), or generic metadata accessor
// ([Runtime.InstantiateGeneric], [Runtime.OptionalType]); resolve a [Protocol]
// from its descriptor symbol or address ([ProtocolFromPointer]); and look up
// protocol witness tables ([Type.WitnessTable], [Type.Conformance],
// [Type.Conforms]), including conditional conformances instantiated on demand
// by the Swift runtime.
//
//	rt, err := swiftruntime.Open()
//	t, err := rt.TypeByMangledName("Si")            // Swift.Int
//	p, err := rt.ProtocolBySymbol("$sSHMp")         // Swift.Hashable
//	wt, err := t.WitnessTable(p)
//
// Value Witness Table (VWT) operations drive value layout ([Type.Layout],
// [Type.FieldOffsets], [Type.TupleElementOffsets]), copying, moving,
// destruction, and enum/Optional tag inspection and construction without
// assuming Go struct layouts:
//
//   - Single-payload enums and Optional<T>: [Runtime.OptionalType] (via
//     $sSqMa), [Runtime.NewOptionalSome], [Runtime.NewOptionalSomeTake],
//     [Runtime.NewOptionalNone], [Type.SinglePayloadTag],
//     [Type.StoreSinglePayloadTag], and [ManagedValue.OptionalIsSome],
//     [ManagedValue.OptionalCopy], and [ManagedValue.OptionalTake].
//   - General and multi-payload enums: [Type.HasEnumWitnesses], [Type.EnumTag],
//     [Type.ProjectEnumData], [Type.InjectEnumTag], [EnumCaseTag],
//     [NewEnumEmpty], [NewEnumPayload], [NewEnumPayloadTake], and
//     [ManagedValue.EnumTag], [ManagedValue.ProjectEnumData],
//     [ManagedValue.InjectEnumTag], [ManagedValue.CopyEnumPayload], and
//     [ManagedValue.TakeEnumPayload].
//
// [ManagedValue] owns a pinned, alignment-honoring buffer and tracks
// initialization and in-place enum projection state so [ManagedValue.Destroy]
// always invokes the matching destroy witness before unpinning.
//
// Conformance is answered by swift_conformsToProtocol2 (falling back to
// swift_conformsToProtocol), which consults the conformance records of every
// image loaded into this process. A conformance declared by an unloaded
// framework is reported as absent until [Runtime.Load] maps it.
//
// Demangling uses [Runtime.Demangle], which calls libswiftCore's own demangler
// and needs no installed toolchain or subprocess discovery. For simplified
// names, module names, or Swift calling-convention checks via the toolchain's
// libswiftDemangle, use package swiftruntime/demangle.
//
// A Runtime serializes calls into libswiftCore. Metadata pointers are
// process-global and permanent, so a Type or Protocol stays valid for the
// life of the process; both are inert values that carry no ownership.
//
// The libswiftCore mirror layer (the function table and metadata kind
// constants) lives in libswift.hand.go; keep it free of logic.
package swiftruntime
