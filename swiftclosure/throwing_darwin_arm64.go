//go:build darwin && arm64

package swiftclosure

import (
	"errors"
	"fmt"
	"unsafe"

	"github.com/tmc/swiftgo/swiftruntime"
	"github.com/tmc/swiftgo/swiftstring"
)

// LendThrowingFrameFunc lends call to Swift as a nonescaping throwing closure
// using the full register-capturing trampoline (x0..x7, d0..d7, x8, x20, x21).
//
// Returning nil leaves x21 zeroed and returns the registers written to Frame
// (or the indirect result written through Frame.Ret). Returning a non-nil Go
// error bridges it to a +1 Swift-owned NSError returned in x21 (leaving return
// registers zeroed and indirect result buffers uninitialized, matching Swift's
// throwing ABI) without failing [Loan.Err]. Panics are contained, recorded on
// [Loan.Err], and thrown to Swift as a Swift error.
func LendThrowingFrameFunc(call func(*Frame) error) (*Loan, error) {
	if call == nil {
		return nil, errors.New("swiftclosure: nil throwing frame callback")
	}
	if err := initErrorBridge(); err != nil {
		return nil, err
	}
	return lend(&loanBody{
		call:      call,
		throws:    true,
		revokeTag: makeRevokeTag(loanKindThrowing, 0),
	}), nil
}

// LendThrowingIntFunc lends fn to Swift as a nonescaping () throws -> Int
// closure.
func LendThrowingIntFunc(fn func() (int, error)) (*Loan, error) {
	if fn == nil {
		return nil, errors.New("swiftclosure: nil throwing Int callback")
	}
	return LendThrowingFrameFunc(func(f *Frame) error {
		v, err := fn()
		if err != nil {
			return err
		}
		f.X[0] = uintptr(int64(v))
		return nil
	})
}

// LendThrowingIntArgFunc lends fn to Swift as a nonescaping (Int) throws -> Int
// closure.
func LendThrowingIntArgFunc(fn func(int) (int, error)) (*Loan, error) {
	if fn == nil {
		return nil, errors.New("swiftclosure: nil throwing Int callback")
	}
	return LendThrowingFrameFunc(func(f *Frame) error {
		v, err := fn(int(int64(f.X[0])))
		if err != nil {
			return err
		}
		f.X[0] = uintptr(int64(v))
		return nil
	})
}

// LendThrowingStringFunc lends fn to Swift as a nonescaping () throws -> String
// closure (owned +1 String returned in x0/x1 on success, +1 NSError in x21 on
// throw).
func LendThrowingStringFunc(fn func() (string, error)) (*Loan, error) {
	if fn == nil {
		return nil, errors.New("swiftclosure: nil throwing String callback")
	}
	return LendThrowingFrameFunc(func(f *Frame) error {
		s, err := fn()
		if err != nil {
			return err
		}
		out, err := swiftstring.FromUTF8(s)
		if err != nil {
			return fmt.Errorf("build Swift String result: %w", err)
		}
		f.X[0] = uintptr(out.CountAndFlags)
		f.X[1] = out.Object
		return nil
	})
}

// LendThrowingStringMapFunc lends fn to Swift as a nonescaping
// (String) throws -> String closure with explicit [Borrow] or [Consume]
// ownership of the incoming String argument. Under [Consume], the incoming
// String is released once on every path, including when fn throws, panics, or
// the loan is revoked.
func LendThrowingStringMapFunc(own Ownership, fn func(string) (string, error)) (*Loan, error) {
	if !own.valid() {
		return nil, fmt.Errorf("swiftclosure: invalid ownership %d", own)
	}
	if fn == nil {
		return nil, errors.New("swiftclosure: nil throwing String callback")
	}
	if err := initErrorBridge(); err != nil {
		return nil, err
	}
	var consume func(*Frame)
	revokeTag := makeRevokeTag(loanKindThrowing, 0)
	if own == Consume {
		consume = releaseDirectStringArg
		revokeTag = makeRevokeTag(loanKindThrowingConsumeString, 0)
	}
	return lend(&loanBody{
		call: func(f *Frame) error {
			in := swiftstring.String{CountAndFlags: uint64(f.X[0]), Object: f.X[1]}
			s, err := in.UTF8()
			if err != nil {
				return fmt.Errorf("read Swift String argument: %w", err)
			}
			res, err := fn(s)
			if err != nil {
				return err
			}
			out, err := swiftstring.FromUTF8(res)
			if err != nil {
				return fmt.Errorf("build Swift String result: %w", err)
			}
			f.X[0] = uintptr(out.CountAndFlags)
			f.X[1] = out.Object
			return nil
		},
		consume:   consume,
		throws:    true,
		revokeTag: revokeTag,
	}), nil
}

