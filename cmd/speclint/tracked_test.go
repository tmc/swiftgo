package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestIndexUsesTrackedFilesOnly proves both modes of the basename index.
//
// Arm 1 is the fix: an untracked file must not make a tracked basename look
// ambiguous, and must not by itself make a bare name look resolvable. Before
// this, swiftgen/testdata held ten gen<hash>/ directories -- exactly one with
// any tracked file -- and a bare `conformance.json` was reported ambiguous
// against twelve candidates. A new hash directory appeared while a test run
// was in flight, so this tool's count depended on which tests had last been
// run: the very property it exists to measure.
//
// Arm 2 is the one that keeps the fix honest. Outside a git checkout there is
// no tracked set, and the index must fall back to walking everything rather
// than reporting that nothing resolves. A linter that grades an exported
// tarball as 100% unresolved is not stricter, it is broken.
func TestIndexUsesTrackedFilesOnly(t *testing.T) {
	t.Run("untracked files are not candidates", func(t *testing.T) {
		root := t.TempDir()
		mk := func(rel string) {
			p := filepath.Join(root, rel)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte("x\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		mk("pkg/conformance.json")
		run := func(args ...string) {
			cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
			cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, out)
			}
		}
		run("init", "-q")
		run("add", "pkg/conformance.json")

		// Written only after the add, so it is untracked -- the shape of a
		// gen<hash>/ directory left behind by a test run.
		mk("testdata/gen999/conformance.json")

		l := &linter{root: root}
		if err := l.index(); err != nil {
			t.Fatal(err)
		}
		got := l.byBase["conformance.json"]
		if len(got) != 1 {
			t.Fatalf("byBase[conformance.json] = %v (%d entries), want only the tracked one", got, len(got))
		}
		if filepath.Base(filepath.Dir(got[0])) != "pkg" {
			t.Errorf("indexed %q, want the tracked pkg/ copy", got[0])
		}
	})

	t.Run("outside a checkout everything is indexed", func(t *testing.T) {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, "lone.go"), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if set, err := trackedFiles(root); err != nil || set != nil {
			t.Fatalf("trackedFiles(non-checkout) = %v, %v; want nil, nil", set, err)
		}
		l := &linter{root: root}
		if err := l.index(); err != nil {
			t.Fatal(err)
		}
		if len(l.byBase["lone.go"]) != 1 {
			t.Errorf("byBase[lone.go] = %v, want the file indexed; a non-checkout must not grade as all-unresolved", l.byBase["lone.go"])
		}
	})
}
