//go:build !(darwin && arm64)

package swiftruntime

import "errors"

// WithAutoreleasePool reports that Objective-C pools are unsupported here.
func WithAutoreleasePool(f func() error) error {
	return errors.New("swiftruntime: autorelease pools are measured on darwin/arm64 only")
}
