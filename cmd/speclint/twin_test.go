package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestLandedTwinResolvesInBothDirectories proves the twin resolver both ways.
//
// The arm that matters is the third: a twin that is genuinely absent must
// still fail. A resolver taught to look in more places can be taught to look
// in enough places that nothing is ever missing, which is the same as not
// checking. The first two arms exist because 25ea116 moved two landed .go
// artifacts under testdata/ (so the go tool would not build them) and the
// resolver, which knew only the flat directory, reported both as "durable copy
// GONE: restore from git history" while the files sat in the tree.
func TestLandedTwinResolvesInBothDirectories(t *testing.T) {
	root := t.TempDir()
	flat := filepath.Join(root, "docs/specs/evidence-2026-08-25")
	if err := os.MkdirAll(filepath.Join(flat, "testdata"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(rel string) {
		if err := os.WriteFile(filepath.Join(flat, rel), []byte("package p\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("tmp__flat__note.md")
	write("testdata/tmp__nested__probe.go")

	for _, tt := range []struct {
		name  string
		cite  string
		found bool
	}{
		{"twin in the flat evidence directory", "~/tmp/flat/note.md", true},
		{"twin carried under testdata", "~/tmp/nested/probe.go", true},
		{"twin that is genuinely gone", "~/tmp/nested/absent.go", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l := &linter{root: root}
			_, n := l.resolve(filepath.Join(root, "docs/specs/x.md"), tt.cite)
			if got := n >= 0; got != tt.found {
				t.Errorf("resolve(%q) found = %v, want %v (n=%d)", tt.cite, got, tt.found, n)
			}
			if tt.found && len(l.landedTwins) != 1 {
				t.Errorf("resolve(%q) recorded %d landed-twin notes, want 1", tt.cite, len(l.landedTwins))
			}
			if !tt.found && len(l.landedTwins) != 0 {
				t.Errorf("resolve(%q) recorded a landed-twin note for an absent twin", tt.cite)
			}
		})
	}
}
