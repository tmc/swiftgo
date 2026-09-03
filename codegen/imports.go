package codegen

import (
	"fmt"
	"path"
	"sort"
	"strings"
)

// ImportSet manages a collection of Go import statements with automatic deduplication and aliasing.
type ImportSet struct {
	// Map from import path to alias (or "" for no alias)
	imports map[string]string
}

// NewImportSet creates a new empty ImportSet.
func NewImportSet() *ImportSet {
	return &ImportSet{
		imports: make(map[string]string),
	}
}

// Add adds an import path to the set.
// If the import path is already present, this is a no-op.
// The package name is auto-extracted from the path for potential aliasing.
func (s *ImportSet) Add(importPath string) {
	if _, exists := s.imports[importPath]; !exists {
		// No alias by default
		s.imports[importPath] = ""
	}
}

// AddAliased adds an import path with an explicit alias.
// Examples:
//   s.AddAliased("mlx", "github.com/tmc/mlx-go/mlx")
//   s.AddAliased("_", "unsafe") // blank import
func (s *ImportSet) AddAliased(alias, importPath string) {
	s.imports[importPath] = alias
}

// AddMultiple adds multiple import paths at once.
func (s *ImportSet) AddMultiple(importPaths ...string) {
	for _, p := range importPaths {
		s.Add(p)
	}
}

// Has checks if an import path is present in the set.
func (s *ImportSet) Has(importPath string) bool {
	_, exists := s.imports[importPath]
	return exists
}

// Remove removes an import path from the set.
func (s *ImportSet) Remove(importPath string) {
	delete(s.imports, importPath)
}

// Clear removes all imports from the set.
func (s *ImportSet) Clear() {
	s.imports = make(map[string]string)
}

// Count returns the number of imports in the set.
func (s *ImportSet) Count() int {
	return len(s.imports)
}

// Generate produces the Go import declaration as a string.
// Returns an empty string if there are no imports.
// Single imports are not wrapped in parentheses.
// Multiple imports are sorted alphabetically and grouped (stdlib, then third-party).
func (s *ImportSet) Generate() string {
	if len(s.imports) == 0 {
		return ""
	}

	// Collect all imports
	type importEntry struct {
		path  string
		alias string
	}
	var entries []importEntry
	for p, a := range s.imports {
		entries = append(entries, importEntry{path: p, alias: a})
	}

	// Sort by path
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].path < entries[j].path
	})

	// Group into stdlib and third-party
	var stdlib, thirdParty []importEntry
	for _, e := range entries {
		if isStdlibPackage(e.path) {
			stdlib = append(stdlib, e)
		} else {
			thirdParty = append(thirdParty, e)
		}
	}

	// Generate import block
	if len(entries) == 1 {
		// Single import - no parentheses
		e := entries[0]
		if e.alias != "" {
			return fmt.Sprintf("import %s %q\n", e.alias, e.path)
		}
		return fmt.Sprintf("import %q\n", e.path)
	}

	// Multiple imports - use parentheses and group
	var b strings.Builder
	b.WriteString("import (\n")

	// Write stdlib imports
	for _, e := range stdlib {
		if e.alias != "" {
			fmt.Fprintf(&b, "\t%s %q\n", e.alias, e.path)
		} else {
			fmt.Fprintf(&b, "\t%q\n", e.path)
		}
	}

	// Add blank line between stdlib and third-party
	if len(stdlib) > 0 && len(thirdParty) > 0 {
		b.WriteString("\n")
	}

	// Write third-party imports
	for _, e := range thirdParty {
		if e.alias != "" {
			fmt.Fprintf(&b, "\t%s %q\n", e.alias, e.path)
		} else {
			fmt.Fprintf(&b, "\t%q\n", e.path)
		}
	}

	b.WriteString(")\n")
	return b.String()
}

// isStdlibPackage checks if a package path is from the Go standard library.
// This is a heuristic: stdlib packages don't have dots in their path.
func isStdlibPackage(importPath string) bool {
	// Special case: blank and dot imports
	if importPath == "." || importPath == "" {
		return true
	}

	// Stdlib packages don't have dots (no domain name)
	// Exception: "golang.org/x/..." is technically not stdlib but we treat it as such
	if strings.HasPrefix(importPath, "golang.org/x/") {
		return true
	}

	// Check for dots in the path (indicates third-party with domain)
	// This is before the first slash
	firstSlash := strings.Index(importPath, "/")
	if firstSlash == -1 {
		// No slash - check for dot
		return !strings.Contains(importPath, ".")
	}

	// Check the part before the first slash
	domain := importPath[:firstSlash]
	return !strings.Contains(domain, ".")
}

// ExtractPackageName extracts the package name from an import path.
// Examples:
//   "fmt" -> "fmt"
//   "github.com/tmc/mlx-go/mlx" -> "mlx"
//   "github.com/tmc/mlx-go/mlx/nn" -> "nn"
func ExtractPackageName(importPath string) string {
	return path.Base(importPath)
}
