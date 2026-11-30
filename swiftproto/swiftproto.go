package swiftproto

import (
	"errors"
	"fmt"
	"io"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

var _ io.Closer = (*Conformance)(nil)

// ErrUnsupported reports that runtime struct and protocol conformance synthesis
// is unavailable on the current platform (it requires darwin/arm64).
var ErrUnsupported = fmt.Errorf("swiftproto: %w", swiftcall.ErrUnsupportedPlatform)

// ErrRevoked is recorded on [Conformance.Err] when Swift invokes a method
// witness after [Conformance.Close] has revoked its Go handler.
var ErrRevoked = errors.New("swiftproto: protocol witness revoked")

// Field describes one stored property of a synthesized Swift struct.
type Field struct {
	// Name is the stored property name recorded in the Swift FieldDescriptor.
	// Must be non-empty and contain no NUL bytes.
	Name string

	// Type is the Swift runtime metadata of the field. It determines the
	// field's size, alignment, offset, and value-witness delegation.
	Type swiftruntime.Type

	// MangledType optionally overrides the mangled type name emitted into the
	// FieldDescriptor (for example, "Si" or "SaySSG"). When empty and
	// TypeDescriptor is zero, [DefineStruct] derives the FieldDescriptor entry
	// from Type automatically.
	MangledType string

	// TypeDescriptor optionally names the field's nominal type descriptor
	// address (a "...Mn" symbol) to emit an indirect symbolic reference
	// (\x02 <rel32 to GOT> + MangledType suffix) in the FieldDescriptor.
	// When non-zero, MangledType holds any trailing generic specialization
	// suffix (such as "ySiG") and may be empty for non-generic types.
	TypeDescriptor uintptr

	// ReadOnly marks the field as a Swift let property (FieldRecordFlags = 0)
	// instead of a mutable var property (FieldRecordFlags::IsVar = 2).
	ReadOnly bool
}

// StructSpec describes a Swift nominal struct to synthesize in static memory.
type StructSpec struct {
	// Module is the Swift module name recorded in the module context descriptor.
	// If empty, it defaults to "SwiftGo". Must contain no NUL bytes.
	Module string

	// Name is the unqualified Swift struct name (for example, "GoBox"). Must be
	// non-empty and contain no NUL bytes.
	Name string

	// Fields lists the struct's stored properties in declaration order.
	// An empty slice synthesizes a zero-sized struct (size 0, stride 1, align 1).
	Fields []Field
}

// Frame holds the arm64 swiftcc register set captured on entry to a method
// witness thunk and restored on exit back to Swift.
//
// On entry from Swift:
//   - Self (x20) holds the conforming value's address (indirect self, as used by
//     generic and existential protocol witness calls) or direct self value.
//   - Ret (x8) holds the indirect result buffer address when the requirement
//     returns an indirect or address-only value (such as an associated type).
//   - X[0..7] and F[0..7] hold integer/pointer and floating-point arguments,
//     followed in the trailing integer registers by Swift's hidden Self type
//     metadata and Self witness table pointers.
//   - Err (x21) holds the swifterror register. Non-throwing witnesses must
//     leave Err untouched so callee-saved x21 is preserved bit-for-bit;
//     throwing witnesses may write a +1 Swift error pointer into Err.
//
// On return to Swift, X[0..7], F[0..7], and Err are reloaded from Frame.
type Frame struct {
	X    [8]uintptr
	Ret  uintptr
	Self uintptr
	F    [8]uint64
	Err  uintptr
	slot uintptr
}

// WitnessKind identifies the role of a resilient witness entry in a
// [ConformanceSpec].
type WitnessKind uint8

const (
	// WitnessMethod binds a Go callback to a method, getter, setter, subscript,
	// or initializer requirement descriptor (symbol ending in "Tq").
	WitnessMethod WitnessKind = iota + 1

	// WitnessAssociatedType binds an associated type requirement descriptor
	// (symbol ending in "Tl") to a concrete Swift type or symbolic reference.
	WitnessAssociatedType

	// WitnessAssociatedConformance binds an associated conformance requirement
	// descriptor (symbol ending in "Tn") to a protocol witness table.
	WitnessAssociatedConformance

	// WitnessBaseProtocol binds an inherited base-protocol requirement
	// descriptor (symbol ending in "Tb") to the conforming type's base
	// protocol witness table.
	WitnessBaseProtocol
)

// Witness describes one resilient witness entry in a [ConformanceSpec].
// Prefer the typed constructors ([MethodWitness], [MethodWitnessWithFallback],
// [AssociatedTypeWitness], [AssociatedTypeMangledWitness],
// [AssociatedTypeSymbolicWitness], [AssociatedConformanceWitness], and
// [AssociatedConformanceFuncWitness]).
type Witness struct {
	Kind WitnessKind

	// Requirement is the address of the target protocol requirement descriptor
	// (for example, a "Tq", "Tl", or "Tn" symbol from the protocol's library).
	Requirement uintptr

	// Handler is invoked for [WitnessMethod] entries.
	Handler func(*Frame)

	// Fallback is optionally invoked for [WitnessMethod] entries when Handler
	// panics or has been revoked by [Conformance.Close]. It must not capture
	// short-lived user state that should be reclaimed on Close.
	Fallback func(*Frame)

	// AssociatedType is the concrete Swift type for [WitnessAssociatedType]
	// when neither MangledType nor TypeDescriptor is set.
	AssociatedType swiftruntime.Type

	// MangledType is the mangled type name (or generic suffix when
	// TypeDescriptor is set) for [WitnessAssociatedType].
	MangledType string

	// TypeDescriptor is an optional nominal type descriptor address ("...Mn")
	// for [WitnessAssociatedType], emitted as an indirect symbolic reference.
	TypeDescriptor uintptr

	// WitnessTable is a static protocol witness table pointer for
	// [WitnessAssociatedConformance].
	WitnessTable uintptr

	// AssociatedConformanceFunc is an optional dynamic lookup callback for
	// [WitnessAssociatedConformance] when WitnessTable is zero. It receives
	// (assocTypeMeta, selfMeta, selfPWT) and returns a protocol witness table
	// pointer.
	AssociatedConformanceFunc func(assocMeta, selfMeta, selfPWT uintptr) uintptr
}

// MethodWitness returns a [Witness] binding fn to the method, getter, setter,
// subscript, or initializer requirement descriptor at reqAddr.
func MethodWitness(reqAddr uintptr, fn func(*Frame)) Witness {
	return Witness{
		Kind:        WitnessMethod,
		Requirement: reqAddr,
		Handler:     fn,
	}
}

// MethodWitnessWithFallback returns a [Witness] like [MethodWitness] with a
// fallback callback run if fn panics or is invoked after [Conformance.Close].
func MethodWitnessWithFallback(reqAddr uintptr, fn, fallback func(*Frame)) Witness {
	return Witness{
		Kind:        WitnessMethod,
		Requirement: reqAddr,
		Handler:     fn,
		Fallback:    fallback,
	}
}

// AssociatedTypeWitness returns a [Witness] binding the associated type
// requirement descriptor at reqAddr to typ.
func AssociatedTypeWitness(reqAddr uintptr, typ swiftruntime.Type) Witness {
	return Witness{
		Kind:           WitnessAssociatedType,
		Requirement:    reqAddr,
		AssociatedType: typ,
	}
}

// AssociatedTypeMangledWitness returns a [Witness] binding the associated type
// requirement descriptor at reqAddr to a Swift mangled type name (such as "Si"
// or "SaySSG").
func AssociatedTypeMangledWitness(reqAddr uintptr, mangled string) Witness {
	return Witness{
		Kind:        WitnessAssociatedType,
		Requirement: reqAddr,
		MangledType: mangled,
	}
}

// AssociatedTypeSymbolicWitness returns a [Witness] binding the associated
// type requirement descriptor at reqAddr to an indirect symbolic reference
// targeting nominalDescAddr (a "...Mn" symbol) with an optional trailing
// generic specialization suffix (such as "ySiG").
func AssociatedTypeSymbolicWitness(reqAddr, nominalDescAddr uintptr, genericSuffix string) Witness {
	return Witness{
		Kind:           WitnessAssociatedType,
		Requirement:    reqAddr,
		TypeDescriptor: nominalDescAddr,
		MangledType:    genericSuffix,
	}
}

// AssociatedConformanceWitness returns a [Witness] binding the associated
// conformance requirement descriptor at reqAddr to the protocol witness table
// witnessTable.
func AssociatedConformanceWitness(reqAddr, witnessTable uintptr) Witness {
	return Witness{
		Kind:         WitnessAssociatedConformance,
		Requirement:  reqAddr,
		WitnessTable: witnessTable,
	}
}

// AssociatedConformanceFuncWitness returns a [Witness] binding the associated
// conformance requirement descriptor at reqAddr to a dynamic Go lookup
// function.
func AssociatedConformanceFuncWitness(reqAddr uintptr, fn func(assocMeta, selfMeta, selfPWT uintptr) uintptr) Witness {
	return Witness{
		Kind:                      WitnessAssociatedConformance,
		Requirement:               reqAddr,
		AssociatedConformanceFunc: fn,
	}
}

// BaseProtocolWitness returns a [Witness] binding an inherited base-protocol
// requirement descriptor at reqAddr (a "Tb" symbol) to the conforming type's
// protocol witness table for that base protocol.
func BaseProtocolWitness(reqAddr, witnessTable uintptr) Witness {
	return Witness{
		Kind:         WitnessBaseProtocol,
		Requirement:  reqAddr,
		WitnessTable: witnessTable,
	}
}

// ConformanceSpec describes a resilient protocol conformance to register with
// the Swift runtime via swift_registerProtocolConformances.
type ConformanceSpec struct {
	// Type is the synthesized Swift struct receiving the conformance.
	Type *StructType

	// Protocol is the target Swift protocol descriptor.
	Protocol swiftruntime.Protocol

	// Witnesses lists the resilient witness entries for the conformance.
	// Requirements with default implementations in the protocol descriptor
	// may be omitted; Swift populates them automatically.
	Witnesses []Witness
}
