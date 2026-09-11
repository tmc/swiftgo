package main

import (
	"os/exec"
	"regexp"
	"strconv"
	"testing"
)

// speclint has always been able to measure the real corpus, and has always
// found it red: it reports 2172 citations, 337 of them unresolved, and exits 1.
// Nothing ran it. Its own tests check the linter's logic against synthetic
// trees, docs/README.md counts test files, and no gate anywhere pointed the
// linter at docs/specs. So the drift it measures accumulated for weeks without
// ever failing anything.
//
// These budgets are a ratchet, not a target. They may only go down. Lowering
// one after repairing citations is the point; raising one to make a red build
// green is the defect this file exists to prevent.
const (
	maxUnresolvedCitations = 337
	maxProblems            = 344
)

// minCorpusCitations guards the denominator. A ratchet that passes because the
// linter found nothing is the failure mode this repository keeps rediscovering:
// zero problems out of zero citations is not a clean corpus, it is a broken
// measurement. speclint refuses an empty population itself; this floor also
// catches a walk that is merely truncated.
const minCorpusCitations = 2000

// summaryRE matches speclint's own summary line:
//
//	# 2172 citations = 1835 resolved + 337 unresolved; 344 problems on 344 citations
var summaryRE = regexp.MustCompile(`# (\d+) citations = (\d+) resolved \+ (\d+) unresolved; (\d+) problems`)

// TestSpecCorpusDoesNotDriftFurther runs the real binary over the real corpus.
// It deliberately does not use the lint helper: that helper builds a bare
// linter, so it neither skips the catalogue records nor loads the evidence
// MANIFEST, and it scores a different population (2468 citations, not 2172).
// Ratcheting on a population the tool itself excludes would pin the wrong
// number.
func TestSpecCorpusDoesNotDriftFurther(t *testing.T) {
	// speclint exits 1 while the corpus is red, so err is expected; the
	// summary line on stdout is the result.
	out, _ := exec.Command("go", "run", ".", "-root", repoRoot, "-specs", "docs/specs").CombinedOutput()
	m := summaryRE.FindStringSubmatch(string(out))
	if m == nil {
		t.Fatalf("speclint printed no summary line, so there is nothing to check:\n%s", out)
	}
	num := func(i int) int {
		n, err := strconv.Atoi(m[i])
		if err != nil {
			t.Fatalf("summary field %d: %v", i, err)
		}
		return n
	}
	total, resolved, unresolved, problems := num(1), num(2), num(3), num(4)

	if total < minCorpusCitations {
		t.Fatalf("linted only %d citations, want >= %d: the walk is broken, so the counts below prove nothing",
			total, minCorpusCitations)
	}
	if resolved+unresolved != total {
		t.Fatalf("summary does not partition: %d resolved + %d unresolved != %d", resolved, unresolved, total)
	}
	t.Logf("corpus: %d citations, %d resolved, %d unresolved, %d problems", total, resolved, unresolved, problems)

	if unresolved > maxUnresolvedCitations {
		t.Errorf("unresolved citations = %d, budget %d: %d new citation(s) do not resolve against the tree. "+
			"Fix the citation, do not raise the budget.", unresolved, maxUnresolvedCitations, unresolved-maxUnresolvedCitations)
	}
	if problems > maxProblems {
		t.Errorf("problems = %d, budget %d: %d new problem(s). Fix them, do not raise the budget.",
			problems, maxProblems, problems-maxProblems)
	}

	// The ratchet only ratchets if a repair is noticed. This is not a
	// failure: it is the instruction to lower the constants in that commit.
	if unresolved < maxUnresolvedCitations || problems < maxProblems {
		t.Logf("corpus improved: lower maxUnresolvedCitations to %d and maxProblems to %d in this commit",
			unresolved, problems)
	}
}
