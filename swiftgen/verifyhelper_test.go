package swiftgen

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestGeneratedVerifyHelpersAreCalled reads every committed generated test
// file and requires each swiftVerify helper in it to be called.
//
// The verify file is built by two walks over the same properties: one emits
// the helper that reads a property through the Go binding, the other emits the
// rows that call it. When only the second walk learns to skip a property, the
// helper is still written and nothing calls it. That is the one shape of dead
// code the toolchain does not report -- an unused package-level func is legal
// Go and go vet says nothing -- so the loss of coverage is invisible: the
// declaration is no longer executed anywhere and the file still reads as
// though it were.
//
// This gate found that shape once, in the Foundation package, where dropping
// the clock and random rows from the differential left twelve helpers uncalled
// and took the only execution Date.timeIntervalSinceNow, DateInterval.duration
// and UUID.uuidString had.
//
// It walks example/ too, where the committed generated package with the most
// properties lives, and where this happened. That is no longer a special case:
// the drift gate skipped example/ on the false premise that it was gitignored
// -- it is not, and two tracked generated files are under it -- so this gate
// was written around that bug rather than over the same tree. The premise and
// the skip are both gone now.
func TestGeneratedVerifyHelpersAreCalled(t *testing.T) {
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	var checked int
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", ".claude", "scratch", "testdata", "node_modules":
				// .claude holds a worktree per concurrent agent,
				// each with its own half-finished copy of every
				// generated package. Reading them reports another
				// tree's work in progress as this tree's.
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !strings.HasPrefix(string(data), generatedBanner) {
			return nil
		}
		checked++
		rel, err := filepath.Rel(root, path)
		if err != nil {
			rel = path
		}
		for _, name := range uncalledVerifyHelpers(t, rel, data) {
			t.Errorf("%s: %s is defined and never called, so the binding it "+
				"reads is executed by nothing; emit no helper for a row the "+
				"differential drops, or give the row somewhere to go", rel, name)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	if checked == 0 {
		t.Fatal("no generated test file found, so this gate proved nothing")
	}
	t.Logf("%d generated test files checked", checked)
}

// uncalledVerifyHelpers returns the names of the swiftVerify helpers this file
// defines and does not mention again, sorted.
//
// It counts identifiers rather than matching text so that a name inside a
// comment or a string literal does not read as a call.
func uncalledVerifyHelpers(t *testing.T, name string, src []byte) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), name, src, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", name, err)
	}
	defined := make(map[string]bool)
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if ok && fn.Recv == nil && strings.HasPrefix(fn.Name.Name, "swiftVerify") {
			defined[fn.Name.Name] = true
		}
	}
	uses := make(map[string]int)
	ast.Inspect(file, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && defined[id.Name] {
			uses[id.Name]++
		}
		return true
	})
	var uncalled []string
	for helper := range defined {
		// One use is the declaration's own name.
		if uses[helper] < 2 {
			uncalled = append(uncalled, helper)
		}
	}
	sort.Strings(uncalled)
	return uncalled
}
