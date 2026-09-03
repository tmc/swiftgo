package codegen

import (
	"strings"
	"testing"
)

func TestGenerateHeader_Minimal(t *testing.T) {
	opts := HeaderOptions{
		PackageName: "mlx",
	}

	got := GenerateHeader(opts)

	// Should have copyright
	if !strings.Contains(got, "Copyright") {
		t.Error("Expected copyright notice")
	}

	// Should have package declaration
	if !strings.Contains(got, "package mlx") {
		t.Error("Expected package declaration")
	}

	// Should have DO NOT EDIT
	if !strings.Contains(got, "DO NOT EDIT") {
		t.Error("Expected DO NOT EDIT notice")
	}
}

func TestGenerateHeader_WithGenerator(t *testing.T) {
	opts := HeaderOptions{
		PackageName:   "mlxllm",
		GeneratorName: "gen-mlx-lm-common",
		SourceFile:    "MLXNN/Module.swift",
	}

	got := GenerateHeader(opts)

	// Should mention generator and source
	if !strings.Contains(got, "gen-mlx-lm-common") {
		t.Error("Expected generator name")
	}
	if !strings.Contains(got, "MLXNN/Module.swift") {
		t.Error("Expected source file")
	}
}

func TestGenerateHeader_WithBuildTags(t *testing.T) {
	opts := HeaderOptions{
		BuildTags:   "//go:build !ios",
		PackageName: "mlx",
	}

	got := GenerateHeader(opts)

	// Should have build tag at the top
	lines := strings.Split(got, "\n")
	if len(lines) < 1 || !strings.HasPrefix(lines[0], "//go:build") {
		t.Errorf("Expected build tag at top, got:\n%s", got)
	}

	// Should have blank line after build tag
	if len(lines) < 2 || lines[1] != "" {
		t.Errorf("Expected blank line after build tag, got:\n%s", got)
	}
}

func TestGenerateHeader_WithBuildTagsNoPrefixshould(t *testing.T) {
	opts := HeaderOptions{
		BuildTags:   "!ios",
		PackageName: "mlx",
	}

	got := GenerateHeader(opts)

	// Should add //go:build prefix
	if !strings.Contains(got, "//go:build !ios") {
		t.Errorf("Expected //go:build prefix to be added, got:\n%s", got)
	}
}

func TestGenerateHeader_WithCopyright(t *testing.T) {
	opts := HeaderOptions{
		PackageName: "mlx",
		Copyright:   "Copyright © 2024 Acme Corp.",
	}

	got := GenerateHeader(opts)

	// Should use custom copyright
	if !strings.Contains(got, "Acme Corp") {
		t.Errorf("Expected custom copyright, got:\n%s", got)
	}
	if strings.Contains(got, "Apple Inc") {
		t.Errorf("Should not have default copyright, got:\n%s", got)
	}
}

func TestGenerateHeader_WithExtraComments(t *testing.T) {
	opts := HeaderOptions{
		PackageName: "mlx",
		ExtraComments: []string{
			"This is a special note.",
			"Another note.",
		},
	}

	got := GenerateHeader(opts)

	// Should include extra comments
	if !strings.Contains(got, "This is a special note") {
		t.Error("Expected first extra comment")
	}
	if !strings.Contains(got, "Another note") {
		t.Error("Expected second extra comment")
	}
}

func TestGenerateHeaderSimple(t *testing.T) {
	got := GenerateHeaderSimple("mlxllm", "gen-mlx-lm-common", "MLXNN/Module.swift")

	// Should have all basic elements
	if !strings.Contains(got, "package mlxllm") {
		t.Error("Expected package declaration")
	}
	if !strings.Contains(got, "gen-mlx-lm-common") {
		t.Error("Expected generator name")
	}
	if !strings.Contains(got, "MLXNN/Module.swift") {
		t.Error("Expected source file")
	}
}

func TestGenerateFileHeader_WithImports(t *testing.T) {
	opts := HeaderOptions{
		PackageName:   "mlx",
		GeneratorName: "gen-mlx",
	}

	imports := NewImportSet()
	imports.Add("fmt")
	imports.Add("os")

	got := GenerateFileHeader(opts, imports)

	// Should have package declaration
	if !strings.Contains(got, "package mlx") {
		t.Error("Expected package declaration")
	}

	// Should have imports
	if !strings.Contains(got, "import (") {
		t.Error("Expected import block")
	}
	if !strings.Contains(got, "\"fmt\"") || !strings.Contains(got, "\"os\"") {
		t.Error("Expected both imports")
	}

	// Imports should come after package declaration
	pkgIdx := strings.Index(got, "package mlx")
	impIdx := strings.Index(got, "import (")
	if pkgIdx == -1 || impIdx == -1 {
		t.Fatal("Could not find package or import")
	}
	if pkgIdx > impIdx {
		t.Error("Expected package before imports")
	}
}

func TestGenerateFileHeader_NoImports(t *testing.T) {
	opts := HeaderOptions{
		PackageName: "mlx",
	}

	got := GenerateFileHeader(opts, nil)

	// Should not have import block
	if strings.Contains(got, "import") {
		t.Errorf("Expected no imports, got:\n%s", got)
	}
}

func TestGenerateFileHeader_EmptyImports(t *testing.T) {
	opts := HeaderOptions{
		PackageName: "mlx",
	}

	imports := NewImportSet()

	got := GenerateFileHeader(opts, imports)

	// Should not have import block
	if strings.Contains(got, "import") {
		t.Errorf("Expected no imports for empty set, got:\n%s", got)
	}
}
