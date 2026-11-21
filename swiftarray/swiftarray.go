package swiftarray

import (
	"errors"
	"unsafe"
)

// Header is the 32-byte header at the start of a Swift Array buffer: a
// two-word HeapObject followed by the array body.
//
// The heap object is a metadata pointer and a refcount word, per
// include/swift/ABI/HeapObject.h. An earlier revision of this type carried one
// word for the two, which read the refcount as the element count.
type Header struct {
	Metadata         uintptr
	RefCounts        uintptr
	Count            int
	CapacityAndFlags uint
}

// Capacity returns the element capacity. Swift stores it shifted left one bit,
// with the low bit recording whether the element type bridges to Objective-C
// verbatim; see _SwiftArrayBodyStorage in stdlib/public/core/ArrayBody.swift.
func (h Header) Capacity() int {
	return int(h.CapacityAndFlags >> 1)
}

// BridgedVerbatim reports whether the element type is bridged verbatim, the low
// bit of the capacity word.
//
// It is true when an element can be handed to Objective-C as an id with no
// conversion, which a class reference can and Int cannot. Measured on
// darwin/arm64: false for Array<Int>, true for an Array of a Swift class.
func (h Header) BridgedVerbatim() bool {
	return h.CapacityAndFlags&1 != 0
}

// ElementPointer returns a pointer to the element at index i, given a pointer
// to the first element. Elements begin one Header past the buffer pointer.
//
// It returns nil if dataPtr is nil, index is negative, or index*elementStride
// overflows uintptr.
func ElementPointer(dataPtr unsafe.Pointer, index int, elementStride uintptr) unsafe.Pointer {
	if dataPtr == nil || index < 0 {
		return nil
	}
	if index == 0 || elementStride == 0 {
		return dataPtr
	}
	idx := uintptr(index)
	if idx > ^uintptr(0)/elementStride {
		return nil
	}
	return unsafe.Add(dataPtr, idx*elementStride)
}

// ReadHeader reads the header of a Swift Array buffer. The buffer must be one
// Swift allocated, kept alive by a reference the caller holds.
//
// ReadHeader checks that the pointer is non-nil and properly aligned for
// [Header]. Whether it addresses an Array buffer at all is the caller's
// contract: a wrong pointer reads 32 bytes of whatever is there and reports
// them as a header, or faults. Do not read this error as validation.
func ReadHeader(arrayBufferPointer unsafe.Pointer) (Header, error) {
	if arrayBufferPointer == nil {
		return Header{}, errors.New("nil array buffer pointer")
	}
	if uintptr(arrayBufferPointer)%unsafe.Alignof(Header{}) != 0 {
		return Header{}, errors.New("unaligned array buffer pointer")
	}
	h := *(*Header)(arrayBufferPointer)
	return h, nil
}
