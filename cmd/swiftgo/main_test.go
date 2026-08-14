package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestClassifyResolvesQualifiedExtension(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Demo.swiftinterface")
	if err := os.WriteFile(path, []byte("public final class Box {}\nextension Demo::Box {\n public init(_ value: Swift.Int)\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	decls, err := classify(path, "Demo")
	if err != nil {
		t.Fatal(err)
	}
	if len(decls) != 2 || !decls[1].ExtensionResolved {
		t.Fatalf("classify declarations = %+v", decls)
	}
}
