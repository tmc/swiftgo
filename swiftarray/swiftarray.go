// Package swiftarray provides helpers for handling Swift Array<T> storage buffers and headers.
package swiftarray

import (
	"errors"
	"unsafe"
)

// Header represents the standard 32-byte header of a Swift Array buffer.
type Header struct {
	ObjectHeader uintptr // Refcount /isa
	Count        int
	Capacity     int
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
