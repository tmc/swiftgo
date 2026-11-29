package swiftgo

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"github.com/tmc/swiftgo/swiftruntime"
)

// A Value holds an owned, pinned Swift value tied to the [Library] that
// created or adopted it.
//
// Call [Value.Close] when done to run the type's Swift destroy witness and
// unpin its storage. The zero value is closed and not usable; obtain one from
// [Library.NewValue], [Library.NewOptionalValue], [Library.Adopt], or
// [Value.Clone]. Its methods are safe for concurrent use.
type Value struct {
	mu         sync.RWMutex
	lib        *Library
	gen        uint64
	mv         *swiftruntime.ManagedValue
	cleanup    runtime.Cleanup
	hasCleanup bool
}

func (v *Value) checkLocked() error {
	if v.mv == nil || v.lib == nil || v.gen == 0 || v.lib.gen.Load() != v.gen {
		return ErrClosed
	}
	return nil
}

func (v *Value) checkForLocked(lib *Library) error {
	if lib == nil || lib.activeGen() == 0 {
		return ErrClosed
	}
	if err := v.checkLocked(); err != nil {
		return err
	}
	if !v.lib.sharesDomain(lib) {
		return ErrForeignLibrary
	}
	return nil
}

// Close runs the Swift destroy witness over v's storage and unpins its buffer.
//
// Close is idempotent and safe to call on a nil or zero Value, or after its
// owning [Library] has already been closed.
func (v *Value) Close() error {
	if v == nil {
		return nil
	}
	v.mu.Lock()
	mv := v.mv
	v.mv = nil
	v.gen = 0
	if v.hasCleanup {
		v.cleanup.Stop()
		v.cleanup = runtime.Cleanup{}
		v.hasCleanup = false
	}
	v.mu.Unlock()
	runtime.KeepAlive(v)
	if mv == nil {
		return nil
	}
	return mv.Destroy()
}

// Discard releases v's pinned storage without running the Swift destroy
// witness. Use Discard only after a consuming parameter transfer has handed
// ownership of v's Swift value to Swift. Discard is idempotent and safe to
// call on a nil or zero Value.
func (v *Value) Discard() {
	if v == nil {
		return
	}
	v.mu.Lock()
	mv := v.mv
	v.mv = nil
	v.gen = 0
	if v.hasCleanup {
		v.cleanup.Stop()
		v.cleanup = runtime.Cleanup{}
		v.hasCleanup = false
	}
	v.mu.Unlock()
	runtime.KeepAlive(v)
	if mv == nil {
		return
	}
	mv.Discard()
}

// Closed reports whether v is nil, zero, closed, discarded, or belongs to a
// closed [Library].
func (v *Value) Closed() bool {
	if v == nil {
		return true
	}
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.checkLocked() != nil
}

// Library returns the [Library] that owns v, or nil for a nil or zero Value.
func (v *Value) Library() *Library {
	if v == nil {
		return nil
	}
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.lib
}

// Type returns the Swift type metadata of v, or the zero [swiftruntime.Type]
// if v is nil or closed.
func (v *Value) Type() swiftruntime.Type {
	if v == nil {
		return swiftruntime.Type{}
	}
	v.mu.RLock()
	defer v.mu.RUnlock()
	if v.checkLocked() != nil {
		return swiftruntime.Type{}
	}
	return v.mv.Type()
}

// Pointer returns the pinned pointer to v's Swift value storage, or
// [ErrClosed] if v or its owning [Library] is closed.
//
// Callers converting the returned pointer to uintptr for a Swift call must
// keep v alive across the call; prefer [Value.Borrow] or [Value.BorrowFor]
// whenever possible.
func (v *Value) Pointer() (unsafe.Pointer, error) {
	if v == nil {
		return nil, ErrClosed
	}
	v.mu.RLock()
	defer v.mu.RUnlock()
	if err := v.checkLocked(); err != nil {
		return nil, err
	}
	return v.mv.Pointer(), nil
}

// PointerFor returns the pinned pointer to v's Swift value storage after
// verifying that lib and v are open and share a runtime domain.
//
// It returns [ErrClosed] if lib, v, or v's owning [Library] is closed, and
// [ErrForeignLibrary] if lib and v's owning library are in different domains.
func (v *Value) PointerFor(lib *Library) (unsafe.Pointer, error) {
	if lib == nil || lib.activeGen() == 0 {
		return nil, ErrClosed
	}
	if v == nil {
		return nil, ErrClosed
	}
	v.mu.RLock()
	defer v.mu.RUnlock()
	if err := v.checkForLocked(lib); err != nil {
		return nil, err
	}
	return v.mv.Pointer(), nil
}

