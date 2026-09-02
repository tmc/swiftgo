package codegen

import (
	"fmt"
	"go/format"
	"os"
	"path/filepath"
)

// WriteGoFile writes Go source code to a file with automatic formatting.
//
// The function:
// - Creates parent directories if they don't exist
// - Formats the code with go/format.Source
// - Writes the formatted code to the file
// - Returns an error if formatting or writing fails
//
// If the code has syntax errors, formatting will fail and the error will be returned.
// This is intentional - it's better to fail fast on syntax errors than to write invalid code.
func WriteGoFile(path string, code string) error {
	// Format the code
	formatted, err := format.Source([]byte(code))
	if err != nil {
		return fmt.Errorf("format source: %w", err)
	}

	// Create parent directories
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create directory %s: %w", dir, err)
	}

	// Write the file
	if err := os.WriteFile(path, formatted, 0644); err != nil {
		return fmt.Errorf("write file %s: %w", path, err)
	}

	return nil
}

// WriteGoFileUnformatted writes Go source code to a file without formatting.
// This is useful when the code is known to be invalid Go (e.g., template placeholders)
// or when formatting is not desired.
func WriteGoFileUnformatted(path string, code string) error {
	// Create parent directories
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create directory %s: %w", dir, err)
	}

	// Write the file
	if err := os.WriteFile(path, []byte(code), 0644); err != nil {
		return fmt.Errorf("write file %s: %w", path, err)
	}

	return nil
}

// FormatGoCode formats Go source code using go/format.Source.
// Returns the formatted code or an error if formatting fails.
func FormatGoCode(code string) (string, error) {
	formatted, err := format.Source([]byte(code))
	if err != nil {
		return "", fmt.Errorf("format source: %w", err)
	}
	return string(formatted), nil
}

// MustFormatGoCode formats Go source code and panics if formatting fails.
// This is useful in code generation where invalid syntax is a programming error.
func MustFormatGoCode(code string) string {
	formatted, err := FormatGoCode(code)
	if err != nil {
		panic(fmt.Sprintf("failed to format Go code: %v", err))
	}
	return formatted
}
