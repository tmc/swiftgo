// Package swiftarray reads the storage buffer of a Swift Array<T>: its header
// and the elements laid out after it.
//
// It does not construct an Array. Nothing here allocates a buffer, and the
// package calls no runtime allocator. Every function takes a buffer Swift
// already built and whose lifetime the caller manages.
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
func (h Header) BridgedVerbatim() bool {
	return h.CapacityAndFlags&1 != 0
}

// ElementPointer returns a pointer to the element at index i, given a pointer
// to the first element. Elements begin one Header past the buffer pointer.
func ElementPointer(dataPtr unsafe.Pointer, index int, elementStride uintptr) unsafe.Pointer {
	return unsafe.Add(dataPtr, uintptr(index)*elementStride)
}

// ReadHeader reads the header of a Swift Array buffer. The buffer must be one
// Swift allocated, kept alive by a reference the caller holds.
func ReadHeader(arrayBufferPointer unsafe.Pointer) (Header, error) {
	if arrayBufferPointer == nil {
		return Header{}, errors.New("nil array buffer pointer")
	}
	h := *(*Header)(arrayBufferPointer)
	return h, nil
}
