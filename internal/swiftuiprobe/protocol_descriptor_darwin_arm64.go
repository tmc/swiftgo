//go:build darwin && arm64

package swiftuiprobe

import (
	"fmt"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Machinery for building a Swift protocol descriptor, its requirement rows, and
// a conformance descriptor that carries resilient witnesses and a generic
// witness table — all out of the ABI definitions rather than out of a
// compiler-produced copy. Nothing here loads a fixture or registers anything:
// the layout is written into memory the caller supplies.
//
// The protocol descriptor is the last borrowed structure T33 and T34 left. What
// makes it worth building is that the runtime reads two of its fields on a path
// that has nothing to do with matching: instantiateWitnessTable sizes the table
// from NumRequirements and fills unwritten slots from each row's
// DefaultImplementation (swift/stdlib/public/runtime/Metadata.cpp:6370-6378,
// :6620-6629). Conformance lookup compares descriptors by ADDRESS, so a probe
// that only registers and looks up would prove nothing about the contents.

// TargetProtocolDescriptor (swift/include/swift/ABI/Metadata.h:3352) extends
// TargetContextDescriptor, whose Flags (:3104) and Parent (:3107) are four
// bytes each, and then declares Name (:3384, non-nullable),
// NumRequirementsInSignature (:3388), NumRequirements (:3394) and
// AssociatedTypeNames (:3398, nullable).
//
// Two trailing arrays follow, in the order the TrailingObjects list declares
// them at :3354-3357 and counts them at :3372-3380:
// GenericRequirementDescriptor[NumRequirementsInSignature] and then
// ProtocolRequirement[NumRequirements]. Everything built here leaves the
// requirement signature empty, so protoBytes is both the size of the fixed
// part and the offset of the requirement array.
const (
	protoFlags      = 0
	protoParent     = 4
	protoName       = 8
	protoNumSigReqs = 12
	protoNumReqs    = 16
	protoAssocNames = 20
	protoBytes      = 24
)

// TargetProtocolRequirement (swift/include/swift/ABI/Metadata.h:1850) is a
// four-byte ProtocolRequirementFlags (:1851) followed by a four-byte union of
// DefaultFuncImplementation and DefaultImplementation (:1855-1858), which
// getDefaultImplementation() (:1860) selects between on Flags.isFunctionImpl().
//
// Both arms are the same shape on this target. A TargetCompactFunctionPointer
// is swift::RelativeDirectPointer for everything that is not
// SWIFT_COMPACT_ABSOLUTE_FUNCTION_POINTER (swift/include/swift/ABI/
// TargetLayout.h:105-111), which is a wasm build, so one writer serves both.
const (
	protoReqFlags = 0
	protoReqImpl  = 4
	protoReqSize  = 8
)

// ContextDescriptorKind::Protocol is 3
// (swift/include/swift/ABI/MetadataValues.h:1850).
const protoKindProtocol = 3

// ProtocolRequirementFlags (swift/include/swift/ABI/MetadataValues.h:625): the
// kind is the low four bits (KindMask, :642), IsInstanceMask is 0x10 (:643) and
// IsAsyncMask is 0x20 (:644). Kind::Method is 1 in the enum at :628-638.
//
// Method with IsAsync clear is what makes isFunctionImpl() true (:724-736), so
// these rows exercise the DefaultFuncImplementation arm of the union rather
// than the plain relative-pointer arm.
const (
	protoReqKindMethod = 1
	protoReqIsInstance = 0x10
)

// protoReqFlagsWord builds a requirement's flags word rather than copying one.
// The kind decides which arm of the union getDefaultImplementation() reads and,
// under ptrauth, which key initProtocolWitness signs the slot with
// (Metadata.cpp:6500-6512). IsAsync is left clear, which is what keeps the
// requirement on the function-pointer arm; the extra discriminator
// (ExtraDiscriminatorShift, MetadataValues.h:645) is left zero because this
// host is arm64 and nothing signs.
func protoReqFlagsWord(kind uint32, isInstance bool) uint32 {
	f := kind & 0x0f
	if isInstance {
		f |= protoReqIsInstance
	}
	return f
}

// ConformanceFlags bits, swift/include/swift/ABI/MetadataValues.h:770-771.
// These two are what put the trailing resilient witnesses and the generic
// witness table into the descriptor's layout
// (swift/include/swift/ABI/Metadata.h:3053-3061, :3065-3067).
const (
	protoConfHasResilientWitnesses  = 1 << 16
	protoConfHasGenericWitnessTable = 1 << 17
)

// TargetGenericWitnessTable (swift/include/swift/ABI/Metadata.h:2703):
// WitnessTableSizeInWords (:2706), then a uint16 whose low bit is
// requiresInstantiation() and whose remaining bits are the private size in
// words (:2716, :2733-2739), then a nullable compact function pointer
// Instantiator (:2719-2726) and a nullable relative PrivateData (:2731).
const (
	protoGWTSize         = 0
	protoGWTPrivateFlags = 2
	protoGWTInstantiator = 4
	protoGWTPrivateData  = 8
	protoGWTBytes        = 12
)

// TargetResilientWitness (swift/include/swift/ABI/Metadata.h:2641) is a
// relative INDIRECTABLE pointer to a requirement row (:2642, the alias at :666)
// and a four-byte union of Impl and FuncImpl (:2643-2646).
//
// The header that precedes the array is TargetResilientWitnessesHeader
// (:2810), a single uint32 count.
const (
	protoResReq   = 0
	protoResImpl  = 4
	protoResBytes = 8
)

// protoPoisonValue is what a Go implementation returns when no probe means it to
// be reached. It is far outside the range any other implementation here
// produces, so a slot that holds it names itself.
const protoPoisonValue int64 = 0x7353735373537353

// protoDefaultValue is what the implementation installed for requirement i
// returns. The index is in the answer, so two slots holding two different
// implementations produce two different numbers rather than two copies of one.
func protoDefaultValue(i int) int64 { return int64(i)*1000 + 35 }

var (
	protoDefaultCbs   []uintptr
	protoDefaultCalls []int
	protoPoisonCb     uintptr
	protoPoisonCalls  int
)

// protoDefaultImpl returns the address written into requirement i's
// DefaultImplementation. The implementations are distinct functions, not one
// function called with an index: a runtime that installed the same address in
// every slot has to fail the element-wise comparison, and it could not if the
// probe wrote one address everywhere.
func protoDefaultImpl(i int) uintptr {
	for len(protoDefaultCbs) <= i {
		n := len(protoDefaultCbs)
		protoDefaultCbs = append(protoDefaultCbs, 0)
		protoDefaultCalls = append(protoDefaultCalls, 0)
		protoDefaultCbs[n] = purego.NewCallback(func() int64 {
			protoDefaultCalls[n]++
			return protoDefaultValue(n)
		})
	}
	return protoDefaultCbs[i]
}

// protoPoisonImpl is the address a resilient witness offers when the probe
// expects the runtime to ignore it.
func protoPoisonImpl() uintptr {
	if protoPoisonCb == 0 {
		protoPoisonCb = purego.NewCallback(func() int64 {
			protoPoisonCalls++
			return protoPoisonValue
		})
	}
	return protoPoisonCb
}

func protoResetCallRecord() {
	for i := range protoDefaultCalls {
		protoDefaultCalls[i] = 0
	}
	protoPoisonCalls = 0
}

// protoRel writes a four-byte relative direct pointer at field.
func protoRel(field, target uintptr) error {
	if target == 0 {
		*(*int32)(unsafe.Pointer(field)) = 0
		return nil
	}
	d := int64(target) - int64(field)
	if int64(int32(d)) != d {
		return fmt.Errorf("relative pointer %#x -> %#x is outside int32 range", field, target)
	}
	*(*int32)(unsafe.Pointer(field)) = int32(d)
	return nil
}

// protoSpec describes the protocol to build.
type protoSpec struct {
	Name   string
	Parent uintptr // a module context descriptor, or 0 for a top-level context

	// Defaults holds one DefaultImplementation address per requirement row
	// laid out. A zero entry writes a null default, which the runtime installs
	// as a null witness rather than skipping.
	Defaults []uintptr

	// DeclaredCount is written into NumRequirements. Zero means len(Defaults).
	// It is separate from the number of rows laid out on purpose: the count and
	// the array are two different things in the ABI, and a probe that wants to
	// vary one without moving the other needs them separable.
	DeclaredCount int
}

// scratchProtocol is where buildScratchProtocol put each piece.
type scratchProtocol struct {
	desc  uintptr // the protocol descriptor
	reqs  uintptr // the first requirement row
	rows  int     // rows actually laid out
	count int     // what NumRequirements says
	name  uintptr
	end   uintptr
}

// req returns the address of requirement row i. It is deliberately willing to
// name a row past the declared count: the out-of-bounds control needs an
// address the runtime will reject, and it has to be a real address in this
// layout rather than a wild one, or the control would be testing something
// else.
func (p scratchProtocol) req(i int) uintptr { return p.reqs + uintptr(i)*protoReqSize }

// buildScratchProtocol writes a protocol descriptor, its requirement rows and its
// name into mem.
//
// The requirement signature is left empty, so the ProtocolRequirement array
// begins at protoBytes: with NumRequirementsInSignature zero there are no
// GenericRequirementDescriptors between the fixed fields and the rows.
func buildScratchProtocol(mem, size uintptr, spec protoSpec) (scratchProtocol, error) {
	rows := len(spec.Defaults)
	count := spec.DeclaredCount
	if count == 0 {
		count = rows
	}
	name := []byte(spec.Name + "\x00")

	reqsOff := uintptr(protoBytes)
	nameOff := reqsOff + uintptr(rows)*protoReqSize
	end := nameOff + uintptr(len(name))
	if end > size {
		return scratchProtocol{}, fmt.Errorf("scratch protocol needs %d bytes, have %d", end, size)
	}

	p := scratchProtocol{
		desc:  mem,
		reqs:  mem + reqsOff,
		rows:  rows,
		count: count,
		name:  mem + nameOff,
		end:   mem + end,
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(p.name)), len(name)), name)

	put32 := func(at uintptr, v uint32) { *(*uint32)(unsafe.Pointer(at)) = v }

	// The flags word is built, not copied. The kind is the low five bits
	// (MetadataValues.h:1897) and IsUnique is 0x40 (:1907), set because this
	// descriptor is the only record of the protocol. IsGeneric (0x80, :1902) is
	// clear because there is no generic context, and the kind-specific bits
	// (:1917, the high sixteen) are all clear: HasClassConstraint
	// (ProtocolContextDescriptorFlags:2136) clear says the protocol is not
	// class-bound, IsResilient (:2140) clear says it is not, and
	// SpecialProtocolKind (:2143) zero says it is not Error or any other
	// special protocol.
	put32(p.desc+protoFlags, metaCtxFlagsWord(protoKindProtocol))
	if err := protoRel(p.desc+protoParent, spec.Parent); err != nil {
		return scratchProtocol{}, fmt.Errorf("Parent: %w", err)
	}
	if err := protoRel(p.desc+protoName, p.name); err != nil {
		return scratchProtocol{}, fmt.Errorf("Name: %w", err)
	}
	put32(p.desc+protoNumSigReqs, 0)
	put32(p.desc+protoNumReqs, uint32(count))
	// AssociatedTypeNames is nullable (Metadata.h:3398) and left null: no row
	// here is an associated type requirement.
	put32(p.desc+protoAssocNames, 0)

	for i, impl := range spec.Defaults {
		row := p.req(i)
		put32(row+protoReqFlags, protoReqFlagsWord(protoReqKindMethod, true))
		if err := protoRel(row+protoReqImpl, impl); err != nil {
			return scratchProtocol{}, fmt.Errorf("requirement %d DefaultImplementation: %w", i, err)
		}
	}
	return p, nil
}

