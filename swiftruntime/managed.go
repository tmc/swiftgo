//go:build darwin || linux

package swiftruntime

import (
	"errors"
	"fmt"
	"runtime"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
)

// ManagedValue wraps a pointer to a Swift value on the heap or in an allocated
// buffer. It pins the buffer with [runtime.Pinner] so Swift may hold the
// address across a call.
//
// The caller owns the value and must call [ManagedValue.Destroy] exactly once,
// on every path, ordinarily with defer. Dropping a ManagedValue without
// destroying it is not a slow leak: the pinner still holds the buffer, so the
// next garbage collection panics the process with
//
//	runtime.Pinner: found leaking pinned pointer; forgot to call Unpin()?
//
// There is deliberately no cleanup that unpins on the caller's behalf.
// Unpinning is the lesser half of Destroy; the other half runs the type's
// destroy witness, which releases whatever Swift references the value holds. A
// cleanup could only do the first, so it would trade a loud, located crash for
// a silent leak inside the Swift runtime, with no caller left to return the
// witness's error to.
type ManagedValue struct {
	typ    Type
	buf    []byte
	ptr    unsafe.Pointer
	pinner runtime.Pinner

	// initialized records whether the buffer holds a live value. A fresh
	// buffer holds zeroes, which are not a valid value of most types, so
	// destroying one would hand the witness a null class reference to
	// release. Callers say when Swift has written to it.
	initialized bool

	// projected holds the original enum type while mv's payload has been
	// destructively projected in place via [ManagedValue.ProjectEnumData].
	// While projected is valid, typ is the payload type so [ManagedValue.Destroy]
	// destroys the live payload rather than calling the enum's destroy witness
	// over stripped tag bits, and [ManagedValue.InjectEnumTag] restores typ.
	projected Type
}

// NewManagedValue allocates a stride-sized, alignment-honoring buffer for a
// Swift value of type t, pins it with [runtime.Pinner], and returns a
// [ManagedValue]. The buffer begins uninitialized; call
// [ManagedValue.SetInitialized] after Swift writes a value into it, or
// [ManagedValue.InitializeCopy] to copy an existing value.
func NewManagedValue(t Type) (*ManagedValue, error) {
	if !t.Valid() {
		return nil, errors.New("invalid type")
	}
	if t.rt.isClosed() {
		return nil, errors.New("runtime is closed")
	}
	layout := t.Layout()
	if layout.Stride == 0 {
		return nil, errors.New("zero stride type")
	}
	// The buffer is stride-sized, not size-sized: stride includes the tail
	// padding a following element would need, and Swift may write it.
	//
	// Alignment is the type's, not Go's. Go guarantees only enough
	// alignment for the element type, which for a byte slice is one, and
	// in practice gives eight; a type whose value witness table asks for
	// sixteen -- SIMD16<UInt8>, for one -- would be written to a misaligned
	// address. Over-allocate by align-1 and start at the first aligned
	// offset inside the slice, keeping the whole slice referenced so the
	// interior pointer stays alive.
	align := layout.Alignment
	if align == 0 {
		align = 1
	}
	buf := make([]byte, layout.Stride+align-1)
	off := (align - uintptr(unsafe.Pointer(&buf[0]))%align) % align
	ptr := unsafe.Pointer(&buf[off])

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
	if mv == nil {
		return nil
	}
	return mv.ptr
}

// Type returns the Type metadata of the managed value.
func (mv *ManagedValue) Type() Type {
	if mv == nil {
		return Type{}
	}
	return mv.typ
}

// SetInitialized records that Swift has written a value into the buffer, so
// that Destroy runs the destroy witness over it. Call it after the call that
// initializes the buffer, and not before: a buffer of zeroes is not a value.
// It is a no-op on a nil or already-closed ManagedValue.
func (mv *ManagedValue) SetInitialized() {
	if mv == nil || mv.ptr == nil {
		return
	}
	mv.initialized = true
}

