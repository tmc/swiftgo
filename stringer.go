package swiftgo

import (
	"errors"
	"fmt"
	"runtime"
)

// ErrNotStringConvertible reports that a [Value]'s Swift type does not conform
// to the requested string-conversion protocol (Swift.CustomStringConvertible or
// Swift.CustomDebugStringConvertible).
var ErrNotStringConvertible = errors.New("swiftgo: type does not conform to string convertible protocol")

var _ fmt.Stringer = (*Value)(nil)

type stringProtocol uint8

const (
	protoCustomStringConvertible stringProtocol = iota
	protoCustomDebugStringConvertible
)

// Description returns the Swift CustomStringConvertible.description of v.
//
// It dispatches Swift.CustomStringConvertible.description through the type's
// protocol witness table, copies the resulting Swift.String into Go memory, and
// releases the Swift string storage before returning.
//
// Description returns [ErrClosed] if v or its owning [Library] is closed,
// [ErrNotInitialized] if v's underlying storage is uninitialized, and an error
// wrapping [ErrNotStringConvertible] if v's Swift type does not conform to
// Swift.CustomStringConvertible.
func (v *Value) Description() (string, error) {
	return v.describe(protoCustomStringConvertible)
}

// DebugDescription returns the Swift CustomDebugStringConvertible.debugDescription of v.
//
// It dispatches Swift.CustomDebugStringConvertible.debugDescription through the
// type's protocol witness table, copies the resulting Swift.String into Go
// memory, and releases the Swift string storage before returning.
//
// DebugDescription returns [ErrClosed] if v or its owning [Library] is closed,
// [ErrNotInitialized] if v's underlying storage is uninitialized, and an error
// wrapping [ErrNotStringConvertible] if v's Swift type does not conform to
// Swift.CustomDebugStringConvertible.
func (v *Value) DebugDescription() (string, error) {
	return v.describe(protoCustomDebugStringConvertible)
}

func (v *Value) describe(which stringProtocol) (string, error) {
	if v == nil {
		return "", ErrClosed
	}
	v.mu.RLock()
	defer v.mu.RUnlock()
	if err := v.checkLocked(); err != nil {
		return "", err
	}
	if !v.mv.Initialized() {
		return "", ErrNotInitialized
	}
	out, err := describeValue(v.lib.rt, v.mv.Type(), v.mv.Pointer(), which)
	runtime.KeepAlive(v)
	return out, err
}

// String implements [fmt.Stringer].
//
// It returns [Value.Description] when v's Swift type conforms to
// Swift.CustomStringConvertible, falls back to [Value.DebugDescription] when it
// conforms to Swift.CustomDebugStringConvertible, and otherwise formats
// "<swiftgo.Value: <TypeName>>". A nil Value formats as "<swiftgo.Value: nil>"
// and a closed or discarded Value formats as "<swiftgo.Value: closed>". String
// never panics.
func (v *Value) String() string {
	if v == nil {
		return "<swiftgo.Value: nil>"
	}
	if s, err := v.Description(); err == nil {
		return s
	} else if errors.Is(err, ErrClosed) {
		return "<swiftgo.Value: closed>"
	}
	if s, err := v.DebugDescription(); err == nil {
		return s
	} else if errors.Is(err, ErrClosed) {
		return "<swiftgo.Value: closed>"
	}
	typ := v.Type()
	if !typ.Valid() {
		return "<swiftgo.Value: closed>"
	}
	if name := typ.Name(); name != "" {
		return fmt.Sprintf("<swiftgo.Value: %s>", name)
	}
	return "<swiftgo.Value: unknown>"
}
