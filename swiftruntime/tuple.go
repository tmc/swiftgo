//go:build darwin || linux

package swiftruntime

import (
	"errors"
	"fmt"
	"runtime"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
)

// maxTupleElements is TargetTupleTypeFlags::NumElementsMask (0x0000FFFF) from
// include/swift/ABI/MetadataValues.h. Counts above this would collide with
// flag bits (such as NonConstantLabelsMask at bit 16).
const maxTupleElements = 0xFFFF

// TupleType returns the unlabeled Swift tuple metadata for elems, instantiated
// through swift_getTupleTypeMetadata / 2 / 3.
//
// Zero elements returns the canonical empty tuple metadata () (Swift.Void).
// Single-element unlabeled tuples do not exist in Swift's type system and are
// rejected; callers should use the element [Type] directly. Two or more
// elements return the canonical tuple metadata matching Swift's layout and
// value witness table.
func (rt *Runtime) TupleType(elems ...Type) (Type, error) {
	if rt == nil {
		return Type{}, errors.New("nil runtime")
	}
	if len(elems) == 1 {
		return Type{}, errors.New("unlabeled single-element tuple does not exist in Swift; use the element type directly")
	}
	if len(elems) > maxTupleElements {
		return Type{}, fmt.Errorf("tuple has %d elements; maximum is %d", len(elems), maxTupleElements)
	}
	for i, e := range elems {
		if !e.Valid() {
			return Type{}, fmt.Errorf("tuple element %d: invalid type", i)
		}
		if e.rt != rt {
			return Type{}, fmt.Errorf("tuple element %d: belongs to another runtime", i)
		}
	}

	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.api.lib == 0 {
		return Type{}, errors.New("runtime is closed")
	}

	var r1, r2 uintptr
	var err error
	switch {
	case len(elems) == 2 && rt.api.getTupleTypeMetadata2 != 0:
		args := [7]uintptr{0, elems[0].Pointer(), elems[1].Pointer(), 0, 0}
		r1, r2, _, _, err = swiftcall.Call(rt.api.getTupleTypeMetadata2, 0, &args, 5)
	case len(elems) == 3 && rt.api.getTupleTypeMetadata3 != 0:
		args := [7]uintptr{0, elems[0].Pointer(), elems[1].Pointer(), elems[2].Pointer(), 0, 0}
		r1, r2, _, _, err = swiftcall.Call(rt.api.getTupleTypeMetadata3, 0, &args, 6)
	default:
		if rt.api.getTupleTypeMetadata == 0 {
			return Type{}, errors.New("libswiftCore does not export swift_getTupleTypeMetadata")
		}
		if len(elems) == 0 {
			args := [7]uintptr{0, 0, 0, 0, 0}
			r1, r2, _, _, err = swiftcall.Call(rt.api.getTupleTypeMetadata, 0, &args, 5)
		} else {
			ptrs := make([]uintptr, len(elems))
			for i, e := range elems {
				ptrs[i] = e.Pointer()
			}
			var pinner runtime.Pinner
			pinner.Pin(&ptrs[0])
			defer pinner.Unpin()
			args := [7]uintptr{0, uintptr(len(elems)), uintptr(unsafe.Pointer(&ptrs[0])), 0, 0}
			r1, r2, _, _, err = swiftcall.Call(rt.api.getTupleTypeMetadata, 0, &args, 5)
			runtime.KeepAlive(ptrs)
		}
	}
	if err != nil {
		return Type{}, fmt.Errorf("tuple metadata (%d elements): %w", len(elems), err)
	}
	if r1 == 0 {
		return Type{}, fmt.Errorf("tuple metadata (%d elements): %w", len(elems), ErrNotFound)
	}
	if r2 != 0 {
		return Type{}, fmt.Errorf("tuple metadata (%d elements): incomplete metadata state %#x", len(elems), r2)
	}
	typ := Type{rt: rt, ptr: toBytePtr(r1)}
	if k := typ.Kind(); k != KindTuple {
		return Type{}, fmt.Errorf("tuple metadata (%d elements): got kind %v, want tuple", len(elems), k)
	}
	return typ, nil
}

// TupleElementOffsets returns the byte offset of each element of a tuple type,
// in declaration order, read out of TargetTupleTypeMetadata:
//
//	+0   Kind (KindTuple == 0x301)
//	+8   NumElements
//	+16  Labels
//	+24  Elements[0].Type
//	+32  Elements[0].Offset
//	...
//
// Types other than tuples are refused. For the empty tuple (), it returns
// (nil, nil).
func (t Type) TupleElementOffsets() ([]uintptr, error) {
	if !t.Valid() {
		return nil, errors.New("invalid type")
	}
	if t.rt.isClosed() {
		return nil, errors.New("runtime is closed")
	}
	if k := t.Kind(); k != KindTuple {
		return nil, fmt.Errorf("tuple element offsets of %s: a %v is not a tuple", t.Name(), k)
	}
	wordSize := unsafe.Sizeof(uintptr(0))
	numElements := *(*uintptr)(unsafe.Add(unsafe.Pointer(t.ptr), wordSize))
	if numElements == 0 {
		return nil, nil
	}
	if numElements > maxTupleElements {
		return nil, fmt.Errorf("tuple element offsets of %s: element count %d exceeds limit %d", t.Name(), numElements, maxTupleElements)
	}
	layout := t.Layout()
	offsets := make([]uintptr, numElements)
	for i := uintptr(0); i < numElements; i++ {
		elemPtr := *(*uintptr)(unsafe.Add(unsafe.Pointer(t.ptr), (3+2*i)*wordSize))
		if elemPtr == 0 {
			return nil, fmt.Errorf("tuple element offsets of %s: element %d has nil metadata", t.Name(), i)
		}
		off := *(*uintptr)(unsafe.Add(unsafe.Pointer(t.ptr), (4+2*i)*wordSize))
		elemLayout := Type{rt: t.rt, ptr: toBytePtr(elemPtr)}.Layout()
		if off > layout.Stride || elemLayout.Size > layout.Stride-off {
			return nil, fmt.Errorf("tuple element offsets of %s: element %d offset %d (size %d) exceeds tuple stride %d",
				t.Name(), i, off, elemLayout.Size, layout.Stride)
		}
		offsets[i] = off
	}
	return offsets, nil
}
