package census

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// manifestPath is the checked-in frozen M0 census manifest. The gate reads it
// back from disk rather than from an in-memory result, so a stale or missing
// file is a failure, not a skipped check.
const manifestPath = "testdata/swiftui-census-manifest.json"

// siblingRepo locates the tmc/swiftui sibling checkout and skips the census
// tests when the checkout, git, or the frozen commit is unavailable, so the
// rest of the module still builds and tests elsewhere.
//
// The skip is only half of a safe precondition. A release-candidate run needs
// to assert that the gates it is reading actually executed, so
// SWIFTUI_ORACLE_REQUIRED=1 turns every skip below into a failure naming what
// is missing. Without that, setting the variable and reading "ok" from this
// package certifies neither the census gate nor its mutation teeth. The same
// variable governs the render-oracle skips in ./swiftui and
// ./internal/swiftuiprobe; this package reads the same sibling checkout, so it
// answers to the same demand.
func siblingRepo(t *testing.T) string {
	t.Helper()
	repo, err := SiblingRepo()
	if err != nil {
		skipUnlessRequired(t, "sibling repo unavailable: %v", err)
	}
	if _, err := exec.LookPath("git"); err != nil {
		skipUnlessRequired(t, "git unavailable: %v", err)
	}
	if err := VerifyFrozenCommit(repo); err != nil {
		skipUnlessRequired(t, "frozen commit %s unavailable in %s: %v", FrozenCommit, repo, err)
	}
	return repo
}

// skipUnlessRequired skips with reason, or fails with it when the caller set
// SWIFTUI_ORACLE_REQUIRED=1. It does not return.
//
// Every caller is an environment precondition. A census that disagrees with
// the frozen manifest, or a tree that fails to materialize, is a failure
// through the normal path and never reaches here.
func skipUnlessRequired(t *testing.T, format string, args ...any) {
	t.Helper()
	if os.Getenv("SWIFTUI_ORACLE_REQUIRED") == "1" {
		t.Fatalf("SWIFTUI_ORACLE_REQUIRED=1: "+format, args...)
	}
	t.Skipf(format, args...)
}

// frozenTree materializes the frozen commit's tree into a fresh directory.
// The census is a function of the committed tree, so a dirty sibling
// worktree cannot change the numbers under test.
func frozenTree(t *testing.T) string {
	t.Helper()
	repo := siblingRepo(t)
	dir := t.TempDir()
	if err := MaterializeFrozenTree(repo, dir); err != nil {
		t.Fatalf("materialize frozen tree: %v", err)
	}
	return dir
}

func readManifest(t *testing.T, path string) *Manifest {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read manifest from disk: %v", err)
	}
	m, err := ManifestFromJSON(data)
	if err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	return m
}

// TestM0CensusGate is the M0 gate: the checked-in manifest and a fresh
// census of the frozen tree are both read back from disk and must agree
// byte for byte, and the semantic checks must pass. The gate fails unless
// the root and per-overlay denominators are non-zero, exact, deterministic,
// and read from disk, every row is classified exactly once, every example
// references accounted capabilities, and no SwiftUI completion percentage
// is published.
func TestM0CensusGate(t *testing.T) {
	tree := frozenTree(t)
	manifest := readManifest(t, manifestPath)
	if err := CheckTree(tree, manifest, M0Policy()); err != nil {
		t.Fatalf("M0 census gate RED: %v", err)
	}
}

// mutation is one M0 census tooth: name, old, and new applied to a scratch
// copy of the frozen tree. The test fails if old is absent ("this mutation
// never applied and proves nothing") and fails if the census check passes
// after the mutation.
type mutation struct {
	name, old, new string
}

// m0Mutations are the four teeth the M0 gate requires: removing an exported
// declaration, duplicating an alias-shaped declaration (the frozen tree has
// no real Go aliases; the census invariant is that every exported name
// appears exactly once per package), hiding a tagged file from the darwin
// build, and deleting an example's only swiftui reference. Each old string
// is unique in the frozen tree, so each mutation reaches exactly one anchor.
func m0Mutations() []mutation {
	return []mutation{
		{
			name: "remove exported declaration",
			old: "func NewIntState(initial int) *IntState {\n" +
				"\tptr := _SUIStateCreateInt(int32(initial))\n" +
				"\treturn &IntState{ptr: ptr, retained: newRetained(ptr)}\n" +
				"}",
			new: "// census tooth: NewIntState removed",
		},
		{
			name: "duplicate an alias",
			old:  "type Edge int32",
			new:  "type Edge int32\n\n// census tooth: duplicated declaration\n\ntype Edge int32",
		},
		{
			name: "hide a tagged file",
			old: "//go:build darwin\n" +
				"// +build darwin\n" +
				"\n" +
				"// Command counter demonstrates reactive state management with SwiftUI from Go.",
			new: "//go:build !darwin\n" +
				"// +build darwin\n" +
				"\n" +
				"// Command counter demonstrates reactive state management with SwiftUI from Go.",
		},
		{
			name: "delete an example reference",
			old: "import (\n" +
				"\t\"fmt\"\n" +
				"\t\"log\"\n" +
				"\t\"runtime\"\n" +
				"\t\"time\"\n" +
				"\n" +
				"\t\"github.com/tmc/swiftui\"\n" +
				")",
			new: "import (\n" +
				"\t\"fmt\"\n" +
				"\t\"log\"\n" +
				"\t\"runtime\"\n" +
				"\t\"time\"\n" +
				")",
		},
	}
}

// TestM0CensusMutationTeeth is the M0 mutation gate: each of the four teeth
// makes the census check RED. Each tooth operates on a scratch copy of the
// frozen tree, never on a file under version control, and the test first
// proves the pristine scratch copy is green so the RED is caused by the
// mutation, not by a stale manifest.
func TestM0CensusMutationTeeth(t *testing.T) {
	policy := M0Policy()
	manifest := readManifest(t, manifestPath)

	pristine := frozenTree(t)
	if err := CheckTree(pristine, manifest, policy); err != nil {
		t.Fatalf("pristine frozen tree is not green: %v", err)
	}

	for _, m := range m0Mutations() {
		t.Run(m.name, func(t *testing.T) {
			tree := frozenTree(t)
			files := allFiles(t, tree)
			occurrences := 0
			for _, f := range files {
				data, err := os.ReadFile(f)
				if err != nil {
					t.Fatalf("read %s: %v", f, err)
				}
				occurrences += strings.Count(string(data), m.old)
			}
			if occurrences == 0 {
				t.Fatalf("mutation %q never applied: %q absent from the frozen tree", m.name, m.old)
			}
			for _, f := range files {
				data, err := os.ReadFile(f)
				if err != nil {
					t.Fatalf("read %s: %v", f, err)
				}
				replaced := strings.ReplaceAll(string(data), m.old, m.new)
				if replaced != string(data) {
					if err := os.WriteFile(f, []byte(replaced), 0o644); err != nil {
						t.Fatalf("write %s: %v", f, err)
					}
				}
			}
			if err := CheckTree(tree, manifest, policy); err == nil {
				t.Fatalf("mutation %q left the census green; the check must go RED", m.name)
			}
		})
	}
}

// allFiles returns every regular file under root, sorted.
func allFiles(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	return files
}
