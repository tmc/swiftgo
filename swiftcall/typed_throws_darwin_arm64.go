//go:build darwin && arm64

package swiftcall

import (
	"errors"
	"fmt"
)

// Threw reports whether the callee returned a non-zero x21 error indicator.
//
// For untyped throws (throws / throws(any Error)), Err holds an owned Swift
// error box pointer. For Swift 6 typed throws (throws(E)), Err is 1 when an
// error was thrown; the thrown value is in R1..R4 (direct) or in the
// caller-supplied error buffer (indirect).
func (r Result) Threw() bool {
	return r.Err != 0
}

// InvokeTypedError invokes a Swift 6 typed-throwing symbol (throws(E)) with
// self in x20, resultPtr in x8 (zero when the normal result returns in
// registers), and x21 zeroed.
//
// When errorPtr is zero, the callee uses direct typed-error return: if
// [Result.Threw] is true, the thrown error value occupies R1..R4 instead of
// the normal return value.
//
// When errorPtr is non-zero, the callee uses indirect typed-error return
// (required for resilient error types, generic error types, error structs
// larger than 4 words, float-containing error structs, or any typed-throwing
// function with an indirect normal result in x8). errorPtr is passed as a
// trailing pointer argument after args (in the next available integer register
// x0..x7, or spilled at 8-byte alignment on the stack if x0..x7 are full). If
// [Result.Threw] is true, the caller's buffer at errorPtr holds the
// initialized error value and must be destroyed/released by the caller if E is
// non-trivial. If [Result.Threw] is false, the buffer at errorPtr is untouched.
//
// Any Go memory addressed by self, resultPtr, errorPtr, or args must be pinned
// and kept alive by the caller for the duration of the call.
func InvokeTypedError(fn, self, resultPtr, errorPtr uintptr, args []Arg) (Result, error) {
	if fn == 0 {
		return Result{}, errors.New("nil Swift target")
	}
	if errorPtr == 0 {
		return Invoke(fn, self, resultPtr, args)
	}
	fullArgs := make([]Arg, len(args)+1)
	copy(fullArgs, args)
	fullArgs[len(args)] = Int(errorPtr)
	return Invoke(fn, self, resultPtr, fullArgs)
}

// ExecuteTypedError validates p and performs a call with an optional indirect
// typed-error buffer address.
//
// For plans with ThrowKind == [ThrowTypedIndirect], errorPtr must be non-zero
// and is placed according to p.ErrorSlot (integer register or 8-byte-aligned
// stack slot). For all other plans, errorPtr must be zero.
//
// When the plan declares any throw convention ([ThrowUntyped],
// [ThrowTypedDirect], or [ThrowTypedIndirect]), Result.Err carries x21 on
// return. For typed throws, a non-zero Result.Err (1) signals that the callee
// threw; the normal return registers/resultPtr are uninitialized on the throw
// path.
func (p Plan) ExecuteTypedError(fn, self, resultPtr, errorPtr uintptr, args []Arg, hidden ...uintptr) (Result, error) {
	if err := p.Validate(); err != nil {
		return Result{}, err
	}
	if p.Coroutine {
		return Result{}, fmt.Errorf("plan %s: coroutine plan must be started with BeginCoroutine", p.Symbol)
	}
	tk := p.effectiveThrowKind()
	if tk == ThrowTypedIndirect {
		if errorPtr == 0 {
			return Result{}, fmt.Errorf("plan %s: indirect typed throw requires a non-nil error buffer", p.Symbol)
		}
	} else if errorPtr != 0 {
		return Result{}, fmt.Errorf("plan %s: throw kind %s does not accept an indirect error buffer", p.Symbol, tk)
	}
	c := new(callArgs)
	stackBuf, err := populateCallArgs(c, p, fn, self, resultPtr, errorPtr, args, hidden)
	if err != nil {
		return Result{}, err
	}
	do(c, stackBuf)
	res := Result{R1: c.r1, R2: c.r2, R3: c.r3, R4: c.r4, F: c.fr}
	if tk != ThrowNone {
		res.Err = c.err
	}
	return res, nil
}
