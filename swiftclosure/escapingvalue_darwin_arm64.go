//go:build darwin && arm64

package swiftclosure

import (
	"errors"
	"fmt"
	"unsafe"

	"github.com/tmc/swiftgo/swiftruntime"
	"github.com/tmc/swiftgo/swiftstring"
)

// Ownership describes whether Swift borrows or transfers ownership of a value
// argument passed into an escaping closure.
type Ownership uint8

const (
	// Borrow means Swift passes the argument guaranteed (@guaranteed for direct
	// values, @in_guaranteed for indirect values). The closure reads or copies
	// it during the call and must not release or destroy it; Swift releases it
	// after the closure returns.
	Borrow Ownership = iota

	// Consume means Swift transfers ownership of the argument to the closure
	// (@owned for direct values, @in for indirect values). This package
	// releases or destroys the argument once on every path out of the closure,
	// including after a panic or revocation.
	Consume
)

func (o Ownership) valid() bool { return o == Borrow || o == Consume }

// Frame holds the arm64 swiftcc/swifttailcc register block captured on entry
// to a value, throwing, or async trampoline and restored on exit. Offsets are
// fixed by trampoline_value_darwin_arm64.s, trampoline_escapingvalue_darwin_arm64.s,
// and trampoline_async_darwin_arm64.s.
//
// On entry, X[0..7] hold direct integer/pointer arguments (or pointers to
// indirect arguments; for async closures with an indirect result, X[0] holds
// the result buffer), F[0..7] hold floating-point arguments, Ret holds x8
// (the caller-supplied indirect result buffer address on sync calls, if any),
// Ctx holds x20 (the closure context), and Err holds x21 on sync calls (0 for
// throwing closures; preserved untouched for non-throwing closures).
//
// On exit, X[0..7] and F[0..7] are reloaded into registers for sync direct
// returns (X[0..3] and F[0..3] for async direct returns). For throwing
// closures, Err is reloaded into x21 (sync) or x20 (async): 0 on success, or a
// +1 Swift-owned Error pointer on throw.
type Frame struct {
	X   [8]uintptr
	Ret uintptr
	Ctx uintptr
	F   [8]uint64
	Err uintptr
}

// LendEscapingFrameFunc lends call to Swift as a general escaping closure using
// the full register-capturing trampoline (x0..x7, d0..d7, x8, x20).
//
// If call returns a non-nil error or panics, the failure is recorded on
// [Escaping.Err], X and F are cleared, and zero (if non-nil) runs to leave
// Swift with a valid fallback result. Subsequent invocations after a failure or
// [Escaping.Close] do not run call; they clear X and F and run zero.
//
// zero is retained with the context object until the Swift runtime destroys
// that context, while call is dropped immediately on Close. zero should not
// capture user state that ought to be collected on Close.
func LendEscapingFrameFunc(call func(*Frame) error, zero func(*Frame)) (*Escaping, error) {
	if call == nil {
		return nil, errors.New("swiftclosure: nil frame callback")
	}
	return lendEscapingFrame(call, zero, nil)
}

// LendEscapingIndirectStringFunc lends fn to Swift as an escaping closure with
// indirect String result: Swift SIL type () -> @out String (context in x20,
// caller-allocated 16-byte result buffer in x8).
//
// This is the exact ABI used by generic Swift initializers such as
// SwiftUI.Binding<String>.init(get:set:) for their getter parameter.
//
// fn's result is converted with [swiftstring.FromUTF8] and transferred at +1
// into *x8. On error, panic, or revocation, an owned empty String is written
// into *x8 so Swift can safely read and destroy the result buffer.
func LendEscapingIndirectStringFunc(fn func() string) (*Escaping, error) {
	if fn == nil {
		return nil, errors.New("swiftclosure: nil String callback")
	}
	return lendEscapingFrame(
		func(f *Frame) error {
			if f.Ret == 0 {
				return errors.New("null indirect result buffer")
			}
			out, err := swiftstring.FromUTF8(fn())
			if err != nil {
				return fmt.Errorf("build Swift String result: %w", err)
			}
			*(*swiftstring.String)(unsafe.Add(nil, f.Ret)) = out
			return nil
		},
		writeEmptyIndirectString,
		nil,
	)
}

