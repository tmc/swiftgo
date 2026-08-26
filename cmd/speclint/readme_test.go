package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// repoRoot is the module root, two levels up from cmd/speclint.
const repoRoot = "../.."

// tagCountRE matches the tagged-suite lines in docs/README.md:
//
//	go test -tags swiftuioracle ./...      # 77 test files: SwiftUI differential oracle
var tagCountRE = regexp.MustCompile(`go test -tags (\w+) \./\.\.\.\s*#\s*(\d+) test files?`)

// splitCountRE matches the sentence stating how much of the suite a bare
// `go test ./...` actually builds.
var splitCountRE = regexp.MustCompile(`builds \*\*(\d+) of the (\d+) test files\*\*`)

// TestREADMECountsMatchTheTree keeps docs/README.md's test-file arithmetic from
// becoming prose.
//
// The README tells a reader that a bare `go test ./...` builds 255 of 391 test
// files and that the rest sit behind four build tags. That claim is the reason
// someone runs the tagged suites at all -- and a reader who believes a stale
// number runs the wrong commands and concludes the teeth are covered when they
// are not.
//
// Those numbers drift on any commit that adds or removes a test file, and
// nothing else in the repository fails when they do. This test re-derives every
// one of them from the tracked tree, so the README goes red the day it stops
// describing the code rather than silently misleading whoever reads it next.
//
// Counting is deliberately restricted to tracked files: an earlier pass of this
// same measurement globbed the working tree, descended into the ignored
// .claude/worktrees/ checkouts, and reported 427 oracle files against a repo
// holding 557 .go files in total.
func TestREADMECountsMatchTheTree(t *testing.T) {
	readme := filepath.Join(repoRoot, "docs", "README.md")
	data, err := os.ReadFile(readme)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)

	tagged := tagCountRE.FindAllStringSubmatch(text, -1)
	if len(tagged) == 0 {
		t.Fatal("docs/README.md lists no tagged suites; the section this test guards is gone, " +
			"which is itself the drift it exists to catch")
	}

	total := 0
	for _, m := range tagged {
		tag, want := m[1], mustAtoi(t, m[2])
		got := countTracked(t, `^//go:build.*`+tag, "*_test.go")
		if got != want {
			t.Errorf("docs/README.md says %d test files carry -tags %s; the tree has %d.\n"+
				"Update the README (and the total) rather than this test.", want, tag, got)
		}
		total += got
	}

	m := splitCountRE.FindStringSubmatch(text)
	if m == nil {
		t.Fatal("docs/README.md no longer states how many test files a bare `go test ./...` builds")
	}
	wantDefault, wantTotal := mustAtoi(t, m[1]), mustAtoi(t, m[2])

	if gotTotal := countTracked(t, "", "*_test.go"); gotTotal != wantTotal {
		t.Errorf("docs/README.md says the repository has %d test files; it has %d", wantTotal, gotTotal)
	}

	// The default-visible count is not derivable by grep alone -- platform
	// constraints exclude a few more files than the tags do -- so assert the
	// relationship the README asserts: the tagged files are exactly the ones a
	// bare run omits, minus the platform-excluded remainder the README
	// acknowledges.
	if wantDefault+total > wantTotal {
		t.Errorf("docs/README.md is self-inconsistent: %d default-visible + %d tagged = %d, "+
			"more than the stated total of %d", wantDefault, total, wantDefault+total, wantTotal)
	}
}

// countTracked counts tracked files matching glob whose contents match re.
// An empty re counts every tracked file matching the glob.
func countTracked(t *testing.T, re, glob string) int {
	t.Helper()
	var out []byte
	var err error
	if re == "" {
		out, err = exec.Command("git", "-C", repoRoot, "ls-files", glob).Output()
	} else {
		out, err = exec.Command("git", "-C", repoRoot, "grep", "-l", re, "--", glob).Output()
	}
	if err != nil {
		t.Skipf("git unavailable or not a checkout: %v", err)
	}
	n := 0
	for _, line := range strings.Split(string(out), "\n") {
		if strings.TrimSpace(line) != "" {
			n++
		}
	}
	if n == 0 {
		t.Fatalf("counting %q in %q found nothing; the instrument is broken, not the tree", re, glob)
	}
	return n
}

func mustAtoi(t *testing.T, s string) int {
	t.Helper()
	n, err := strconv.Atoi(s)
	if err != nil {
		t.Fatalf("parsing %q: %v", s, err)
	}
	return n
}