// LendThrowingValueFunc lends fn to Swift as a nonescaping throwing closure
// taking an indirect argument of type argType and returning an indirect result
// of type resType: (@in_guaranteed T) throws -> @out U under [Borrow], or
// (@in T) throws -> @out U under [Consume].
//
// When fn returns nil, it must have initialized dst with an owned (+1) value of
// resType. When fn returns a non-nil error (or panics), it must leave dst
// uninitialized: Swift skips destroying dst when x21 is non-zero. Under
// [Consume], arg is destroyed once via argType.Destroy on every path,
// including throw, panic, and revocation.
func LendThrowingValueFunc(argType, resType swiftruntime.Type, own Ownership, fn func(dst, arg unsafe.Pointer) error) (*Loan, error) {
	if !argType.Valid() {
		return nil, errors.New("swiftclosure: invalid argument type")
	}
	if _, ok := argType.VWT(); !ok {
		return nil, errors.New("swiftclosure: argument type has no value witness table")
	}
	if !resType.Valid() {
		return nil, errors.New("swiftclosure: invalid result type")
	}
	if _, ok := resType.VWT(); !ok {
		return nil, errors.New("swiftclosure: result type has no value witness table")
	}
	if !own.valid() {
		return nil, fmt.Errorf("swiftclosure: invalid ownership %d", own)
	}
	if fn == nil {
		return nil, errors.New("swiftclosure: nil throwing value callback")
	}
	if err := initErrorBridge(); err != nil {
		return nil, err
	}
	var consume func(*Frame)
	if own == Consume {
		consume = destroyIndirectValueArg(argType)
	}
	return lend(&loanBody{
		call: func(f *Frame) error {
			if f.X[0] == 0 {
				return errors.New("null indirect argument pointer")
			}
			if f.Ret == 0 {
				return errors.New("null indirect result buffer")
			}
			return fn(rawPointer(f.Ret), rawPointer(f.X[0]))
		},
		consume:   consume,
		throws:    true,
		revokeTag: makeRevokeTag(loanKindThrowing, 0),
	}), nil
}

// LendEscapingThrowingFrameFunc lends call to Swift as a general escaping
// throwing closure using the full register-capturing trampoline (x0..x7,
// d0..d7, x8, x20, x21).
//
// Returning a non-nil Go error bridges it to a +1 Swift-owned NSError in x21
// without poisoning [Escaping.Err]. Panics and post-Close invocations are
// recorded on [Escaping.Err] and thrown to Swift as Swift errors.
func LendEscapingThrowingFrameFunc(call func(*Frame) error) (*Escaping, error) {
	if call == nil {
		return nil, errors.New("swiftclosure: nil throwing frame callback")
	}
	if err := initErrorBridge(); err != nil {
		return nil, err
	}
	return lendEscapingThrowingFrame(call, nil)
}

// LendEscapingThrowingIntFunc lends fn to Swift as an escaping () throws -> Int
// closure.
func LendEscapingThrowingIntFunc(fn func() (int, error)) (*Escaping, error) {
	if fn == nil {
		return nil, errors.New("swiftclosure: nil throwing Int callback")
	}
	return LendEscapingThrowingFrameFunc(func(f *Frame) error {
		v, err := fn()
		if err != nil {
			return err
		}
		f.X[0] = uintptr(int64(v))
		return nil
	})
}

// LendEscapingThrowingIntArgFunc lends fn to Swift as an escaping
// (Int) throws -> Int closure.
func LendEscapingThrowingIntArgFunc(fn func(int) (int, error)) (*Escaping, error) {
	if fn == nil {
		return nil, errors.New("swiftclosure: nil throwing Int callback")
	}
	return LendEscapingThrowingFrameFunc(func(f *Frame) error {
		v, err := fn(int(int64(f.X[0])))
		if err != nil {
			return err
		}
		f.X[0] = uintptr(int64(v))
		return nil
	})
}

