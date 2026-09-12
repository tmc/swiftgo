//go:build darwin || linux

package swiftruntime

import (
	"errors"
	"fmt"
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
	if payload == nil || payload.ptr == nil || !payload.initialized {
		return nil, errors.New("uninitialized payload")
	}
	if payload.typ.rt != rt {
		return nil, errors.New("payload belongs to another runtime")
	}
	optional, err := rt.optionalType(payload.typ)
	if err != nil {
		return nil, err
	}
	value, err := NewManagedValue(optional)
	if err != nil {
		return nil, fmt.Errorf("allocate optional: %w", err)
	}
	if take {
		err = payload.typ.Take(value.ptr, payload.ptr)
	} else {
		err = payload.typ.Copy(value.ptr, payload.ptr)
	}
	if err != nil {
		value.Discard()
		return nil, fmt.Errorf("initialize optional payload: %w", err)
	}
	if take {
		payload.Discard()
	}
	if err := payload.typ.StoreSinglePayloadTag(value.ptr, 0, 1); err != nil {
		_ = payload.typ.Destroy(value.ptr)
		value.Discard()
		return nil, fmt.Errorf("store optional some tag: %w", err)
	}
	value.SetInitialized()
	return value, nil
}

// NewOptionalNone constructs Optional.none for payload type.
func (rt *Runtime) NewOptionalNone(payload Type) (*ManagedValue, error) {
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
	value.SetInitialized()
	return value, nil
}

// OptionalType returns the Optional<payload> type for payload.
func (rt *Runtime) OptionalType(payload Type) (Type, error) {
	return rt.optionalType(payload)
}

func (rt *Runtime) optionalType(payload Type) (Type, error) {
	mangled := payload.MangledName()
	if mangled == "" {
		return Type{}, errors.New("payload has no mangled name")
	}
	optional, err := rt.TypeByMangledName(mangled + "Sg")
	if err != nil {
		return Type{}, fmt.Errorf("optional metadata for %s: %w", mangled, err)
	}
	return optional, nil
}
