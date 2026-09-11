//go:build darwin

package swiftgen

import (
	"os"
	"path/filepath"
	"testing"
)

// TestFindGeneratedPackagesSkipsVolatileDirs is the tooth for the drift gate's
// skip list.
//
// The skip list is the one part of this gate with a recorded failure behind it:
// walking into .claude/worktrees made the gate report another agent's
// half-finished copy of every generated package as this tree's drift, eight
// packages where there are two. The fix shipped without a tooth, so deleting
// the case would restore the defect silently.
//
// It lives here rather than in TestCommittedOutputDriftTeeth for two reasons.
// That test is behind the swiftgenmutation tag, so it is invisible to the
// untagged gate of record, and it skips without swiftc -- neither of which has
// anything to do with which directories a walker descends into. And its cases
// all assert that a mutation produces a FAILURE, whereas this property is a
// COUNT; dropped into that loop the tooth would be structurally incapable of
// failing.
//
// The root is built here rather than generated, so nothing about this tooth
// depends on a Swift toolchain.
func TestFindGeneratedPackagesSkipsVolatileDirs(t *testing.T) {
	root := t.TempDir()

	// One real generated package, and one planted in each region the gate
	// must not descend into. Every planted file carries the same banner, so
	// the only thing that can exclude them is the skip list.
	write := func(rel string, banner bool) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		var data []byte
		if banner {
			data = []byte(generatedBanner + "\n\npackage p\n")
		} else {
			data = []byte("package p\n")
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	write("real/zz_generated.go", true)
	write("real/notgenerated.go", false)
	planted := []string{
		".claude/worktrees/w/pkg/zz_generated.go",
		"scratch/pkg/zz_generated.go",
		"swiftgen/testdata/gen1/zz_generated.go",
		"node_modules/m/zz_generated.go",
		".git/pkg/zz_generated.go",
	}
	for _, p := range planted {
		write(p, true)
	}

	// example/ is deliberately NOT planted above. It stood in the skip list
	// for build products this walk cannot match, and excluded a tracked
	// generated package. The tooth for a deleted entry is a package it would
	// have hidden.
	write("example/localefacts/internal/foundation/foundation.gen.go", true)

	found := findGeneratedPackages(t, root)

	// Control, asserted first: a walker that found nothing at all would
	// satisfy the count assertion below for entirely the wrong reason.
	realDir := filepath.Join(root, "real")
	if got := found[realDir]; len(got) != 1 || got[0] != "zz_generated.go" {
		t.Fatalf("control: the walker did not find the one real generated "+
			"package (%v), so this test cannot say anything about skipping", found)
	}

	exampleDir := filepath.Join(root, "example", "localefacts", "internal", "foundation")
	if got := found[exampleDir]; len(got) != 1 {
		t.Errorf("findGeneratedPackages did not find the tracked generated package "+
			"under example/ (%v); the skip list excluded it once already and an "+
			"unwalked package is indistinguishable from a clean one", found)
	}

	if len(found) != 2 {
		t.Errorf("findGeneratedPackages found %d packages, want 2; it descended "+
			"into a region whose contents are not committed output: %v",
			len(found), found)
	}
}