// InitializeCopy initializes mv with a copy of the Swift value at src.
//
// src must point at one initialized value of mv's type and remain pinned for
// the call. On success mv owns the copied value and [ManagedValue.Destroy]
// will destroy it. It is an error to initialize one ManagedValue twice.
func (mv *ManagedValue) InitializeCopy(src unsafe.Pointer) error {
	if mv == nil || mv.ptr == nil {
		return errors.New("managed value is closed")
	}
	if mv.typ.rt.isClosed() {
		return errors.New("runtime is closed")
	}
	if mv.initialized {
		return errors.New("managed value is already initialized")
	}
	if src == nil {
		return errors.New("nil source value")
	}
	if err := mv.typ.Copy(mv.ptr, src); err != nil {
		return err
	}
	mv.initialized = true
	return nil
}

// Initialized reports whether the buffer is known to hold a live value.
func (mv *ManagedValue) Initialized() bool {
	if mv == nil {
		return false
	}
	return mv.initialized
}

// TakeClassReference transfers an owned class reference out of mv. mv must
// hold an initialized Swift class value. The returned reference remains +1;
// mv no longer owns a Swift value or pinned storage.
func (mv *ManagedValue) TakeClassReference() (uintptr, error) {
	if mv == nil || mv.ptr == nil || !mv.initialized {
		return 0, errors.New("managed value is closed")
	}
	if mv.typ.rt.isClosed() {
		return 0, errors.New("runtime is closed")
	}
	if mv.typ.Kind() != KindClass {
		return 0, fmt.Errorf("managed value has type %s, not class", mv.typ.Name())
	}
	layout := mv.typ.Layout()
	if layout.Size != unsafe.Sizeof(uintptr(0)) || layout.Alignment > unsafe.Alignof(uintptr(0)) {
		return 0, fmt.Errorf("class value layout size=%d alignment=%d", layout.Size, layout.Alignment)
	}
	object := *(*uintptr)(mv.ptr)
	if object == 0 {
		return 0, errors.New("nil class reference")
	}
	mv.Discard()
	return object, nil
}

// Destroy runs the destroy witness over the value and releases the buffer. It
// is safe to call more than once, and does nothing for a nil receiver or a
// buffer that was never initialized.
//
// The witness runs before the buffer is unpinned. Unpinning first lets the
// collector move or reclaim the buffer while the witness is still reading the
// value out of it, which releases whatever now occupies that address.
func (mv *ManagedValue) Destroy() error {
	if mv == nil || mv.ptr == nil {
		return nil
	}
	var err error
	if mv.initialized {
		err = mv.typ.Destroy(mv.ptr)
		mv.initialized = false
	}
	mv.projected = Type{}
	// No test asserts that the witness runs first, and none can. Pin state
	// is not observable: runtime.Pinner exposes only Pin and Unpin, and
	// runtime.isPinned is not linkname-pullable -- a //go:linkname to it
	// fails at link time with "invalid reference to runtime.isPinned". So no
	// test can ask whether the buffer is pinned at the moment the witness
	// reads it, whatever it puts in the witness's place.
	//
	// Nor is the effect observable. Go's collector does not move heap
	// objects, so today the pin cannot be the difference between a valid and
	// a stale address; the rule is a contract against a collector that
	// might. The other half, reclamation, cannot bite here either: mv.buf
	// still holds the slice and mv is live to the end of the method, so the
	// buffer is reachable whether or not it is pinned. Swapping these two
	// statements and running the suite under -race, GOGC=1,
	// GOEXPERIMENT=cgocheck2 and -d=checkptr=2 leaves everything green --
	// that was measured, not assumed. cgocheck in particular can never see
	// this: swiftcall.Call takes a uintptr and never crosses cgo, so the
	// pointer-passing rules never engage.
	//
	// Keep the order anyway, and do not "clean it up" into a defer. The
	// order is the contract; that it is currently unfalsifiable is a fact
	// about Go's collector, not a licence to invert it.
	mv.pinner.Unpin()
	mv.ptr = nil
	mv.buf = nil
	return err
}

// Discard releases a buffer whose Swift value was consumed by another call
// or was never initialized. Unlike Destroy, it does not run the value witness.
func (mv *ManagedValue) Discard() {
	if mv == nil || mv.ptr == nil {
		return
	}
	mv.initialized = false
	mv.projected = Type{}
	mv.pinner.Unpin()
	mv.ptr = nil
	mv.buf = nil
}

