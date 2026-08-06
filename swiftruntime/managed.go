//go:build darwin || linux

package swiftruntime

import (
	"errors"
	"fmt"
	"runtime"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
)

// ManagedValue wraps a pointer to a Swift value on the heap or in an allocated buffer.
// It uses runtime.Pinner to pin the memory buffer across foreign calls.
// Callers MUST explicitly call Destroy to clean up non-trivial values.
type ManagedValue struct {
	typ    Type
	buf    []byte
	ptr    unsafe.Pointer
	pinner runtime.Pinner
}

// NewManagedValue allocates a stride-sized buffer for a Swift value of type t,
// pins it with runtime.Pinner, and returns a ManagedValue.
func NewManagedValue(t Type) (*ManagedValue, error) {
	if !t.Valid() {
		return nil, errors.New("invalid type")
	}
	layout := t.Layout()
	if layout.Stride == 0 {
		return nil, errors.New("zero stride type")
	}
	// Allocate stride-sized buffer as required by Swift ABI memory layout.
	buf := make([]byte, layout.Stride)
	ptr := unsafe.Pointer(&buf[0])

	mv := &ManagedValue{
		typ: t,
		buf: buf,
		ptr: ptr,
	}
	mv.pinner.Pin(ptr)

	return mv, nil
}

// Pointer returns the raw pointer to the underlying Swift value buffer.
func (mv *ManagedValue) Pointer() unsafe.Pointer {
	return mv.ptr
}

// Type returns the Type metadata of the managed value.
func (mv *ManagedValue) Type() Type {
	return mv.typ
}

// Destroy explicitly unpins the buffer and destroys non-trivial values ahead of garbage collection.
func (mv *ManagedValue) Destroy() error {
	if mv.ptr == nil {
		return nil
	}
	mv.pinner.Unpin()
	err := mv.typ.Destroy(mv.ptr)
	mv.ptr = nil
	mv.buf = nil
	return err
}

// Retain increments the reference count of a Swift class instance or heap object using swift_retain.
// It returns an error if the swift_retain symbol was not resolved.
func (rt *Runtime) Retain(obj uintptr) (uintptr, error) {
	if obj == 0 {
		return 0, nil
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.api.swiftRetain == 0 {
		return 0, errors.New("swift_retain symbol not resolved")
	}
	args := [7]uintptr{obj}
	swiftcall.Call(rt.api.swiftRetain, 0, &args, 1)
	return obj, nil
}

// Release decrements the reference count of a Swift class instance or heap object using swift_release.
func (rt *Runtime) Release(obj uintptr) {
	if obj == 0 {
		return
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.api.swiftRelease == 0 {
		return
	}
	args := [7]uintptr{obj}
	swiftcall.Call(rt.api.swiftRelease, 0, &args, 1)
}

// ErrorRelease decrements the reference count of a Swift error object (returned in x21) using swift_errorRelease.
func (rt *Runtime) ErrorRelease(errObj uintptr) {
	if errObj == 0 {
		return
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.api.swiftErrorRelease == 0 {
		return
	}
	args := [7]uintptr{errObj}
	swiftcall.Call(rt.api.swiftErrorRelease, 0, &args, 1)
}

// SwiftError wraps a non-zero x21 error pointer from Swift.
type SwiftError struct {
	Ptr uintptr
}

func (e *SwiftError) Error() string {
	return fmt.Sprintf("swift error at %#x", e.Ptr)
}

// ExtractError checks the x21 error pointer returned by a swiftcall.Call.
// If errPtr is non-zero, it wraps it in a *SwiftError.
func ExtractError(errPtr uintptr) error {
	if errPtr == 0 {
		return nil
	}
	return &SwiftError{Ptr: errPtr}
}
