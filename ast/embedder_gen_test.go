package ast

import "testing"

func TestGenerateEmbeddingModel(t *testing.T) {
	content := readRealSwiftEmbedder(t, "EmbeddingModel.swift")

	l := NewExtLexer(string(content))
	p := NewParser(l)
	file := p.ParseFile()

	// Generate protocol as interface
	for _, proto := range file.Protocols {
		t.Logf("=== Protocol: %s ===", proto.Name.Name)
		code := GenerateProtocol(proto)
		t.Log(code)
	}

	// Generate actor as struct with mutex
	for _, actor := range file.Actors {
		t.Logf("=== Actor: %s ===", actor.Name.Name)
		code := GenerateActor(actor)
		t.Log(code)
	}
}

func TestGenerateBertModel(t *testing.T) {
	content := readRealSwiftEmbedder(t, "Bert.swift")

	l := NewExtLexer(string(content))
	p := NewParser(l)
	file := p.ParseFile()

	// Generate struct for BertConfiguration
	for _, s := range file.Structs {
		if s.Name.Name == "BertConfiguration" {
			t.Logf("=== Struct: %s ===", s.Name.Name)
			code := GenerateStruct(s)
			t.Log(code)
		}
	}

	// Generate class for BertModel
	for _, cls := range file.Classes {
		if cls.Name.Name == "BertModel" {
			t.Logf("=== Class: %s ===", cls.Name.Name)
			code := GenerateClass(cls)
			t.Log(code)
		}
	}
}
