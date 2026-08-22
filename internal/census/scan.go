package census

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var errSkipFollowDir = fmt.Errorf("skip census directory")

// walkFollow visits a tree through directory symlinks while retaining the
// logical path below root. Framework SDKs use symlinks for cryptex overlays;
// filepath.WalkDir treats those directories as leaves and silently drops the
// modules beneath them. Physical directories are visited once to avoid loops.
func walkFollow(root string, visit func(path, name string, isDir bool) error) error {
	seen := make(map[string]bool)
	var walk func(path, logical string) error
	walk = func(path, logical string) error {
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		if info.IsDir() {
			real, err := filepath.EvalSymlinks(path)
			if err != nil {
				return err
			}
			real, err = filepath.Abs(real)
			if err != nil {
				return err
			}
			if seen[real] {
				return nil
			}
			seen[real] = true
			entries, err := os.ReadDir(path)
			if err != nil {
				return err
			}
			for _, entry := range entries {
				child := filepath.Join(path, entry.Name())
				childLogical := filepath.Join(logical, entry.Name())
				childInfo, err := os.Stat(child)
				if err != nil {
					return err
				}
				if childInfo.IsDir() {
					visitErr := visit(childLogical, entry.Name(), true)
					if visitErr == errSkipFollowDir {
						continue
					}
					if visitErr != nil {
						return visitErr
					}
					if err := walk(child, childLogical); err != nil {
						return err
					}
					continue
				}
				if err := visit(childLogical, entry.Name(), false); err != nil {
					return err
				}
			}
			return nil
		}
		return visit(logical, filepath.Base(logical), false)
	}
	return walk(root, root)
}

// tree holds the census facts that are mechanical functions of a tree:
// exported declarations per package directory, build-tag variants, examples
// and their capability references, overlay structure, and bridge facts. The
// classification policy is applied separately, after the scan.
type tree struct {
	decls     map[string][]Decl   // package dir -> exported declarations
	aliases   map[string]int      // package dir -> real alias count (type X = Y)
	tagged    []TaggedFile        // tagged files, sorted by path
	exDirs    []string            // example directories, sorted
	exImports map[string][]string // example dir -> swiftui module imports
	exRefs    map[string][]string // example dir -> capability references
	exRaw     map[string][]rawRef // example dir -> unresolved selector references
	exFiles   map[string][]string // example dir -> go files
	exTags    map[string]string   // example dir -> build tag of its main file
	dylibs    []string            // embeddedbridge dylib paths, sorted
	swift     []string            // swift file paths, sorted
	packages  []string            // dirs containing Package.swift, sorted
	exports   map[string]bool     // capability index: qualified name -> true
	census    map[string]bool     // package dirs whose declarations are counted
}

// qualified returns the qualified capability name for a package dir and an
// exported name: root.Text or overlay.charts.Chart.
func qualified(dir, name string) string {
	if dir == "." {
		return "root." + name
	}
	return "overlay." + dir + "." + name
}

// pkgLabel returns the human-readable label for a package dir.
func pkgLabel(dir string) string {
	if dir == "." {
		return "root"
	}
	return dir
}

