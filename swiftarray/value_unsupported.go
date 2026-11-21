//go:build !(darwin && arm64)

package swiftarray

import (
	"errors"
	"iter"
	"unsafe"
)

var errUnsupported = errors.New("swiftarray: building or adopting Swift Arrays requires darwin/arm64")

// A Builder builds Swift Arrays of one element type and adopts ones Swift
// returned. On platforms other than darwin/arm64, [NewBuilder] fails closed.
type Builder struct{}

// NewBuilder reports that Array construction requires darwin/arm64.
func NewBuilder(elementMangled string) (*Builder, error) {
	return nil, errUnsupported
}

// Stride returns 0 on unsupported platforms.
func (b *Builder) Stride() uintptr { return 0 }

// Build reports that Array construction requires darwin/arm64.
func (b *Builder) Build(count int, fill func(elements unsafe.Pointer)) (Value, error) {
	return Value{}, errUnsupported
}

// BuildObjCObjects returns an unsupported-platform error.
func (b *Builder) BuildObjCObjects(handles []uintptr) (Value, error) {
	return Value{}, errUnsupported
}

// BuildOptionalObjCObjects returns an unsupported-platform error.
func (b *Builder) BuildOptionalObjCObjects(handles []uintptr) (Value, error) {
	return Value{}, errUnsupported
}

// Wrap returns a zero Value on unsupported platforms.
func (b *Builder) Wrap(word uintptr) Value { return Value{} }

// A Value is a Swift Array handle. On platforms other than darwin/arm64 its
// operations fail closed.
type Value struct{}

// Word returns 0 on unsupported platforms.
func (v Value) Word() uintptr { return 0 }

// Header reports that Array inspection requires darwin/arm64.
func (v Value) Header() (Header, error) { return Header{}, errUnsupported }

// Count reports that Array inspection requires darwin/arm64.
func (v Value) Count() (int, error) { return 0, errUnsupported }

// Element reports that Array inspection requires darwin/arm64.
func (v Value) Element(i int) (unsafe.Pointer, error) { return nil, errUnsupported }

// Len returns 0 on unsupported platforms.
func (v *Value) Len() int { return 0 }

// At reports that Array inspection requires darwin/arm64.
func (v *Value) At(i int) (unsafe.Pointer, error) { return nil, errUnsupported }

// All yields nothing on unsupported platforms.
func (v *Value) All() iter.Seq2[int, unsafe.Pointer] {
	return func(func(int, unsafe.Pointer) bool) {}
}

// Each yields nothing on unsupported platforms.
func (v *Value) Each[T any](decode func(unsafe.Pointer) (T, error)) iter.Seq2[T, error] {
	return func(func(T, error) bool) {}
}

// Copy reports that Array copying requires darwin/arm64.
func (v Value) Copy() (Value, error) { return Value{}, errUnsupported }

// Take reports that Array moving requires darwin/arm64.
func (v *Value) Take() (Value, error) { return Value{}, errUnsupported }

// Release reports that Array release requires darwin/arm64.
func (v Value) Release() error { return errUnsupported }
