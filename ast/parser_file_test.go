package ast

import (
	"strings"
	"testing"
)

func TestParseSimpleStruct(t *testing.T) {
	input := `
public struct GemmaConfiguration: Codable, Sendable {
	let vocabSize: Int
	let hiddenSize: Int
}
`
	p := NewFileParser(input)
	file := p.ParseFile()

	if len(file.Structs) != 1 {
		t.Fatalf("expected 1 struct, got %d", len(file.Structs))
	}

	s := file.Structs[0]
	if s.Name.Name != "GemmaConfiguration" {
		t.Errorf("expected name GemmaConfiguration, got %s", s.Name.Name)
	}

	if s.Access != AccessPublic {
		t.Errorf("expected public access, got %v", s.Access)
	}

	if len(s.Conforms) != 2 {
		t.Fatalf("expected 2 conformances, got %d", len(s.Conforms))
	}

	if s.Conforms[0].Name != "Codable" {
		t.Errorf("expected first conformance to be Codable, got %s", s.Conforms[0].Name)
	}

	if s.Conforms[1].Name != "Sendable" {
		t.Errorf("expected second conformance to be Sendable, got %s", s.Conforms[1].Name)
	}

	if len(s.Members) != 2 {
		t.Fatalf("expected 2 members, got %d", len(s.Members))
	}
}

func TestParseCodingKeysEnum(t *testing.T) {
	input := `
enum CodingKeys: String, CodingKey {
	case vocabSize = "vocab_size"
	case hiddenSize = "hidden_size"
}
`
	p := NewFileParser(input)
	file := p.ParseFile()

	if len(file.Enums) != 1 {
		t.Fatalf("expected 1 enum, got %d", len(file.Enums))
	}

	e := file.Enums[0]
	if e.Name.Name != "CodingKeys" {
		t.Errorf("expected name CodingKeys, got %s", e.Name.Name)
	}

	if e.RawType == nil || e.RawType.Name != "String" {
		t.Errorf("expected raw type String, got %v", e.RawType)
	}

	if len(e.Conforms) != 1 {
		t.Fatalf("expected 1 conformance, got %d", len(e.Conforms))
	}

	if e.Conforms[0].Name != "CodingKey" {
		t.Errorf("expected conformance to be CodingKey, got %s", e.Conforms[0].Name)
	}

	if len(e.Cases) != 2 {
		t.Fatalf("expected 2 cases, got %d", len(e.Cases))
	}

	// Check first case
	case0 := e.Cases[0]
	if case0.Name.Name != "vocabSize" {
		t.Errorf("expected case name vocabSize, got %s", case0.Name.Name)
	}

	if lit, ok := case0.RawValue.(*BasicLit); !ok {
		t.Errorf("expected raw value to be BasicLit, got %T", case0.RawValue)
	} else if !strings.Contains(lit.Value, "vocab_size") {
		t.Errorf("expected raw value to contain vocab_size, got %s", lit.Value)
	}

	// Check second case
	case1 := e.Cases[1]
	if case1.Name.Name != "hiddenSize" {
		t.Errorf("expected case name hiddenSize, got %s", case1.Name.Name)
	}

	if lit, ok := case1.RawValue.(*BasicLit); !ok {
		t.Errorf("expected raw value to be BasicLit, got %T", case1.RawValue)
	} else if !strings.Contains(lit.Value, "hidden_size") {
		t.Errorf("expected raw value to contain hidden_size, got %s", lit.Value)
	}
}

func TestParseStructWithMembers(t *testing.T) {
	input := `
public struct Point {
	var x: Int
	var y: Int
}
`
	p := NewFileParser(input)
	file := p.ParseFile()

	if len(file.Structs) != 1 {
		t.Fatalf("expected 1 struct, got %d", len(file.Structs))
	}

	s := file.Structs[0]
	if s.Name.Name != "Point" {
		t.Errorf("expected name Point, got %s", s.Name.Name)
	}

	if len(s.Members) != 2 {
		t.Fatalf("expected 2 members, got %d", len(s.Members))
	}

	// Both members should be var declarations
	for i, member := range s.Members {
		if _, ok := member.(*VarDecl); !ok {
			t.Errorf("member %d is not a VarDecl, got %T", i, member)
		}
	}
}

