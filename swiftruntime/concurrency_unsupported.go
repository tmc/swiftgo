//go:build !darwin

package swiftruntime

import (
	"fmt"
	"io"

	"github.com/tmc/swiftgo/swiftcall"
)

var _ io.Closer = (*Concurrency)(nil)

// A Concurrency is the Swift concurrency runtime on Darwin. On other platforms
// [OpenConcurrency] and [OpenConcurrencyPath] fail closed.
type Concurrency struct{}

// OpenConcurrency fails closed on non-Darwin platforms.
func OpenConcurrency() (*Concurrency, error) {
	return nil, fmt.Errorf("swiftruntime: concurrency runtime requires darwin: %w", swiftcall.ErrUnsupportedPlatform)
}

// OpenConcurrencyPath fails closed on non-Darwin platforms.
func OpenConcurrencyPath(string) (*Concurrency, error) {
	return nil, fmt.Errorf("swiftruntime: concurrency runtime requires darwin: %w", swiftcall.ErrUnsupportedPlatform)
}

// Close is a no-op on non-Darwin platforms and implements [io.Closer].
func (c *Concurrency) Close() error { return nil }

// TaskCreate returns zero on non-Darwin platforms.
func (c *Concurrency) TaskCreate() uintptr { return 0 }

// TaskEnqueueGlobal returns zero on non-Darwin platforms.
func (c *Concurrency) TaskEnqueueGlobal() uintptr { return 0 }

// TaskAlloc returns zero on non-Darwin platforms.
func (c *Concurrency) TaskAlloc() uintptr { return 0 }

// TaskDealloc returns zero on non-Darwin platforms.
func (c *Concurrency) TaskDealloc() uintptr { return 0 }

// TaskCancel returns zero on non-Darwin platforms.
func (c *Concurrency) TaskCancel() uintptr { return 0 }

// TaskGetCurrent returns zero on non-Darwin platforms.
func (c *Concurrency) TaskGetCurrent() uintptr { return 0 }
