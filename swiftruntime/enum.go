//go:build darwin || linux

package swiftruntime

import (
	"errors"
	"fmt"
	"runtime"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
)

// enumVWT is the tail an enum's value witness table carries past [VWT],
// present only when the flags set hasEnumWitnesses. From
// EnumValueWitnessTable in include/swift/ABI/ValueWitnessTable.h.
type enumVWT struct {
	VWT
	GetEnumTag                 uintptr
	DestructiveProjectEnumData uintptr
	DestructiveInjectEnumTag   uintptr
}

// HasEnumWitnesses reports whether t's value witness table carries enum
// witnesses (getEnumTag, destructiveProjectEnumData, destructiveInjectEnumTag).
func (t Type) HasEnumWitnesses() bool {
	vwt, ok := t.VWT()
	return ok && vwt.Flags&hasEnumWitnesses != 0
}

func (t Type) enumVWT() (enumVWT, error) {
	vwt, ok := t.VWT()
	if !ok {
		return enumVWT{}, errors.New("no VWT")
	}
	if vwt.Flags&hasEnumWitnesses == 0 {
		return enumVWT{}, fmt.Errorf("%s has no enum witnesses", t)
	}
	vwtPtrPtr := (*unsafe.Pointer)(unsafe.Add(unsafe.Pointer(t.ptr), -int(unsafe.Sizeof(uintptr(0)))))
	return *(*enumVWT)(*vwtPtrPtr), nil
}

// EnumTag runs the enum's getEnumTag witness over the initialized value at p.
// Cases are numbered payload cases first, in declaration order, then the
// cases with no payload, in declaration order; an enum case's WC symbol holds
// its number, and [EnumCaseTag] reads it.
//
// The caller owns the buffer and must pin it as [Type.Copy] requires.
func (t Type) EnumTag(p unsafe.Pointer) (uint32, error) {
	vwt, err := t.enumVWT()
	if err != nil {
		return 0, err
	}
	if vwt.GetEnumTag == 0 {
		return 0, errors.New("no GetEnumTag")
	}
	if p == nil {
		return 0, errors.New("nil enum value pointer")
	}
	args := [7]uintptr{uintptr(p), uintptr(unsafe.Pointer(t.ptr))}
	r1, _, _, _, err := swiftcall.Call(vwt.GetEnumTag, 0, &args, 2)
	if err != nil {
		return 0, err
	}
	return uint32(r1), nil
}

// ProjectEnumData runs the enum's destructiveProjectEnumData witness over the
// initialized enum value at p, stripping tag bits in place so that offset zero
// of p holds an initialized value of the active case's payload type.
//
// This operation is destructive: once it returns, p no longer holds a valid
// value of the enum type and must not be passed to [Type.Destroy] or
// [Type.EnumTag]. The caller must take, destroy with the payload type's VWT,
// or re-inject a tag with [Type.InjectEnumTag]. Prefer
// [ManagedValue.ProjectEnumData], [ManagedValue.CopyEnumPayload], or
// [ManagedValue.TakeEnumPayload] for tracked ownership transitions.
func (t Type) ProjectEnumData(p unsafe.Pointer) error {
	vwt, err := t.enumVWT()
	if err != nil {
		return err
	}
	if vwt.DestructiveProjectEnumData == 0 {
		return errors.New("no DestructiveProjectEnumData")
	}
	if p == nil {
		return errors.New("nil enum value pointer")
	}
	args := [7]uintptr{uintptr(p), uintptr(unsafe.Pointer(t.ptr))}
	_, _, _, _, err = swiftcall.Call(vwt.DestructiveProjectEnumData, 0, &args, 2)
	return err
}

// InjectEnumTag runs the enum's destructiveInjectEnumTag witness, turning the
// storage at p into the case numbered tag, as [Type.EnumTag] numbers them. A
// payload case's payload must already be initialized at offset zero of p; the
// witness writes only the tag.
//
// The caller owns the buffer and must pin it as [Type.Copy] requires.
func (t Type) InjectEnumTag(p unsafe.Pointer, tag uint32) error {
	vwt, err := t.enumVWT()
	if err != nil {
		return err
	}
	if vwt.DestructiveInjectEnumTag == 0 {
		return errors.New("no DestructiveInjectEnumTag")
	}
	if p == nil {
		return errors.New("nil enum value pointer")
	}
	args := [7]uintptr{uintptr(p), uintptr(tag), uintptr(unsafe.Pointer(t.ptr))}
	_, _, _, _, err = swiftcall.Call(vwt.DestructiveInjectEnumTag, 0, &args, 3)
	return err
}

