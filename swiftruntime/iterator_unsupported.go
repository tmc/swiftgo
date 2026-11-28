//go:build !(darwin && arm64)

package swiftruntime

import (
	"fmt"

	"github.com/tmc/swiftgo/swiftcall"
)

var errIteratorUnsupported = fmt.Errorf("swiftruntime: iterator witness requires darwin/arm64: %w", swiftcall.ErrUnsupportedPlatform)

// IteratorWitness holds the resolved Swift.IteratorProtocol conformance for one
// concrete iterator type on darwin/arm64. On other platforms its operations
// fail closed.
type IteratorWitness struct{}

// Element returns the zero [Type] on platforms other than darwin/arm64.
func (w IteratorWitness) Element() Type { return Type{} }

// Optional returns the zero [Type] on platforms other than darwin/arm64.
func (w IteratorWitness) Optional() Type { return Type{} }

// IteratorProtocolWitness fails closed on platforms other than darwin/arm64.
func (rt *Runtime) IteratorProtocolWitness(Type) (IteratorWitness, error) {
	return IteratorWitness{}, errIteratorUnsupported
}

// Next fails closed on platforms other than darwin/arm64.
func (w IteratorWitness) Next(*ManagedValue) (*ManagedValue, error) {
	return nil, errIteratorUnsupported
}

// Present fails closed on platforms other than darwin/arm64.
func (w IteratorWitness) Present(*ManagedValue) (bool, error) {
	return false, errIteratorUnsupported
}

// CopyElement fails closed on platforms other than darwin/arm64.
func (w IteratorWitness) CopyElement(*ManagedValue) (*ManagedValue, error) {
	return nil, errIteratorUnsupported
}
