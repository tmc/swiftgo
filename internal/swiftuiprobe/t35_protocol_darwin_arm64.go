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
// requirement signature empty, so t35ProtoBytes is both the size of the fixed
// part and the offset of the requirement array.
const (
	t35ProtoFlags      = 0
	t35ProtoParent     = 4
	t35ProtoName       = 8
	t35ProtoNumSigReqs = 12
	t35ProtoNumReqs    = 16
	t35ProtoAssocNames = 20
	t35ProtoBytes      = 24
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
	t35ReqFlags = 0
	t35ReqImpl  = 4
	t35ReqSize  = 8
)

// ContextDescriptorKind::Protocol is 3
// (swift/include/swift/ABI/MetadataValues.h:1850).
const t35KindProtocol = 3

// ProtocolRequirementFlags (swift/include/swift/ABI/MetadataValues.h:625): the
// kind is the low four bits (KindMask, :642), IsInstanceMask is 0x10 (:643) and
// IsAsyncMask is 0x20 (:644). Kind::Method is 1 in the enum at :628-638.
//
// Method with IsAsync clear is what makes isFunctionImpl() true (:724-736), so
// these rows exercise the DefaultFuncImplementation arm of the union rather
// than the plain relative-pointer arm.
const (
	t35ReqKindMethod = 1
	t35ReqIsInstance = 0x10
)

// t35ReqFlagsWord builds a requirement's flags word rather than copying one.
// The kind decides which arm of the union getDefaultImplementation() reads and,
// under ptrauth, which key initProtocolWitness signs the slot with
// (Metadata.cpp:6500-6512). IsAsync is left clear, which is what keeps the
// requirement on the function-pointer arm; the extra discriminator
// (ExtraDiscriminatorShift, MetadataValues.h:645) is left zero because this
// host is arm64 and nothing signs.
func t35ReqFlagsWord(kind uint32, isInstance bool) uint32 {
	f := kind & 0x0f
	if isInstance {
		f |= t35ReqIsInstance
	}
	return f
}

// ConformanceFlags bits, swift/include/swift/ABI/MetadataValues.h:770-771.
// These two are what put the trailing resilient witnesses and the generic
// witness table into the descriptor's layout
// (swift/include/swift/ABI/Metadata.h:3053-3061, :3065-3067).
const (
	t35ConfHasResilientWitnesses  = 1 << 16
	t35ConfHasGenericWitnessTable = 1 << 17
)

// TargetGenericWitnessTable (swift/include/swift/ABI/Metadata.h:2703):
// WitnessTableSizeInWords (:2706), then a uint16 whose low bit is
// requiresInstantiation() and whose remaining bits are the private size in
// words (:2716, :2733-2739), then a nullable compact function pointer
// Instantiator (:2719-2726) and a nullable relative PrivateData (:2731).
const (
	t35GWTSize         = 0
	t35GWTPrivateFlags = 2
	t35GWTInstantiator = 4
	t35GWTPrivateData  = 8
	t35GWTBytes        = 12
)

// TargetResilientWitness (swift/include/swift/ABI/Metadata.h:2641) is a
// relative INDIRECTABLE pointer to a requirement row (:2642, the alias at :666)
// and a four-byte union of Impl and FuncImpl (:2643-2646).
//
// The header that precedes the array is TargetResilientWitnessesHeader
// (:2810), a single uint32 count.
const (
	t35ResReq   = 0
	t35ResImpl  = 4
	t35ResBytes = 8
)

// t35PoisonValue is what a Go implementation returns when no probe means it to
// be reached. It is far outside the range any other implementation here
// produces, so a slot that holds it names itself.
const t35PoisonValue int64 = 0x7353735373537353

// t35DefaultValue is what the implementation installed for requirement i
// returns. The index is in the answer, so two slots holding two different
// implementations produce two different numbers rather than two copies of one.
func t35DefaultValue(i int) int64 { return int64(i)*1000 + 35 }

var (
	t35DefaultCbs   []uintptr
	t35DefaultCalls []int
	t35PoisonCb     uintptr
	t35PoisonCalls  int
)

// t35DefaultImpl returns the address written into requirement i's
// DefaultImplementation. The implementations are distinct functions, not one
// function called with an index: a runtime that installed the same address in
// every slot has to fail the element-wise comparison, and it could not if the
// probe wrote one address everywhere.
func t35DefaultImpl(i int) uintptr {
	for len(t35DefaultCbs) <= i {
		n := len(t35DefaultCbs)
		t35DefaultCbs = append(t35DefaultCbs, 0)
		t35DefaultCalls = append(t35DefaultCalls, 0)
		t35DefaultCbs[n] = purego.NewCallback(func() int64 {
			t35DefaultCalls[n]++
			return t35DefaultValue(n)
		})
	}
	return t35DefaultCbs[i]
}

