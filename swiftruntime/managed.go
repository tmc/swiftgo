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
// For non-trivial types (where VWT Trivial flag bit 0x10000 is NOT set), ManagedValue
// attaches automatic cleanup via runtime.SetFinalizer to invoke VWT Destroy.
type ManagedValue struct {
	typ Type
	ptr unsafe.Pointer
}

// NewManagedValue allocates a buffer for a Swift value of type t, initializes it if needed,
// and returns a ManagedValue. If t is non-trivial, a cleanup is registered to invoke VWT Destroy.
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
		ptr: ptr,
	}

	if !layout.Trivial {
		runtime.SetFinalizer(mv, func(m *ManagedValue) {
			m.typ.Destroy(m.ptr)
		})
	}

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

// Destroy explicitly destroys the value ahead of garbage collection.
func (mv *ManagedValue) Destroy() error {
	if mv.ptr == nil {
		return nil
	}
	runtime.SetFinalizer(mv, nil)
	err := mv.typ.Destroy(mv.ptr)
	mv.ptr = nil
	return err
}

// Retain increments the reference count of a Swift class instance or heap object using swift_retain.
func (rt *Runtime) Retain(obj uintptr) uintptr {
	if obj == 0 {
		return 0
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.api.swiftRetain == 0 {
		return obj
	}
	args := [7]uintptr{obj}
	swiftcall.Call(rt.api.swiftRetain, 0, &args, 1)
	return obj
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
