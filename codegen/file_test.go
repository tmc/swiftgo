package codegen

import (
	"strings"
	"testing"

	"github.com/tmc/swiftgo/ast"
)

func TestGenerateFile_Empty(t *testing.T) {
	file := &ast.File{}
	opts := FileOptions{
		PackageName:   "test",
		GeneratorName: "test-gen",
		SourceFile:    "Test.swift",
	}

	code := GenerateFile(file, opts)

	if !strings.Contains(code, "package test") {
		t.Error("Expected package declaration")
	}
	if !strings.Contains(code, "test-gen") {
		t.Error("Expected generator name in header")
	}
}

func TestGenerateFile_WithImports(t *testing.T) {
	file := &ast.File{}
	imports := NewImportSet()
	imports.Add("fmt")
	imports.Add("os")

	opts := FileOptions{
		PackageName: "test",
		Imports:     imports,
	}

	code := GenerateFile(file, opts)

	if !strings.Contains(code, "import (") {
		t.Error("Expected import block")
	}
	if !strings.Contains(code, "\"fmt\"") || !strings.Contains(code, "\"os\"") {
		t.Error("Expected both imports")
	}
}

func TestGenerateFile_WithProtocols(t *testing.T) {
	proto := &ast.ProtocolDecl{
		Name: &ast.Identifier{Name: "TestProtocol"},
	}
	file := &ast.File{
		Protocols: []*ast.ProtocolDecl{proto},
	}

	opts := FileOptions{
		PackageName: "test",
	}

	code := GenerateFile(file, opts)

	// Should generate protocol as interface
	if !strings.Contains(code, "TestProtocol") {
		t.Error("Expected protocol to be generated")
	}
}

func TestGenerateFile_SkipsPrivate(t *testing.T) {
	proto := &ast.ProtocolDecl{
		Name: &ast.Identifier{Name: "_PrivateProtocol"},
	}
	file := &ast.File{
		Protocols: []*ast.ProtocolDecl{proto},
	}

	opts := FileOptions{
		PackageName: "test",
	}

	code := GenerateFile(file, opts)

	// Should skip private protocol
	if strings.Contains(code, "_PrivateProtocol") {
		t.Error("Should not generate private protocol")
	}
}

func TestShouldSkip(t *testing.T) {
	tests := []struct {
		name string
		skip bool
	}{
		{"Public", false},
		{"_Private", true},
		{"", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := shouldSkip(tt.name)
			if got != tt.skip {
				t.Errorf("shouldSkip(%q) = %v, want %v", tt.name, got, tt.skip)
			}
		})
	}
}