// Borrow passes v's pinned Swift storage pointer to fn while holding a read
// lock that prevents concurrent [Value.Close] and keeping v alive until fn
// returns.
//
// If v or its owning [Library] is closed, Borrow returns [ErrClosed] without
// calling fn. fn must not call [Value.Close] or [Value.Discard] on v.
func (v *Value) Borrow(fn func(ptr unsafe.Pointer) error) error {
	if v == nil {
		return ErrClosed
	}
	if fn == nil {
		return errors.New("swiftgo: nil borrow callback")
	}
	v.mu.RLock()
	defer v.mu.RUnlock()
	if err := v.checkLocked(); err != nil {
		return err
	}
	err := fn(v.mv.Pointer())
	runtime.KeepAlive(v)
	return err
}

// Mutate passes v's pinned Swift storage to fn with exclusive access to v.
// The pointer is valid only during fn. fn must leave an initialized Swift
// value in the storage and must not call methods on v.
//
// Mutate returns [ErrClosed] if v or its owning [Library] is closed. A nil
// callback is an error. Mutate releases the lock before returning fn's error.
func (v *Value) Mutate(fn func(ptr unsafe.Pointer) error) error {
	if v == nil {
		return ErrClosed
	}
	if fn == nil {
		return errors.New("swiftgo: nil mutate callback")
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if err := v.checkLocked(); err != nil {
		return err
	}
	err := fn(v.mv.Pointer())
	runtime.KeepAlive(v)
	return err
}

// BorrowFor behaves like [Value.Borrow] and additionally verifies that lib is
// open and shares v's runtime domain.
//
// It returns [ErrClosed] if lib, v, or v's owning [Library] is closed, and
// [ErrForeignLibrary] if the libraries are in different domains. In either
// case it does not call fn. fn must not call [Value.Close] or [Value.Discard] on v.
func (v *Value) BorrowFor(lib *Library, fn func(ptr unsafe.Pointer) error) error {
	if lib == nil || lib.activeGen() == 0 {
		return ErrClosed
	}
	if v == nil {
		return ErrClosed
	}
	if fn == nil {
		return errors.New("swiftgo: nil borrow callback")
	}
	v.mu.RLock()
	defer v.mu.RUnlock()
	if err := v.checkForLocked(lib); err != nil {
		return err
	}
	err := fn(v.mv.Pointer())
	runtime.KeepAlive(v)
	return err
}

// As borrows v's pinned Swift storage pointer under a read lock, calls decode
// to extract a Go value of type T, and keeps v alive until decode returns.
//
// As returns [ErrClosed] if v or its owning [Library] is closed, and an error
// if decode is nil. decode must not call [Value.Close] or [Value.Discard] on v.
func (v *Value) As[T any](decode func(unsafe.Pointer) (T, error)) (T, error) {
	var zero T
	if v == nil {
		return zero, ErrClosed
	}
	if decode == nil {
		return zero, errors.New("swiftgo: nil decode callback")
	}
	v.mu.RLock()
	defer v.mu.RUnlock()
	if err := v.checkLocked(); err != nil {
		return zero, err
	}
	out, err := decode(v.mv.Pointer())
	runtime.KeepAlive(v)
	if err != nil {
		return zero, err
	}
	return out, nil
}

// Clone allocates a new [Value] owned by the same [Library] and initializes it
// with a Swift copy of v through the type's copy value witness. It returns
// [ErrClosed] if v or its owning [Library] is closed.
func (v *Value) Clone() (*Value, error) {
	if v == nil {
		return nil, ErrClosed
	}
	v.mu.RLock()
	defer v.mu.RUnlock()
	if err := v.checkLocked(); err != nil {
		return nil, err
	}
	lib := v.lib
	gen := v.gen
	mv, err := swiftruntime.NewManagedValue(v.mv.Type())
	if err != nil {
		return nil, fmt.Errorf("swiftgo: clone allocate: %w", err)
	}
	if err := mv.InitializeCopy(v.mv.Pointer()); err != nil {
		_ = mv.Destroy()
		return nil, fmt.Errorf("swiftgo: clone copy: %w", err)
	}
	runtime.KeepAlive(v)
	if lib.gen.Load() != gen {
		_ = mv.Destroy()
		return nil, ErrClosed
	}
	return lib.newOwnedValue(gen, mv), nil
}