// t35PoisonImpl is the address a resilient witness offers when the probe
// expects the runtime to ignore it.
func t35PoisonImpl() uintptr {
	if t35PoisonCb == 0 {
		t35PoisonCb = purego.NewCallback(func() int64 {
			t35PoisonCalls++
			return t35PoisonValue
		})
	}
	return t35PoisonCb
}

func t35ResetCallRecord() {
	for i := range t35DefaultCalls {
		t35DefaultCalls[i] = 0
	}
	t35PoisonCalls = 0
}

// t35Rel writes a four-byte relative direct pointer at field.
func t35Rel(field, target uintptr) error {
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

// t35ProtoSpec describes the protocol to build.
type t35ProtoSpec struct {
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

// t35Protocol is where t35BuildProtocol put each piece.
type t35Protocol struct {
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
func (p t35Protocol) req(i int) uintptr { return p.reqs + uintptr(i)*t35ReqSize }

// t35BuildProtocol writes a protocol descriptor, its requirement rows and its
// name into mem.
//
// The requirement signature is left empty, so the ProtocolRequirement array
// begins at t35ProtoBytes: with NumRequirementsInSignature zero there are no
// GenericRequirementDescriptors between the fixed fields and the rows.
func t35BuildProtocol(mem, size uintptr, spec t35ProtoSpec) (t35Protocol, error) {
	rows := len(spec.Defaults)
	count := spec.DeclaredCount
	if count == 0 {
		count = rows
	}
	name := []byte(spec.Name + "\x00")

	reqsOff := uintptr(t35ProtoBytes)
	nameOff := reqsOff + uintptr(rows)*t35ReqSize
	end := nameOff + uintptr(len(name))
	if end > size {
		return t35Protocol{}, fmt.Errorf("scratch protocol needs %d bytes, have %d", end, size)
	}

	p := t35Protocol{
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
	put32(p.desc+t35ProtoFlags, t34CtxFlagsWord(t35KindProtocol))
	if err := t35Rel(p.desc+t35ProtoParent, spec.Parent); err != nil {
		return t35Protocol{}, fmt.Errorf("Parent: %w", err)
	}
	if err := t35Rel(p.desc+t35ProtoName, p.name); err != nil {
		return t35Protocol{}, fmt.Errorf("Name: %w", err)
	}
	put32(p.desc+t35ProtoNumSigReqs, 0)
	put32(p.desc+t35ProtoNumReqs, uint32(count))
	// AssociatedTypeNames is nullable (Metadata.h:3398) and left null: no row
	// here is an associated type requirement.
	put32(p.desc+t35ProtoAssocNames, 0)

	for i, impl := range spec.Defaults {
		row := p.req(i)
		put32(row+t35ReqFlags, t35ReqFlagsWord(t35ReqKindMethod, true))
		if err := t35Rel(row+t35ReqImpl, impl); err != nil {
			return t35Protocol{}, fmt.Errorf("requirement %d DefaultImplementation: %w", i, err)
		}
	}
	return p, nil
}

// t35ResilientWitness is one entry of the conformance's resilient witness
// array. Requirement is the absolute address of a requirement row, or zero to
// write a null pointer — the case Metadata.cpp:6598 skips.
type t35ResilientWitness struct {
	Requirement uintptr
	Impl        uintptr
}

// t35ConfSpec describes the conformance to build.
type t35ConfSpec struct {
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

	Resilient []t35ResilientWitness

	// RequiresInstantiation sets the low bit of the generic witness table's
	// private-size word (Metadata.h:2733-2739). It is the only one of the five
	// conditions in doesNotRequireInstantiation (Metadata.cpp:6436-6467) a probe
	// can set without changing anything else, which is what the count
	// measurement needs: with it clear, whether the runtime instantiates is
	// decided by comparing the pattern's size against NumRequirements.
	RequiresInstantiation bool
}

// t35Conformance is where t35BuildConformance put each piece.
type t35Conformance struct {
	record  uintptr
	desc    uintptr
	gwt     uintptr
	pattern uintptr
	words   int // words in the pattern, including the descriptor word
	end     uintptr
}

// t35BuildConformance writes a conformance record, its descriptor, the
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
func t35BuildConformance(mem, size uintptr, spec t35ConfSpec) (t35Conformance, error) {
	const (
		recordOff = 0
		descOff   = 8
	)
	flags := uint32(t35ConfHasGenericWitnessTable)
	// TypeReferenceKind = DirectTypeDescriptor (MetadataValues.h:494), because
	// TypeRef points straight at the conforming type's context descriptor.
	// IsRetroactive, IsSynthesizedNonUnique, the two conditional counts,
	// IsConformanceOfProtocol and HasGlobalActorIsolation are all clear, and
	// each of those keeps a trailing object out of the layout.
	off := uintptr(descOff + t33DescSize)
	if len(spec.Resilient) > 0 {
		flags |= t35ConfHasResilientWitnesses
	}
	var headerOff, resOff uintptr
	if len(spec.Resilient) > 0 {
		headerOff = off
		off += 4
		resOff = off
		off += uintptr(len(spec.Resilient)) * t35ResBytes
	}
	gwtOff := off
	off += t35GWTBytes

	patternOff := (off + 7) &^ 7
	words := len(spec.Pattern) + 1
	end := patternOff + uintptr(words)*8
	if end > size {
		return t35Conformance{}, fmt.Errorf("scratch conformance needs %d bytes, have %d", end, size)
	}

	l := t35Conformance{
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

	if err := t35Rel(l.desc+t33OffProtocol, spec.Protocol); err != nil {
		return t35Conformance{}, fmt.Errorf("Protocol: %w", err)
	}
	// Protocol is a relative INDIRECTABLE pointer (Metadata.h:2881, and
	// RelativePointer.h:242-243), so an odd delta would be read as the address
	// of a pointer to load rather than as the descriptor itself.
	if raw := *(*int32)(unsafe.Pointer(l.desc + t33OffProtocol)); raw&1 != 0 {
		return t35Conformance{}, fmt.Errorf("Protocol delta %#x has the indirect bit set", raw)
	}
	if err := t35Rel(l.desc+t33OffTypeRef, spec.TypeDesc); err != nil {
		return t35Conformance{}, fmt.Errorf("TypeRef: %w", err)
	}
	if err := t35Rel(l.desc+t33OffWitness, l.pattern); err != nil {
		return t35Conformance{}, fmt.Errorf("WitnessTablePattern: %w", err)
	}
	put32(l.desc+t33OffFlags, flags)

	if len(spec.Resilient) > 0 {
		put32(mem+headerOff, uint32(len(spec.Resilient)))
		for i, w := range spec.Resilient {
			row := mem + resOff + uintptr(i)*t35ResBytes
			if err := t35Rel(row+t35ResReq, w.Requirement); err != nil {
				return t35Conformance{}, fmt.Errorf("resilient witness %d Requirement: %w", i, err)
			}
			if raw := *(*int32)(unsafe.Pointer(row + t35ResReq)); raw&1 != 0 {
				return t35Conformance{}, fmt.Errorf("resilient witness %d Requirement delta %#x has the indirect bit set", i, raw)
			}
			if err := t35Rel(row+t35ResImpl, w.Impl); err != nil {
				return t35Conformance{}, fmt.Errorf("resilient witness %d Impl: %w", i, err)
			}
		}
	}

	put16(l.gwt+t35GWTSize, uint16(words))
	var priv uint16
	if spec.RequiresInstantiation {
		priv |= 1
	}
	// The private size is zero, so nothing is allocated before the address
	// point and no conditional requirement has anywhere to be stored — which is
	// consistent with the flags word declaring no conditional requirements.
	put16(l.gwt+t35GWTPrivateFlags, priv)
	// Instantiator is nullable and null: nothing runs after the copy.
	put32(l.gwt+t35GWTInstantiator, 0)
	// PrivateData null sends getCache to the global cache keyed on this
	// generic witness table (Metadata.cpp:6418-6430) instead of to the
	// preallocated per-conformance one, and keeps getNondependentWitnessTable
	// (:6836-6838) out of the path.
	put32(l.gwt+t35GWTPrivateData, 0)

	// Word zero of the pattern is the conformance descriptor
	// (TargetWitnessTable's only member, Metadata.h:1885-1895), which
	// swift_conformsToProtocol reads back on every lookup
	// (ProtocolConformance.cpp:472).
	putPtr(l.pattern, l.desc)
	for i, w := range spec.Pattern {
		putPtr(l.pattern+uintptr(i+1)*8, w)
	}

	if err := t35Rel(l.record, l.desc); err != nil {
		return t35Conformance{}, fmt.Errorf("record: %w", err)
	}
	return l, nil
}