// LendEscapingThrowingStringFunc lends fn to Swift as an escaping
// () throws -> String closure.
func LendEscapingThrowingStringFunc(fn func() (string, error)) (*Escaping, error) {
	if fn == nil {
		return nil, errors.New("swiftclosure: nil throwing String callback")
	}
	return LendEscapingThrowingFrameFunc(func(f *Frame) error {
		s, err := fn()
		if err != nil {
			return err
		}
		out, err := swiftstring.FromUTF8(s)
		if err != nil {
			return fmt.Errorf("build Swift String result: %w", err)
		}
		f.X[0] = uintptr(out.CountAndFlags)
		f.X[1] = out.Object
		return nil
	})
}

// LendEscapingThrowingStringMapFunc lends fn to Swift as an escaping
// (String) throws -> String closure with explicit [Borrow] or [Consume]
// ownership of the incoming String argument. Under [Consume], the incoming
// String is released once on every path, including throw, panic, and
// revocation.
func LendEscapingThrowingStringMapFunc(own Ownership, fn func(string) (string, error)) (*Escaping, error) {
	if !own.valid() {
		return nil, fmt.Errorf("swiftclosure: invalid ownership %d", own)
	}
	if fn == nil {
		return nil, errors.New("swiftclosure: nil throwing String callback")
	}
	if err := initErrorBridge(); err != nil {
		return nil, err
	}
	var consume func(*Frame)
	if own == Consume {
		consume = releaseDirectStringArg
	}
	return lendEscapingThrowingFrame(
		func(f *Frame) error {
			in := swiftstring.String{CountAndFlags: uint64(f.X[0]), Object: f.X[1]}
			s, err := in.UTF8()
			if err != nil {
				return fmt.Errorf("read Swift String argument: %w", err)
			}
			res, err := fn(s)
			if err != nil {
				return err
			}
			out, err := swiftstring.FromUTF8(res)
			if err != nil {
				return fmt.Errorf("build Swift String result: %w", err)
			}
			f.X[0] = uintptr(out.CountAndFlags)
			f.X[1] = out.Object
			return nil
		},
		consume,
	)
}

// LendEscapingThrowingValueFunc lends fn to Swift as an escaping throwing
// closure taking an indirect argument of type argType and returning an indirect
// result of type resType: (@in_guaranteed T) throws -> @out U under [Borrow],
// or (@in T) throws -> @out U under [Consume].
//
// When fn returns nil, it must initialize dst with an owned (+1) value of
// resType. When fn returns a non-nil error (or panics), it must leave dst
// uninitialized. Under [Consume], arg is destroyed once via argType.Destroy on
// every path, including throw, panic, and revocation.
func LendEscapingThrowingValueFunc(argType, resType swiftruntime.Type, own Ownership, fn func(dst, arg unsafe.Pointer) error) (*Escaping, error) {
	if !argType.Valid() {
		return nil, errors.New("swiftclosure: invalid argument type")
	}
	if _, ok := argType.VWT(); !ok {
		return nil, errors.New("swiftclosure: argument type has no value witness table")
	}
	if !resType.Valid() {
		return nil, errors.New("swiftclosure: invalid result type")
	}
	if _, ok := resType.VWT(); !ok {
		return nil, errors.New("swiftclosure: result type has no value witness table")
	}
	if !own.valid() {
		return nil, fmt.Errorf("swiftclosure: invalid ownership %d", own)
	}
	if fn == nil {
		return nil, errors.New("swiftclosure: nil throwing value callback")
	}
	if err := initErrorBridge(); err != nil {
		return nil, err
	}
	var consume func(*Frame)
	if own == Consume {
		consume = destroyIndirectValueArg(argType)
	}
	return lendEscapingThrowingFrame(
		func(f *Frame) error {
			if f.X[0] == 0 {
				return errors.New("null indirect argument pointer")
			}
			if f.Ret == 0 {
				return errors.New("null indirect result buffer")
			}
			return fn(rawPointer(f.Ret), rawPointer(f.X[0]))
		},
		consume,
	)
}
