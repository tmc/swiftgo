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
	// Protocol is a protocol, mangled P. A protocol is not a type: it has
	// no metadata symbol and no value representation, so it is valid only
	// where a declaration's enclosing context is named, never in a
	// signature. [Nominal.valid] excludes it for that reason and
	// [Nominal.validReceiver] admits it.
	Protocol Nominal = "P"
)

// valid reports whether n is a kind a type can have -- the kinds a metadata
// symbol and a signature position accept.
func (n Nominal) valid() bool {
	return n == Struct || n == Class || n == Enum
}

// validReceiver reports whether n is a kind a declaration's enclosing context
// can have. A protocol can be one and cannot be a type, which is the whole
// difference from [Nominal.valid].
func (n Nominal) validReceiver() bool {
	return n.valid() || n == Protocol
}

// encodeIdentifier encodes a name as a length-prefixed identifier or uses
// stdlib abbreviations. A name holding characters that cannot appear in a
// symbol is punycoded; see punycode.go.
func encodeIdentifier(name string) (string, error) {
	switch name {
	case "String":
		return "SS", nil
	case "Int":
		return "Si", nil
	case "Double":
		return "Sd", nil
	case "Float":
		return "Sf", nil
	case "Bool":
		return "Sb", nil
	case "Hashable":
		return "SH", nil
	case "Equatable":
		return "SQ", nil
	case "UnsafeRawBufferPointer":
		// Measured against the compiler on the shipped framework:
		// `swift demangle $s9CryptoKit6SHA256V6update13bufferPointerySW_tF`
		// prints
		// CryptoKit.SHA256.update(bufferPointer: Swift.UnsafeRawBufferPointer) -> (),
		// and `swift demangle $sSW` prints Swift.UnsafeRawBufferPointer
		// on its own. The abbreviation encodes the nominal kind, which
		// is why this belongs here and not in stdlibNominals.
		//
		// The abbreviation says nothing about the CALL. The type is two
		// words and the second is an END POINTER, not a count; see the
		// K2 record. A caller that mangles this correctly and passes a
		// count still faults.
		return "SW", nil
	}
	if name == "" {
		return "", fmt.Errorf("empty identifier")
	}
	if needsPunycode(name) {
		return punycodeIdentifier(name)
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

// encodeNominal encodes module, type name and nominal kind for a metadata
// symbol, without the "$s" prefix or the symbol suffix.
//
// module is the module the type mangles in, which @_originallyDefinedIn moves
// away from the module whose interface declares it; see [Func.Module]. That is
// what makes the word table below load-bearing rather than a nicety. A
// retargeted type usually shares a word with the module it is retargeted to --
// SwiftUICore's types retarget to SwiftUI, CoreAIDelegates' to CoreAIRuntime --
// and the shared word is written as a letter naming the earlier one. Measured
// against the compiler on a struct MMovedStruct moved to module MMoved:
//
//	$s6MMoved0A6StructVN     type metadata
//	$s6MMoved0A6StructVMa    metadata accessor
//
// where 0A6Struct is the word MMoved, already in the table from the module,
// then the literal "Struct". Concatenating length-prefixed identifiers gives
// $s6MMoved12MMovedStructVN, which is a well-formed symbol naming nothing.
func encodeNominal(module, typeName string, kind Nominal, kinds map[string]Nominal) (string, error) {
	if !kind.valid() {
		return "", fmt.Errorf("invalid nominal kind %q", string(kind))
	}
	if module == "Swift" {
		if s, ok := abbreviation(typeName); ok {
			return s, nil
		}
	}
	t, err := nominalType(module, typeName)
	if err != nil {
		return "", err
	}
	s := newSymbol(kinds)
	if err := s.appendNominalDecl(t, kind, "ty:"+module+"."+typeName); err != nil {
		return "", err
	}
	return s.body(), nil
}

// MangleTypeName returns the mangled name of a type spelled as an interface
// spells it, without the $s prefix: the form a runtime resolves to metadata
// with swift_getTypeByMangledNameInContext. It is how a bound generic type,
// which has no metadata accessor of its own to call without arguments, is
// named to the runtime. kinds gives the nominal kind of every module type the
// spelling names; see [Func.TypeKinds].
func MangleTypeName(spelling string, kinds map[string]Nominal) (string, error) {
	s := newSymbol(kinds)
	if err := s.appendTypeSpelling(spelling); err != nil {
		return "", fmt.Errorf("type name %s: %w", spelling, err)
	}
	return s.body(), nil
}

// MangleMetadataAccessor returns the type metadata accessor symbol for the
// named nominal type.
func MangleMetadataAccessor(module, typeName string, kind Nominal, kinds map[string]Nominal) (string, error) {
	s, err := encodeNominal(module, typeName, kind, kinds)
	if err != nil {
		return "", fmt.Errorf("metadata accessor for %s.%s: %w", module, typeName, err)
	}
	return "$s" + s + "Ma", nil
}

// MangleMetadataSymbol returns the type metadata symbol for the named nominal type.
func MangleMetadataSymbol(module, typeName string, kind Nominal, kinds map[string]Nominal) (string, error) {
	s, err := encodeNominal(module, typeName, kind, kinds)
	if err != nil {
		return "", fmt.Errorf("metadata for %s.%s: %w", module, typeName, err)
	}
	return "$s" + s + "N", nil
}

// MangleProtocolDescriptor returns the protocol descriptor symbol for the named
// protocol. Protocols have no nominal kind. module is the module the protocol
// mangles in; see [Func.Module].
func MangleProtocolDescriptor(module, protoName string) (string, error) {
	if module == "Swift" {
		if s, ok := abbreviation(protoName); ok {
			return "$s" + s + "Mp", nil
		}
	}
	body, err := encodeProtocol(module, protoName)
	if err != nil {
		return "", fmt.Errorf("protocol descriptor for %s.%s: %w", module, protoName, err)
	}
	return "$s" + body + "Mp", nil
}

// encodeProtocol encodes a reference to a protocol declaration -- the module
// and the name, with no kind letter -- without the "$s" prefix. As with
// [encodeNominal] the word table is what makes a module and a name sharing a
// word come out right: measured, wfx.wfxSpec's descriptor is $s3wfx0A4SpecMp,
// not $s3wfx7wfxSpecMp.
func encodeProtocol(module, protoName string) (string, error) {
	s := newSymbol(nil)
	if err := s.appendModule(module); err != nil {
		return "", err
	}
	if err := s.appendIdentifier(protoName); err != nil {
		return "", err
	}
	return s.body(), nil
}

// MangleExistentialType returns the runtime mangled name of the existential
// type "any Module.Proto" -- the name [swiftruntime.Runtime.TypeByMangledName]
// takes, with no "$s" prefix, because it is a type name rather than a symbol.
//
// The form is the protocol declaration followed by _p, which is the same
// encoding a protocol-typed parameter has inside a function symbol. Only a
// protocol of a named module is encodable: a standard-library protocol is
// written with its abbreviation and nothing here has measured the existential
// form of one.
func MangleExistentialType(module, protoName string) (string, error) {
	if module == "" || module == "Swift" {
		return "", fmt.Errorf("existential of %s.%s: only a protocol of a named module is encodable", module, protoName)
	}
	body, err := encodeProtocol(module, protoName)
	if err != nil {
		return "", fmt.Errorf("existential of %s.%s: %w", module, protoName, err)
	}
	return body + "_p", nil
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
