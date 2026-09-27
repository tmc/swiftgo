package swiftgen

import (
	"bufio"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestGateMapResolves checks testdata/gatemap.tsv against the tree: every
// test it names must be a top-level Test function of its package, in a file
// whose build constraint carries the tags the map says it needs. A renamed
// or deleted gate would otherwise leave a -run that matches nothing and
// exits 0.
func TestGateMapResolves(t *testing.T) {
	f, err := os.Open("testdata/gatemap.tsv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	type loc struct{ tags string }
	pkgs := map[string]map[string]loc{}
	funcs := func(pkg string) map[string]loc {
		if m, ok := pkgs[pkg]; ok {
			return m
		}
		m := map[string]loc{}
		files, _ := filepath.Glob(filepath.Join("..", pkg, "*_test.go"))
		fset := token.NewFileSet()
		for _, file := range files {
			af, err := parser.ParseFile(fset, file, nil, parser.ParseComments)
			if err != nil {
				t.Fatalf("parsing %s: %v", file, err)
			}
			tags := ""
			for _, cg := range af.Comments {
				if cg.Pos() > af.Package {
					break
				}
				for _, c := range cg.List {
					if strings.HasPrefix(c.Text, "//go:build ") {
						tags = c.Text
					}
				}
			}
			for _, name := range testFuncNames(af) {
				m[name] = loc{tags}
			}
		}
		pkgs[pkg] = m
		return m
	}
	rows := 0
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		cols := strings.Split(line, "\t")
		if len(cols) != 5 {
			t.Errorf("want 5 columns, got %d: %q", len(cols), line)
			continue
		}
		rows++
		area, pkg, tests, tags := cols[0], cols[1], cols[2], cols[3]
		m := funcs(pkg)
		if len(m) == 0 {
			t.Errorf("%s: package %s has no test functions", area, pkg)
			continue
		}
		for _, name := range strings.Split(tests, "|") {
			l, ok := m[name]
			if !ok {
				t.Errorf("%s: %s is not a top-level test in %s", area, name, pkg)
				continue
			}
			tagged := strings.Contains(l.tags, "swiftgenmutation")
			if tagged != (tags == "swiftgenmutation") {
				t.Errorf("%s: %s has build line %q, map says tags %q", area, name, l.tags, tags)
			}
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if rows == 0 {
		t.Fatal("gate map has no rows")
	}
}

// testFuncNames returns the top-level functions of f that go test runs.
func testFuncNames(f *ast.File) []string {
	var names []string
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || !strings.HasPrefix(fn.Name.Name, "Test") || fn.Type.Params.NumFields() != 1 {
			continue
		}
		names = append(names, fn.Name.Name)
	}
	return names
}
