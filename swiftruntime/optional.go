//go:build darwin || linux

package swiftruntime

import (
	"errors"
	"fmt"
	"runtime"
	"unsafe"
)

// NewOptionalSome constructs Optional.some by copying payload. The caller
// continues to own payload and must destroy it independently.
func (rt *Runtime) NewOptionalSome(payload *ManagedValue) (*ManagedValue, error) {
	return rt.newOptionalSome(payload, false)
}

// NewOptionalSomeTake constructs Optional.some by consuming payload. On
// success payload is empty and must not be used again.
func (rt *Runtime) NewOptionalSomeTake(payload *ManagedValue) (*ManagedValue, error) {
	return rt.newOptionalSome(payload, true)
}

func (rt *Runtime) newOptionalSome(payload *ManagedValue, take bool) (*ManagedValue, error) {
	if rt == nil {
		return nil, errors.New("nil runtime")
	}
	if payload == nil || payload.ptr == nil || !payload.initialized {
		return nil, errors.New("uninitialized payload")
	}
	if payload.typ.rt != rt {
		return nil, errors.New("payload belongs to another runtime")
	}
	elem := payload.typ
	optional, err := rt.optionalType(elem)
	if err != nil {
		return nil, err
	}
	value, err := NewManagedValue(optional)
	if err != nil {
		return nil, fmt.Errorf("allocate optional: %w", err)
	}
	if take {
		err = elem.Take(value.ptr, payload.ptr)
	} else {
		err = elem.Copy(value.ptr, payload.ptr)
	}
	runtime.KeepAlive(payload)
	if err != nil {
		value.Discard()
		return nil, fmt.Errorf("initialize optional payload: %w", err)
	}
	if take {
		payload.Discard()
	}
	if err := elem.StoreSinglePayloadTag(value.ptr, 0, 1); err != nil {
		_ = elem.Destroy(value.ptr)
		value.Discard()
		return nil, fmt.Errorf("store optional some tag: %w", err)
	}
	runtime.KeepAlive(value)
	value.SetInitialized()
	return value, nil
}

// NewOptionalNone constructs Optional.none for payload type.
func (rt *Runtime) NewOptionalNone(payload Type) (*ManagedValue, error) {
	if rt == nil {
		return nil, errors.New("nil runtime")
	}
	if !payload.Valid() {
		return nil, errors.New("invalid payload type")
	}
	if payload.rt != rt {
		return nil, errors.New("payload belongs to another runtime")
	}
	optional, err := rt.optionalType(payload)
	if err != nil {
		return nil, err
	}
	value, err := NewManagedValue(optional)
	if err != nil {
		return nil, fmt.Errorf("allocate optional: %w", err)
	}
	if err := payload.StoreSinglePayloadTag(value.ptr, 1, 1); err != nil {
		value.Discard()
		return nil, fmt.Errorf("store optional none tag: %w", err)
	}
	runtime.KeepAlive(value)
	value.SetInitialized()
	return value, nil
}

// OptionalType returns the Optional<elem> type for elem, instantiated via
// libswiftCore's Optional metadata accessor ($sSqMa).
func (rt *Runtime) OptionalType(elem Type) (Type, error) {
	if rt == nil {
		return Type{}, errors.New("nil runtime")
	}
	if !elem.Valid() {
		return Type{}, errors.New("invalid element type")
	}
	if elem.rt != rt {
		return Type{}, errors.New("element type belongs to another runtime")
	}
	return rt.optionalType(elem)
}

func (rt *Runtime) optionalType(elem Type) (Type, error) {
	rt.mu.Lock()
	if rt.api.lib == 0 {
		rt.mu.Unlock()
		return Type{}, errors.New("runtime is closed")
	}
	accessor := rt.api.optionalMetadataAccessor
	rt.mu.Unlock()
	if accessor != 0 {
		optional, err := rt.InstantiateGeneric(accessor, elem.Pointer())
		if err != nil {
			return Type{}, fmt.Errorf("optional metadata for %s: %w", elem.Name(), err)
		}
		return optional, nil
	}
	mangled := elem.MangledName()
	if mangled == "" {
		return Type{}, errors.New("element has no mangled name and runtime does not export $sSqMa")
	}
	optional, err := rt.TypeByMangledName(mangled + "Sg")
	if err != nil {
		return Type{}, fmt.Errorf("optional metadata for %s: %w", mangled, err)
	}
	return optional, nil
}

