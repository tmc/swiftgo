package swiftmangle

import (
	"fmt"
	"strconv"

	"github.com/tmc/swiftgo/swiftruntime"
)

// A Nominal is the kind of a nominal type. Metadata symbols encode the kind,
// so a struct, a class and an enum of the same name have different symbols.
type Nominal string

// The nominal kinds, named by the letter each mangles to.
const (
	Struct Nominal = "V"
	Class  Nominal = "C"
	Enum   Nominal = "O"
)

func (n Nominal) valid() bool {
	return n == Struct || n == Class || n == Enum
}

// encodeIdentifier encodes a name as a length-prefixed identifier or uses stdlib abbreviations.
// Non-ASCII names require punycode and are refused.
func encodeIdentifier(name string) (string, error) {
	switch name {
	case "String":
		return "SS", nil
	case "Int":
		return "Si", nil
	case "Double":
		return "Sd", nil
	case "Bool":
		return "Sb", nil
	case "Hashable":
		return "SH", nil
	case "Equatable":
		return "SQ", nil
	}
	if name == "" {
		return "", fmt.Errorf("empty identifier")
	}
	for _, r := range name {
		if r >= 0x80 {
			return "", fmt.Errorf("non-ASCII identifier %q: punycode mangling is not implemented", name)
		}
	}
	return strconv.Itoa(len(name)) + name, nil
}

// abbreviation reports whether name has a stdlib abbreviation, which already
// encodes the nominal kind.
func abbreviation(name string) (string, bool) {
	s, err := encodeIdentifier(name)
	if err != nil || len(s) != 2 || s[0] != 'S' {
		return "", false
	}
	return s, true
}

// encodeNominal encodes module, type name and nominal kind for a metadata symbol,
// without the "$s" prefix or the symbol suffix.
func encodeNominal(module, typeName string, kind Nominal) (string, error) {
	if !kind.valid() {
		return "", fmt.Errorf("invalid nominal kind %q", string(kind))
	}
	if module == "Swift" {
		if s, ok := abbreviation(typeName); ok {
			return s, nil
		}
		name, err := encodeIdentifier(typeName)
		if err != nil {
			return "", err
		}
		return "s" + name + string(kind), nil
	}
	m, err := encodeIdentifier(module)
	if err != nil {
		return "", err
	}
	name, err := encodeIdentifier(typeName)
	if err != nil {
		return "", err
	}
	return m + name + string(kind), nil
}

// MangleMetadataAccessor returns the type metadata accessor symbol for the
// named nominal type.
func MangleMetadataAccessor(module, typeName string, kind Nominal) (string, error) {
	s, err := encodeNominal(module, typeName, kind)
	if err != nil {
		return "", fmt.Errorf("metadata accessor for %s.%s: %w", module, typeName, err)
	}
	return "$s" + s + "Ma", nil
}

// MangleMetadataSymbol returns the type metadata symbol for the named nominal type.
func MangleMetadataSymbol(module, typeName string, kind Nominal) (string, error) {
	s, err := encodeNominal(module, typeName, kind)
	if err != nil {
		return "", fmt.Errorf("metadata for %s.%s: %w", module, typeName, err)
	}
	return "$s" + s + "N", nil
}

// MangleProtocolDescriptor returns the protocol descriptor symbol for the named
// protocol. Protocols have no nominal kind.
func MangleProtocolDescriptor(module, protoName string) (string, error) {
	if module == "Swift" {
		if s, ok := abbreviation(protoName); ok {
			return "$s" + s + "Mp", nil
		}
		name, err := encodeIdentifier(protoName)
		if err != nil {
			return "", fmt.Errorf("protocol descriptor for %s.%s: %w", module, protoName, err)
		}
		return "$ss" + name + "Mp", nil
	}
	m, err := encodeIdentifier(module)
	if err != nil {
		return "", fmt.Errorf("protocol descriptor for %s.%s: %w", module, protoName, err)
	}
	name, err := encodeIdentifier(protoName)
	if err != nil {
		return "", fmt.Errorf("protocol descriptor for %s.%s: %w", module, protoName, err)
	}
	return "$s" + m + name + "Mp", nil
}

// Demangle demangles a Swift symbol.
//
// The demangler drops the nominal kind: the struct, class and enum manglings of
// one name all demangle to the same string. A mangle-demangle round trip is a
// syntax check, not a check that the symbol exists.
func Demangle(symbol string) (string, error) {
	rt, err := swiftruntime.Open()
	if err != nil {
		return "", err
	}
	defer rt.Close()
	return rt.Demangle(symbol)
}
