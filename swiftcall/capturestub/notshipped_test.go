package capturestub

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const importPath = "github.com/tmc/swiftgo/swiftcall/capturestub"

// TestNothingShippedImportsCaptureStub is the guard the package doc promises.
//
// This package contains hand-written AArch64 assembly. That is acceptable only
// because it is an instrument a TEST points the swiftcall trampoline at, never
// code executed on a real call to a Swift symbol. So the claim "no shipped
// swiftgo code imports it" is checked rather than asserted: walk the whole
// module, and fail if any non-test .go file outside this directory imports
// this path.
//
// A _test.go file importing it is fine and expected; that is the whole point.
//
// Scope, so this test is not cited for more than it shows: capturestub is a
// public, non-internal package in the shipped swiftgo module, so it ships to
// consumers and any consumer may import it. This test proves only that no
// shipped code inside this module does. It is not evidence that the assembly
// is unshipped or unreachable.
func TestNothingShippedImportsCaptureStub(t *testing.T) {
	root, err := moduleRoot()
	if err != nil {
		t.Fatal(err)
	}
	self, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	scanned := 0
	var offenders []string
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", ".claude", "testdata", "node_modules":
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		if dir, _ := filepath.Abs(filepath.Dir(p)); dir == self {
			return nil
		}
		scanned++
		f, err := parser.ParseFile(token.NewFileSet(), p, nil, parser.ImportsOnly)
		if err != nil {
			// A file that does not parse cannot be shown not to import this
			// package, so it is reported rather than skipped.
			offenders = append(offenders, p+": "+err.Error())
			return nil
		}
		for _, im := range f.Imports {
			v, err := strconv.Unquote(im.Path.Value)
			if err == nil && v == importPath {
				offenders = append(offenders, p)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// A walk that found nothing to look at would pass vacuously.
	if scanned < 10 {
		t.Fatalf("the walk parsed only %d non-test .go files under %s; it is not looking at the module", scanned, root)
	}
	t.Logf("parsed %d non-test .go files under %s", scanned, root)
	if len(offenders) != 0 {
		t.Errorf("%s is a test instrument and must not be imported by shipped code in this module, but it is imported by:\n  %s\n"+
			"(this check covers only imports inside this module; capturestub is a public package in a shipped module, so it remains importable by consumers and its assembly ships either way)",
			importPath, strings.Join(offenders, "\n  "))
	}
}

func moduleRoot() (string, error) {
	d, err := filepath.Abs(".")
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
			return d, nil
		}
		p := filepath.Dir(d)
		if p == d {
			return "", os.ErrNotExist
		}
		d = p
	}
}
