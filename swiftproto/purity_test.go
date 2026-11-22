package swiftproto_test

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestRuntimePurity verifies that swiftproto stays free of os/exec imports and
// framework-specific types (SwiftUI, Foundation, Combine, etc.).
func TestRuntimePurity(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	forbiddenTerms := []string{"SwiftUI", "AnyView", "NSHostingView", "DynamicProperty", "AttributeGraph"}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		path := filepath.Join(".", name)
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, imp := range f.Imports {
			impPath, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatalf("unquote import in %s: %v", name, err)
			}
			if impPath == "os/exec" {
				t.Errorf("%s imports %q; swiftproto must stay free of os/exec", name, impPath)
			}
		}
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		for _, term := range forbiddenTerms {
			if strings.Contains(string(src), term) {
				t.Errorf("%s references framework-specific term %q; swiftproto must stay framework-agnostic", name, term)
			}
		}
	}
}
