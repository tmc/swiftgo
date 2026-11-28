//go:build linux || (darwin && !arm64)

package swiftarray

import "github.com/tmc/swiftgo/swiftexistential"

// BuildNativeExistentials reports that native existential arrays require darwin/arm64.
func (b *Builder) BuildNativeExistentials(values []*swiftexistential.Value) (*Value, error) {
	return nil, errUnsupported
}
