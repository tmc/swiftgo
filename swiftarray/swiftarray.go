// Package swiftarray provides helpers for handling Swift Array<T> storage buffers and headers.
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

// SliceHeader describes a slice pointing to an Array's contiguous elements.
type SliceHeader struct {
	Data unsafe.Pointer
	Len  int
	Cap  int
}

// ElementPointer returns a pointer to the element at index i in buffer ptr.
func ElementPointer(dataPtr unsafe.Pointer, index int, elementStride uintptr) unsafe.Pointer {
	return unsafe.Add(dataPtr, uintptr(index)*elementStride)
}

// ReadHeader extracts count and capacity from a Swift Array buffer pointer.
func ReadHeader(arrayBufferPointer unsafe.Pointer) (Header, error) {
	if arrayBufferPointer == nil {
		return Header{}, errors.New("nil array buffer pointer")
	}
	h := *(*Header)(arrayBufferPointer)
	return h, nil
}
