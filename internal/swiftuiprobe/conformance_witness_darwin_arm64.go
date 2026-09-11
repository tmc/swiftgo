//go:build darwin && arm64

package swiftuiprobe

import (
	"fmt"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Machinery for building a protocol conformance record, its descriptor and a
// witness table out of the ABI definitions rather than out of a
// compiler-produced copy. Nothing here registers anything: the layout is
// written into memory the caller supplies, and what happens to it afterwards
// is the caller's business.
//
// Field offsets come from the order
// ProtocolConformanceDescriptorBuilder::layout emits them in
// (swift/lib/IRGen/GenProto.cpp:2240-2249 — addProtocol, addConformingType,
// addWitnessTable, addFlags) together with the declarations in
// swift/include/swift/ABI/Metadata.h: Protocol at :2881, TypeRef at :2884,
// WitnessTablePattern at :2887 and Flags at :2890. The first three are
// four-byte relative pointers and the fourth is a uint32 of flags.
const (
	confOffProtocol = 0
	confOffTypeRef  = 4
	confOffWitness  = 8
	confOffFlags    = 12
	confDescSize    = 16
)

// confGoNullaryValue is what the Go witness for a nullary Int requirement
// returns for a receiver whose stored Int is base. It is not a constant,
// because a witness that ignored self could return a constant; and it is not
// anything SwiftwitnessyImpl computes for the same receiver, so a result that
// matches it cannot have come from a compiler-produced witness.
func confGoNullaryValue(base int64) int64 { return base*1000 + 33 }

// confPoisonValue is returned by every slot no probe means to have called. It
// is far outside the range any fixture requirement produces, so a dispatch
// that lands on the wrong slot is a specific wrong number rather than a
// plausible one.
const confPoisonValue int64 = 0x7333733373337333

// What the Go witnesses saw, so that a caller can check the runtime handed
// them the receiver, metadata and table it was supposed to rather than
// checking only the number that came back.
var (
	confNullarySelf     uintptr
	confNullaryMetadata uintptr
	confNullaryTable    uintptr
	confNullaryCalls    int
	confPoisonCalls     int
)

func confResetWitnessRecord() {
	confNullarySelf, confNullaryMetadata, confNullaryTable = 0, 0, 0
	confNullaryCalls, confPoisonCalls = 0, 0
}

var (
	confGoNullaryCb uintptr
	confGoPoisonCb  uintptr

	confNullaryWitnessAddr uintptr
	confPoisonWitnessAddr  uintptr
)

func confNullaryWitnessTramp()
func confPoisonWitnessTramp()

func initConfWitnesses() {
	if confGoNullaryCb != 0 {
		return
	}
	confGoNullaryCb = purego.NewCallback(func(self, metadata, table uintptr) int64 {
		confNullarySelf, confNullaryMetadata, confNullaryTable = self, metadata, table
		confNullaryCalls++
		return confGoNullaryValue(*(*int64)(unsafe.Pointer(self)))
	})
	confGoPoisonCb = purego.NewCallback(func() int64 {
		confPoisonCalls++
		return confPoisonValue
	})
	fnNullary := confNullaryWitnessTramp
	confNullaryWitnessAddr = **(**uintptr)(unsafe.Pointer(&fnNullary))
	fnPoison := confPoisonWitnessTramp
	confPoisonWitnessAddr = **(**uintptr)(unsafe.Pointer(&fnPoison))
}

// confGoNullaryWitness returns the address Swift should find in a witness
// table slot for a nullary Int requirement it is meant to dispatch into Go.
func confGoNullaryWitness() uintptr { initConfWitnesses(); return confNullaryWitnessAddr }

// confGoPoisonWitness returns the address for every other slot.
func confGoPoisonWitness() uintptr { initConfWitnesses(); return confPoisonWitnessAddr }

// confScratchLayout is where confBuildScratch put each piece.
type confScratchLayout struct {
	record  uintptr // the conformance record: one relative pointer
	desc    uintptr // the conformance descriptor
	table   uintptr // the witness table
	entries int     // words in the table, including the descriptor word
}

// confScratchFlags builds the ConformanceFlags word rather than copying one.
// Every field is named here so that a bit left at zero is a decision on
// record rather than an omission; the bit positions are
// swift/include/swift/ABI/MetadataValues.h:759-776.
func confScratchFlags() uint32 {
	var f uint32
	// TypeReferenceKind (:761-762) = DirectTypeDescriptor (:494), because
	// TypeRef below points straight at the conforming type's context
	// descriptor.
	f |= uint32(0) << 3
	// IsRetroactive (:764) = false: the conformance is not accompanied by a
	// trailing module context, and setting this would give the descriptor a
	// trailing object that is not there.
	// IsSynthesizedNonUnique (:765) = false.
	// NumConditionalRequirements (:767) = 0 and
	// NumConditionalPackDescriptors (:775) = 0: the conforming type is not
	// generic, so there is nothing to check.
	// HasResilientWitnesses (:770) = false: the table below is a complete
	// fragile witness table, not a list of resilient witnesses to instantiate
	// one from.
	// HasGenericWitnessTable (:771) = false. This is the bit that decides
	// whether the table is used as written: with no generic witness table
	// swift_getWitnessTable returns the pattern directly
	// (swift/stdlib/public/runtime/Metadata.cpp:6819-6824), so the bytes below
	// are the bytes Swift dispatches through.
	// IsConformanceOfProtocol (:772) = false, HasGlobalActorIsolation (:773) =
	// false.
	return f
}

// confNumRequirements reads NumRequirements out of a protocol descriptor. A
// TargetProtocolDescriptor extends TargetContextDescriptor, whose Flags
// (swift/include/swift/ABI/Metadata.h:3103) and Parent (:3106) occupy four
// bytes each, and then declares Name (:3384), NumRequirementsInSignature
// (:3388) and NumRequirements (:3394).
func confNumRequirements(protocol uintptr) int {
	return int(*(*uint32)(unsafe.Pointer(protocol + 16)))
}

// confBuildScratch writes a conformance record, its descriptor and a witness
// table into mem, which must be size bytes of writable memory within int32
// reach of protocol and typeDesc. witnesses supplies the table's requirement
// entries in requirement-index order; the caller decides what goes in each.
//
// The table's first word is the conformance descriptor
// (swift/lib/IRGen/GenProto.cpp:1593-1606, and TargetWitnessTable's only
// declared member at swift/include/swift/ABI/Metadata.h:1885-1895), and the
// requirements follow it, because WitnessTableFirstRequirementOffset is 1
// (swift/include/swift/ABI/MetadataValues.h:1835). That word is not
// decorative: swift_conformsToProtocol reads it back out of the table on
// every lookup (swift/stdlib/public/runtime/ProtocolConformance.cpp:472).
func confBuildScratch(mem, size, protocol, typeDesc uintptr, witnesses []uintptr) (confScratchLayout, error) {
	// The record is a RelativeDirectPointer to the descriptor
	// (swift/include/swift/ABI/Metadata.h:3082-3085), so it needs four bytes.
	// The descriptor follows at the next word and the table after it; mem is
	// page-aligned, so the table's words are aligned too.
	const (
		recordOff = 0
		descOff   = 8
		tableOff  = descOff + confDescSize
	)
	l := confScratchLayout{
		record:  mem + recordOff,
		desc:    mem + descOff,
		table:   mem + tableOff,
		entries: len(witnesses) + 1,
	}
	if need := uintptr(tableOff + l.entries*8); need > size {
		return confScratchLayout{}, fmt.Errorf("scratch conformance needs %d bytes, have %d", need, size)
	}
	rel := func(field, target uintptr) error {
		d := int64(target) - int64(field)
		if int64(int32(d)) != d {
			return fmt.Errorf("relative pointer %#x -> %#x is outside int32 range", field, target)
		}
		*(*int32)(unsafe.Pointer(field)) = int32(d)
		return nil
	}
	if err := rel(l.desc+confOffProtocol, protocol); err != nil {
		return confScratchLayout{}, fmt.Errorf("Protocol: %w", err)
	}
	if err := rel(l.desc+confOffTypeRef, typeDesc); err != nil {
		return confScratchLayout{}, fmt.Errorf("TypeRef: %w", err)
	}
	if err := rel(l.desc+confOffWitness, l.table); err != nil {
		return confScratchLayout{}, fmt.Errorf("WitnessTablePattern: %w", err)
	}
	*(*uint32)(unsafe.Pointer(l.desc + confOffFlags)) = confScratchFlags()

	*(*uintptr)(unsafe.Pointer(l.table)) = l.desc
	for i, w := range witnesses {
		*(*uintptr)(unsafe.Pointer(l.table + uintptr(i+1)*8)) = w
	}
	if err := rel(l.record, l.desc); err != nil {
		return confScratchLayout{}, fmt.Errorf("record: %w", err)
	}
	return l, nil
}
