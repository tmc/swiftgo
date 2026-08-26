package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tree writes files under a fresh directory and returns its path. Keys are
// slash-separated paths relative to the root.
func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func lint(t *testing.T, root string) *linter {
	t.Helper()
	l := &linter{root: root, lines: make(map[string]int)}
	if err := l.index(); err != nil {
		t.Fatal(err)
	}
	specs, err := filepath.Glob(filepath.Join(root, "docs/specs/*.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range specs {
		if err := l.checkFile(s); err != nil {
			t.Fatal(err)
		}
	}
	return l
}

// TestEmptyPopulationFails is the guard against the dominant failure mode: a
// checker that enumerates nothing exits 0 and reads as a clean tree. run must
// refuse an empty population rather than report success.
func TestEmptyPopulationFails(t *testing.T) {
	// Records exist and are non-trivial, but carry no citation at all.
	root := tree(t, map[string]string{
		"a.go":                      "package a\n",
		"docs/specs/empty.md":       "# a record with prose but no citations\n\nNothing cited here.\n",
		"docs/specs/fenced-only.md": "# fenced\n\n```\n`a.go:1`\n```\n",
	})
	err := run([]string{"-root", root})
	if err == nil {
		t.Fatal("run succeeded on a zero-citation population; an empty population must be an error, not a clean report")
	}
	if !strings.Contains(err.Error(), "empty population") {
		t.Fatalf("run error = %v, want it to name the empty population", err)
	}

	// Same guard at the source: the linter itself saw nothing.
	if n := lint(t, root).total; n != 0 {
		t.Fatalf("fixture is not actually empty: total = %d", n)
	}
}

// TestNonEmptyPopulation is the positive control for the guard above: pointed
// at a tree where citations exist, the same code path enumerates them.
func TestNonEmptyPopulation(t *testing.T) {
	root := tree(t, map[string]string{
		"a.go":              "package a\nvar A int\nvar B int\n",
		"docs/specs/one.md": "cites `a.go:2` and `a.go:3`\n",
	})
	l := lint(t, root)
	if l.total != 2 {
		t.Fatalf("total = %d, want 2", l.total)
	}
	if len(l.problems) != 0 {
		t.Fatalf("problems = %v, want none", l.problems)
	}
	// run must not error, and must not be confused with the empty case.
	if err := run([]string{"-root", root}); err != nil {
		t.Fatalf("run on a healthy tree: %v", err)
	}
}

// TestResolvedPlusUnresolvedPartitionsTotal pins the arithmetic that the old
// summary line invited readers to get wrong. resolved and problems overlap --
// a citation whose path resolves can still fail its line range -- so their sum
// exceeds the total by exactly the number of problems charged to resolved
// citations. Only resolved+unresolved partitions the population.
func TestResolvedPlusUnresolvedPartitionsTotal(t *testing.T) {
	root := tree(t, map[string]string{
		"a.go":               "package a\nvar A int\nvar B int\n", // 3 lines
		"docs/specs/mix.md":  "ok `a.go:2`, past the end `a.go:99`, gone `pkg/gone.go:1`\n",
		"pkg/placeholder.go": "package pkg\n",
	})
	l := lint(t, root)

	if l.total != 3 {
		t.Fatalf("total = %d, want 3", l.total)
	}
	if got := l.checked + (l.total - l.checked); got != l.total {
		t.Fatalf("resolved+unresolved = %d, want %d", got, l.total)
	}
	// a.go:2 and a.go:99 both resolve; pkg/gone.go does not.
	if l.checked != 2 {
		t.Fatalf("resolved = %d, want 2", l.checked)
	}
	// One missing-file (unresolved) plus one line-range (resolved).
	if len(l.problems) != 2 {
		t.Fatalf("problems = %d, want 2: %v", len(l.problems), l.problems)
	}
	// The refuted reading: resolved+problems is NOT the total. It overshoots
	// by the count of problems charged to citations that did resolve.
	overlap := 0
	for _, p := range l.problems {
		if p.kind == "line-range" || p.kind == "quote" {
			overlap++
		}
	}
	if overlap != 1 {
		t.Fatalf("problems on resolved citations = %d, want 1", overlap)
	}
	if l.checked+len(l.problems)-l.total != overlap {
		t.Fatalf("resolved+problems-total = %d, want %d (the overlap)",
			l.checked+len(l.problems)-l.total, overlap)
	}
}

// TestMultiSpanCitationYieldsOneProblemPerSpan documents the second way the
// problem count can exceed the citation count: a citation carrying several
// comma-separated spans is one citation but reports one problem per failing
// span. The distinct-citation count in the summary must not be fooled.
func TestMultiSpanCitationYieldsOneProblemPerSpan(t *testing.T) {
	root := tree(t, map[string]string{
		"a.go":                "package a\nvar A int\n", // 2 lines
		"docs/specs/spans.md": "cites `a.go:50,60-70`\n",
		"docs/specs/twice.md": "one `gone.go` and another `gone.go` on one line\n",
		"pkg/placeholder2.go": "package pkg\n",
	})
	l := lint(t, root)

	byOrd := make(map[int]int)
	for _, p := range l.problems {
		byOrd[p.ord]++
	}
	// spans.md: 1 citation, 2 failing spans => 2 problems on 1 citation.
	// twice.md: 2 textually identical citations => 2 problems on 2 citations.
	if l.total != 3 {
		t.Fatalf("total = %d, want 3", l.total)
	}
	if len(l.problems) != 4 {
		t.Fatalf("problems = %d, want 4: %v", len(l.problems), l.problems)
	}
	if len(byOrd) != 3 {
		t.Fatalf("distinct citations with problems = %d, want 3; keying on citation "+
			"text rather than ordinal would collapse the two gone.go citations", len(byOrd))
	}
}
