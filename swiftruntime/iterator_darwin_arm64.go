//go:build darwin && arm64

package swiftruntime

import (
	"fmt"
	"runtime"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
)

// IteratorWitness holds the resolved Swift.IteratorProtocol conformance for one
// concrete iterator type. It owns no values. Values returned by
// [IteratorWitness.Next] belong to the caller and must be destroyed with
// [ManagedValue.Destroy].
type IteratorWitness struct {
	element  Type
	optional Type
	next     uintptr
	typ      Type
	table    uintptr
}

// Element returns the concrete associated Element type.
func (w IteratorWitness) Element() Type { return w.element }

// Optional returns the Optional<Element> type returned by next.
func (w IteratorWitness) Optional() Type { return w.optional }

// IteratorProtocolWitness returns the associated Element metadata and next
// witness for typ. It supports the standard IteratorProtocol only.
func (rt *Runtime) IteratorProtocolWitness(typ Type) (IteratorWitness, error) {
	if !typ.Valid() || typ.rt != rt {
		return IteratorWitness{}, fmt.Errorf("swiftruntime: iterator type belongs to another runtime")
	}
	protocol, err := rt.ProtocolBySymbol("$sStMp")
	if err != nil {
		return IteratorWitness{}, fmt.Errorf("swiftruntime: iterator protocol descriptor: %w", err)
	}
	table, ok := typ.Conformance(protocol)
	if !ok {
		return IteratorWitness{}, fmt.Errorf("swiftruntime: %s does not conform to IteratorProtocol", typ.Name())
	}
	base, err := rt.Symbol("$sStTL")
	if err != nil {
		return IteratorWitness{}, fmt.Errorf("swiftruntime: iterator protocol requirements: %w", err)
	}
	elementDescriptor, err := rt.Symbol("$s7ElementStTl")
	if err != nil {
		return IteratorWitness{}, fmt.Errorf("swiftruntime: iterator protocol Element descriptor: %w", err)
	}
	nextDescriptor, err := rt.Symbol("$sSt4next7ElementQzSgyFTq")
	if err != nil {
		return IteratorWitness{}, fmt.Errorf("swiftruntime: iterator protocol next descriptor: %w", err)
	}
	if nextDescriptor < base || (nextDescriptor-base)%8 != 0 {
		return IteratorWitness{}, fmt.Errorf("swiftruntime: iterator protocol next descriptor offset is invalid")
	}
	nextIndex := (nextDescriptor - base) / 8
	if nextIndex < 1 || nextIndex > 16 {
		return IteratorWitness{}, fmt.Errorf("swiftruntime: iterator protocol next witness index %d is outside measured bounds", nextIndex)
	}
	associated, err := rt.Symbol("swift_getAssociatedTypeWitness")
	if err != nil {
		return IteratorWitness{}, fmt.Errorf("swiftruntime: iterator protocol Element metadata: %w", err)
	}
	args := []swiftcall.Arg{swiftcall.Int(0), swiftcall.Int(table), swiftcall.Int(typ.Pointer()), swiftcall.Int(base), swiftcall.Int(elementDescriptor)}
	metadata, err := swiftcall.Invoke(associated, 0, 0, args)
	if err != nil {
		return IteratorWitness{}, fmt.Errorf("swiftruntime: iterator protocol Element metadata: %w", err)
	}
	if metadata.R1 == 0 || metadata.R2 != 0 {
		return IteratorWitness{}, fmt.Errorf("swiftruntime: iterator protocol Element metadata response = (%#x, %d)", metadata.R1, metadata.R2)
	}
	element, err := rt.TypeFromPointer(metadata.R1)
	if err != nil {
		return IteratorWitness{}, fmt.Errorf("swiftruntime: iterator protocol Element type: %w", err)
	}
	optional, err := rt.optionalType(element)
	if err != nil {
		return IteratorWitness{}, fmt.Errorf("swiftruntime: iterator protocol Element optional type: %w", err)
	}
	next := *(*uintptr)(rawPointer(table + nextIndex*unsafe.Sizeof(uintptr(0))))
	if next == 0 {
		return IteratorWitness{}, fmt.Errorf("swiftruntime: iterator protocol next witness is nil")
	}
	return IteratorWitness{element: element, optional: optional, next: next, typ: typ, table: table}, nil
}

// Next calls the IteratorProtocol next witness. The returned Optional<Element>
// is initialized storage owned by the caller.
func (w IteratorWitness) Next(iterator *ManagedValue) (*ManagedValue, error) {
	if iterator == nil || !iterator.initialized || iterator.typ != w.typ {
		return nil, fmt.Errorf("swiftruntime: iterator value does not match witness")
	}
	result, err := NewManagedValue(w.optional)
	if err != nil {
		return nil, err
	}
	args := []swiftcall.Arg{swiftcall.Int(w.typ.Pointer()), swiftcall.Int(w.table)}
	if _, err := swiftcall.Invoke(w.next, uintptr(iterator.Pointer()), uintptr(result.Pointer()), args); err != nil {
		runtime.KeepAlive(iterator)
		result.Discard()
		return nil, fmt.Errorf("swiftruntime: iterator protocol next: %w", err)
	}
	runtime.KeepAlive(iterator)
	result.SetInitialized()
	return result, nil
}

// Present reports whether result is Optional.some. The result must be the
// initialized Optional<Element> returned by [IteratorWitness.Next].
func (w IteratorWitness) Present(result *ManagedValue) (bool, error) {
	if result == nil || !result.initialized || result.typ != w.optional {
		return false, fmt.Errorf("swiftruntime: iterator result does not match witness")
	}
	tag, err := w.element.SinglePayloadTag(result.Pointer(), 1)
	runtime.KeepAlive(result)
	if err != nil {
		return false, fmt.Errorf("swiftruntime: iterator protocol result tag: %w", err)
	}
	return tag == 0, nil
}

// CopyElement returns an owned copy of result's Element. result must be a
// present Optional<Element> returned by [IteratorWitness.Next].
func (w IteratorWitness) CopyElement(result *ManagedValue) (*ManagedValue, error) {
	present, err := w.Present(result)
	if err != nil {
		return nil, err
	}
	if !present {
		return nil, fmt.Errorf("swiftruntime: iterator protocol result is empty")
	}
	element, err := NewManagedValue(w.element)
	if err != nil {
		return nil, err
	}
	if err := element.InitializeCopy(result.Pointer()); err != nil {
		element.Discard()
		return nil, fmt.Errorf("swiftruntime: iterator protocol Element copy: %w", err)
	}
	runtime.KeepAlive(result)
	return element, nil
}
