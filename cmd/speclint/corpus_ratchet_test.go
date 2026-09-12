package main

import (
	"os/exec"
	"regexp"
	"strconv"
	"strings"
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
	maxUnresolvedCitations = 328
	maxProblems            = 325
)

// minCorpusCitations guards the denominator. A ratchet that passes because the
// linter found nothing is the failure mode this repository keeps rediscovering:
// zero problems out of zero citations is not a clean corpus, it is a broken
// measurement. speclint refuses an empty population itself; this floor also
// catches a walk that is merely truncated.
const minCorpusCitations = 2000

// maxByClass partitions maxProblems. An aggregate budget is gameable: repair
// two citations, break two unrelated ones, and the total is unchanged while
// the corpus is no better. The class vector prices each kind of defect
// separately, so a trade has to be made within a class to go unnoticed.
//
// These sum to maxProblems, and the test asserts that, so a class speclint
// stops reporting cannot silently free up budget for another.
// Raised twice on 2026-09-11, both times for a deliberate removal, both times
// by a delta measured one removal at a time rather than estimated. A raise is
// otherwise the defect this file exists to prevent, so each one is priced here.
//
// Seven, for deleting cmd/gateledger and internal/gateledger: six bare names
// and cmd/gateledger/merge.go:51, all in
// docs/specs/section5-gate-ledger-2026-08-25.md.
//
// Five more, for retiring the Swift-translator tree to the parked branch:
// three bare names in docs/specs/block-lifetime-2026-08-07.md that resolved
// into attic/packages/objcblock; two in the gate ledger at 3566 and 3609 that
// read "main.go" and had been resolving uniquely through the archived speclint
// copy, and are ambiguous across ten cmd/*/main.go without it; and header.go
// at 2066, which stops being ambiguous once codegen/header.go is gone and
// becomes the line-range error it always was. Deleting ast, the largest piece
// at 34,894 lines, cost nothing: no record cites it.
//
// Both raises were argued from the immutability rule: a record could not be
// edited, so a citation into a moved file could not be repointed, so the
// budget had to absorb it. That argument is retired. A citation now pins the
// commit it measured (path@sha:line), which is a claim about an object git
// holds forever, so moving a file no longer breaks anything and the twelve
// repaired themselves along with 125 others.
//
// What is left is not unrepairable for want of permission. It is unrepairable
// because there is nothing to point at: eleven citations name paths that were
// never committed under any name at any commit -- pre-registered test files
// that were never written, a sibling record that was never authored, and two
// fixture paths that existed only inside one test's temporary directory -- and
// six are catalogue rows in the gate ledger that exist to record a broken
// citation, so repairing them would falsify the ledger.
var maxByClass = map[string]int{
	"ambiguous":    82,
	"bare-name":    164,
	"external":     62,
	"line-range":   6,
	"missing-file": 11,
}

// The raw budgets score the corpus with catalogue exclusion switched off.
// The default run excludes six catalogue records as QUOTATION, which is
// correct -- a catalogue of known-bad citations is not itself a claim -- but
// it means 186 problems are invisible to the numbers above. Drift added
// inside a catalogue record would not move them at all. These do.
const (
	maxRawUnresolved = 514
	maxRawProblems   = 515
)

// classRE matches speclint's per-class tally lines, which are a class name
// and a count alone on the line:
//
//	# missing-file  30
var classRE = regexp.MustCompile(`(?m)^# ([a-z][a-z-]*) +(\d+)$`)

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
// runSpeclint runs the real binary over the real corpus and returns its
// output. speclint exits 1 while the corpus is red, so the error is expected;
// the summary line on stdout is the result.
func runSpeclint(t *testing.T, extra ...string) string {
	t.Helper()
	args := append([]string{"run", ".", "-root", repoRoot, "-specs", "docs/specs"}, extra...)
	out, _ := exec.Command("go", args...).CombinedOutput()
	return string(out)
}

// summary parses speclint's summary line into its four counts.
func summary(t *testing.T, out string) (total, resolved, unresolved, problems int) {
	t.Helper()
	m := summaryRE.FindStringSubmatch(out)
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
	return num(1), num(2), num(3), num(4)
}

func TestSpecCorpusDoesNotDriftFurther(t *testing.T) {
	out := runSpeclint(t)
	requireNoBlindExemption(t, out)
	total, resolved, unresolved, problems := summary(t, out)

	if total < minCorpusCitations {
		t.Fatalf("linted only %d citations, want >= %d: the walk is broken, so the counts below prove nothing",
			total, minCorpusCitations)
	}
	if resolved+unresolved != total {
		t.Fatalf("summary does not partition: %d resolved + %d unresolved != %d", resolved, unresolved, total)
	}
	checkClasses(t, out, problems)
	t.Logf("corpus: %d citations, %d resolved, %d unresolved, %d problems", total, resolved, unresolved, problems)

	if unresolved > maxUnresolvedCitations {
		t.Errorf("unresolved citations = %d, budget %d: %d new citation(s) do not resolve against the tree. "+
			"Fix the citation, do not raise the budget.%s",
			unresolved, maxUnresolvedCitations, unresolved-maxUnresolvedCitations, linkedWorktreeCaveat(t))
	}
	if problems > maxProblems {
		t.Errorf("problems = %d, budget %d: %d new problem(s). Fix them, do not raise the budget.%s",
			problems, maxProblems, problems-maxProblems, linkedWorktreeCaveat(t))
	}

	// The ratchet only ratchets if a repair is noticed. This is not a
	// failure: it is the instruction to lower the constants in that commit.
	if unresolved < maxUnresolvedCitations || problems < maxProblems {
		t.Logf("corpus improved: lower maxUnresolvedCitations to %d and maxProblems to %d in this commit",
			unresolved, problems)
	}
}