func TestParseQualifiedTypeName(t *testing.T) {
	input := `
class TestClass {
	func process(mask: MLXFast.ScaledDotProductAttentionMaskMode, cache: KVCache?) {}
}
`
	p := NewFileParser(input)
	file := p.ParseFile()

	if len(file.Classes) != 1 {
		t.Fatalf("expected 1 class, got %d", len(file.Classes))
	}

	// Just verify it parses without hanging
	t.Log("Successfully parsed qualified type names")
}

func TestParseComputedProperties(t *testing.T) {
	input := `
public struct Foo: Codable {
    private let _a: Float?
    public var a: Float { _a ?? 1.0 }
    private let _b: Bool?
    public var b: Bool { _b ?? false }
}
`
	p := NewFileParser(input)
	file := p.ParseFile()

	if len(file.Structs) != 1 {
		t.Fatalf("expected 1 struct, got %d", len(file.Structs))
	}

	s := file.Structs[0]
	t.Logf("Struct: %s", s.Name.Name)
	t.Logf("Members count: %d", len(s.Members))
	
	for i, member := range s.Members {
		if prop, ok := member.(*PropertyDecl); ok {
			t.Logf("  Member %d: %s (type: %s, computed: %v)", 
				i, prop.Name.Name, prop.Tok, prop.IsComputed)
		} else {
			t.Logf("  Member %d: %T", i, member)
		}
	}
	
	if len(s.Members) != 4 {
		t.Errorf("Expected 4 members (_a, a, _b, b), got %d", len(s.Members))
	}
}

func TestParseProtocol(t *testing.T) {
	input := `
public protocol KVCache: Evaluatable {
	var offset: Int { get }
	var maxSize: Int? { get }
	func update(keys: MLXArray, values: MLXArray) -> (MLXArray, MLXArray)
}
`
	p := NewFileParser(input)
	file := p.ParseFile()

	if len(file.Protocols) != 1 {
		t.Fatalf("expected 1 protocol, got %d", len(file.Protocols))
	}

	proto := file.Protocols[0]
	if proto.Name.Name != "KVCache" {
		t.Errorf("expected name KVCache, got %s", proto.Name.Name)
	}

	if proto.Access != AccessPublic {
		t.Errorf("expected public access, got %v", proto.Access)
	}

	if len(proto.Inherits) != 1 {
		t.Fatalf("expected 1 inheritance, got %d", len(proto.Inherits))
	}

	if proto.Inherits[0].Name != "Evaluatable" {
		t.Errorf("expected inheritance from Evaluatable, got %s", proto.Inherits[0].Name)
	}
}

func TestParseProtocolMultipleInheritance(t *testing.T) {
	input := `
public protocol QuantizedKVCacheProtocol: KVCache, Sendable {
	var groupSize: Int { get }
}
`
	p := NewFileParser(input)
	file := p.ParseFile()

	if len(file.Protocols) != 1 {
		t.Fatalf("expected 1 protocol, got %d", len(file.Protocols))
	}

	proto := file.Protocols[0]
	if proto.Name.Name != "QuantizedKVCacheProtocol" {
		t.Errorf("expected name QuantizedKVCacheProtocol, got %s", proto.Name.Name)
	}

	if len(proto.Inherits) != 2 {
		t.Fatalf("expected 2 inheritances, got %d", len(proto.Inherits))
	}

	if proto.Inherits[0].Name != "KVCache" {
		t.Errorf("expected first inheritance from KVCache, got %s", proto.Inherits[0].Name)
	}

	if proto.Inherits[1].Name != "Sendable" {
		t.Errorf("expected second inheritance from Sendable, got %s", proto.Inherits[1].Name)
	}
}
