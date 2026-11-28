//go:build !(darwin && arm64)

package swiftproto

import "github.com/tmc/swiftgo/swiftruntime"

// StructType is unavailable on platforms other than darwin/arm64.
type StructType struct{}

// Type returns the zero [swiftruntime.Type] on unsupported platforms.
func (s *StructType) Type() swiftruntime.Type { return swiftruntime.Type{} }

// Descriptor returns 0 on unsupported platforms.
func (s *StructType) Descriptor() uintptr { return 0 }

// Layout returns the zero [swiftruntime.Layout] on unsupported platforms.
func (s *StructType) Layout() swiftruntime.Layout { return swiftruntime.Layout{} }

// FieldOffsets returns nil on unsupported platforms.
func (s *StructType) FieldOffsets() []uintptr { return nil }

// FieldOffset returns (0, false) on unsupported platforms.
func (s *StructType) FieldOffset(name string) (uintptr, bool) { return 0, false }

// DefineStruct fails closed with [ErrUnsupported] on platforms other than
// darwin/arm64.
func DefineStruct(rt *swiftruntime.Runtime, spec StructSpec) (*StructType, error) {
	return nil, ErrUnsupported
}

// Conformance is unavailable on platforms other than darwin/arm64.
type Conformance struct{}

// Type returns nil on unsupported platforms.
func (c *Conformance) Type() *StructType { return nil }

// Protocol returns the zero [swiftruntime.Protocol] on unsupported platforms.
func (c *Conformance) Protocol() swiftruntime.Protocol { return swiftruntime.Protocol{} }

// WitnessTable returns 0 on unsupported platforms.
func (c *Conformance) WitnessTable() uintptr { return 0 }

// Descriptor returns 0 on unsupported platforms.
func (c *Conformance) Descriptor() uintptr { return 0 }

// Err returns [ErrUnsupported] on unsupported platforms.
func (c *Conformance) Err() error { return ErrUnsupported }

// SetHandler fails closed with [ErrUnsupported] on unsupported platforms.
func (c *Conformance) SetHandler(reqAddr uintptr, fn func(*Frame)) error { return ErrUnsupported }

// Close is a no-op on unsupported platforms.
func (c *Conformance) Close() error { return nil }

// RegisterConformance fails closed with [ErrUnsupported] on platforms other
// than darwin/arm64.
func RegisterConformance(rt *swiftruntime.Runtime, spec ConformanceSpec) (*Conformance, error) {
	return nil, ErrUnsupported
}

// Revoked reports 0 on unsupported platforms.
func Revoked() uint64 { return 0 }

// ReadBytes is a no-op on unsupported platforms.
func ReadBytes(addr uintptr, dst []byte) {}

// WriteBytes is a no-op on unsupported platforms.
func WriteBytes(addr uintptr, src []byte) {}
