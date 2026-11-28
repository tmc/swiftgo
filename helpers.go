package swiftgo

import (
	"errors"
	"fmt"
	"runtime"
	"unsafe"

	"github.com/tmc/swiftgo/swiftarray"
	"github.com/tmc/swiftgo/swiftruntime"
)

// NewOptionalValue allocates pinned storage for Optional<elemType>, invokes
// initFn to initialize the optional in place (for example via an indirect x8
// result from a failable initializer or Optional-returning function), and
// unwraps the result.
//
// When the initialized value is Optional.none, NewOptionalValue destroys the
// empty optional and returns (nil, false, nil). When it is Optional.some,
// NewOptionalValue takes the payload out of the optional, adopts it onto l
// (honoring [WithAutoClose]), and returns (val, true, nil).
//
// If initFn returns an error or panics, the uninitialized optional storage is
// released without running the Swift destroy witness. If l is closed before
// NewOptionalValue returns, any initialized value is destroyed and [ErrClosed]
// is returned.
func (l *Library) NewOptionalValue(elemType swiftruntime.Type, initFn func(dst unsafe.Pointer) error) (*Value, bool, error) {
	gen := l.activeGen()
	if gen == 0 {
		return nil, false, ErrClosed
	}
	if initFn == nil {
		return nil, false, errors.New("swiftgo: nil value initializer")
	}
	optType, err := l.rt.OptionalType(elemType)
	if err != nil {
		return nil, false, fmt.Errorf("swiftgo: optional type: %w", err)
	}
	optMV, err := swiftruntime.NewManagedValue(optType)
	if err != nil {
		return nil, false, fmt.Errorf("swiftgo: allocate optional value: %w", err)
	}
	// Destroy unpins without running the Swift destroy witness while optMV is
	// uninitialized (covering initFn error/panic), runs the witness if optMV
	// was initialized and an error occurs before OptionalTake consumes it, and
	// is a no-op once OptionalTake has consumed optMV.
	defer func() {
		_ = optMV.Destroy()
	}()

	err = initFn(optMV.Pointer())
	runtime.KeepAlive(optMV)
	if err != nil {
		return nil, false, err
	}
	optMV.SetInitialized()
	if l.gen.Load() != gen {
		return nil, false, ErrClosed
	}

	payloadMV, ok, err := optMV.OptionalTake(elemType)
	if err != nil {
		return nil, false, fmt.Errorf("swiftgo: take optional value: %w", err)
	}
	if !ok {
		return nil, false, nil
	}
	val, err := l.Adopt(payloadMV)
	if err != nil {
		_ = payloadMV.Destroy()
		return nil, false, err
	}
	return val, true, nil
}

// WrapOptionalValue builds an initialized Optional<elemType>
// [*swiftruntime.ManagedValue] suitable for passing to a Swift function taking
// an Optional<elemType> parameter.
//
// If v is nil, WrapOptionalValue returns Optional.none. If v is non-nil,
// WrapOptionalValue borrows v for l, copies its payload into Optional<elemType>,
// and stores the .some single-payload enum tag; v remains owned by the caller.
// It returns [ErrClosed] if l or v is closed, and [ErrForeignLibrary] if v
// belongs to a different [Library].
//
// The caller owns the returned [*swiftruntime.ManagedValue] and must call
// [swiftruntime.ManagedValue.Destroy] after a borrowed Swift call, or
// [swiftruntime.ManagedValue.Discard] after Swift consumes it in an @in /
// OwnershipTake call.
func (l *Library) WrapOptionalValue(elemType swiftruntime.Type, v *Value) (*swiftruntime.ManagedValue, error) {
	gen := l.activeGen()
	if gen == 0 {
		return nil, ErrClosed
	}
	if v == nil {
		mv, err := l.rt.NewOptionalNone(elemType)
		if err != nil {
			return nil, fmt.Errorf("swiftgo: wrap optional none: %w", err)
		}
		if l.gen.Load() != gen {
			_ = mv.Destroy()
			return nil, ErrClosed
		}
		return mv, nil
	}

	optType, err := l.rt.OptionalType(elemType)
	if err != nil {
		return nil, fmt.Errorf("swiftgo: optional type: %w", err)
	}
	optMV, err := swiftruntime.NewManagedValue(optType)
	if err != nil {
		return nil, fmt.Errorf("swiftgo: allocate optional value: %w", err)
	}
	if err := v.BorrowFor(l, func(ptr unsafe.Pointer) error {
		vType := v.mv.Type()
		if vType.Pointer() != elemType.Pointer() {
			return fmt.Errorf("swiftgo: wrap optional value: value has type %s, want %s", vType.Name(), elemType.Name())
		}
		if err := elemType.Copy(optMV.Pointer(), ptr); err != nil {
			return fmt.Errorf("swiftgo: copy optional payload: %w", err)
		}
		return nil
	}); err != nil {
		optMV.Discard()
		return nil, err
	}
	runtime.KeepAlive(optMV)
	if err := optMV.StoreSinglePayloadTag(elemType, 0, 1); err != nil {
		_ = elemType.Destroy(optMV.Pointer())
		optMV.Discard()
		return nil, fmt.Errorf("swiftgo: store optional some tag: %w", err)
	}
	if l.gen.Load() != gen {
		_ = optMV.Destroy()
		return nil, ErrClosed
	}
	return optMV, nil
}

