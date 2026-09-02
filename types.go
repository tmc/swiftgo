package swiftgo

import "strings"

// TypeMapper maps Swift types to Go types.
type TypeMapper interface {
	GoType(swiftType string) string
}

type defaultTypeMapper struct {
	types map[string]string
}

func (m *defaultTypeMapper) GoType(swiftType string) string {
	// Handle optional types
	if strings.HasSuffix(swiftType, "?") {
		baseType := strings.TrimSuffix(swiftType, "?")
		if goType, ok := m.types[baseType]; ok {
			return "*" + goType
		}
		return "*" + baseType
	}
	if goType, ok := m.types[swiftType]; ok {
		return goType
	}
	return swiftType
}

// ExtendableTypeMapper wraps a base mapper and allows adding custom mappings.
type ExtendableTypeMapper struct {
	base   TypeMapper
	custom map[string]string
}

// Add adds a custom type mapping.
func (m *ExtendableTypeMapper) Add(swiftType, goType string) {
	m.custom[swiftType] = goType
}

// GoType returns the Go type for a Swift type.
func (m *ExtendableTypeMapper) GoType(swiftType string) string {
	if goType, ok := m.custom[swiftType]; ok {
		return goType
	}
	return m.base.GoType(swiftType)
}