// EnumCaseTag answers the case number held at addr, the resolved address of
// an enum case's WC symbol: the tag [Type.InjectEnumTag] takes for that case.
// A generic enum's case symbols are shared by every specialization, so one
// symbol answers for them all.
func EnumCaseTag(addr uintptr) (uint32, error) {
	if addr == 0 {
		return 0, errors.New("enum case symbol is not resolved")
	}
	return *(*uint32)(unsafe.Pointer(toBytePtr(addr))), nil
}

// NewEnumEmpty constructs a payload-less case of enumType with case number tag
// using the enum's destructiveInjectEnumTag witness.
func NewEnumEmpty(enumType Type, tag uint32) (*ManagedValue, error) {
	if !enumType.Valid() {
		return nil, errors.New("invalid enum type")
	}
	if !enumType.HasEnumWitnesses() {
		return nil, fmt.Errorf("%s has no enum witnesses", enumType)
	}
	mv, err := NewManagedValue(enumType)
	if err != nil {
		return nil, fmt.Errorf("allocate enum %s: %w", enumType.Name(), err)
	}
	if err := enumType.InjectEnumTag(mv.ptr, tag); err != nil {
		mv.Discard()
		return nil, fmt.Errorf("inject enum tag %d for %s: %w", tag, enumType.Name(), err)
	}
	runtime.KeepAlive(mv)
	mv.SetInitialized()
	return mv, nil
}

// NewEnumPayload constructs a payload case of enumType with case number tag by
// copying payload into offset zero and calling destructiveInjectEnumTag. The
// caller continues to own payload and must destroy it independently.
func NewEnumPayload(enumType Type, tag uint32, payload *ManagedValue) (*ManagedValue, error) {
	return newEnumPayload(enumType, tag, payload, false)
}

// NewEnumPayloadTake constructs a payload case of enumType with case number
// tag by consuming payload and calling destructiveInjectEnumTag. On success
// payload is empty and must not be used again.
func NewEnumPayloadTake(enumType Type, tag uint32, payload *ManagedValue) (*ManagedValue, error) {
	return newEnumPayload(enumType, tag, payload, true)
}

func newEnumPayload(enumType Type, tag uint32, payload *ManagedValue, take bool) (*ManagedValue, error) {
	if !enumType.Valid() {
		return nil, errors.New("invalid enum type")
	}
	if !enumType.HasEnumWitnesses() {
		return nil, fmt.Errorf("%s has no enum witnesses", enumType)
	}
	if payload == nil || payload.ptr == nil || !payload.initialized {
		return nil, errors.New("uninitialized payload")
	}
	if payload.typ.rt != enumType.rt {
		return nil, errors.New("payload belongs to another runtime")
	}
	elem := payload.typ
	if err := checkPayloadFits(enumType, elem); err != nil {
		return nil, err
	}
	mv, err := NewManagedValue(enumType)
	if err != nil {
		return nil, fmt.Errorf("allocate enum %s: %w", enumType.Name(), err)
	}
	if take {
		err = elem.Take(mv.ptr, payload.ptr)
	} else {
		err = elem.Copy(mv.ptr, payload.ptr)
	}
	runtime.KeepAlive(payload)
	if err != nil {
		mv.Discard()
		return nil, fmt.Errorf("initialize enum payload %s: %w", elem.Name(), err)
	}
	if take {
		payload.Discard()
	}
	if err := enumType.InjectEnumTag(mv.ptr, tag); err != nil {
		_ = elem.Destroy(mv.ptr)
		mv.Discard()
		return nil, fmt.Errorf("inject enum tag %d for %s: %w", tag, enumType.Name(), err)
	}
	runtime.KeepAlive(mv)
	mv.SetInitialized()
	return mv, nil
}

// SinglePayloadTag runs payload's getEnumTagSinglePayload witness over the
// initialized single-payload enum value held by mv.
func (mv *ManagedValue) SinglePayloadTag(payload Type, emptyCases uint32) (uint32, error) {
	if mv == nil || mv.ptr == nil {
		return 0, errors.New("managed value is closed")
	}
	if mv.typ.rt.isClosed() {
		return 0, errors.New("runtime is closed")
	}
	if mv.projected.Valid() {
		return 0, errors.New("managed value enum data is currently projected")
	}
	if !mv.initialized {
		return 0, errors.New("managed value is uninitialized")
	}
	if !payload.Valid() {
		return 0, errors.New("invalid payload type")
	}
	if payload.rt != mv.typ.rt {
		return 0, errors.New("payload belongs to another runtime")
	}
	if err := checkPayloadFits(mv.typ, payload); err != nil {
		return 0, err
	}
	tag, err := payload.SinglePayloadTag(mv.ptr, emptyCases)
	runtime.KeepAlive(mv)
	return tag, err
}

