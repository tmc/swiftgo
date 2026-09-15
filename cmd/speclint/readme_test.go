package main

import (
	"errors"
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

// taggedTotalRE matches the sentence stating how much of the suite is invisible
// to a bare `go test ./...`.
//
// This deliberately pins the TAGGED total and not the repository total. An
// earlier version asserted "256 of the 392 test files", and the very next
// commit from another session added one test file and turned the README red for
// a reason that had nothing to do with the README. A pin every contributor
// trips teaches them to bump the number, which is how it stops being a check.
// The tagged total moves only when a tagged suite moves, which is the event
// worth being told about.
var taggedTotalRE = regexp.MustCompile(`\*\*(\d+) test files sit behind build tags\*\*`)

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

	m := taggedTotalRE.FindStringSubmatch(text)
	if m == nil {
		t.Fatal("docs/README.md no longer states how many test files sit behind build tags")
	}
	if want := mustAtoi(t, m[1]); want != total {
		t.Errorf("docs/README.md says %d test files sit behind build tags; the per-tag rows sum to %d.\n"+
			"Update the README rather than this test.", want, total)
	}
}

// countTracked counts tracked files matching glob whose contents match re.
//
// git grep exits 1 when it matches nothing. That is an answer, not a failure:
// it says the tree carries no file with that build tag, which is precisely the
// drift this file exists to report. Reading it as a failure is how the gate
// went blind. A README row named a tag whose only carrier had been deleted, the
// count failed, the failure read as "git unavailable", and t.Skipf skipped the
// whole test -- suppressing that row's drift and, with it, the total assertion
// over every other row. Two numbers were wrong for two commits and the gate
// reported ok. Only an exit status other than 1 means git could not answer.
//
// A zero is therefore returned to the caller rather than failed here. The
// caller knows what it asked for and can say which row is wrong; this function
// cannot tell a deleted carrier from a misspelled tag, and both are drift
// between the README and the tree either way.
func countTracked(t *testing.T, re, glob string) int {
	t.Helper()
	out, err := exec.Command("git", "-C", repoRoot, "grep", "-l", re, "--", glob).Output()
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 {
			t.Skipf("git unavailable or not a checkout: %v", err)
		}
	}
	n := 0
	for _, line := range strings.Split(string(out), "\n") {
		if strings.TrimSpace(line) != "" {
			n++
		}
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

// testNameRE matches a Go test identifier written in prose.
var testNameRE = regexp.MustCompile(`\bTest[A-Z][A-Za-z0-9_]*`)

// TestREADMENamesRealTests keeps docs/README.md from telling a reader to run a
// test that does not exist.
//
// The README names tests as the thing an environment variable gates:
// SWIFTGO_COREAI_MODEL is "required by TestF1ModelChainReachability", and
// without SWIFTUI_SIBLING_REPO "the census gate skips". A reader acts on that
// by running `go test -run TestF1ModelChainReachability`, and go test answers a
// filter that matches nothing with `ok ... [no tests to run]` and exit 0. The
// reader concludes the gate passed on their machine.
//
// So a renamed or deleted test does not merely make the README stale -- it
// converts the README's guidance into a command that reports success for
// having done nothing. That is this project's most-repeated defect, found six
// times, and the README was reintroducing it in prose.
//
// Names are re-derived from the tracked tree for the reason given at
// countTracked: the working tree carries ignored worktree checkouts whose test
// files are not this repository's.
func TestREADMENamesRealTests(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoRoot, "docs/README.md"))
	if err != nil {
		t.Fatal(err)
	}
	names := testNameRE.FindAllString(string(data), -1)
	if len(names) == 0 {
		// The README names tests today. Finding none means the regex stopped
		// matching, not that the README stopped making claims -- and a check
		// that silently measures an empty population is the exact failure
		// this test exists to prevent.
		t.Fatal("docs/README.md names no tests: empty population, not a pass")
	}
	// Parsed, not grepped. A `^func Test` grep matches the test files swiftgo
	// writes as backtick-quoted constants for a spawned `go test` to
	// materialize, so it reports names that no package declares -- exactly the
	// names a README recipe must not cite. See declaredTestNames.
	decls := declaredTests(t)
	declared := map[string]bool{}
	for name := range decls {
		declared[name] = true
	}
	if len(declared) == 0 {
		t.Fatal("no test declarations found in the tracked tree: instrument broken, not a pass")
	}
	seen := map[string]bool{}
	for _, name := range names {
		if seen[name] {
			continue
		}
		seen[name] = true
		if !declared[name] {
			t.Errorf("docs/README.md names %s, which no tracked test declares; "+
				"`go test -run %s` would print ok having run nothing", name, name)
		}
	}
	t.Logf("checked %d test name(s) named in docs/README.md against %d declared", len(seen), len(declared))
}
