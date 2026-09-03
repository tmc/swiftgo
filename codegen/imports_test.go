package codegen

import (
	"strings"
	"testing"
)

func TestImportSet_Add(t *testing.T) {
	s := NewImportSet()

	s.Add("fmt")
	if !s.Has("fmt") {
		t.Error("Expected fmt to be in set")
	}

	// Adding same import again should be no-op
	s.Add("fmt")
	if s.Count() != 1 {
		t.Errorf("Expected 1 import, got %d", s.Count())
	}
}

func TestImportSet_AddAliased(t *testing.T) {
	s := NewImportSet()

	s.AddAliased("mlx", "github.com/tmc/mlx-go/mlx")
	if !s.Has("github.com/tmc/mlx-go/mlx") {
		t.Error("Expected import to be in set")
	}

	// Verify alias is stored
	got := s.Generate()
	if !strings.Contains(got, "mlx \"github.com/tmc/mlx-go/mlx\"") {
		t.Errorf("Expected aliased import, got:\n%s", got)
	}
}

func TestImportSet_AddMultiple(t *testing.T) {
	s := NewImportSet()

	s.AddMultiple("fmt", "os", "io")
	if s.Count() != 3 {
		t.Errorf("Expected 3 imports, got %d", s.Count())
	}
}

func TestImportSet_Remove(t *testing.T) {
	s := NewImportSet()
	s.Add("fmt")
	s.Add("os")

	s.Remove("fmt")
	if s.Has("fmt") {
		t.Error("Expected fmt to be removed")
	}
	if s.Count() != 1 {
		t.Errorf("Expected 1 import, got %d", s.Count())
	}
}

func TestImportSet_Clear(t *testing.T) {
	s := NewImportSet()
	s.AddMultiple("fmt", "os", "io")

	s.Clear()
	if s.Count() != 0 {
		t.Errorf("Expected 0 imports after clear, got %d", s.Count())
	}
}

func TestImportSet_Generate_Empty(t *testing.T) {
	s := NewImportSet()
	got := s.Generate()
	if got != "" {
		t.Errorf("Expected empty string for no imports, got %q", got)
	}
}

func TestImportSet_Generate_Single(t *testing.T) {
	s := NewImportSet()
	s.Add("fmt")

	got := s.Generate()
	want := "import \"fmt\"\n"
	if got != want {
		t.Errorf("Generate() = %q, want %q", got, want)
	}
}

func TestImportSet_Generate_SingleAliased(t *testing.T) {
	s := NewImportSet()
	s.AddAliased("mlx", "github.com/tmc/mlx-go/mlx")

	got := s.Generate()
	want := "import mlx \"github.com/tmc/mlx-go/mlx\"\n"
	if got != want {
		t.Errorf("Generate() = %q, want %q", got, want)
	}
}

func TestImportSet_Generate_Multiple(t *testing.T) {
	s := NewImportSet()
	s.Add("fmt")
	s.Add("os")

	got := s.Generate()
	// Should be wrapped in parentheses and sorted
	if !strings.Contains(got, "import (") {
		t.Errorf("Expected import ( block, got:\n%s", got)
	}
	if !strings.Contains(got, "\"fmt\"") || !strings.Contains(got, "\"os\"") {
		t.Errorf("Expected both imports, got:\n%s", got)
	}
}

func TestImportSet_Generate_Grouped(t *testing.T) {
	s := NewImportSet()
	// Stdlib
	s.Add("fmt")
	s.Add("os")
	// Third-party
	s.Add("github.com/tmc/mlx-go/mlx")
	s.Add("github.com/foo/bar")

	got := s.Generate()

	// Should have import ( block
	if !strings.Contains(got, "import (") {
		t.Errorf("Expected import ( block, got:\n%s", got)
	}

	// Should have all imports
	expectedImports := []string{"\"fmt\"", "\"os\"", "\"github.com/tmc/mlx-go/mlx\"", "\"github.com/foo/bar\""}
	for _, exp := range expectedImports {
		if !strings.Contains(got, exp) {
			t.Errorf("Expected import %s, got:\n%s", exp, got)
		}
	}

	// Check grouping: stdlib should come before third-party
	fmtIdx := strings.Index(got, "\"fmt\"")
	mlxIdx := strings.Index(got, "\"github.com/tmc/mlx-go/mlx\"")
	if fmtIdx == -1 || mlxIdx == -1 {
		t.Fatal("Could not find imports in output")
	}
	if fmtIdx > mlxIdx {
		t.Errorf("Expected stdlib before third-party, got:\n%s", got)
	}

	// Should have blank line between groups
	lines := strings.Split(got, "\n")
	foundBlankLine := false
	for _, line := range lines {
		if line == "" {
			foundBlankLine = true
			break
		}
	}
	if !foundBlankLine {
		t.Errorf("Expected blank line between groups, got:\n%s", got)
	}
}

func TestImportSet_Generate_Sorted(t *testing.T) {
	s := NewImportSet()
	// Add in non-alphabetical order
	s.Add("os")
	s.Add("fmt")
	s.Add("io")

	got := s.Generate()

	// Find positions of each import
	fmtIdx := strings.Index(got, "\"fmt\"")
	ioIdx := strings.Index(got, "\"io\"")
	osIdx := strings.Index(got, "\"os\"")

	if fmtIdx == -1 || ioIdx == -1 || osIdx == -1 {
		t.Fatal("Could not find all imports")
	}

	// Should be sorted: fmt < io < os
	if !(fmtIdx < ioIdx && ioIdx < osIdx) {
		t.Errorf("Expected sorted imports (fmt, io, os), got:\n%s", got)
	}
}

func TestIsStdlibPackage(t *testing.T) {
	tests := []struct {
		path   string
		isStd  bool
	}{
		{"fmt", true},
		{"os", true},
		{"io/ioutil", true},
		{"encoding/json", true},
		{"golang.org/x/tools", true},
		{"github.com/tmc/mlx-go/mlx", false},
		{"github.com/foo/bar", false},
		{"example.com/pkg", false},
		{"", true},
		{".", true},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			got := isStdlibPackage(tt.path)
			if got != tt.isStd {
				t.Errorf("isStdlibPackage(%q) = %v, want %v", tt.path, got, tt.isStd)
			}
		})
	}
}

func TestExtractPackageName(t *testing.T) {
	tests := []struct {
		path string
		want string
	}{
		{"fmt", "fmt"},
		{"os", "os"},
		{"github.com/tmc/mlx-go/mlx", "mlx"},
		{"github.com/tmc/mlx-go/mlx/nn", "nn"},
		{"io/ioutil", "ioutil"},
		{"encoding/json", "json"},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			got := ExtractPackageName(tt.path)
			if got != tt.want {
				t.Errorf("ExtractPackageName(%q) = %q, want %q", tt.path, got, tt.want)
			}
		})
	}
}
