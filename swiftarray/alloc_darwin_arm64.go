//go:build darwin && arm64

package swiftarray

import (
	"errors"
	"fmt"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

// corePath is the Swift standard library, whose Array intrinsic Allocate calls.
const corePath = "/usr/lib/swift/libswiftCore.dylib"

// allocateSymbol names the stdlib entry point
//
//	func _allocateUninitializedArray<Element>(_ builtinCount: Builtin.Word)
//	    -> (Array<Element>, Builtin.RawPointer)
//
// declared in stdlib/public/core/ArrayShared.swift. It is the intrinsic the
// compiler emits for array literals and for building a variadic argument.
//
// The declaration is @inlinable and @inline(__always), so a caller compiled
// against the stdlib inlines it and emits no call. libswiftCore still exports
// the out-of-line body for ABI stability, which is what makes it reachable by
// dlsym; a -Onone build of a Swift array literal links against exactly this
// symbol. That is the measured fact behind this package's construction path.
const allocateSymbol = "$ss27_allocateUninitializedArrayySayxG_BptBwlF"

// An Allocator allocates Swift Array buffers. The zero value is not usable;
// call [NewAllocator].
//
// An Allocator holds no state that changes, so it is safe for concurrent use.
type Allocator struct {
	fn uintptr
}

// NewAllocator resolves the stdlib's Array allocation intrinsic from the
// system Swift standard library.
func NewAllocator() (*Allocator, error) {
	return NewAllocatorPath(corePath)
}

// NewAllocatorPath is [NewAllocator] with an explicit libswiftCore path, such
// as one from a toolchain rather than the system.
//
// The library is deliberately never unloaded: the resolved symbol is valid
// only while the image is mapped, and an Allocator outlives this call.
func NewAllocatorPath(path string) (*Allocator, error) {
	handle, err := dl.Dlopen(path, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		return nil, fmt.Errorf("swiftarray: open %s: %w", path, err)
	}
	fn, err := dl.Dlsym(handle, allocateSymbol)
	if err != nil {
		return nil, fmt.Errorf("swiftarray: resolve %s: %w", allocateSymbol, err)
	}
	return &Allocator{fn: fn}, nil
}

// Allocate allocates an Array with count uninitialized elements of type
// elementType. It returns the one-word Array value and a pointer to storage
// for the elements.
//
// Ownership: the Array comes back at +1 and the caller owns it. Release it by
// running elementType's Array metadata destroy witness over the word — that
// is, resolve Array<Element> with [swiftruntime.Runtime.TypeByMangledName] and
// call Destroy on a variable holding the word. Nothing else frees the buffer.
//
// The elements are uninitialized memory, not zeroed. Before the Array is
// released, or handed to any Swift code, the caller must initialize all count
// of them, and must store each reference-counted element at +1: the Array's
// destroy releases every element, so a borrowed reference stored here is
// over-released.
//
// A count of zero returns the stdlib's shared empty-array singleton and a
// pointer that must not be written through.
func (a *Allocator) Allocate(elementType swiftruntime.Type, count int) (array uintptr, elements unsafe.Pointer, err error) {
	if a == nil || a.fn == 0 {
		return 0, nil, errors.New("swiftarray: nil Allocator")
	}
	if !elementType.Valid() {
		return 0, nil, errors.New("swiftarray: invalid element type")
	}
	if count < 0 {
		return 0, nil, errors.New("swiftarray: negative count")
	}
	// x0 takes the element count, x1 the Element metadata: a free generic
	// function receives its metadata arguments after its formal ones. The
	// result is the two-word tuple (Array, RawPointer) in x0 and x1.
	args := [7]uintptr{uintptr(count), elementType.Pointer()}
	r1, r2, _, _, err := swiftcall.Call(a.fn, 0, &args, 2)
	if err != nil {
		return 0, nil, fmt.Errorf("swiftarray: allocate: %w", err)
	}
	if r1 == 0 {
		return 0, nil, errors.New("swiftarray: allocate returned a nil Array")
	}
	return r1, rawPointer(r2), nil
}

// rawPointer converts an ABI pointer word to an unsafe.Pointer without pointer
// arithmetic from nil, which -race's checkptr rejects for Go heap addresses.
func rawPointer(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}
