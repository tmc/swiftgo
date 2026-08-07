// Package swiftarray reads and builds the storage buffer of a Swift Array<T>:
// its header and the elements laid out after it.
//
// [ReadHeader] and [ElementPointer] read a buffer Swift already built and
// whose lifetime the caller manages. They allocate nothing.
//
// [Allocator] builds one, on darwin/arm64 only. It calls the standard
// library's array-literal intrinsic, not swift_allocObject: allocating the
// storage object by hand would also mean deriving the storage class metadata
// for the element type, which is what the intrinsic exists to do. See
// [NewAllocator] for what is resolved and why it is reachable.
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
func ElementPointer(dataPtr unsafe.Pointer, index int, elementStride uintptr) unsafe.Pointer {
	return unsafe.Add(dataPtr, uintptr(index)*elementStride)
}

// ReadHeader reads the header of a Swift Array buffer. The buffer must be one
// Swift allocated, kept alive by a reference the caller holds.
//
// The only thing ReadHeader can check is that the pointer is not nil. Whether
// it addresses an Array buffer at all is the caller's contract: a wrong
// pointer reads 32 bytes of whatever is there and reports them as a header,
// or faults. Do not read this error as validation.
func ReadHeader(arrayBufferPointer unsafe.Pointer) (Header, error) {
	if arrayBufferPointer == nil {
		return Header{}, errors.New("nil array buffer pointer")
	}
	h := *(*Header)(arrayBufferPointer)
	return h, nil
}
