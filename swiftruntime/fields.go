//go:build darwin || linux

package swiftruntime

import (
	"errors"
	"fmt"
	"unsafe"
)

// A struct's stored-property offsets are not in its metadata header. They are
// in a field-offset vector whose position the nominal type descriptor names, so
// reading one is two hops: metadata word one is the descriptor, and the
// descriptor says how many fields there are and at which metadata word the
// vector starts.
//
// The offsets below are TargetStructDescriptor's, from
// include/swift/ABI/Metadata.h, and they are measured rather than read: the
// vector this arithmetic reaches for swiftfixture.AccS5 is [0 8 16 24 32],
// which is what TestFieldOffsetsAreTheStructLayout compares against the sizes
// the same struct's members occupy.
//
//	descriptor +0x14  uint32  NumFields
//	descriptor +0x18  uint32  FieldOffsetVectorOffset, in words from metadata
//
// Only a struct is read here. A class descriptor puts the same two numbers
// somewhere else, and an enum has no field-offset vector at all, so answering
// for either would be arithmetic over the wrong bytes with no fault to show
// for it.
const (
	structNumFieldsOffset   = 0x14
	structVectorWordsOffset = 0x18
)

// FieldOffsets returns the byte offset of each stored property of a struct, in
// declaration order, read out of the type's field-offset vector at run time.
//
// It is deliberately a runtime read and not a computation. A resilient struct's
// layout is not knowable from its declaration — that is what resilience means —
// so a caller that added up member sizes would be right about a frozen struct
// and silently wrong about an evolving one.
//
// Types other than structs are refused rather than answered for.
func (t Type) FieldOffsets() ([]uintptr, error) {
	if !t.Valid() {
		return nil, errors.New("invalid type")
	}
	if t.rt.isClosed() {
		return nil, ErrClosed
	}
	if k := t.Kind(); k != KindStruct {
		return nil, fmt.Errorf("field offsets of %s: a %v has no struct field-offset vector", t.Name(), k)
	}
	words := (*[2]uintptr)(unsafe.Pointer(t.ptr))
	descriptor := words[1]
	if descriptor == 0 {
		return nil, fmt.Errorf("field offsets of %s: no nominal type descriptor", t.Name())
	}
	numFields := *(*uint32)(unsafe.Add(nil, descriptor+structNumFieldsOffset))
	vectorWords := *(*uint32)(unsafe.Add(nil, descriptor+structVectorWordsOffset))
	if numFields == 0 {
		return nil, nil
	}
	if vectorWords == 0 {
		return nil, fmt.Errorf("field offsets of %s: %d fields but no field-offset vector", t.Name(), numFields)
	}
	// The vector's entries are uint32, not words: a struct field offset is
	// bounded by the struct's size. Reading them as words would give the
	// second field's offset shifted into the first field's high half, which
	// is a plausible large integer rather than a fault.
	base := t.Pointer() + uintptr(vectorWords)*8
	offsets := make([]uintptr, numFields)
	for i := range offsets {
		offsets[i] = uintptr(*(*uint32)(unsafe.Add(nil, base+uintptr(i)*4)))
	}
	return offsets, nil
}
