//go:build !(darwin && arm64)

package swiftobjc

import (
	"fmt"
	"io"

	"github.com/tmc/swiftgo/swiftcall"
)

var _ io.Closer = (*IntBlock)(nil)

var errUnsupported = fmt.Errorf("swiftobjc: %w", swiftcall.ErrUnsupportedPlatform)

// ErrBlockRevoked is recorded on [IntBlock.Err] when an Objective-C block is
// invoked after [IntBlock.Close] or with a stale registry generation. It wraps
// [swiftcall.ErrClosed].
var ErrBlockRevoked = fmt.Errorf("objc block revoked: %w", swiftcall.ErrClosed)

// Retain reports that retaining an Objective-C object requires darwin/arm64.
// A zero id returns zero without error.
func Retain(id uintptr) (uintptr, error) {
	if id == 0 {
		return 0, nil
	}
	return 0, errUnsupported
}

// Release reports that releasing an Objective-C object requires darwin/arm64.
// A zero id is a no-op.
func Release(id uintptr) error {
	if id == 0 {
		return nil
	}
	return errUnsupported
}

// Class reports that Objective-C runtime lookup requires darwin/arm64.
func Class(name string) (uintptr, error) { return 0, errUnsupported }

// MethodIMP reports that Objective-C runtime lookup requires darwin/arm64.
func MethodIMP(class, sel uintptr) (uintptr, error) { return 0, errUnsupported }

// Selector reports that Objective-C runtime lookup requires darwin/arm64.
func Selector(name string) (uintptr, error) { return 0, errUnsupported }

// Resolve reports that Objective-C runtime dispatch requires darwin/arm64.
func (p Plan) Resolve() (class, sel uintptr, err error) { return 0, 0, errUnsupported }

// Send reports that Objective-C runtime dispatch requires darwin/arm64.
func (p Plan) Send(recv uintptr, args ...uintptr) (uintptr, error) { return 0, errUnsupported }

// Protocol reports that Objective-C runtime lookup requires darwin/arm64.
func Protocol(name string) (uintptr, error) { return 0, errUnsupported }

// MethodEncoding reports that Objective-C runtime inspection requires darwin/arm64.
func MethodEncoding(class uintptr, sel uintptr) (string, error) { return "", errUnsupported }

// An Impl is the Go implementation of one Objective-C requirement.
type Impl func(args []uintptr) uintptr

// A Delegate is unavailable on platforms other than darwin/arm64.
type Delegate struct{}

// Realize reports that Objective-C delegate realization requires darwin/arm64.
func (p DelegatePlan) Realize(impls map[string]Impl) (*Delegate, error) { return nil, errUnsupported }

// DelegatesLive reports zero on unsupported platforms.
func DelegatesLive() int { return 0 }

// Pointer reports that Objective-C delegate realization requires darwin/arm64.
func (d *Delegate) Pointer() (uintptr, error) { return 0, errUnsupported }

// Class reports that Objective-C delegate realization requires darwin/arm64.
func (d *Delegate) Class() (uintptr, error) { return 0, errUnsupported }

// Close returns nil on unsupported platforms.
func (d *Delegate) Close() error { return nil }

// An IntBlock is unavailable on platforms other than darwin/arm64.
type IntBlock struct{}

// BlockRevoked reports zero on unsupported platforms.
func BlockRevoked() uint64 { return 0 }

// BlockDisposed reports zero on unsupported platforms.
func BlockDisposed() uint64 { return 0 }

// BlockPromoted reports zero on unsupported platforms.
func BlockPromoted() uint64 { return 0 }

// BlocksLive reports zero on unsupported platforms.
func BlocksLive() int { return 0 }

// BlockObjectsLive reports zero on unsupported platforms.
func BlockObjectsLive() int { return 0 }

// LendIntBlock reports that Objective-C blocks require darwin/arm64.
func LendIntBlock(fn func(int) int) (*IntBlock, error) { return nil, errUnsupported }

// Pointer returns zero on unsupported platforms.
func (b *IntBlock) Pointer() uintptr { return 0 }

// RetainWord returns (0, false) on unsupported platforms.
func (b *IntBlock) RetainWord() (uint32, bool) { return 0, false }

// Flags returns (0, false) on unsupported platforms.
func (b *IntBlock) Flags() (uint32, bool) { return 0, false }

// Close is a no-op on unsupported platforms.
func (b *IntBlock) Close() error { return nil }

// Err returns nil on unsupported platforms.
func (b *IntBlock) Err() error { return nil }

// Disposed reports false on unsupported platforms.
func (b *IntBlock) Disposed() bool { return false }
