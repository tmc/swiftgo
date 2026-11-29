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

// DiscoverTypes returns an error wrapping [swiftcall.ErrUnsupportedPlatform] on
// unsupported platforms.
func (rt *Runtime) DiscoverTypes(imagePath string) ([]DiscoveredType, error) {
	if rt == nil {
		return nil, ErrClosed
	}
	return nil, fmt.Errorf("swiftruntime: discover types: %w", swiftcall.ErrUnsupportedPlatform)
}

// DiscoverProtocols returns an error wrapping
// [swiftcall.ErrUnsupportedPlatform] on unsupported platforms.
func (rt *Runtime) DiscoverProtocols(imagePath string) ([]DiscoveredProtocol, error) {
	if rt == nil {
		return nil, ErrClosed
	}
	return nil, fmt.Errorf("swiftruntime: discover protocols: %w", swiftcall.ErrUnsupportedPlatform)
}

// DiscoverFieldDescriptors returns an error wrapping
// [swiftcall.ErrUnsupportedPlatform] on unsupported platforms.
func (rt *Runtime) DiscoverFieldDescriptors(imagePath string) ([]DiscoveredFieldDescriptor, error) {
	if rt == nil {
		return nil, ErrClosed
	}
	return nil, fmt.Errorf("swiftruntime: discover field descriptors: %w", swiftcall.ErrUnsupportedPlatform)
}
