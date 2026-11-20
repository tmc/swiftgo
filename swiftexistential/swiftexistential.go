//go:build darwin || linux

package swiftexistential

import (
	"errors"
	"fmt"
	"runtime"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

// The opaque existential container's layout, measured on darwin/arm64 three
// ways that agree: Swift's own MemoryLayout, the disassembly of a Swift
// function returning one, and reading back a container Swift wrote into a Go
// buffer through x8.
//
//	+0  .. +24  inline value buffer, three words
//	+24         const Metadata *      the payload's dynamic type
//	+32         const WitnessTable *  payload : P
//
// A class-constrained protocol's existential is a different shape — sixteen
// bytes, a reference and its tables, with no value buffer at all — and a
// composition carries one more table word per protocol. [NewBuilder] rejects
// both by measuring the size rather than trusting the caller's spelling.
const (
	metadataOffset = 24
	witnessOffset  = 32

	// ContainerSize is the size of a single-protocol opaque container.
	ContainerSize = witnessOffset + 8
)

// corePath is the Swift standard library, whose box projection Payload calls.
const corePath = "/usr/lib/swift/libswiftCore.dylib"

// A Builder resolves one existential type and allocates containers of it. The
// zero value is not usable; call [NewBuilder].
//
// A Builder holds no state that changes, so it is safe for concurrent use.
type Builder struct {
	rt         *swiftruntime.Runtime
	typ        swiftruntime.Type
	projectBox uintptr
}

// NewBuilder resolves the existential type named by its runtime mangled name —
// "12swiftfixture9T2axValue_p" for any swiftfixture.T2axValue (as emitted by
// github.com/tmc/swiftgen/swiftmangle) — and returns a Builder for it.
//
// The metadata is checked, not assumed. It must be an existential and it must
// be [ContainerSize] bytes wide: a class-constrained protocol resolves to a
// sixteen-byte class container and a composition to a wider one, and writing
// the opaque layout into either scribbles past the value. Refusing here is what
// keeps that mistake out of the containers this package hands to Swift.
//
// The runtime is deliberately never closed: the metadata it hands back is valid
// only while the image is mapped, and a Builder outlives this call.
func NewBuilder(rt *swiftruntime.Runtime, mangled string) (*Builder, error) {
	if rt == nil {
		return nil, errors.New("swiftexistential: nil runtime")
	}
	if mangled == "" {
		return nil, errors.New("swiftexistential: empty mangled name")
	}
	typ, err := rt.TypeByMangledName(mangled)
	if err != nil {
		return nil, fmt.Errorf("swiftexistential: existential metadata %s: %w", mangled, err)
	}
	if kind := typ.Kind(); kind != swiftruntime.KindExistential {
		return nil, fmt.Errorf("swiftexistential: %s resolves to a %v, not an existential", mangled, kind)
	}
	if size := typ.Layout().Size; size != ContainerSize {
		return nil, fmt.Errorf("swiftexistential: %s has a %d-byte container; only the %d-byte single-protocol opaque container is measured",
			mangled, size, ContainerSize)
	}
	handle, err := dl.Dlopen(corePath, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		return nil, fmt.Errorf("swiftexistential: open %s: %w", corePath, err)
	}
	projectBox, err := dl.Dlsym(handle, "swift_projectBox")
	if err != nil {
		return nil, fmt.Errorf("swiftexistential: resolve swift_projectBox: %w", err)
	}
	return &Builder{rt: rt, typ: typ, projectBox: projectBox}, nil
}

// Type is the existential type's own metadata. Its value witnesses are what
// copy, take and destroy a container, and they are correct for a boxed payload
// and an inline one alike.
func (b *Builder) Type() swiftruntime.Type { return b.typ }

// New allocates uninitialized storage for one container.
//
// Nothing has written a value into it yet, so it is not a container: destroying
// it would run the witness over zeroes. Whatever fills it — a Swift call that
// returns any P through the indirect-result register, [Value.Copy], or
// [Value.Take] — calls [Value.SetInitialized] afterwards.
func (b *Builder) New() (*Value, error) {
	if b == nil {
		return nil, errors.New("swiftexistential: nil Builder")
	}
	mv, err := swiftruntime.NewManagedValue(b.typ)
	if err != nil {
		return nil, fmt.Errorf("swiftexistential: allocate container: %w", err)
	}
	return &Value{b: b, mv: mv}, nil
}

// A Value is one existential container the caller owns: storage for the
// forty bytes, pinned for as long as Swift may hold its address.
//
// It must be destroyed exactly once, with [Value.Destroy].
type Value struct {
	b  *Builder
	mv *swiftruntime.ManagedValue
}

// Pointer is the container's address, which is what an "any P" argument
// travels as: the parameter is passed as a pointer to the container in one
// integer register, and the convention is +0 guaranteed, so the callee neither
// consumes nor releases it and this Value stays the caller's to destroy.
func (v *Value) Pointer() unsafe.Pointer {
	if v == nil || v.mv == nil {
		return nil
	}
	return v.mv.Pointer()
}

// SetInitialized records that a container has been written into the storage,
// so that Destroy runs the existential type's destroy witness over it.
func (v *Value) SetInitialized() {
	if v != nil && v.mv != nil {
		v.mv.SetInitialized()
	}
}

// words reads the container as five words, after checking it holds a value.
func (v *Value) words() (*[5]uintptr, error) {
	if v == nil || v.mv == nil || v.mv.Pointer() == nil {
		return nil, errors.New("swiftexistential: destroyed or zero container")
	}
	if !v.mv.Initialized() {
		return nil, errors.New("swiftexistential: container holds no value")
	}
	return (*[5]uintptr)(v.mv.Pointer()), nil
}

// PayloadType is the dynamic type of the value in the container, read out of
// the metadata word the container carries. It is what makes the container
// self-describing: the static type says only which protocol was satisfied.
func (v *Value) PayloadType() (swiftruntime.Type, error) {
	w, err := v.words()
	if err != nil {
		return swiftruntime.Type{}, err
	}
	t, err := v.b.rt.TypeFromPointer(w[metadataOffset/8])
	if err != nil {
		return swiftruntime.Type{}, fmt.Errorf("swiftexistential: payload metadata: %w", err)
	}
	return t, nil
}

// WitnessTable is the protocol witness table the container carries, which is
// how the callee dispatches the protocol's requirements on the payload.
func (v *Value) WitnessTable() (uintptr, error) {
	w, err := v.words()
	if err != nil {
		return 0, err
	}
	return w[witnessOffset/8], nil
}

// Boxed reports whether the payload lives in a separately allocated box rather
// than in the container's inline buffer.
//
// The answer is the payload's own value witness flag, which is the runtime's
// decision and the only authority. It is deliberately not a size comparison:
// swiftfixture's T2axInline and T2axWeak are both sixteen bytes and land on
// opposite sides, because a weak reference cannot be taken bitwise. A caller
// that sorted by size would read T2axWeak's box pointer as the value and get a
// plausible integer with no fault.
func (v *Value) Boxed() (bool, error) {
	t, err := v.PayloadType()
	if err != nil {
		return false, err
	}
	return !t.Layout().Inline, nil
}

// Payload is the address of the value inside the container: the container
// itself when the payload is inline, and the projection of the box when it is
// not. The pointer is valid until the container is destroyed.
//
// This is the one indirection the specification's section 3.2 is about. Reading
// the container's first word as the value when the payload is boxed returns the
// box address, and boxing a payload that is inline returns the box address too;
// both are plausible integers and neither faults.
func (v *Value) Payload() (unsafe.Pointer, error) {
	w, err := v.words()
	if err != nil {
		return nil, err
	}
	boxed, err := v.Boxed()
	if err != nil {
		return nil, err
	}
	if !boxed {
		return v.mv.Pointer(), nil
	}
	if v.b.projectBox == 0 {
		return nil, errors.New("swiftexistential: swift_projectBox is not resolved")
	}
	args := [7]uintptr{w[0]}
	r1, _, _, _, err := swiftcall.Call(v.b.projectBox, 0, &args, 1)
	if err != nil {
		return nil, fmt.Errorf("swiftexistential: project box: %w", err)
	}
	runtime.KeepAlive(v)
	if r1 == 0 {
		return nil, errors.New("swiftexistential: swift_projectBox returned nil")
	}
	// unsafe.Add from nil converts without the uintptr-to-pointer round trip
	// vet flags: the box is Swift's heap, which the Go collector neither
	// moves nor traces.
	return unsafe.Add(nil, r1), nil
}

// Copy returns a second owned container holding the same value, by running the
// existential type's initializeWithCopy witness. Both containers must be
// destroyed.
//
// The witness is the runtime's own and is correct for both residencies with no
// branch here: an inline payload is copied with its own copy witness, and a
// boxed one is shared by retaining the box. A boxed copy therefore has the same
// first word as its source, which is what copy-on-write means at this boundary.
func (v *Value) Copy() (*Value, error) {
	if _, err := v.words(); err != nil {
		return nil, err
	}
	dst, err := v.b.New()
	if err != nil {
		return nil, err
	}
	if err := v.b.typ.Copy(dst.mv.Pointer(), v.mv.Pointer()); err != nil {
		dst.mv.Discard()
		return nil, fmt.Errorf("swiftexistential: copy: %w", err)
	}
	runtime.KeepAlive(v)
	dst.SetInitialized()
	return dst, nil
}

// Take moves the value out of v into a new container, leaving v holding
// nothing. The returned container owes the one destroy v owed.
//
// It is not a plain copy of the forty bytes: v must stop naming the value, or
// destroying both would be a double free. It is not a Copy either — nothing is
// retained — so a caller that copied when it meant to take leaks and one that
// took when it meant to copy over-releases.
func (v *Value) Take() (*Value, error) {
	if _, err := v.words(); err != nil {
		return nil, err
	}
	dst, err := v.b.New()
	if err != nil {
		return nil, err
	}
	if err := v.b.typ.Take(dst.mv.Pointer(), v.mv.Pointer()); err != nil {
		dst.mv.Discard()
		return nil, fmt.Errorf("swiftexistential: take: %w", err)
	}
	runtime.KeepAlive(v)
	dst.SetInitialized()
	// The value moved: v names storage that no longer holds one, so its
	// buffer is released without running the destroy witness.
	v.mv.Discard()
	v.mv = nil
	return dst, nil
}

// Destroy runs the existential type's destroy witness over the container and
// releases its storage. It must be called exactly once for every container the
// caller owns, and is a no-op for one already destroyed or taken from.
//
// The witness releases a boxed payload's box and destroys an inline payload in
// place; which one it does is its business, not this package's.
func (v *Value) Destroy() error {
	if v == nil || v.mv == nil {
		return nil
	}
	err := v.mv.Destroy()
	v.mv = nil
	if err != nil {
		return fmt.Errorf("swiftexistential: destroy: %w", err)
	}
	return nil
}
