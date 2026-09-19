package main

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// CLAUDE.md orients a session that has no other context, which makes it the
// one document whose rot is most expensive: it is read first, by a reader with
// nothing to check it against. Every defect fixed in docs/specs on 2026-09-18
// was a pointer that was true when written, so this file gets a gate on the
// day it is written rather than a month later.

// orientationPathRE matches a backticked repo path in CLAUDE.md, with an
// optional :line anchor.
var orientationPathRE = regexp.MustCompile("`((?:[a-zA-Z0-9_.-]+/)*[a-zA-Z0-9_.-]+\\.(?:go|json|md))(?::(\\d+))?`")

// orientationSymbolRE matches the shape CLAUDE.md uses to pin a symbol to a
// line: `urlFamilyDecl` (`swiftgen/url_family_darwin_test.go:63`).
//
// The separator is \s+, not a literal space: CLAUDE.md is wrapped prose, and a
// pin that happens to fall across a line break was silently unchecked here
// until 2026-09-18 -- the gate read as green while one of its pins was not in
// its population at all.
var orientationSymbolRE = regexp.MustCompile("`([A-Za-z_][A-Za-z0-9_]*)`\\s+\\(`((?:[a-zA-Z0-9_.-]+/)*[a-zA-Z0-9_.-]+\\.go):(\\d+)`\\)")

// TestOrientationPointersResolve fails when CLAUDE.md names a path that does
// not exist, a line past the end of the file, or a symbol that is not on the
// line it claims.
//
// The last of those is the point. speclint proves a citation resolves; it does
// not read what is on the far end. An orientation file that says a scoping
// rule lives at line 63 is worth nothing once an edit above moves it to 71 --
// the path still resolves, and the reader still lands in the wrong place.
func TestOrientationPointersResolve(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(repoRoot, "CLAUDE.md"))
	if err != nil {
		t.Fatalf("read CLAUDE.md: %v", err)
	}
	doc := string(b)

	paths := orientationPathRE.FindAllStringSubmatch(doc, -1)
	if len(paths) == 0 {
		t.Fatal("CLAUDE.md names no repo paths; either the file no longer orients anyone or this pattern is dead")
	}

	lineCount := func(path string) (int, error) {
		f, err := os.Open(filepath.Join(repoRoot, path))
		if err != nil {
			return 0, err
		}
		defer f.Close()
		n := 0
		s := bufio.NewScanner(f)
		s.Buffer(make([]byte, 0, 1<<20), 1<<20)
		for s.Scan() {
			n++
		}
		return n, s.Err()
	}

	for _, m := range paths {
		path := m[1]
		n, err := lineCount(path)
		if err != nil {
			t.Errorf("CLAUDE.md names %s, which does not resolve: %v", path, err)
			continue
		}
		if m[2] == "" {
			continue
		}
		want, err := strconv.Atoi(m[2])
		if err != nil {
			t.Errorf("CLAUDE.md anchor %s:%s is not a number", path, m[2])
			continue
		}
		if want > n {
			t.Errorf("CLAUDE.md cites %s:%d; that file has %d lines", path, want, n)
		}
	}

	// The teeth: a pinned symbol must be on the line it is pinned to.
	syms := orientationSymbolRE.FindAllStringSubmatch(doc, -1)
	if len(syms) == 0 {
		t.Fatal("CLAUDE.md pins no symbol to a line; this half of the gate has no population")
	}
	for _, m := range syms {
		sym, path, at := m[1], m[2], m[3]
		n, _ := strconv.Atoi(at)
		b, err := os.ReadFile(filepath.Join(repoRoot, path))
		if err != nil {
			t.Errorf("CLAUDE.md pins %s to %s:%s, which does not resolve: %v", sym, path, at, err)
			continue
		}
		lines := strings.Split(string(b), "\n")
		if n < 1 || n > len(lines) {
			t.Errorf("CLAUDE.md pins %s to %s:%d; that file has %d lines", sym, path, n, len(lines))
			continue
		}
		if !strings.Contains(lines[n-1], sym) {
			t.Errorf("CLAUDE.md says %s is at %s:%d.\n\tThat line reads: %s\n\tMove the anchor, or the reader lands in the wrong place.",
				sym, path, n, strings.TrimSpace(lines[n-1]))
		}
	}
	t.Logf("checked %d paths and %d line-pinned symbols in CLAUDE.md", len(paths), len(syms))
}
