//go:build !(darwin && arm64)

package swiftruntime

import (
	"fmt"

	"github.com/tmc/swiftgo/swiftcall"
)

// DiscoverConformances returns an error wrapping
// [swiftcall.ErrUnsupportedPlatform] on unsupported platforms.
func (rt *Runtime) DiscoverConformances(imagePath string, proto Protocol) ([]ConformanceRecord, error) {
	if rt == nil {
		return nil, ErrClosed
	}
	return nil, fmt.Errorf("swiftruntime: discover conformances: %w", swiftcall.ErrUnsupportedPlatform)
}
