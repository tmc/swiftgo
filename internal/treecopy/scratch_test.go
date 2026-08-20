package treecopy

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestScratchMatchesTheDirectoriesTestsCreate is the unit tooth for Scratch.
// The committed fixtures are listed beside the scratch ones because the two
// mistakes are opposite and a test that made only the first assertion would
// pass a rule that pruned everything.
func TestScratchMatchesTheDirectoriesTestsCreate(t *testing.T) {
	scratch := []string{
		"swiftgen/testdata/gen1234",
		"testdata/gen1234",
		"swiftgen/testdata/v1urlgen99",
		"swiftgen/testdata/swiftcallcopy7",
		"swiftgencopy4488",
	}
	for _, rel := range scratch {
		if !Scratch(rel) {
			t.Errorf("Scratch(%q) = false; a copier will walk into a directory a "+
				"concurrent test deletes underneath it", rel)
		}
	}

	// The committed input. testdata/v1url is the sharp case: the scratch
	// prefix "v1urlgen" extends the committed name, so a rule that matched
	// the shorter one would prune a fixture the copy needs to build.
	keep := []string{
		"swiftgen/testdata/v1url",
		"swiftgen/testdata/g2hcloseorder",
		"swiftgen/testdata/c2ccallback",
		"swiftgen/testdata/f0",
		"swiftgen/generate.go",
		"internal/fixture/fixture.swift",
	}
	for _, rel := range keep {
		if Scratch(rel) {
			t.Errorf("Scratch(%q) = true, but that is committed input; the copy "+
				"will not build without it", rel)
		}
	}

	// "gen" is a prefix inside testdata only. A directory named gen* that is
	// not a testdata child is ordinary source and must survive, or the rule
	// prunes by a coincidence of naming.
	for _, rel := range []string{"swiftgen", "internal/generic/x", "generate/gen.go"} {
		if Scratch(rel) {
			t.Errorf("Scratch(%q) = true; the testdata prefixes are being matched "+
				"outside a testdata directory", rel)
		}
	}
}

// TestKeepTestdataPrunesMetadataButNotTestdata is the tooth for the rule the
// tree-mutation teeth copy with. They run `go test ./swiftgen/` inside the
// copy, and swiftgen's //go:embed directives name files under its testdata, so
// a copy that pruned testdata would not build.
func TestKeepTestdataPrunesMetadataButNotTestdata(t *testing.T) {
	for _, rel := range []string{".git", ".claude", "scratch", "node_modules", "swiftgen/testdata/gen1"} {
		if !KeepTestdata(rel) {
			t.Errorf("KeepTestdata(%q) = false; that region is written underneath "+
				"the copy by git, by another agent's worktree, or by a concurrent test", rel)
		}
	}
	for _, rel := range []string{"swiftgen/testdata", "swiftgen/testdata/f0"} {
		if KeepTestdata(rel) {
			t.Fatalf("KeepTestdata(%q) = true; the copy cannot build swiftgen "+
				"without the files its //go:embed directives name", rel)
		}
	}
}

// inTreeTempPattern matches an os.MkdirTemp call whose first argument places
// the new directory inside the checkout rather than under os.TempDir.
var inTreeTempPattern = regexp.MustCompile(`os\.MkdirTemp\("(testdata|\.\.|\.)", "([^"]+)"\)`)

// TestScratchCoversEveryInTreeTempPattern reads the module's own test sources
// and requires Scratch to prune every directory they create inside the
// checkout.
//
// The lists are checked against the source rather than maintained by hand
// because that is exactly how the defect arose. swiftgen's package copier
// pruned the directories whose name contained "copy", which covered three of
// the five patterns its own tests use; the two that did not match were created
// and deleted underneath its walk by a concurrent `go test ./...`, and the
// copy failed for a reason that had nothing to do with the mutation it was
// measuring. A case added later with a sixth pattern would reintroduce the
// same race silently. Here it reddens.
func TestScratchCoversEveryInTreeTempPattern(t *testing.T) {
	root := filepath.Join("..", "..")
	found := make(map[string]string) // "parent\x00prefix" -> file
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return err
			}
			// The same rule the copiers use, so this scan does not
			// walk into the regions it exists to keep them out of.
			if KeepTestdata(filepath.ToSlash(rel)) {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for _, m := range inTreeTempPattern.FindAllStringSubmatch(string(data), -1) {
			found[m[1]+"\x00"+m[2]] = p
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// The control, asserted first and separately: a scan that stopped
	// matching anything would satisfy every coverage check below by finding
	// nothing to check, and would read as "the scratch list is complete".
	if len(found) < 4 {
		t.Fatalf("found %d in-tree MkdirTemp pattern(s) (%v); the scanner is "+
			"broken, so this test cannot say anything about coverage", len(found), found)
	}

	seen := make(map[string]bool)
	for k, file := range found {
		parent, prefix, _ := strings.Cut(k, "\x00")
		var rel string
		if parent == "testdata" {
			rel = "testdata/" + prefix + "1234"
		} else {
			rel = prefix + "1234"
		}
		seen[prefix] = true
		if !Scratch(rel) {
			t.Errorf("%s creates %s* inside the checkout and Scratch does not prune "+
				"it; every copier in this module will walk into a directory that "+
				"test deletes underneath it", file, strings.TrimSuffix(rel, "1234"))
		}
	}

	// Separately: a prefix in either list that nothing creates any more is a
	// prune with no site, and a prune with no site can only remove real input.
	for _, list := range [][]string{TestdataScratchPrefixes, RootScratchPrefixes} {
		for _, p := range list {
			if !seen[p] {
				t.Errorf("the scratch prefix %q is created by no test in this "+
					"module; a prune nobody exercises can only remove real input", p)
			}
		}
	}
}
