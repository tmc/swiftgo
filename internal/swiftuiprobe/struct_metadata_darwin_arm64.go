//go:build darwin && arm64

package swiftuiprobe

import (
	"fmt"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Machinery for building Swift type metadata for a struct — a value witness
// table, a module context descriptor, a struct type context descriptor, and
// the metadata record itself — out of the ABI definitions rather than out of a
// compiler-produced type. Nothing here loads a fixture or registers anything:
// the layout is written into memory the caller supplies, and what is done with
// it afterwards is the caller's business.
//
// Every offset below is taken from the local Swift checkout and carries the
// declaration it comes from. The layouts are for a 64-bit target, which is the
// only one this file builds for.

// The value witness table opens with the eight required function witnesses, in
// the order swift/include/swift/ABI/ValueWitness.def expands them at :102-183
// (initializeBufferWithCopyOfBuffer, destroy, initializeWithCopy,
// assignWithCopy, initializeWithTake, assignWithTake, getEnumTagSinglePayload,
// storeEnumTagSinglePayload). The data witnesses follow: size (:188) and
// stride (:202) are SIZE_TYPE and flags (:231) and extraInhabitantCount (:238)
// are UINT_TYPE, which
// swift/include/swift/ABI/ValueWitnessTable.h:114,116 define as StoredSize and
// unsigned — eight bytes and four.
//
// The enum witnesses that follow extraInhabitantCount are not laid out here: a
// struct's table stops at the required range, and the flags word below leaves
// HasEnumWitnesses clear to say so.
const (
	metaNumFuncWitnesses = 8
	metaVWSize           = metaNumFuncWitnesses * 8 // 64
	metaVWStride         = metaVWSize + 8           // 72
	metaVWFlags          = metaVWStride + 8         // 80
	metaVWExtra          = metaVWFlags + 4          // 84
	metaVWTBytes         = metaVWExtra + 4          // 88
)

// The metadata record itself. Kind is the first word
// (swift/include/swift/ABI/Metadata.h:282) and TargetValueMetadata adds
// Description after it (:1352) — an absolute pointer, not a relative one.
//
// The pointer to the value witness table is not inside the record: it is the
// word *before* it, the sole member of TargetTypeMetadataHeaderBase (:160), so
// the allocation has to reserve a word ahead of the address Swift is handed.
const (
	metaKind    = 0
	metaDesc    = 8
	metaBytes   = 16
	metaVWTBack = 8
)

// MetadataKind::Struct is 0 | MetadataKindIsNonHeap
// (swift/include/swift/ABI/MetadataKind.def:44), and MetadataKindIsNonHeap is
// 0x200 (swift/include/swift/ABI/MetadataValues.h:87).
const metaKindStruct = 0x200

// Context descriptor offsets. TargetContextDescriptor declares Flags
// (swift/include/swift/ABI/Metadata.h:3104) and Parent (:3107), four bytes
// each. TargetModuleContextDescriptor adds Name (:3190) and nothing else.
// TargetTypeContextDescriptor adds Name (:4054), AccessFunctionPtr (:4061) and
// Fields (:4065), and TargetStructDescriptor adds NumFields (:4840) and
// FieldOffsetVectorOffset (:4844).
const (
	metaCtxFlags    = 0
	metaCtxParent   = 4
	metaModuleName  = 8
	metaModuleBytes = 12

	metaTypeName           = 8
	metaTypeAccessFn       = 12
	metaTypeFields         = 16
	metaStructNumFields    = 20
	metaStructFieldOffsets = 24
	metaStructBytes        = 28
)

// ContextDescriptorKind values, swift/include/swift/ABI/MetadataValues.h:
// Module is 0 (:1840) and Struct is Type_First + 1 (:1856, :1862).
const (
	metaKindModule     = 0
	metaKindStructDesc = 17
)

// metaCtxFlagsWord builds a context descriptor's Flags word rather than copying
// one. The bit positions are the accessors in
// swift/include/swift/ABI/MetadataValues.h: the kind is the low five bits
// (:1897), IsGeneric is 0x80 (:1902) and IsUnique is 0x40 (:1907).
//
// IsGeneric is left clear because neither descriptor built here has a generic
// context, and setting it would promise trailing generic header objects that
// are not there. HasInvertibleProtocols (0x20, :1912) is likewise clear and for
// the same reason. IsUnique is set: this descriptor is the only record of the
// context it describes, which is what lets the runtime compare it by address
// instead of by name.
func metaCtxFlagsWord(kind uint32) uint32 {
	const isUnique = 0x40
	return kind&0x1f | isUnique
}

// metaValueWitnessFlags builds the flags word of a value witness table. The bit
// values are swift/include/swift/ABI/MetadataValues.h:168-180.
//
// alignMask is the alignment expressed as the low bits that must not be set in
// a pointer to the value, which is what AlignmentMask (:168) holds — one less
// than the alignment, not the alignment.
//
// Everything else is left clear, and each is a claim about the type: IsNonPOD
// (:170) clear says the value can be copied and dropped without calling a
// witness, IsNonInline (:171) clear says it fits in a fixed-size buffer,
// IsNonBitwiseTakable (:174) clear says it can be moved by copying its bits,
// HasEnumWitnesses (:175) clear says the table stops where this one stops, and
// Incomplete (:176) clear says the type is laid out.
func metaValueWitnessFlags(alignMask uint32) uint32 {
	return alignMask & 0xff
}

// metaFuncWitnessCalls counts how many times anything called one of the eight
// function value witnesses. A probe that only reads a data witness expects it
// to stay at zero, and a probe that reads a data witness *because* a function
// witness went unread needs to be able to say so.
var (
	metaFuncWitnessCalls int
	metaFuncWitnessCb    uintptr
)

func metaResetFuncWitnessRecord() { metaFuncWitnessCalls = 0 }

// metaGoFuncWitness is the address written into all eight function witness
// slots. It takes no register rearranging to reach — unlike a protocol
// witness, a value witness is called with the plain C convention and needs no
// Self registers — so this is the callback's own address rather than a
// trampoline to it.
func metaGoFuncWitness() uintptr {
	if metaFuncWitnessCb == 0 {
		metaFuncWitnessCb = purego.NewCallback(func(a, b, c uintptr) uintptr {
			metaFuncWitnessCalls++
			return 0
		})
	}
	return metaFuncWitnessCb
}

// metaSpec describes the type to build. Size and Stride are written into the
// value witness table verbatim, separately and without either being derived
// from the other, so that a caller can put a value in one and leave the other
// holding something it can recognize.
type metaSpec struct {
	Module    string
	Name      string
	Size      uintptr
	Stride    uintptr
	AlignMask uint32
	NumFields uint32

	// FuncWitness is written into all eight function witness slots. A caller
	// that expects none of them to run should point them at something that
	// records having been called.
	FuncWitness uintptr

	// AccessFn is the metadata access function, or zero for none.
	// AccessFunctionPtr is nullable (swift/include/swift/ABI/Metadata.h:4061).
	AccessFn uintptr
}

// metaType is where metaBuildType put each piece.
type metaType struct {
	vwt      uintptr // the value witness table
	module   uintptr // the module context descriptor
	desc     uintptr // the struct type context descriptor
	metadata uintptr // the address Swift is handed
	name     uintptr // the type's name string
	end      uintptr // one past the last byte written
}

// metaBuildType writes a value witness table, a module context descriptor, a
// struct type context descriptor, their name strings and the metadata record
// into mem, which must be size bytes of writable memory.
//
// Every relative pointer written here points from one part of this layout to
// another, so the layout is position-independent as a whole and none of the
// offsets depend on where the Swift image landed.
func metaBuildType(mem, size uintptr, spec metaSpec) (metaType, error) {
	moduleName := []byte(spec.Module + "\x00")
	typeName := []byte(spec.Name + "\x00")

	// The metadata is placed last because it is the only part that must be
	// word-aligned at a fixed distance from something else: the value witness
	// pointer occupies the word before it.
	align := func(off uintptr) uintptr { return (off + 7) &^ 7 }
	vwtOff := uintptr(0)
	moduleOff := align(vwtOff + metaVWTBytes)
	descOff := align(moduleOff + metaModuleBytes)
	moduleNameOff := align(descOff + metaStructBytes)
	typeNameOff := moduleNameOff + uintptr(len(moduleName))
	fullMetaOff := align(typeNameOff + uintptr(len(typeName)))
	end := fullMetaOff + metaVWTBack + metaBytes
	if end > size {
		return metaType{}, fmt.Errorf("scratch type needs %d bytes, have %d", end, size)
	}

	l := metaType{
		vwt:      mem + vwtOff,
		module:   mem + moduleOff,
		desc:     mem + descOff,
		metadata: mem + fullMetaOff + metaVWTBack,
		name:     mem + typeNameOff,
		end:      mem + end,
	}

	rel := func(field, target uintptr) error {
		d := int64(target) - int64(field)
		if int64(int32(d)) != d {
			return fmt.Errorf("relative pointer %#x -> %#x is outside int32 range", field, target)
		}
		*(*int32)(unsafe.Pointer(field)) = int32(d)
		return nil
	}
	put32 := func(at uintptr, v uint32) { *(*uint32)(unsafe.Pointer(at)) = v }
	putPtr := func(at uintptr, v uintptr) { *(*uintptr)(unsafe.Pointer(at)) = v }

	copy(unsafe.Slice((*byte)(unsafe.Pointer(mem+moduleNameOff)), len(moduleName)), moduleName)
	copy(unsafe.Slice((*byte)(unsafe.Pointer(l.name)), len(typeName)), typeName)

	// The value witness table.
	for i := range metaNumFuncWitnesses {
		putPtr(l.vwt+uintptr(i)*8, spec.FuncWitness)
	}
	putPtr(l.vwt+metaVWSize, spec.Size)
	putPtr(l.vwt+metaVWStride, spec.Stride)
	put32(l.vwt+metaVWFlags, metaValueWitnessFlags(spec.AlignMask))
	put32(l.vwt+metaVWExtra, 0)

	// The module context descriptor. Its Parent is null, which is what a
	// top-level context has (swift/include/swift/ABI/Metadata.h:3107).
	put32(l.module+metaCtxFlags, metaCtxFlagsWord(metaKindModule))
	put32(l.module+metaCtxParent, 0)
	if err := rel(l.module+metaModuleName, mem+moduleNameOff); err != nil {
		return metaType{}, fmt.Errorf("module Name: %w", err)
	}

	// The struct type context descriptor.
	put32(l.desc+metaCtxFlags, metaCtxFlagsWord(metaKindStructDesc))
	if err := rel(l.desc+metaCtxParent, l.module); err != nil {
		return metaType{}, fmt.Errorf("Parent: %w", err)
	}
	if err := rel(l.desc+metaTypeName, l.name); err != nil {
		return metaType{}, fmt.Errorf("Name: %w", err)
	}
	if spec.AccessFn != 0 {
		if err := rel(l.desc+metaTypeAccessFn, spec.AccessFn); err != nil {
			return metaType{}, fmt.Errorf("AccessFunctionPtr: %w", err)
		}
	} else {
		put32(l.desc+metaTypeAccessFn, 0)
	}
	// Fields is nullable and left null: there is no field descriptor, which
	// isReflectable() reads as "not reflectable"
	// (swift/include/swift/ABI/Metadata.h:4065,4070).
	put32(l.desc+metaTypeFields, 0)
	put32(l.desc+metaStructNumFields, spec.NumFields)
	// FieldOffsetVectorOffset is zero, which the ABI spells as "there is no
	// field offset vector" rather than "it is at offset zero"
	// (swift/include/swift/ABI/Metadata.h:4844,4848).
	put32(l.desc+metaStructFieldOffsets, 0)

	// The metadata, and the value witness pointer in the word before it.
	putPtr(l.metadata-metaVWTBack, l.vwt)
	putPtr(l.metadata+metaKind, metaKindStruct)
	putPtr(l.metadata+metaDesc, l.desc)
	return l, nil
}