// StoreSinglePayloadTag runs payload's storeEnumTagSinglePayload witness into
// an uninitialized single-payload enum ManagedValue and marks mv initialized.
// For whichCase == 0, the payload must already be initialized at offset zero
// of mv.Pointer(); for whichCase > 0, no payload is required.
func (mv *ManagedValue) StoreSinglePayloadTag(payload Type, whichCase, emptyCases uint32) error {
	if mv == nil || mv.ptr == nil {
		return errors.New("managed value is closed")
	}
	if mv.typ.rt.isClosed() {
		return errors.New("runtime is closed")
	}
	if mv.projected.Valid() {
		return errors.New("managed value enum data is currently projected")
	}
	if mv.initialized {
		return errors.New("managed value is already initialized")
	}
	if !payload.Valid() {
		return errors.New("invalid payload type")
	}
	if payload.rt != mv.typ.rt {
		return errors.New("payload belongs to another runtime")
	}
	if err := checkPayloadFits(mv.typ, payload); err != nil {
		return err
	}
	if err := payload.StoreSinglePayloadTag(mv.ptr, whichCase, emptyCases); err != nil {
		return err
	}
	runtime.KeepAlive(mv)
	mv.initialized = true
	return nil
}

// EnumTag returns the active case tag of an initialized enum ManagedValue
// through its getEnumTag witness.
func (mv *ManagedValue) EnumTag() (uint32, error) {
	if mv == nil || mv.ptr == nil {
		return 0, errors.New("managed value is closed")
	}
	if mv.typ.rt.isClosed() {
		return 0, errors.New("runtime is closed")
	}
	if mv.projected.Valid() {
		return 0, errors.New("managed value enum data is currently projected")
	}
	if !mv.initialized {
		return 0, errors.New("managed value is uninitialized")
	}
	tag, err := mv.typ.EnumTag(mv.ptr)
	runtime.KeepAlive(mv)
	return tag, err
}

// ProjectEnumData destructively projects the active case's payload in place
// through the enum's destructiveProjectEnumData witness.
//
// The caller must check [ManagedValue.EnumTag] first and pass the active case's
// payload type. On success, mv's [ManagedValue.Type] transitions to payload so
// that [ManagedValue.Destroy] destroys the live payload with payload's VWT if
// the caller does not re-inject a tag with [ManagedValue.InjectEnumTag].
func (mv *ManagedValue) ProjectEnumData(payload Type) error {
	if mv == nil || mv.ptr == nil {
		return errors.New("managed value is closed")
	}
	if mv.typ.rt.isClosed() {
		return errors.New("runtime is closed")
	}
	if mv.projected.Valid() {
		return errors.New("managed value enum data is already projected")
	}
	if !mv.initialized {
		return errors.New("managed value is uninitialized")
	}
	if !payload.Valid() {
		return errors.New("invalid payload type")
	}
	if payload.rt != mv.typ.rt {
		return errors.New("payload belongs to another runtime")
	}
	if err := checkPayloadFits(mv.typ, payload); err != nil {
		return err
	}
	enumType := mv.typ
	if err := enumType.ProjectEnumData(mv.ptr); err != nil {
		return err
	}
	runtime.KeepAlive(mv)
	mv.projected = enumType
	mv.typ = payload
	return nil
}

// InjectEnumTag runs destructiveInjectEnumTag on mv and transitions mv to an
// initialized enum value:
//   - If mv is currently projected (after [ManagedValue.ProjectEnumData]),
//     InjectEnumTag re-injects tag for the original enum type and restores
//     [ManagedValue.Type] to that enum type.
//   - If mv is uninitialized, InjectEnumTag injects tag into mv's enum storage
//     and marks mv initialized.
//
// Calling InjectEnumTag on an already-initialized, non-projected ManagedValue
// returns an error to prevent leaking the live value.
func (mv *ManagedValue) InjectEnumTag(tag uint32) error {
	if mv == nil || mv.ptr == nil {
		return errors.New("managed value is closed")
	}
	if mv.typ.rt.isClosed() {
		return errors.New("runtime is closed")
	}
	if mv.projected.Valid() {
		enumType := mv.projected
		if err := enumType.InjectEnumTag(mv.ptr, tag); err != nil {
			return err
		}
		runtime.KeepAlive(mv)
		mv.typ = enumType
		mv.projected = Type{}
		mv.initialized = true
		return nil
	}
	if mv.initialized {
		return errors.New("managed value is already initialized")
	}
	if err := mv.typ.InjectEnumTag(mv.ptr, tag); err != nil {
		return err
	}
	runtime.KeepAlive(mv)
	mv.initialized = true
	return nil
}