// OptionalPayload returns the wrapped type of t. It returns a zero Type
// for types other than Swift.Optional.
func (t Type) OptionalPayload() Type {
	if !t.Valid() || t.Kind() != KindOptional {
		return Type{}
	}
	// Swift ABI Metadata.h places the generic arguments of an enum after
	// the metadata kind and type descriptor. Optional has one argument.
	p := *(**byte)(unsafe.Add(unsafe.Pointer(t.ptr), 2*unsafe.Sizeof(uintptr(0))))
	return Type{rt: t.rt, ptr: p}
}

// OptionalIsSome reports whether mv holds Optional.some for element type elem,
// using elem's getEnumTagSinglePayload value witness. mv must hold an
// initialized Optional<elem> value.
func (mv *ManagedValue) OptionalIsSome(elem Type) (bool, error) {
	if err := mv.checkOptional(elem); err != nil {
		return false, err
	}
	tag, err := elem.SinglePayloadTag(mv.ptr, 1)
	runtime.KeepAlive(mv)
	if err != nil {
		return false, fmt.Errorf("optional tag for %s: %w", elem.Name(), err)
	}
	return tag == 0, nil
}

// OptionalCopy copies the payload out of mv if it holds Optional.some for elem.
// When mv holds Optional.none it returns (nil, false, nil). mv remains
// initialized and owned by the caller in both cases.
func (mv *ManagedValue) OptionalCopy(elem Type) (*ManagedValue, bool, error) {
	some, err := mv.OptionalIsSome(elem)
	if err != nil || !some {
		return nil, false, err
	}
	out, err := NewManagedValue(elem)
	if err != nil {
		return nil, false, fmt.Errorf("allocate optional payload %s: %w", elem.Name(), err)
	}
	if err := out.InitializeCopy(mv.ptr); err != nil {
		out.Discard()
		return nil, false, fmt.Errorf("copy optional payload %s: %w", elem.Name(), err)
	}
	runtime.KeepAlive(mv)
	return out, true, nil
}

// OptionalTake consumes mv and returns its payload when it holds Optional.some
// for elem. On a nil error mv is consumed (empty and safe to pass to Destroy):
// if ok is true the caller owns the returned payload; if ok is false mv held
// Optional.none and has been destroyed. On a non-nil error mv is left intact.
func (mv *ManagedValue) OptionalTake(elem Type) (*ManagedValue, bool, error) {
	some, err := mv.OptionalIsSome(elem)
	if err != nil {
		return nil, false, err
	}
	if !some {
		if err := mv.Destroy(); err != nil {
			return nil, false, fmt.Errorf("destroy optional none %s: %w", elem.Name(), err)
		}
		return nil, false, nil
	}
	out, err := NewManagedValue(elem)
	if err != nil {
		return nil, false, fmt.Errorf("allocate optional payload %s: %w", elem.Name(), err)
	}
	if err := elem.Take(out.ptr, mv.ptr); err != nil {
		out.Discard()
		return nil, false, fmt.Errorf("take optional payload %s: %w", elem.Name(), err)
	}
	runtime.KeepAlive(mv)
	out.SetInitialized()
	mv.Discard()
	return out, true, nil
}

func (mv *ManagedValue) checkOptional(elem Type) error {
	if mv == nil || mv.ptr == nil {
		return errors.New("managed value is closed")
	}
	if mv.projected.Valid() {
		return errors.New("managed value enum data is currently projected")
	}
	if !mv.initialized {
		return errors.New("managed value is uninitialized")
	}
	if !elem.Valid() {
		return errors.New("invalid element type")
	}
	if elem.rt != mv.typ.rt {
		return errors.New("element type belongs to another runtime")
	}
	wantOpt, err := elem.rt.optionalType(elem)
	if err != nil {
		return err
	}
	if mv.typ.Pointer() != wantOpt.Pointer() {
		return fmt.Errorf("managed value has type %s, want %s", mv.typ.Name(), wantOpt.Name())
	}
	return nil
}