// LendEscapingIndirectStringArgFunc lends fn to Swift as an escaping closure
// taking an indirect String argument: Swift SIL type (@in_guaranteed String) -> ()
// when own is [Borrow], or (@in String) -> () when own is [Consume] (pointer to
// String in x0, context in x20).
//
// Borrow matches generic Swift initializers such as
// SwiftUI.Binding<String>.init(get:set:) for their setter parameter. Under
// Consume, the incoming String is released once on every path, including panic
// and revocation.
func LendEscapingIndirectStringArgFunc(own Ownership, fn func(string)) (*Escaping, error) {
	if !own.valid() {
		return nil, fmt.Errorf("swiftclosure: invalid ownership %d", own)
	}
	if fn == nil {
		return nil, errors.New("swiftclosure: nil String callback")
	}
	var consume func(*Frame)
	if own == Consume {
		consume = releaseIndirectStringArg
	}
	return lendEscapingFrame(
		func(f *Frame) error {
			if f.X[0] == 0 {
				return errors.New("null indirect String argument")
			}
			s, err := (*swiftstring.String)(unsafe.Add(nil, f.X[0])).GoString()
			if err != nil {
				return fmt.Errorf("read Swift String argument: %w", err)
			}
			fn(s)
			return nil
		},
		nil,
		consume,
	)
}

// LendEscapingStringArgFuncWithOwnership lends fn to Swift as a direct escaping
// (String) -> Void closure (String words in x0/x1, context in x20) with explicit
// [Borrow] (@guaranteed) or [Consume] (@owned) ownership.
//
// Under Consume, the incoming String is released once on every path, including
// panic and revocation.
func LendEscapingStringArgFuncWithOwnership(own Ownership, fn func(string)) (*EscapingStringArg, error) {
	if !own.valid() {
		return nil, fmt.Errorf("swiftclosure: invalid ownership %d", own)
	}
	if fn == nil {
		return nil, errors.New("swiftclosure: nil String callback")
	}
	var consume func(*Frame)
	if own == Consume {
		consume = releaseDirectStringArg
	}
	e, err := lendEscapingFrame(
		func(f *Frame) error {
			in := swiftstring.String{CountAndFlags: uint64(f.X[0]), Object: f.X[1]}
			s, err := in.GoString()
			if err != nil {
				return fmt.Errorf("read Swift String argument: %w", err)
			}
			fn(s)
			return nil
		},
		nil,
		consume,
	)
	if err != nil {
		return nil, err
	}
	return &EscapingStringArg{Escaping: e}, nil
}

// LendEscapingStringMapFunc lends fn to Swift as a direct escaping
// (String) -> String closure (argument in x0/x1 with explicit [Borrow] or
// [Consume] ownership, owned +1 result in x0/x1, context in x20).
//
// On error, panic, or revocation, an owned empty String is returned in x0/x1,
// and under Consume the incoming argument is still released exactly once.
func LendEscapingStringMapFunc(own Ownership, fn func(string) string) (*Escaping, error) {
	if !own.valid() {
		return nil, fmt.Errorf("swiftclosure: invalid ownership %d", own)
	}
	if fn == nil {
		return nil, errors.New("swiftclosure: nil String callback")
	}
	var consume func(*Frame)
	if own == Consume {
		consume = releaseDirectStringArg
	}
	return lendEscapingFrame(
		func(f *Frame) error {
			in := swiftstring.String{CountAndFlags: uint64(f.X[0]), Object: f.X[1]}
			s, err := in.GoString()
			if err != nil {
				return fmt.Errorf("read Swift String argument: %w", err)
			}
			out, err := swiftstring.FromUTF8(fn(s))
			if err != nil {
				return fmt.Errorf("build Swift String result: %w", err)
			}
			f.X[0] = uintptr(out.CountAndFlags)
			f.X[1] = out.Object
			return nil
		},
		writeEmptyDirectString,
		consume,
	)
}

