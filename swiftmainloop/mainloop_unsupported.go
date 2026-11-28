//go:build !darwin

package swiftmainloop

import (
	"fmt"

	"github.com/tmc/swiftgo/swiftcall"
)

var errUnsupported = fmt.Errorf("swiftmainloop: %w", swiftcall.ErrUnsupportedPlatform)

// OnMainThread reports false on platforms other than darwin.
func OnMainThread() bool { return false }

// A Loop is unavailable on platforms other than darwin.
type Loop struct{}

// New reports that the main-thread run loop requires darwin.
func New() (*Loop, error) { return nil, errUnsupported }

// Do is a no-op and reports false on unsupported platforms.
func (l *Loop) Do(f func()) bool { return false }

// Stop is a no-op on unsupported platforms.
func (l *Loop) Stop() {}

// Run reports that the main-thread run loop requires darwin.
func (l *Loop) Run() error { return errUnsupported }

// Running reports false on unsupported platforms.
func (l *Loop) Running() bool { return false }

// Done returns nil on unsupported platforms.
func (l *Loop) Done() <-chan struct{} { return nil }

// Wakes reports zero on unsupported platforms.
func (l *Loop) Wakes() uint64 { return 0 }

// Handled reports zero on unsupported platforms.
func (l *Loop) Handled() uint64 { return 0 }
