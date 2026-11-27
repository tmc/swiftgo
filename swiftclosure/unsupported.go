//go:build !(darwin && arm64)

package swiftclosure

import (
	"errors"
	"unsafe"

	"github.com/tmc/swiftgo/swiftruntime"
)

var errUnsupported = errors.New("swiftclosure: native Swift closures require darwin/arm64")

// ErrRevoked is reported by an escaping closure that was invoked after it was
// revoked.
var ErrRevoked = errors.New("escaping closure revoked")

// Ownership describes whether Swift borrows or transfers ownership of a value
// argument passed into a closure.
type Ownership uint8

const (
	// Borrow means Swift passes the argument guaranteed (@guaranteed / @in_guaranteed).
	Borrow Ownership = iota
	// Consume means Swift transfers ownership of the argument (@owned / @in).
	Consume
)

// Frame holds the arm64 swiftcc/swifttailcc register block captured on entry
// to a value, throwing, or async trampoline and restored on exit.
type Frame struct {
	X   [8]uintptr
	Ret uintptr
	Ctx uintptr
	F   [8]uint64
	Err uintptr
}

// IntFunc is unavailable on platforms other than darwin/arm64.
type IntFunc struct{}

// Revoked reports zero on unsupported platforms.
func Revoked() uint64 { return 0 }

// Loans reports zero on unsupported platforms.
func Loans() int { return 0 }

// LendIntFunc returns an inactive handle on unsupported platforms.
func LendIntFunc(fn func(int) int) *IntFunc { return &IntFunc{} }

func (c *IntFunc) Function() uintptr { return 0 }
func (c *IntFunc) Context() uintptr  { return 0 }
func (c *IntFunc) Return()           {}

// Loan is unavailable on platforms other than darwin/arm64.
type Loan struct{}

func (l *Loan) Function() uintptr { return 0 }
func (l *Loan) Context() uintptr  { return 0 }
func (l *Loan) Return()           {}
func (l *Loan) Err() error {
	if l == nil {
		return nil
	}
	return errUnsupported
}

func LendOpaqueFunc(size int, fn func(arg []byte) []byte) *Loan { return &Loan{} }
func LendStringFunc(fn func(string) string) *Loan               { return &Loan{} }
func LendIntArrayFunc(fn func([]int) []int) *Loan               { return &Loan{} }

func LendThrowingFrameFunc(call func(*Frame) error) (*Loan, error) { return nil, errUnsupported }
func LendThrowingIntFunc(fn func() (int, error)) (*Loan, error)    { return nil, errUnsupported }
func LendThrowingIntArgFunc(fn func(int) (int, error)) (*Loan, error) {
	return nil, errUnsupported
}
func LendThrowingStringFunc(fn func() (string, error)) (*Loan, error) { return nil, errUnsupported }
func LendThrowingStringMapFunc(own Ownership, fn func(string) (string, error)) (*Loan, error) {
	return nil, errUnsupported
}
func LendThrowingValueFunc(argType, resType swiftruntime.Type, own Ownership, fn func(dst, arg unsafe.Pointer) error) (*Loan, error) {
	return nil, errUnsupported
}

// Escaping is unavailable on platforms other than darwin/arm64.
type Escaping struct{}

func (e *Escaping) Function() uintptr      { return 0 }
func (e *Escaping) Context() uintptr       { return 0 }
func (e *Escaping) RetainContext() uintptr { return 0 }
func (e *Escaping) Close()                 {}
func (e *Escaping) Detach()                {}
func (e *Escaping) Err() error {
	if e == nil {
		return nil
	}
	return errUnsupported
}
func (e *Escaping) Destroyed() bool                               { return false }
func (e *Escaping) SetIsolation(actor, witnessTable uintptr) error { return errUnsupported }
func (e *Escaping) SetMainActorIsolation() error                  { return errUnsupported }
func (e *Escaping) Isolation() (actor, witnessTable uintptr)      { return 0, 0 }

// EscapingString is unavailable on platforms other than darwin/arm64.
type EscapingString struct{ *Escaping }

func (e *EscapingString) Function() uintptr      { return 0 }
func (e *EscapingString) Context() uintptr       { return 0 }
func (e *EscapingString) RetainContext() uintptr { return 0 }
func (e *EscapingString) Close()                 {}
func (e *EscapingString) Detach()                {}
func (e *EscapingString) Err() error {
	if e == nil {
		return nil
	}
	return e.Escaping.Err()
}
func (e *EscapingString) Destroyed() bool                               { return false }
func (e *EscapingString) SetIsolation(actor, witnessTable uintptr) error { return errUnsupported }
func (e *EscapingString) SetMainActorIsolation() error                  { return errUnsupported }
func (e *EscapingString) Isolation() (actor, witnessTable uintptr)      { return 0, 0 }

// EscapingStringArg is unavailable on platforms other than darwin/arm64.
type EscapingStringArg struct{ *Escaping }