// LendEscapingValueResultFunc lends fn to Swift as an escaping closure with an
// indirect result of type resType: Swift SIL type () -> @out T (uninitialized
// caller buffer in x8, context in x20).
//
// fn must initialize dst with an owned (+1) value of resType (for example via
// [swiftruntime.Type.Copy], [swiftruntime.Type.Take], or a Swift constructor
// targeting dst) and return nil. If fn returns a non-nil error or panics, it
// must leave dst uninitialized; zero is then invoked to write a valid owned
// fallback value into dst so Swift can safely destroy it.
//
// For trivial (POD) types, zero may be nil, in which case dst is zero-filled.
// For non-trivial types (such as resilient structs holding Strings or class
// references), zero is required because zero bytes are not a valid value for
// Swift's destroy witness.
func LendEscapingValueResultFunc(resType swiftruntime.Type, zero func(dst unsafe.Pointer) error, fn func(dst unsafe.Pointer) error) (*Escaping, error) {
	if fn == nil {
		return nil, errors.New("swiftclosure: nil value result callback")
	}
	zeroFrame, err := indirectZeroWriter(resType, zero)
	if err != nil {
		return nil, err
	}
	return lendEscapingFrame(
		func(f *Frame) error {
			if f.Ret == 0 {
				return errors.New("null indirect result buffer")
			}
			return fn(unsafe.Add(nil, f.Ret))
		},
		zeroFrame,
		nil,
	)
}

// LendEscapingValueArgFunc lends fn to Swift as an escaping closure taking an
// indirect argument of type argType: Swift SIL type (@in_guaranteed T) -> ()
// when own is [Borrow], or (@in T) -> () when own is [Consume] (pointer to T
// in x0, context in x20).
//
// Under Borrow, fn reads or copies from arg and must not destroy it. Under
// Consume, fn must not destroy or take from arg; this package runs
// argType.Destroy(arg) once on every path out of the closure, including panic
// and revocation.
func LendEscapingValueArgFunc(argType swiftruntime.Type, own Ownership, fn func(arg unsafe.Pointer) error) (*Escaping, error) {
	if !argType.Valid() {
		return nil, errors.New("swiftclosure: invalid argument type")
	}
	if _, ok := argType.VWT(); !ok {
		return nil, errors.New("swiftclosure: argument type has no value witness table")
	}
	if !own.valid() {
		return nil, fmt.Errorf("swiftclosure: invalid ownership %d", own)
	}
	if fn == nil {
		return nil, errors.New("swiftclosure: nil value argument callback")
	}
	var consume func(*Frame)
	if own == Consume {
		consume = destroyIndirectValueArg(argType)
	}
	return lendEscapingFrame(
		func(f *Frame) error {
			if f.X[0] == 0 {
				return errors.New("null indirect argument pointer")
			}
			return fn(unsafe.Add(nil, f.X[0]))
		},
		nil,
		consume,
	)
}

