package ast

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseBertSwift(t *testing.T) {
	content := readRealSwiftEmbedder(t, "Bert.swift")

	l := NewExtLexer(string(content))
	p := NewParser(l)
	file := p.ParseFile()

	t.Logf("Classes: %d", len(file.Classes))
	for _, cls := range file.Classes {
		t.Logf("  - %s (inherit: %v)", cls.Name.Name, cls.Inherit)
	}

	t.Logf("Structs: %d", len(file.Structs))
	for _, s := range file.Structs {
		t.Logf("  - %s (conforms: %d)", s.Name.Name, len(s.Conforms))
	}

	// Check for expected classes
	expectedClasses := []string{"BertModel", "DistilBertModel"}
	for _, expected := range expectedClasses {
		found := false
		for _, cls := range file.Classes {
			if cls.Name.Name == expected {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected class %s not found", expected)
		}
	}

	// Check for BertConfiguration struct
	foundConfig := false
	for _, s := range file.Structs {
		if s.Name.Name == "BertConfiguration" {
			foundConfig = true
			t.Logf("BertConfiguration members: %d", len(s.Members))
			break
		}
	}
	if !foundConfig {
		t.Error("expected struct BertConfiguration not found")
	}
}

func TestParseEmbeddingModelSwift(t *testing.T) {
	content := readRealSwiftEmbedder(t, "EmbeddingModel.swift")

	l := NewExtLexer(string(content))
	p := NewParser(l)
	file := p.ParseFile()

	t.Logf("Protocols: %d", len(file.Protocols))
	for _, proto := range file.Protocols {
		t.Logf("  - %s (inherits: %d, members: %d)", proto.Name.Name, len(proto.Inherits), len(proto.Members))
	}

	t.Logf("Actors: %d", len(file.Actors))
	for _, actor := range file.Actors {
		t.Logf("  - %s (members: %d)", actor.Name.Name, len(actor.Members))
	}

	// Check for EmbeddingModel protocol
	foundProto := false
	for _, proto := range file.Protocols {
		if proto.Name.Name == "EmbeddingModel" {
			foundProto = true
			t.Logf("EmbeddingModel protocol has %d members", len(proto.Members))
		}
	}
	if !foundProto {
		t.Error("expected protocol EmbeddingModel not found")
	}

	// Check for ModelContainer actor
	foundActor := false
	for _, actor := range file.Actors {
		if actor.Name.Name == "ModelContainer" {
			foundActor = true
			t.Logf("ModelContainer actor has %d members", len(actor.Members))
		}
	}
	if !foundActor {
		t.Error("expected actor ModelContainer not found")
	}
}

func readRealSwiftEmbedder(t *testing.T, name string) []byte {
	t.Helper()
	root := os.Getenv("MODELIR_REAL_SWIFT_EMBEDDERS")
	if root == "" {
		t.Skip("MODELIR_REAL_SWIFT_EMBEDDERS not set")
	}
	content, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Skipf("real swift embedder source not available: %v", err)
	}
	return content
}