// checkClasses enforces the per-class vector and the partition that makes it
// mean something: the classes must still add up to the aggregate, or a budget
// freed by a vanished class could pay for a defect in another.
func checkClasses(t *testing.T, out string, problems int) {
	t.Helper()
	got := map[string]int{}
	sum := 0
	for _, m := range classRE.FindAllStringSubmatch(out, -1) {
		n, err := strconv.Atoi(m[2])
		if err != nil {
			t.Fatalf("class %s: %v", m[1], err)
		}
		got[m[1]] = n
		sum += n
	}
	if len(got) == 0 {
		t.Fatal("speclint reported no per-class tallies, so the class budgets prove nothing")
	}
	if sum != problems {
		t.Errorf("classes sum to %d but the summary reports %d problems: the vector no longer partitions the total", sum, problems)
	}
	for class, n := range got {
		budget, ok := maxByClass[class]
		if !ok {
			t.Errorf("speclint reports an unbudgeted class %q (%d): give it a ceiling in maxByClass", class, n)
			continue
		}
		if n > budget {
			t.Errorf("%s = %d, budget %d: %d new problem(s) of this class. Fix them, do not raise the budget.%s",
				class, n, budget, n-budget, linkedWorktreeCaveat(t))
		}
	}
	for class, budget := range maxByClass {
		if _, ok := got[class]; !ok {
			t.Logf("class %s no longer reported; drop its budget of %d in this commit", class, budget)
		}
	}
}

// TestRawSpecCorpusDoesNotDriftFurther scores the corpus with the catalogue
// exclusion switched off. Without it the six catalogue records are a blind
// spot: a citation broken inside one of them changes none of the default
// numbers, because those records are skipped wholesale as QUOTATION.
func TestRawSpecCorpusDoesNotDriftFurther(t *testing.T) {
	out := runSpeclint(t, "-catalogue=")
	total, resolved, unresolved, problems := summary(t, out)

	if total < minCorpusCitations {
		t.Fatalf("linted only %d citations, want >= %d: the walk is broken, so the counts below prove nothing",
			total, minCorpusCitations)
	}
	if resolved+unresolved != total {
		t.Fatalf("summary does not partition: %d resolved + %d unresolved != %d", resolved, unresolved, total)
	}
	t.Logf("raw corpus: %d citations, %d resolved, %d unresolved, %d problems", total, resolved, unresolved, problems)

	if unresolved > maxRawUnresolved {
		t.Errorf("raw unresolved citations = %d, budget %d: %d new citation(s) do not resolve, and the "+
			"default run does not see them. Fix the citation, do not raise the budget.%s",
			unresolved, maxRawUnresolved, unresolved-maxRawUnresolved, linkedWorktreeCaveat(t))
	}
	if problems > maxRawProblems {
		t.Errorf("raw problems = %d, budget %d: %d new problem(s) hidden from the default population. "+
			"Fix them, do not raise the budget.", problems, maxRawProblems, problems-maxRawProblems)
	}
	if unresolved < maxRawUnresolved || problems < maxRawProblems {
		t.Logf("raw corpus improved: lower maxRawUnresolved to %d and maxRawProblems to %d in this commit",
			unresolved, problems)
	}
}

// requireNoBlindExemption fails when the errata pardons a path whose line
// numbers are still live.
//
// Exemptions resolve through baseCite, which strips the span, so naming a path
// without a line span in an errata pardons every span of that file. That is
// the point when the file's cited lines became historical; it is a silent hole
// when they did not, and the hole is in every count this test then checks.
//
// It is asserted on the output rather than the exit status because speclint
// exits 1 whenever any citation fails, which is its normal state, so the
// status cannot tell a refusal from a Tuesday.
// linkedWorktreeCaveat names the one way this measurement can be wrong about
// the tree rather than about the corpus.
//
// Some citations resolve outside the repository: ../swiftui, ../appledocs and
// their kin sit beside the main checkout. A linked worktree does not have those
// siblings, so seventeen citations that resolve on main are unresolved there,
// and every aggregate above reads over budget on code that is clean. An agent
// measuring its branch inside a worktree got the same number on both sides and
// drew the right conclusion about its own change, then reported the absolute
// figure as "main is already red", which nearly cost a good branch.
//
// The comparison is still sound when both sides carry the same artifact. It is
// the absolute number that is not portable, and nothing in speclint's output
// said so. This says so.
func linkedWorktreeCaveat(t *testing.T) string {
	t.Helper()
	dir, err := exec.Command("git", "rev-parse", "--absolute-git-dir").Output()
	if err != nil {
		return ""
	}
	common, err := exec.Command("git", "rev-parse", "--path-format=absolute", "--git-common-dir").Output()
	if err != nil {
		return ""
	}
	if strings.TrimSpace(string(dir)) == strings.TrimSpace(string(common)) {
		return ""
	}
	return "\n\nThis ran in a LINKED WORKTREE, so some of that count may be the tree " +
		"rather than the corpus: citations resolving to sibling checkouts (../swiftui, " +
		"../appledocs) have no siblings here and count as unresolved. Measure the same " +
		"figure on the main checkout before believing it, or compare two branches inside " +
		"this worktree, where both sides carry the artifact equally."
}

func requireNoBlindExemption(t *testing.T, out string) {
	t.Helper()
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "blind-exemption:") {
			t.Errorf("%s\nThe counts below were computed with this path ungraded, so "+
				"they prove less than they claim. Fix the errata, do not budget it.", line)
		}
	}
}
