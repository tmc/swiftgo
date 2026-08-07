package swiftcall

import (
	"unsafe"
)

// SwiftSelf is the value passed in the x20 register: a pointer to the
// receiver for instance methods, or the type metadata for static methods.
type SwiftSelf uintptr

// SwiftError holds the x21 register value after a throwing call. A non-zero
// value is a Swift error object owned by the caller.
type SwiftError uintptr

// IndirectReturnBuffer is a heap-allocated buffer for receiving a Swift
// indirect return value. The buffer is sized by the value witness table's
// stride and must be pinned for the duration of the call.
type IndirectReturnBuffer struct {
	buf []byte
}

// NewIndirectReturnBuffer allocates a buffer of the given stride.
func NewIndirectReturnBuffer(stride int) *IndirectReturnBuffer {
	return &IndirectReturnBuffer{buf: make([]byte, stride)}
}

// Ptr returns the buffer's address, suitable for passing as the x8 argument.
func (b *IndirectReturnBuffer) Ptr() uintptr {
	if len(b.buf) == 0 {
		return 0
	}
	return uintptr(unsafe.Pointer(&b.buf[0]))
}

// Bytes returns the buffer contents after the call.
func (b *IndirectReturnBuffer) Bytes() []byte {
	return b.buf
}