// LendEscapingValueFunc lends fn to Swift as an escaping closure taking an
// indirect argument of type argType and returning an indirect result of type
// resType: Swift SIL type (@in_guaranteed T) -> @out U when own is [Borrow], or
// (@in T) -> @out U when own is [Consume] (argument pointer in x0, result
// buffer in x8, context in x20).
//
// Ownership and fallback rules combine [LendEscapingValueArgFunc] and
// [LendEscapingValueResultFunc]: under Consume, arg is destroyed once via
// argType.Destroy on every path (including error, panic, and revocation); on
// error, panic, or revocation, zero initializes dst with a valid owned value of
// resType.
func LendEscapingValueFunc(argType, resType swiftruntime.Type, own Ownership, zero func(dst unsafe.Pointer) error, fn func(dst, arg unsafe.Pointer) error) (*Escaping, error) {
	if !argType.Valid() {
		return nil, errors.New("swiftclosure: invalid argument type")
	}
	if _, ok := argType.VWT(); !ok {
		return nil, errors.New("swiftclosure: argument type has no value witness table")
	}
	if !own.valid() {
		return nil, fmt.Errorf("swiftclosure: invalid ownership %d", own)
	}
	if fn == nil {
		return nil, errors.New("swiftclosure: nil value callback")
	}
	zeroFrame, err := indirectZeroWriter(resType, zero)
	if err != nil {
		return nil, err
	}
	var consume func(*Frame)
	if own == Consume {
		consume = destroyIndirectValueArg(argType)
	}
	return lendEscapingFrame(
		func(f *Frame) error {
			if f.X[0] == 0 {
				return errors.New("null indirect argument pointer")
			}
			if f.Ret == 0 {
				return errors.New("null indirect result buffer")
			}
			return fn(unsafe.Add(nil, f.Ret), unsafe.Add(nil, f.X[0]))
		},
		zeroFrame,
		consume,
	)
}

func indirectZeroWriter(resType swiftruntime.Type, zero func(dst unsafe.Pointer) error) (func(*Frame), error) {
	if !resType.Valid() {
		return nil, errors.New("swiftclosure: invalid result type")
	}
	if _, ok := resType.VWT(); !ok {
		return nil, errors.New("swiftclosure: result type has no value witness table")
	}
	layout := resType.Layout()
	if zero == nil {
		if !layout.Trivial {
			return nil, fmt.Errorf("swiftclosure: non-trivial result type %s requires a zero initializer", resType.Name())
		}
		size := layout.Size
		return func(f *Frame) {
			if f.Ret != 0 && size > 0 {
				clear(unsafe.Slice((*byte)(unsafe.Add(nil, f.Ret)), size))
			}
		}, nil
	}
	return func(f *Frame) {
		if f.Ret == 0 {
			return
		}
		if err := zero(unsafe.Add(nil, f.Ret)); err != nil {
			panic(fmt.Errorf("initialize fallback %s: %w", resType.Name(), err))
		}
	}, nil
}

func destroyIndirectValueArg(argType swiftruntime.Type) func(*Frame) {
	return func(f *Frame) {
		if f.X[0] == 0 {
			return
		}
		if err := argType.Destroy(unsafe.Add(nil, f.X[0])); err != nil {
			panic(fmt.Errorf("destroy consumed %s: %w", argType.Name(), err))
		}
	}
}

func writeEmptyDirectString(f *Frame) {
	empty, _ := swiftstring.FromUTF8("")
	f.X[0] = uintptr(empty.CountAndFlags)
	f.X[1] = empty.Object
}

func writeEmptyIndirectString(f *Frame) {
	if f.Ret == 0 {
		return
	}
	empty, _ := swiftstring.FromUTF8("")
	*(*swiftstring.String)(unsafe.Add(nil, f.Ret)) = empty
}

func releaseDirectStringArg(f *Frame) {
	in := swiftstring.String{CountAndFlags: uint64(f.X[0]), Object: f.X[1]}
	if err := in.Release(); err != nil {
		panic(fmt.Errorf("release consumed Swift String: %w", err))
	}
}

func releaseIndirectStringArg(f *Frame) {
	if f.X[0] == 0 {
		return
	}
	in := *(*swiftstring.String)(unsafe.Add(nil, f.X[0]))
	if err := in.Release(); err != nil {
		panic(fmt.Errorf("release consumed indirect Swift String: %w", err))
	}
}

