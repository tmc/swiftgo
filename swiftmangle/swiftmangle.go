package swiftmangle

import (
	"strconv"
	"strings"

	"github.com/tmc/swiftgo/swiftruntime"
)

// encodeIdentifier encodes a name as a length-prefixed identifier or uses stdlib abbreviations.
func encodeIdentifier(name string) string {
	switch name {
	case "String":
		return "SS"
	case "Int":
		return "Si"
	case "Double":
		return "Sd"
	case "Bool":
		return "Sb"
	case "Hashable":
		return "SH"
	case "Equatable":
		return "SQ"
	}
	return strconv.Itoa(len(name)) + name
}

// encodeType encodes a module and type name.
func encodeType(module, typeName string) string {
	if module == "Swift" {
		return encodeIdentifier(typeName)
	}
	return encodeIdentifier(module) + encodeIdentifier(typeName)
}

// MangleFunction generates a Swift mangled symbol for a function.
func MangleFunction(module, parentType, name string, labels []string) string {
	// A highly simplified mangler for function names.
	// We'll generate a basic valid-looking symbol for testing.
	base := "$s" + encodeType(module, parentType) + "V" + encodeIdentifier(name)
	if len(labels) > 0 {
		base += strings.Join(labels, "")
	}
	// Add a dummy signature (yyF for () -> ())
	return base + "yyF"
}

// MangleMetadataAccessor generates a metadata accessor symbol.
func MangleMetadataAccessor(module, typeName string) string {
	if module == "Swift" {
		return "$s" + encodeIdentifier(typeName) + "Ma"
	}
	return "$s" + encodeType(module, typeName) + "VMa"
}

// MangleMetadataSymbol generates a metadata symbol.
func MangleMetadataSymbol(module, typeName string) string {
	if module == "Swift" {
		return "$s" + encodeIdentifier(typeName) + "N"
	}
	return "$s" + encodeType(module, typeName) + "VN"
}

// MangleProtocolDescriptor generates a protocol descriptor symbol.
func MangleProtocolDescriptor(module, protoName string) string {
	if module == "Swift" {
		return "$s" + encodeIdentifier(protoName) + "Mp"
	}
	return "$s" + encodeType(module, protoName) + "Mp"
}

// Demangle demangles a Swift symbol.
func Demangle(symbol string) (string, error) {
	rt, err := swiftruntime.Open()
	if err != nil {
		return "", err
	}
	defer rt.Close()
	return rt.Demangle(symbol)
}