func (e *EscapingStringArg) Function() uintptr      { return 0 }
func (e *EscapingStringArg) Context() uintptr       { return 0 }
func (e *EscapingStringArg) RetainContext() uintptr { return 0 }
func (e *EscapingStringArg) Close()                 {}
func (e *EscapingStringArg) Detach()                {}
func (e *EscapingStringArg) Err() error {
	if e == nil {
		return nil
	}
	return e.Escaping.Err()
}
func (e *EscapingStringArg) Destroyed() bool                               { return false }
func (e *EscapingStringArg) SetIsolation(actor, witnessTable uintptr) error { return errUnsupported }
func (e *EscapingStringArg) SetMainActorIsolation() error                  { return errUnsupported }
func (e *EscapingStringArg) Isolation() (actor, witnessTable uintptr)      { return 0, 0 }

func EscapingRevoked() uint64   { return 0 }
func EscapingDestroyed() uint64 { return 0 }
func EscapingContextsLive() int { return 0 }
func EscapingLive() int         { return 0 }

func LendEscapingIntFunc(fn func() int) (*Escaping, error)       { return nil, errUnsupported }
func LendEscapingIntArgFunc(fn func(int) int) (*Escaping, error) { return nil, errUnsupported }
func LendEscapingStringFunc(fn func() string) (*EscapingString, error) {
	return nil, errUnsupported
}
func LendEscapingStringArgFunc(fn func(string)) (*EscapingStringArg, error) {
	return nil, errUnsupported
}
func LendEscapingStringArgFuncWithOwnership(own Ownership, fn func(string)) (*EscapingStringArg, error) {
	return nil, errUnsupported
}
func LendEscapingStringMapFunc(own Ownership, fn func(string) string) (*Escaping, error) {
	return nil, errUnsupported
}
func LendEscapingIndirectStringFunc(fn func() string) (*Escaping, error) {
	return nil, errUnsupported
}
func LendEscapingIndirectStringArgFunc(own Ownership, fn func(string)) (*Escaping, error) {
	return nil, errUnsupported
}
func LendEscapingValueResultFunc(resType swiftruntime.Type, zero func(dst unsafe.Pointer) error, fn func(dst unsafe.Pointer) error) (*Escaping, error) {
	return nil, errUnsupported
}
func LendEscapingValueArgFunc(argType swiftruntime.Type, own Ownership, fn func(arg unsafe.Pointer) error) (*Escaping, error) {
	return nil, errUnsupported
}
func LendEscapingValueFunc(argType, resType swiftruntime.Type, own Ownership, zero func(dst unsafe.Pointer) error, fn func(dst, arg unsafe.Pointer) error) (*Escaping, error) {
	return nil, errUnsupported
}
func LendEscapingFrameFunc(call func(*Frame) error, zero func(*Frame)) (*Escaping, error) {
	return nil, errUnsupported
}

func LendEscapingThrowingFrameFunc(call func(*Frame) error) (*Escaping, error) {
	return nil, errUnsupported
}
func LendEscapingThrowingIntFunc(fn func() (int, error)) (*Escaping, error) {
	return nil, errUnsupported
}
func LendEscapingThrowingIntArgFunc(fn func(int) (int, error)) (*Escaping, error) {
	return nil, errUnsupported
}
func LendEscapingThrowingStringFunc(fn func() (string, error)) (*Escaping, error) {
	return nil, errUnsupported
}
func LendEscapingThrowingStringMapFunc(own Ownership, fn func(string) (string, error)) (*Escaping, error) {
	return nil, errUnsupported
}
func LendEscapingThrowingValueFunc(argType, resType swiftruntime.Type, own Ownership, fn func(dst, arg unsafe.Pointer) error) (*Escaping, error) {
	return nil, errUnsupported
}

func LendEscapingAsyncFrameFunc(throws bool, call func(*Frame) error, zero func(*Frame)) (*Escaping, error) {
	return nil, errUnsupported
}
func LendEscapingAsyncVoidFunc(fn func()) (*Escaping, error) { return nil, errUnsupported }
func LendEscapingAsyncThrowingVoidFunc(fn func() error) (*Escaping, error) {
	return nil, errUnsupported
}
func LendEscapingAsyncIntFunc(fn func() int) (*Escaping, error)       { return nil, errUnsupported }
func LendEscapingAsyncIntArgFunc(fn func(int) int) (*Escaping, error) { return nil, errUnsupported }
func LendEscapingAsyncThrowingIntFunc(fn func() (int, error)) (*Escaping, error) {
	return nil, errUnsupported
}
func LendEscapingAsyncThrowingIntArgFunc(fn func(int) (int, error)) (*Escaping, error) {
	return nil, errUnsupported
}
func LendEscapingAsyncStringFunc(fn func() string) (*Escaping, error) {
	return nil, errUnsupported
}
func LendEscapingAsyncThrowingStringFunc(fn func() (string, error)) (*Escaping, error) {
	return nil, errUnsupported
}