// protoResilientWitness is one entry of the conformance's resilient witness
// array. Requirement is the absolute address of a requirement row, or zero to
// write a null pointer — the case Metadata.cpp:6598 skips.
type protoResilientWitness struct {
	Requirement uintptr
	Impl        uintptr
}

// scratchConfSpec describes the conformance to build.
type scratchConfSpec struct {
	Protocol uintptr
	TypeDesc uintptr

	// Pattern holds the requirement slots of the witness table pattern. The
	// pattern is always one word longer than this, because word zero is the
	// conformance descriptor (WitnessTableFirstRequirementOffset is 1,
	// MetadataValues.h:1835).
	//
	// A slot left zero here is a slot instantiateWitnessTable copies as null,
	// which is what lets the defaults loop fill it.
	Pattern []uintptr

	Resilient []protoResilientWitness

	// RequiresInstantiation sets the low bit of the generic witness table's
	// private-size word (Metadata.h:2733-2739). It is the only one of the five
	// conditions in doesNotRequireInstantiation (Metadata.cpp:6436-6467) a probe
	// can set without changing anything else, which is what the count
	// measurement needs: with it clear, whether the runtime instantiates is
	// decided by comparing the pattern's size against NumRequirements.
	RequiresInstantiation bool
}

// scratchConformance is where buildScratchConformance put each piece.
type scratchConformance struct {
	record  uintptr
	desc    uintptr
	gwt     uintptr
	pattern uintptr
	words   int // words in the pattern, including the descriptor word
	end     uintptr
}

