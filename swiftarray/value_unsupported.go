//go:build !(darwin && arm64)

package swiftarray

import (
	"fmt"
	"iter"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

var errUnsupported = fmt.Errorf("swiftarray: building or adopting Swift Arrays requires darwin/arm64: %w", swiftcall.ErrUnsupportedPlatform)

// An Allocator allocates Swift Array buffers. On platforms other than
// darwin/arm64, [NewAllocator] and [NewAllocatorPath] fail closed.
type Allocator struct{}

// NewAllocator reports that Array allocation requires darwin/arm64.
func NewAllocator() (*Allocator, error) {
	return nil, errUnsupported
}

// NewAllocatorPath reports that Array allocation requires darwin/arm64.
func NewAllocatorPath(path string) (*Allocator, error) {
	return nil, errUnsupported
}

// Allocate reports that Array allocation requires darwin/arm64.
func (a *Allocator) Allocate(elementType swiftruntime.Type, count int) (array uintptr, elements unsafe.Pointer, err error) {
	return 0, nil, errUnsupported
}

// A Builder builds Swift Arrays of one element type and adopts ones Swift
// returned. On platforms other than darwin/arm64, [NewBuilder] and
// [NewBuilderWithRuntime] fail closed.
type Builder struct{}

// NewBuilder reports that Array construction requires darwin/arm64.
func NewBuilder(elementMangled string) (*Builder, error) {
	return nil, errUnsupported
}

// NewBuilderWithRuntime reports that Array construction requires darwin/arm64.
func NewBuilderWithRuntime(rt *swiftruntime.Runtime, elementMangled string) (*Builder, error) {
	return nil, errUnsupported
}

// NewBuilderWithElement reports that Array construction requires darwin/arm64.
func NewBuilderWithElement(rt *swiftruntime.Runtime, elem swiftruntime.Type) (*Builder, error) {
	return nil, errUnsupported
}

// Close is a no-op on unsupported platforms.
func (b *Builder) Close() error { return nil }

// MangledName returns an empty type identity on unsupported platforms.
func (b *Builder) MangledName() string { return "" }

// Stride returns 0 on unsupported platforms.
func (b *Builder) Stride() uintptr { return 0 }

// Build reports that Array construction requires darwin/arm64.
func (b *Builder) Build(count int, fill func(elements unsafe.Pointer)) (*Value, error) {
	return nil, errUnsupported
}

// BuildObjCObjects returns an unsupported-platform error.
func (b *Builder) BuildObjCObjects(handles []uintptr) (*Value, error) {
	return nil, errUnsupported
}

// BuildOptionalObjCObjects returns an unsupported-platform error.
func (b *Builder) BuildOptionalObjCObjects(handles []uintptr) (*Value, error) {
	return nil, errUnsupported
}

// Wrap returns nil on unsupported platforms.
func (b *Builder) Wrap(word uintptr) *Value { return nil }

// A Value is a Swift Array handle. On platforms other than darwin/arm64 its
// operations fail closed.
type Value struct{}

// Word returns 0 on unsupported platforms.
func (v *Value) Word() uintptr { return 0 }

// MangledName returns an empty type identity on unsupported platforms.
func (v *Value) MangledName() string { return "" }

// Header reports that Array inspection requires darwin/arm64.
func (v *Value) Header() (Header, error) { return Header{}, errUnsupported }

// Len returns 0 on unsupported platforms.
func (v *Value) Len() int { return 0 }

// Element reports that Array inspection requires darwin/arm64.
func (v *Value) Element(i int) (unsafe.Pointer, error) { return nil, errUnsupported }

// All yields nothing on unsupported platforms.
func (v *Value) All() iter.Seq2[int, unsafe.Pointer] {
	return func(func(int, unsafe.Pointer) bool) {}
}

// Each yields nothing on unsupported platforms.
func (v *Value) Each[T any](decode func(unsafe.Pointer) (T, error)) iter.Seq2[T, error] {
	return func(func(T, error) bool) {}
}

// Copy reports that Array copying requires darwin/arm64.
func (v *Value) Copy() (*Value, error) { return nil, errUnsupported }

// Take reports that Array moving requires darwin/arm64.
func (v *Value) Take() (*Value, error) { return nil, errUnsupported }

// Close is a no-op on unsupported platforms, returning nil for nil or zero
// Values.
func (v *Value) Close() error { return nil }