// scanTree walks tree root and records every mechanical census fact. The
// capability index is built from the same pass so that example references can
// be validated against accounted capabilities. Declarations are recorded only
// for census packages (the root package and the overlay packages); other
// directories still contribute build-tag variants, examples, and bridge
// facts.
func scanTree(root string, censusPackages map[string]bool) (*tree, error) {
	t := &tree{
		decls:     map[string][]Decl{},
		aliases:   map[string]int{},
		exImports: map[string][]string{},
		exRefs:    map[string][]string{},
		exRaw:     map[string][]rawRef{},
		exFiles:   map[string][]string{},
		exTags:    map[string]string{},
		exports:   map[string]bool{},
		census:    censusPackages,
	}
	err := walkFollow(root, func(path, name string, isDir bool) error {
		if isDir {
			switch name {
			case ".git", "testdata", ".tmp", "dist":
				return errSkipFollowDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		switch {
		case name == "Package.swift":
			t.packages = append(t.packages, filepath.ToSlash(filepath.Dir(rel)))
			t.swift = append(t.swift, rel)
		case strings.HasSuffix(name, ".dylib") && strings.Contains(rel, "internal/embeddedbridge/"):
			t.dylibs = append(t.dylibs, rel)
		case strings.HasSuffix(name, ".swift"):
			t.swift = append(t.swift, rel)
		case strings.HasSuffix(name, ".go"):
			if err := t.scanGoFile(root, rel); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk %s: %w", root, err)
	}
	sort.Strings(t.dylibs)
	sort.Strings(t.swift)
	sort.Strings(t.packages)
	sort.Slice(t.tagged, func(i, j int) bool { return t.tagged[i].Path < t.tagged[j].Path })
	t.exDirs = nil
	for dir := range t.exFiles {
		t.exDirs = append(t.exDirs, dir)
	}
	sort.Strings(t.exDirs)
	for dir, decls := range t.decls {
		sort.Slice(decls, func(i, j int) bool { return decls[i].Name < decls[j].Name })
		for _, d := range decls {
			t.exports[qualified(dir, d.Name)] = true
		}
	}
	t.resolveExampleReferences()
	return t, nil
}

// rawRef is an unresolved selector of an imported swiftui package: the
// package dir and the selected name, recorded before the capability index
// exists.
type rawRef struct {
	pkgDir string
	name   string
}

// resolveExampleReferences resolves every recorded selector against the
// capability index built after the walk, so example references can never
// precede the declarations they must be checked against.
func (t *tree) resolveExampleReferences() {
	for ex, raws := range t.exRaw {
		seen := map[string]bool{}
		for _, r := range raws {
			q := qualified(r.pkgDir, r.name)
			if t.exports[q] && !seen[q] {
				seen[q] = true
				t.exRefs[ex] = append(t.exRefs[ex], q)
			}
		}
	}
}

// scanGoFile records the facts of one Go file: package dir, build tag,
// example membership, and exported declarations with duplicates rejected.
func (t *tree) scanGoFile(root, rel string) error {
	full := filepath.Join(root, filepath.FromSlash(rel))
	data, err := os.ReadFile(full)
	if err != nil {
		return fmt.Errorf("read %s: %w", rel, err)
	}
	if constraint := buildConstraint(data); constraint != "" {
		t.tagged = append(t.tagged, TaggedFile{Path: rel, Constraint: constraint})
	}
	dir := filepath.ToSlash(filepath.Dir(rel))
	ex := ""
	if strings.HasPrefix(dir, "examples/") {
		ex = strings.TrimPrefix(dir, "examples/")
		t.exFiles[ex] = append(t.exFiles[ex], rel)
		if strings.HasSuffix(rel, "main.go") {
			t.exTags[ex] = buildConstraint(data)
		}
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, rel, data, parser.SkipObjectResolution)
	if err != nil {
		return fmt.Errorf("parse %s: %w", rel, err)
	}
	decls := t.decls[dir]
	if t.census[dir] && !strings.HasSuffix(rel, "_test.go") {
		for _, d := range f.Decls {
			for _, sd := range exportedDecls(d) {
				if sd.Alias {
					t.aliases[dir]++
				}
				decl := sd.Decl
				decl.File = rel
				for _, e := range decls {
					if e.Name == decl.Name {
						return fmt.Errorf("duplicate exported declaration %q in %s (%s and %s)",
							decl.Name, pkgLabel(dir), e.File, decl.File)
					}
				}
				decls = append(decls, decl)
				t.decls[dir] = decls
			}
		}
	}
	if ex != "" {
		t.recordExampleReferences(ex, f)
	}
	return nil
}

// exportedDecls returns every exported package-level declaration in a
// declaration. A const or var block yields one entry per exported name; a
// type declaration yields its type spec. Alias reports a real alias
// (type X = Y).
type scannedDecl struct {
	Decl
	Alias bool
}

func exportedDecls(d ast.Decl) []scannedDecl {
	switch x := d.(type) {
	case *ast.FuncDecl:
		if x.Recv == nil && x.Name.IsExported() {
			return []scannedDecl{{Decl: Decl{Name: x.Name.Name, Kind: "func"}}}
		}
	case *ast.GenDecl:
		var out []scannedDecl
		for _, s := range x.Specs {
			switch spec := s.(type) {
			case *ast.TypeSpec:
				if spec.Name.IsExported() {
					out = append(out, scannedDecl{Decl: Decl{Name: spec.Name.Name, Kind: "type"}, Alias: spec.Assign.IsValid()})
				}
			case *ast.ValueSpec:
				if x.Tok == token.CONST || x.Tok == token.VAR {
					for _, n := range spec.Names {
						if n.IsExported() {
							out = append(out, scannedDecl{Decl: Decl{Name: n.Name, Kind: x.Tok.String()}})
						}
					}
				}
			}
		}
		return out
	}
	return nil
}

// buildConstraint returns the //go:build constraint of a Go file, or "" when
// the file is untagged. The legacy // +build form alone is not recorded: the
// census records the constraint that governs the current build system, and a
// file that carries only the legacy form is treated as untagged, matching Go
// tooling.
func buildConstraint(data []byte) string {
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "//go:build") {
			return strings.TrimSpace(strings.TrimPrefix(line, "//go:build"))
		}
		if strings.HasPrefix(line, "package ") {
			return ""
		}
	}
	return ""
}

// recordExampleReferences records the swiftui-module imports of one example
// file and every selector of an imported swiftui package that resolves to an
// accounted exported name. Selector resolution happens after the walk, once
// every declaration is known (see resolveExampleReferences).
func (t *tree) recordExampleReferences(ex string, f *ast.File) {
	importAlias := map[string]string{} // local name -> package path
	for _, imp := range f.Imports {
		path := strings.Trim(imp.Path.Value, `"`)
		if path != Module && !strings.HasPrefix(path, Module+"/") {
			continue
		}
		local := path
		if imp.Name != nil {
			local = imp.Name.Name
		} else {
			parts := strings.Split(path, "/")
			local = parts[len(parts)-1]
		}
		importAlias[local] = path
		t.exImports[ex] = append(t.exImports[ex], path)
	}
	if len(importAlias) == 0 {
		return
	}
	ast.Inspect(f, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		id, ok := sel.X.(*ast.Ident)
		if !ok {
			return true
		}
		path, ok := importAlias[id.Name]
		if !ok {
			return true
		}
		pkgDir := "."
		if path != Module {
			pkgDir = strings.TrimPrefix(path, Module+"/")
		}
		t.exRaw[ex] = append(t.exRaw[ex], rawRef{pkgDir: pkgDir, name: sel.Sel.Name})
		return true
	})
}