// buildScratchConformance writes a conformance record, its descriptor, the
// resilient witness array and header, the generic witness table and the witness
// table pattern into mem.
//
// The trailing objects go in the order TargetProtocolConformanceDescriptor
// declares them (swift/include/swift/ABI/Metadata.h:2846-2856): the retroactive
// context, conditional requirements and pack shape descriptors first — all
// absent here, and each is absent because a flag says so, not because it was
// forgotten — then ResilientWitnessesHeader, then ResilientWitness[N], then
// GenericWitnessTable. Every one of those counts is a function of the flags
// word (:3046-3070), so the flags below and the bytes below have to agree.
func buildScratchConformance(mem, size uintptr, spec scratchConfSpec) (scratchConformance, error) {
	const (
		recordOff = 0
		descOff   = 8
	)
	flags := uint32(protoConfHasGenericWitnessTable)
	// TypeReferenceKind = DirectTypeDescriptor (MetadataValues.h:494), because
	// TypeRef points straight at the conforming type's context descriptor.
	// IsRetroactive, IsSynthesizedNonUnique, the two conditional counts,
	// IsConformanceOfProtocol and HasGlobalActorIsolation are all clear, and
	// each of those keeps a trailing object out of the layout.
	off := uintptr(descOff + confDescSize)
	if len(spec.Resilient) > 0 {
		flags |= protoConfHasResilientWitnesses
	}
	var headerOff, resOff uintptr
	if len(spec.Resilient) > 0 {
		headerOff = off
		off += 4
		resOff = off
		off += uintptr(len(spec.Resilient)) * protoResBytes
	}
	gwtOff := off
	off += protoGWTBytes

	patternOff := (off + 7) &^ 7
	words := len(spec.Pattern) + 1
	end := patternOff + uintptr(words)*8
	if end > size {
		return scratchConformance{}, fmt.Errorf("scratch conformance needs %d bytes, have %d", end, size)
	}

	l := scratchConformance{
		record:  mem + recordOff,
		desc:    mem + descOff,
		gwt:     mem + gwtOff,
		pattern: mem + patternOff,
		words:   words,
		end:     mem + end,
	}

	put32 := func(at uintptr, v uint32) { *(*uint32)(unsafe.Pointer(at)) = v }
	put16 := func(at uintptr, v uint16) { *(*uint16)(unsafe.Pointer(at)) = v }
	putPtr := func(at uintptr, v uintptr) { *(*uintptr)(unsafe.Pointer(at)) = v }

	if err := protoRel(l.desc+confOffProtocol, spec.Protocol); err != nil {
		return scratchConformance{}, fmt.Errorf("Protocol: %w", err)
	}
	// Protocol is a relative INDIRECTABLE pointer (Metadata.h:2881, and
	// RelativePointer.h:242-243), so an odd delta would be read as the address
	// of a pointer to load rather than as the descriptor itself.
	if raw := *(*int32)(unsafe.Pointer(l.desc + confOffProtocol)); raw&1 != 0 {
		return scratchConformance{}, fmt.Errorf("Protocol delta %#x has the indirect bit set", raw)
	}
	if err := protoRel(l.desc+confOffTypeRef, spec.TypeDesc); err != nil {
		return scratchConformance{}, fmt.Errorf("TypeRef: %w", err)
	}
	if err := protoRel(l.desc+confOffWitness, l.pattern); err != nil {
		return scratchConformance{}, fmt.Errorf("WitnessTablePattern: %w", err)
	}
	put32(l.desc+confOffFlags, flags)

	if len(spec.Resilient) > 0 {
		put32(mem+headerOff, uint32(len(spec.Resilient)))
		for i, w := range spec.Resilient {
			row := mem + resOff + uintptr(i)*protoResBytes
			if err := protoRel(row+protoResReq, w.Requirement); err != nil {
				return scratchConformance{}, fmt.Errorf("resilient witness %d Requirement: %w", i, err)
			}
			if raw := *(*int32)(unsafe.Pointer(row + protoResReq)); raw&1 != 0 {
				return scratchConformance{}, fmt.Errorf("resilient witness %d Requirement delta %#x has the indirect bit set", i, raw)
			}
			if err := protoRel(row+protoResImpl, w.Impl); err != nil {
				return scratchConformance{}, fmt.Errorf("resilient witness %d Impl: %w", i, err)
			}
		}
	}

	put16(l.gwt+protoGWTSize, uint16(words))
	var priv uint16
	if spec.RequiresInstantiation {
		priv |= 1
	}
	// The private size is zero, so nothing is allocated before the address
	// point and no conditional requirement has anywhere to be stored — which is
	// consistent with the flags word declaring no conditional requirements.
	put16(l.gwt+protoGWTPrivateFlags, priv)
	// Instantiator is nullable and null: nothing runs after the copy.
	put32(l.gwt+protoGWTInstantiator, 0)
	// PrivateData null sends getCache to the global cache keyed on this
	// generic witness table (Metadata.cpp:6418-6430) instead of to the
	// preallocated per-conformance one, and keeps getNondependentWitnessTable
	// (:6836-6838) out of the path.
	put32(l.gwt+protoGWTPrivateData, 0)

	// Word zero of the pattern is the conformance descriptor
	// (TargetWitnessTable's only member, Metadata.h:1885-1895), which
	// swift_conformsToProtocol reads back on every lookup
	// (ProtocolConformance.cpp:472).
	putPtr(l.pattern, l.desc)
	for i, w := range spec.Pattern {
		putPtr(l.pattern+uintptr(i+1)*8, w)
	}

	if err := protoRel(l.record, l.desc); err != nil {
		return scratchConformance{}, fmt.Errorf("record: %w", err)
	}
	return l, nil
}
