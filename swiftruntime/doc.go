// Package swiftruntime queries the Swift runtime for type metadata,
// protocol conformances, and demangled names.
//
// It is a small, standalone experiment in the shape of [clanglayout]: a
// zero-dependency binding to a vendor library, with the mirror layer kept apart from
// the logic. A Runtime is a loaded libswiftCore. From one, callers resolve a
// [Type] from a mangled name or an Objective-C class, resolve a [Protocol]
// from its descriptor symbol, and ask whether the type conforms.
//
//	rt, err := swiftruntime.Open()
//	t, err := rt.TypeByMangledName("Si")            // Swift.Int
//	p, err := rt.ProtocolBySymbol("$sSHMp")         // Swift.Hashable
//	ok := t.Conforms(p)
//
// Conformance is answered by swift_conformsToProtocol, which consults the
// conformance records of every image loaded into this process. A conformance
// declared by a framework that is not loaded is reported as absent; call
// [Runtime.Load] first to make it visible.
//
// Demangling has two independent implementations. [Runtime.Demangle] uses
// libswiftCore's own demangler and needs no toolchain. [Demangler] uses the
// toolchain's libswiftDemangle, which additionally reports the simplified
// name and the module name.
//
// A Runtime serializes calls into libswiftCore. Metadata pointers are
// process-global and permanent, so a Type or Protocol stays valid for the
// life of the process; both are inert values that carry no ownership.
//
// The libswiftCore mirror layer (the function table and metadata kind
// constants) lives in libswift.hand.go; keep it free of logic.
//
// [clanglayout]: github.com/tmc/appledocs/internal/clanglayout
package swiftruntime