// ArrayBuilder returns a [*swiftarray.Builder] for elementMangled (for example
// "Si", "SS", or a length-prefixed module type name) and caches the result on l.
// It returns [ErrClosed] if l is closed; the cache is cleared when
// [Library.Close] is called.
func (l *Library) ArrayBuilder(elementMangled string) (*swiftarray.Builder, error) {
	gen := l.activeGen()
	if gen == 0 {
		return nil, ErrClosed
	}
	if elementMangled == "" {
		return nil, errors.New("swiftgo: empty element mangled name")
	}

	l.mu.RLock()
	if l.gen.Load() != gen {
		l.mu.RUnlock()
		return nil, ErrClosed
	}
	if b, ok := l.arrayBuilders[elementMangled]; ok {
		l.mu.RUnlock()
		return b, nil
	}
	l.mu.RUnlock()

	b, err := swiftarray.NewBuilderWithRuntime(l.rt, elementMangled)
	if err != nil {
		return nil, fmt.Errorf("swiftgo: array builder %s: %w", elementMangled, err)
	}

	l.mu.Lock()
	if l.gen.Load() != gen {
		l.mu.Unlock()
		return nil, ErrClosed
	}
	if existing, ok := l.arrayBuilders[elementMangled]; ok {
		l.mu.Unlock()
		return existing, nil
	}
	if l.arrayBuilders == nil {
		l.arrayBuilders = make(map[string]*swiftarray.Builder)
	}
	l.arrayBuilders[elementMangled] = b
	l.mu.Unlock()
	return b, nil
}

// EnumCaseTag resolves an enum case tag symbol (WC) in l's image, reads its
// case number via [swiftruntime.EnumCaseTag], and caches the result on l. It
// returns [ErrClosed] if l is closed; the cache is cleared when [Library.Close]
// is called.
func (l *Library) EnumCaseTag(symbol string) (uint32, error) {
	gen := l.activeGen()
	if gen == 0 {
		return 0, ErrClosed
	}
	if symbol == "" {
		return 0, errors.New("swiftgo: empty enum case symbol")
	}

	l.mu.RLock()
	if l.gen.Load() != gen {
		l.mu.RUnlock()
		return 0, ErrClosed
	}
	if tag, ok := l.enumCaseTags[symbol]; ok {
		l.mu.RUnlock()
		return tag, nil
	}
	l.mu.RUnlock()

	addr, err := l.Resolve(symbol)
	if err != nil {
		return 0, err
	}
	if l.gen.Load() != gen {
		return 0, ErrClosed
	}

	tag, err := swiftruntime.EnumCaseTag(addr)
	if err != nil {
		return 0, fmt.Errorf("swiftgo: enum case tag %s: %w", symbol, err)
	}

	l.mu.Lock()
	if l.gen.Load() != gen {
		l.mu.Unlock()
		return 0, ErrClosed
	}
	if l.enumCaseTags == nil {
		l.enumCaseTags = make(map[string]uint32)
	}
	l.enumCaseTags[symbol] = tag
	l.mu.Unlock()
	return tag, nil
}
