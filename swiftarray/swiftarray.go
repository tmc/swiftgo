package swiftarray

import (
	"errors"
	"unsafe"
)

// Header is the 32-byte header at the start of a Swift Array buffer: a
// two-word HeapObject (metadata pointer and refcount word, per
// include/swift/ABI/HeapObject.h) followed by the array count and capacity
// words.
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

// BridgedVerbatim reports whether the element type is bridged verbatim, stored
// in the low bit of CapacityAndFlags.
//
// It is true when an element can be handed to Objective-C as an id with no
// conversion — for example, false for Array<Int> and true for an Array of a
// Swift class.
func (h Header) BridgedVerbatim() bool {
	return h.CapacityAndFlags&1 != 0
}

// ElementPointer returns a pointer to the element at index, given a pointer to
// the first element. Elements begin one [Header] past the buffer pointer.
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

// bridgeObjectTagShift is the bit offset of the high tag byte in a 64-bit
// Swift _BridgeObject word. Bridged Objective-C collections (such as NSArray
// bridged into Swift [AnyObject]) set high tag bits (e.g. bit 62) that arm64
// Top Byte Ignore would otherwise mask out during pointer dereference.
const bridgeObjectTagShift = 56

func isTaggedBridgeObject(p uintptr) bool {
	return uint64(p)>>bridgeObjectTagShift != 0
}

// ReadHeader reads the header of a Swift Array buffer. The buffer must be one
// Swift allocated, kept alive by a reference the caller holds.
//
// ReadHeader checks that the pointer is non-nil, carries no non-native
// _BridgeObject tag bits (such as a Cocoa-bridged NSArray), and is properly
// aligned for [Header]. Whether an untagged pointer addresses a native Array
// buffer at all is the caller's contract: a wrong pointer reads 32 bytes of
// whatever is there and reports them as a header, or faults. Do not read this
// error as validation.
func ReadHeader(arrayBufferPointer unsafe.Pointer) (Header, error) {
	if arrayBufferPointer == nil {
		return Header{}, errors.New("nil array buffer pointer")
	}
	if isTaggedBridgeObject(uintptr(arrayBufferPointer)) {
		return Header{}, errors.New("swiftarray: non-native bridged Array storage is unsupported")
	}
	if uintptr(arrayBufferPointer)%unsafe.Alignof(Header{}) != 0 {
		return Header{}, errors.New("unaligned array buffer pointer")
	}
	h := *(*Header)(arrayBufferPointer)
	return h, nil
}
