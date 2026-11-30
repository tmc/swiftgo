package swiftruntime

// A ConformanceRecord describes a concrete non-generic protocol conformance
// discovered in a loaded image's Swift protocol-conformance section
// (__TEXT,__swift5_proto on Darwin).
type ConformanceRecord struct {
	// Type is the conforming Swift type's runtime metadata.
	Type Type
	// Protocol is the protocol handle the type conforms to.
	Protocol Protocol
	// WitnessTable is the runtime protocol witness table for Type's
	// conformance to Protocol.
	WitnessTable uintptr
	// Name is the nominal type's unqualified name from its type descriptor.
	Name string
	// ProtocolName is the protocol's unqualified name from its protocol
	// descriptor.
	ProtocolName string
}

// A DiscoveredType describes a nominal type (class, struct, or enum) discovered
// in a loaded image's Swift type-descriptor section (__TEXT,__swift5_types on
// Darwin).
type DiscoveredType struct {
	// Name is the nominal type's unqualified name from its type descriptor.
	Name string
	// Kind is the nominal type's metadata kind ([KindClass], [KindStruct], or
	// [KindEnum]).
	Kind Kind
	// Generic reports whether the type has generic parameters.
	Generic bool
	// Descriptor is the runtime address of the type's context descriptor.
	Descriptor uintptr
	// Type is the concrete type metadata for non-generic types, or the zero
	// Type for generic types.
	Type Type
}

// A DiscoveredProtocol describes a Swift protocol discovered in a loaded
// image's Swift protocol-descriptor section (__TEXT,__swift5_protos on Darwin).
type DiscoveredProtocol struct {
	// Name is the protocol's unqualified name from its protocol descriptor.
	Name string
	// Descriptor is the runtime address of the protocol descriptor.
	Descriptor uintptr
	// Protocol is the runtime protocol handle for Descriptor.
	Protocol Protocol
}

// A DiscoveredField describes a stored property or enum case in a
// [DiscoveredFieldDescriptor].
type DiscoveredField struct {
	// Name is the stored property or enum case name.
	Name string
	// MangledTypeName is the raw mangled type name from the field record, or
	// empty for payloadless enum cases.
	MangledTypeName string
	// Var reports whether the stored property is mutable.
	Var bool
	// IndirectCase reports whether the enum case is declared indirect.
	IndirectCase bool
}

// A DiscoveredFieldDescriptor describes the reflection field metadata for a
// nominal type in a loaded image's field-metadata section
// (__TEXT,__swift5_fieldmd on Darwin).
type DiscoveredFieldDescriptor struct {
	// MangledTypeName is the raw mangled name of the nominal type.
	MangledTypeName string
	// Superclass is the raw mangled name of the superclass, or empty if none.
	Superclass string
	// Kind is the Swift FieldDescriptorKind value (0=Struct, 1=Class, 2=Enum,
	// 3=MultiPayloadEnum, 4=Protocol, 5=ClassProtocol, 6=ObjCProtocol,
	// 7=ObjCClass).
	Kind uint16
	// Fields lists the stored properties or enum cases in declaration order.
	Fields []DiscoveredField
}

// A DiscoveredAssociatedType maps one associated type name to its substituted
// mangled type name in a [DiscoveredAssociatedTypeDescriptor].
type DiscoveredAssociatedType struct {
	// Name is the associated type's unqualified name (for example "Element").
	Name string
	// SubstitutedTypeName is the raw mangled name of the concrete type bound
	// to Name.
	SubstitutedTypeName string
}

// A DiscoveredAssociatedTypeDescriptor describes the associated-type bindings
// for one protocol conformance in a loaded image's __TEXT,__swift5_assocty
// section.
type DiscoveredAssociatedTypeDescriptor struct {
	// ConformingTypeName is the raw mangled name of the conforming type.
	ConformingTypeName string
	// ProtocolTypeName is the raw mangled name of the protocol.
	ProtocolTypeName string
	// AssociatedTypes lists the conformance's associated-type bindings in
	// section order.
	AssociatedTypes []DiscoveredAssociatedType
}
