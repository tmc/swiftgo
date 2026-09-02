package codegen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFormatGoCode_Valid(t *testing.T) {
	code := "package main\n\nfunc main() {\nfmt.Println(\"hello\")\n}\n"

	formatted, err := FormatGoCode(code)
	if err != nil {
		t.Fatalf("FormatGoCode failed: %v", err)
	}

	// Should have formatted the code (added spacing, etc.)
	if !strings.Contains(formatted, "package main") {
		t.Error("Expected package declaration")
	}
	if !strings.Contains(formatted, "func main()") {
		t.Error("Expected main function")
	}
}

func TestFormatGoCode_Invalid(t *testing.T) {
	code := "package main\n\nfunc main() {\n// missing brace"

	_, err := FormatGoCode(code)
	if err == nil {
		t.Error("Expected error for invalid code")
	}
}

func TestMustFormatGoCode_Valid(t *testing.T) {
	code := "package main\n\nfunc main() {}\n"

	// Should not panic
	formatted := MustFormatGoCode(code)
	if !strings.Contains(formatted, "package main") {
		t.Error("Expected package declaration")
	}
}

func TestMustFormatGoCode_Invalid(t *testing.T) {
	code := "package main\n\nfunc main() { // missing brace"

	defer func() {
		if r := recover(); r == nil {
			t.Error("Expected panic for invalid code")
		}
	}()

	MustFormatGoCode(code)
}

func TestWriteGoFile_Valid(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.go")

	code := "package main\n\nfunc main() {}\n"

	err := WriteGoFile(testFile, code)
	if err != nil {
		t.Fatalf("WriteGoFile failed: %v", err)
	}

	// Check file exists
	if _, err := os.Stat(testFile); os.IsNotExist(err) {
		t.Error("File was not created")
	}

	// Read and verify content
	content, err := os.ReadFile(testFile)
	if err != nil {
		t.Fatalf("Failed to read file: %v", err)
	}

	if !strings.Contains(string(content), "package main") {
		t.Error("Expected package declaration in file")
	}
}

func TestWriteGoFile_CreatesDirectories(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "subdir", "another", "test.go")

	code := "package main\n\nfunc main() {}\n"

	err := WriteGoFile(testFile, code)
	if err != nil {
		t.Fatalf("WriteGoFile failed: %v", err)
	}

	// Check file exists
	if _, err := os.Stat(testFile); os.IsNotExist(err) {
		t.Error("File was not created")
	}

	// Check directories were created
	dir := filepath.Dir(testFile)
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		t.Error("Directories were not created")
	}
}

func TestWriteGoFile_InvalidCode(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.go")

	code := "package main\n\nfunc main() { // missing brace"

	err := WriteGoFile(testFile, code)
	if err == nil {
		t.Error("Expected error for invalid code")
	}

	// File should not be created
	if _, err := os.Stat(testFile); !os.IsNotExist(err) {
		t.Error("File should not have been created for invalid code")
	}
}

func TestWriteGoFileUnformatted_Valid(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.go")

	code := "package main\n\nfunc main(){}\n" // Intentionally unformatted

	err := WriteGoFileUnformatted(testFile, code)
	if err != nil {
		t.Fatalf("WriteGoFileUnformatted failed: %v", err)
	}

	// Read and verify content matches exactly (no formatting applied)
	content, err := os.ReadFile(testFile)
	if err != nil {
		t.Fatalf("Failed to read file: %v", err)
	}

	if string(content) != code {
		t.Errorf("Content does not match. Expected:\n%s\nGot:\n%s", code, string(content))
	}
}

func TestWriteGoFileUnformatted_InvalidCode(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.go")

	code := "package main\n\nfunc main() { // missing brace"

	// Should succeed even with invalid code (no formatting check)
	err := WriteGoFileUnformatted(testFile, code)
	if err != nil {
		t.Fatalf("WriteGoFileUnformatted should succeed for invalid code: %v", err)
	}

	// File should exist
	if _, err := os.Stat(testFile); os.IsNotExist(err) {
		t.Error("File should have been created")
	}
}