// CopyEnumPayload non-destructively extracts a +1 copy of the active case's
// payload from an initialized enum ManagedValue. mv remains initialized and
// unchanged. The caller must inspect [ManagedValue.EnumTag] first and pass the
// active case's payload type.
func (mv *ManagedValue) CopyEnumPayload(payload Type) (*ManagedValue, error) {
	if mv == nil || mv.ptr == nil {
		return nil, errors.New("managed value is closed")
	}
	if mv.typ.rt.isClosed() {
		return nil, errors.New("runtime is closed")
	}
	if mv.projected.Valid() {
		return nil, errors.New("managed value enum data is currently projected")
	}
	if !mv.initialized {
		return nil, errors.New("managed value is uninitialized")
	}
	if !mv.typ.HasEnumWitnesses() {
		return nil, fmt.Errorf("%s has no enum witnesses", mv.typ)
	}
	if !payload.Valid() {
		return nil, errors.New("invalid payload type")
	}
	if payload.rt != mv.typ.rt {
		return nil, errors.New("payload belongs to another runtime")
	}
	if err := checkPayloadFits(mv.typ, payload); err != nil {
		return nil, err
	}

	clone, err := NewManagedValue(mv.typ)
	if err != nil {
		return nil, fmt.Errorf("allocate enum clone %s: %w", mv.typ.Name(), err)
	}
	if err := clone.InitializeCopy(mv.ptr); err != nil {
		clone.Discard()
		return nil, fmt.Errorf("copy enum %s: %w", mv.typ.Name(), err)
	}
	runtime.KeepAlive(mv)
	out, err := clone.TakeEnumPayload(payload)
	if err != nil {
		_ = clone.Destroy()
		return nil, err
	}
	return out, nil
}

// TakeEnumPayload destructively projects and moves the active case's payload
// out of mv into a new ManagedValue of type payload, consuming mv. On success
// mv is empty and safe to pass to [ManagedValue.Destroy]. The caller must
// inspect [ManagedValue.EnumTag] first and pass the active case's payload type.
func (mv *ManagedValue) TakeEnumPayload(payload Type) (*ManagedValue, error) {
	if mv == nil || mv.ptr == nil {
		return nil, errors.New("managed value is closed")
	}
	if mv.typ.rt.isClosed() {
		return nil, errors.New("runtime is closed")
	}
	if mv.projected.Valid() {
		return nil, errors.New("managed value enum data is currently projected")
	}
	if !mv.initialized {
		return nil, errors.New("managed value is uninitialized")
	}
	if !mv.typ.HasEnumWitnesses() {
		return nil, fmt.Errorf("%s has no enum witnesses", mv.typ)
	}
	if !payload.Valid() {
		return nil, errors.New("invalid payload type")
	}
	if payload.rt != mv.typ.rt {
		return nil, errors.New("payload belongs to another runtime")
	}
	if err := checkPayloadFits(mv.typ, payload); err != nil {
		return nil, err
	}

	out, err := NewManagedValue(payload)
	if err != nil {
		return nil, fmt.Errorf("allocate enum payload %s: %w", payload.Name(), err)
	}
	enumType := mv.typ
	if err := enumType.ProjectEnumData(mv.ptr); err != nil {
		out.Discard()
		return nil, fmt.Errorf("project enum %s: %w", enumType.Name(), err)
	}
	// Once ProjectEnumData succeeds, mv's buffer holds a live payload (not enumType).
	mv.projected = enumType
	mv.typ = payload
	if err := payload.Take(out.ptr, mv.ptr); err != nil {
		out.Discard()
		// mv still owns the projected payload; mv.Destroy will destroy it with payload's VWT.
		return nil, fmt.Errorf("take enum payload %s: %w", payload.Name(), err)
	}
	runtime.KeepAlive(mv)
	out.SetInitialized()
	mv.Discard()
	return out, nil
}

func checkPayloadFits(enumType, payload Type) error {
	el := enumType.Layout()
	pl := payload.Layout()
	if pl.Size > el.Size || pl.Alignment > el.Alignment {
		return fmt.Errorf("payload %s (size=%d align=%d) does not fit in %s (size=%d align=%d)",
			payload.Name(), pl.Size, pl.Alignment, enumType.Name(), el.Size, el.Alignment)
	}
	return nil
}
