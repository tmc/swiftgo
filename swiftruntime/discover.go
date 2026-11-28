package swiftruntime

// A ConformanceRecord describes a concrete non-generic protocol conformance
// discovered in a loaded image's Swift protocol-conformance section
// (__TEXT,__swift5_proto on Darwin).
type ConformanceRecord struct {
	// Type is the conforming Swift type's runtime metadata.
	Type Type
	// WitnessTable is the runtime protocol witness table for Type's
	// conformance to the queried protocol.
	WitnessTable uintptr
	// Name is the nominal type's unqualified name from its type descriptor.
	Name string
}
