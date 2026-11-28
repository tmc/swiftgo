//go:build !(darwin && arm64)

package swiftruntime

import (
	"fmt"

	"github.com/tmc/swiftgo/swiftcall"
)

// WithAutoreleasePool reports that Objective-C pools are unsupported here.
func WithAutoreleasePool(f func() error) error {
	return fmt.Errorf("swiftruntime: autorelease pools require darwin/arm64: %w", swiftcall.ErrUnsupportedPlatform)
}