// invokeEscapingValue is the Go callback every escaping value-shaped or
// indirect-result closure is invoked through. block addresses the Frame on
// Swift's stack.
func invokeEscapingValue(block uintptr) uintptr {
	f := (*Frame)(unsafe.Add(nil, block))
	dispatchEscapingFrame(f)
	return 0
}

func dispatchEscapingFrame(f *Frame) {
	if f.Ctx == 0 {
		escapingRevoked.Add(1)
		f.X = [8]uintptr{}
		f.F = [8]uint64{}
		return
	}
	token := *(*uintptr)(unsafe.Add(nil, f.Ctx+boxPayload))
	idx, gen := uint32(token>>32), uint32(token)

	escapings.Lock()
	var fn func(*Frame) error
	var owner, ctxOwner *Escaping
	var zero, consume func(*Frame)
	var throws bool
	if int(idx) < len(escapings.slots) {
		s := escapings.slots[idx]
		if s.gen == gen && s.current != nil {
			fn = s.frameFn
			owner = s.current
		}
	}
	ctxOwner = escapings.ctx[token]
	if owner != nil {
		zero = owner.zero
		consume = owner.consume
		throws = owner.throws
	} else if ctxOwner != nil {
		zero = ctxOwner.zero
		consume = ctxOwner.consume
		throws = ctxOwner.throws
	}
	escapings.Unlock()

	if owner == nil || fn == nil {
		escapingRevoked.Add(1)
		if ctxOwner != nil {
			ctxOwner.fail(ErrRevoked)
		}
		if consume != nil {
			inArgs := *f
			runEscapingHook(ctxOwner, consume, &inArgs)
		}
		f.X = [8]uintptr{}
		f.F = [8]uint64{}
		if throws {
			f.Err = newSwiftError(ErrRevoked)
		} else if zero != nil {
			runEscapingHook(ctxOwner, zero, f)
		}
		return
	}

	inArgs := *f
	if prevErr := owner.Err(); prevErr != nil {
		if consume != nil {
			runEscapingHook(owner, consume, &inArgs)
		}
		f.X = [8]uintptr{}
		f.F = [8]uint64{}
		if throws {
			f.Err = newSwiftError(prevErr)
		} else if zero != nil {
			runEscapingHook(owner, zero, f)
		}
		return
	}

	if throws {
		f.Err = 0
		var thrown error
		func() {
			defer func() {
				if v := recover(); v != nil {
					perr := wrapEscapingPanic(v)
					owner.fail(perr)
					thrown = perr
				}
				if consume != nil {
					runEscapingHook(owner, consume, &inArgs)
				}
			}()
			thrown = fn(f)
		}()
		if thrown != nil {
			f.X = [8]uintptr{}
			f.F = [8]uint64{}
			f.Err = newSwiftError(thrown)
		}
		return
	}

	failed := false
	func() {
		defer func() {
			if v := recover(); v != nil {
				failed = true
				owner.fail(wrapEscapingPanic(v))
			}
			if consume != nil {
				runEscapingHook(owner, consume, &inArgs)
			}
		}()
		if err := fn(f); err != nil {
			failed = true
			owner.fail(err)
		}
	}()

	if failed {
		f.X = [8]uintptr{}
		f.F = [8]uint64{}
		if zero != nil {
			runEscapingHook(owner, zero, f)
		}
	}
}

func runEscapingHook(owner *Escaping, hook func(*Frame), f *Frame) {
	defer func() {
		if v := recover(); v != nil && owner != nil {
			owner.fail(wrapEscapingPanic(v))
		}
	}()
	hook(f)
}

func wrapEscapingPanic(v any) error {
	if err, ok := v.(error); ok {
		return fmt.Errorf("panic in an escaping closure: %w", err)
	}
	return fmt.Errorf("panic in an escaping closure: %v", v)
}

// escapingValueTrampoline is the invocation function Swift calls for every
// escaping value-shaped or indirect-result closure. See the assembly.
func escapingValueTrampoline()