// Disown marks an initialized ManagedValue as consumed by Swift (for example
// after an @in / OwnershipTake parameter handoff) and releases its pinned Go
// storage without running the Swift destroy witness.
//
// Disown is idempotent and safe to call on a nil or already-consumed
// ManagedValue, and leaves any subsequent [ManagedValue.Destroy] a no-op.
// Use [ManagedValue.Discard] for uninitialized cleanup paths.
func (mv *ManagedValue) Disown() {
	if mv == nil || mv.ptr == nil {
		return
	}
	mv.initialized = false
	mv.projected = Type{}
	mv.pinner.Unpin()
	mv.ptr = nil
	mv.buf = nil
}

// Retain increments the reference count of a Swift class instance or heap object using swift_retain.
// It returns an error if the swift_retain symbol was not resolved.
func (rt *Runtime) Retain(obj uintptr) (uintptr, error) {
	if rt == nil {
		return 0, errors.New("nil runtime")
	}
	if obj == 0 {
		return 0, nil
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.api.lib == 0 {
		return 0, errors.New("runtime is closed")
	}
	if rt.api.swiftRetain == 0 {
		return 0, errors.New("swift_retain symbol not resolved")
	}
	args := [7]uintptr{obj}
	swiftcall.Call(rt.api.swiftRetain, 0, &args, 1)
	return obj, nil
}

// Release decrements the reference count of a Swift class instance or heap object using swift_release.
func (rt *Runtime) Release(obj uintptr) {
	if rt == nil || obj == 0 {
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

// RetainCount reports the strong reference count of a Swift class instance
// through swift_retainCount. It is intended for diagnostics and ownership
// verification rather than control flow.
//
// It returns an error if the runtime does not export swift_retainCount rather
// than reporting zero, which would be indistinguishable from a released object.
func (rt *Runtime) RetainCount(obj uintptr) (uint64, error) {
	if rt == nil {
		return 0, errors.New("nil runtime")
	}
	if obj == 0 {
		return 0, errors.New("retain count of a null reference")
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.api.lib == 0 {
		return 0, errors.New("runtime is closed")
	}
	if rt.api.swiftRetainCount == 0 {
		return 0, errors.New("swift_retainCount symbol not resolved")
	}
	args := [7]uintptr{obj}
	r1, _, _, _, err := swiftcall.Call(rt.api.swiftRetainCount, 0, &args, 1)
	if err != nil {
		return 0, err
	}
	return uint64(r1), nil
}

// ObjectType names the dynamic type of a Swift class instance, through
// swift_getObjectType.
//
// The runtime entry point is used rather than a load of the object's first
// word: the first word of an instance is its isa, which for a Swift class
// backed by Objective-C interop is an Objective-C class pointer and not
// metadata, and swift_getObjectType is the function that knows which it is.
func (rt *Runtime) ObjectType(obj uintptr) (Type, error) {
	if rt == nil {
		return Type{}, errors.New("nil runtime")
	}
	if obj == 0 {
		return Type{}, errors.New("type of a null reference")
	}
	rt.mu.Lock()
	if rt.api.lib == 0 {
		rt.mu.Unlock()
		return Type{}, errors.New("runtime is closed")
	}
	if rt.api.getObjectType == 0 {
		rt.mu.Unlock()
		return Type{}, errors.New("swift_getObjectType symbol not resolved")
	}
	args := [7]uintptr{obj}
	md, _, _, _, err := swiftcall.Call(rt.api.getObjectType, 0, &args, 1)
	rt.mu.Unlock()
	if err != nil {
		return Type{}, err
	}
	if md == 0 {
		return Type{}, errors.New("swift_getObjectType returned no metadata")
	}
	return rt.TypeFromPointer(md)
}

// ErrorRelease decrements the reference count of a Swift error object (returned in x21) using swift_errorRelease.
func (rt *Runtime) ErrorRelease(errObj uintptr) {
	if rt == nil || errObj == 0 {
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
