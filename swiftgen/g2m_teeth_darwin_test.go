//go:build darwin && swiftgenmutation

package swiftgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// G2m's teeth. The properties this slice added are properties of writing a
// directory, so the code that holds them is manifest.go in this package rather
// than generated output. Each case therefore mutates a scratch copy of the
// swiftgen package and requires the named gate — an untagged test in
// g2m_manifest_test.go — to fail in the copy.
//
// The copy is inside this module, so its imports resolve exactly as the
// original's do. It is a copy: nothing outside the temporary directory is
// written.

// TestG2mManifestMutationTeeth is the discrimination proof for the manifest
// transaction's gates.
func TestG2mManifestMutationTeeth(t *testing.T) {
	const src = "manifest.go"
	type step struct{ old, new string }
	cases := []struct {
		name  string
		gate  string
		steps []step
	}{
		{
			// The defect the refutation found: the journal that
			// makes an interrupted commit detectable is never
			// produced. Both the write and the removal go, which is
			// what "no journal" means; leaving the removal behind
			// would fail every generation instead.
			name: "the commit journal is never written",
			gate: "TestG2mCommitInterruptionIsRefusedNotInherited",
			steps: []step{
				{
					old: "\tjournalPath := filepath.Join(dir, journalName)\n" +
						"\tif err := os.WriteFile(journalPath, append(journal, '\\n'), 0o644); err != nil {\n" +
						"\t\treturn err\n\t}\n",
					new: "\tjournalPath := filepath.Join(dir, journalName)\n\t_, _ = journalPath, journal\n",
				},
				{old: "\treturn os.Remove(journalPath)\n", new: "\treturn nil\n"},
			},
		},
		{
			// The owned names go back to being whatever the
			// document on disk says, at both the point they are
			// read and the point they are removed.
			name: "owned file names are not checked",
			gate: "TestG2mOwnedNamesCannotLeaveTheOutputDirectory",
			steps: []step{
				{
					old: "\tfor _, f := range m.Files {\n\t\tif err := checkOwnedName(f.Name); err != nil {\n\t\t\treturn err\n\t\t}\n\t}\n",
					new: "",
				},
				{
					old: "\t\tpath, err := ownedPath(dir, name)\n\t\tif err != nil {\n\t\t\treturn err\n\t\t}\n",
					new: "\t\tpath := filepath.Join(dir, name)\n",
				},
			},
		},
		{
			// A generation is free again to emit a document its own
			// reader refuses.
			name: "the manifest is written without being validated",
			gate: "TestG2mWriteNeverEmitsADocumentItsReaderRefuses",
			steps: []step{{
				old: "\tif err := man.validate(); err != nil {\n" +
					"\t\treturn fmt.Errorf(\"refusing to write a %s that cannot be read back: %w\", ManifestName, err)\n\t}\n",
				new: "",
			}},
		},
		{
			// A previous manifest this reader cannot understand is
			// fatal again, which is what bricks the directory.
			name: "an unreadable previous manifest is fatal",
			gate: "TestG2mWriteNeverEmitsADocumentItsReaderRefuses",
			steps: []step{{
				old: "\t\tfmt.Fprintf(warn, \"swiftgen: ignoring unreadable %s: %v\\n\", filepath.Join(dir, ManifestName), err)\n\t\tprevious = Manifest{}\n",
				new: "\t\treturn fmt.Errorf(\"read previous %s: %w\", ManifestName, err)\n",
			}},
		},
	}

	// Null control. A mutation below is read as evidence only if the same
	// gate passes in an unmutated copy of the same package in the same
	// place.
	clean := copySwiftgen(t)
	for _, c := range cases {
		ok, out := runPackageTest(t, clean, c.gate)
		if !ok || !strings.Contains(out, "--- PASS: "+c.gate) {
			t.Fatalf("null control RED: %s does not pass in an unmutated copy, so the mutation proves nothing:\n%s", c.gate, out)
		}
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := copySwiftgen(t)
			path := filepath.Join(dir, src)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			mutated := string(data)
			for _, s := range c.steps {
				if !strings.Contains(mutated, s.old) {
					t.Fatalf("%s does not contain %q, so this mutation never applied and proves nothing", src, s.old)
				}
				mutated = strings.Replace(mutated, s.old, s.new, 1)
			}
			if err := os.WriteFile(path, []byte(mutated), 0o644); err != nil {
				t.Fatal(err)
			}
			check, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range c.steps {
				if strings.Contains(string(check), s.old) {
					t.Fatal("the mutation is not in the file on disk")
				}
			}

			ok, out := runPackageTest(t, dir, c.gate)
			if ok {
				t.Fatalf("the copy still passes with %s mutated, so %s has no teeth:\n%s", c.name, c.gate, out)
			}
			for _, marker := range []string{"[build failed]", "[setup failed]", "build constraints exclude", "typecheck", "undefined:"} {
				if strings.Contains(out, marker) {
					t.Fatalf("%s: this is a build error rather than a caught mutation:\n%s", marker, out)
				}
			}
			if !strings.Contains(out, "=== RUN   "+c.gate) {
				t.Fatalf("%s never ran under this mutation:\n%s", c.gate, out)
			}
			if !strings.Contains(out, "--- FAIL: "+c.gate) {
				t.Fatalf("%s passed under this mutation; something else failed instead:\n%s", c.gate, out)
			}
		})
	}
}

// copySwiftgen copies this package into a fresh directory beside it, at the
// module root. Beside it rather than under it because the package's TestMain
// builds the fixture from ../internal/fixture: the copy has to sit at the same
// depth for that path to mean the same thing, and it has to be inside the
// module for its imports to resolve.
func copySwiftgen(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("..", "swiftgencopy")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	err = filepath.Walk(".", func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		// Skip this copy and any other scratch copy a sibling case
		// left in testdata, so a copy never contains a copy.
		if info.IsDir() && strings.Contains(filepath.Base(path), "copy") {
			return filepath.SkipDir
		}
		if path == "." {
			return nil
		}
		if info.IsDir() {
			return os.MkdirAll(filepath.Join(dir, path), 0o755)
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dir, path), data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dir
}
