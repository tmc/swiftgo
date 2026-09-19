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
	"ambiguous": 82,
	"bare-name": 164,
	"external":  62,
}

// init derives the two classes that unrepairable owns. Their ceiling is the
// size of that list, so a number and a list cannot drift apart.
func init() {
	for _, e := range unrepairable {
		maxByClass[e.Class]++
	}
}

// unrepairable names every citation that cannot be repaired, and why. It
// replaces a pair of counts.
//
// A count is the wrong instrument at this size. A budget of 6 with no backing
// list is a policy that some six are permanently exempt without saying which,
// and it nets to zero when one is repaired and another introduced, which reads
// green. A named set makes a repair shrink the list and a new failure appear as
// an unnamed entry, and neither can hide the other.
//
// The six gate-ledger rows are not exemptions. A row in
// section5-gate-ledger-2026-08-25.md exists to record that a citation is
// broken, so it must STAY broken: repairing one would make the ledger lie about
// the state it exists to record. Naming them here is what turns six exempt rows
// into six positive gates, because the check below also fails a named entry
// that stops firing.
//
// The key is the record, the line, and the cited text, which is what speclint
// prints. An edit above a cited line moves the key; the check then reports the
// entry as no longer firing and the new position as unnamed, which is the
// repair instruction.
var unrepairable = map[string]struct{ Class, Why string }{
	"docs/specs/c2a-escaping-closure-2026-08-15.md:32: swiftgen/testdata/gen173263601/swiftfixture.go":              {"missing-file", "a fixture written into the temporary directory of one test run; never committed under any name"},
	"docs/specs/c2b-context-lifetime-2026-08-15.md:278: swiftgen/testdata/gen1253487484/swiftfixture.go":            {"missing-file", "a fixture written into the temporary directory of one test run; never committed under any name"},
	"docs/specs/coreaidelegates-runtime-gate-2026-08-20.md:99: internal/coreaidelegates/minimumos_darwin_test.go":   {"missing-file", "written by session 3D0D against the wrong brief and moved out of the tree to ~/tmp/agent-collab/swiftgo/20260820-3D0D631A-orphan-minimumos_darwin_test.go.txt, where it still is; it reads an undefined minimumMacOS, so leaving it in place broke go vet on the package. This record says so at :95-114. The blocker is gone: minimumMacOS is now generated (coreaidelegates.gen.go:69) and Open calls RequireMacOS with it (:76). The ground is claimed by a generated TestOpenRefusesAHostBelowTheDeploymentTarget, which is weaker than the orphan -- it calls RequireMacOS directly and never calls Open, so dropping the call at :76 would not redden it"},
	"docs/specs/effort-model-2026-08-20.md:468: swiftgen/frontier_test.go":                                          {"missing-file", "a test file this record proposed; never written"},
	"docs/specs/effort-model-2026-08-20.md:468: swiftgen/testdata/frontier.json":                                    {"missing-file", "a payload this record proposed; never written"},
	"docs/specs/g5-mlx-u1a-2026-08-13.md:42: swiftgen/swiftgen_darwin_arm64_test.go":                                {"missing-file", "names a file and a receiver_close_guard mutation row no commit ever had; swiftgen_darwin_test.go exists but does not carry that anchor, so it is not a misnaming"},
	"docs/specs/post-plan013-counterfactuals-2026-08-22.md:184: swiftui/s2_spatial_init_probe_darwin_arm64_test.go": {"missing-file", "a probe that RAN, in scratch clone wt-s2; this record reports what it found at :188-193, including its own dlsym bug (it passed underscore-prefixed mangled names and missed), which a proposal cannot have. The clone is gone and the file was never committed"},
	"docs/specs/q2-registrar-route-2026-08-23.md:4: docs/specs/q2-observable-state-2026-08-23.md":                   {"missing-file", "a mis-dated citation of docs/specs/q2-observable-state-2026-08-21.md, which exists; this record's own appended banner at :318-321 says so"},
	"docs/specs/q2-registrar-route-2026-08-23.md:321: docs/specs/q2-observable-state-2026-08-23.md":                 {"missing-file", "the correction banner QUOTING the bad path at :4 in order to record it, so it must stay broken exactly like the gate-ledger rows; the record meant is docs/specs/q2-observable-state-2026-08-21.md"},
	"docs/specs/s4-gate-prereg-2026-08-25.md:7: swiftui/s4_gate_darwin_arm64_test.go":                               {"missing-file", "a pre-registration naming the gate it asks for; the gate landed under another name"},
	"docs/specs/section5-gate-ledger-2026-08-25.md:2055: swiftcall/swiftcall_unsupported.go:1-12":                   {"line-range", "a gate ledger row recording that this citation is broken; repairing it would falsify the ledger"},
	"docs/specs/section5-gate-ledger-2026-08-25.md:2056: swiftinterface/header.go:122-180":                          {"line-range", "a gate ledger row recording that this citation is broken; repairing it would falsify the ledger"},
	"docs/specs/section5-gate-ledger-2026-08-25.md:2066: swiftcall_unsupported.go:1-12":                             {"line-range", "a gate ledger row recording that this citation is broken; repairing it would falsify the ledger"},
	"docs/specs/section5-gate-ledger-2026-08-25.md:2066: header.go:122-180":                                         {"line-range", "a gate ledger row recording that this citation is broken; repairing it would falsify the ledger"},
	"docs/specs/section5-gate-ledger-2026-08-25.md:2113: swiftcall/swiftcall_unsupported.go:1-12":                   {"line-range", "a gate ledger row recording that this citation is broken; repairing it would falsify the ledger"},
	"docs/specs/section5-gate-ledger-2026-08-25.md:2126: swiftinterface/header.go:122-180":                          {"line-range", "a gate ledger row recording that this citation is broken; repairing it would falsify the ledger"},
	"docs/specs/swiftgen-red-triage-2026-08-26.md:39: docs/specs/evidence-2026-08-25/swiftgen.json":                 {"missing-file", "the record asserts this file does NOT exist; the citation is one of absence"},
}

// residueRE matches the problems unrepairable owns. speclint prints the citing
// record as an absolute path when it is given -root, so the key is the
// corpus-relative tail:
//
//	/abs/docs/specs/effort-model-2026-08-20.md:468: missing-file: swiftgen/frontier_test.go
var residueRE = regexp.MustCompile(`(?m)^.*?(docs/specs/[^:]+:\d+): (line-range|missing-file): (\S+)`)

// TestUnrepairableCitationsAreNamed requires every line-range and missing-file
// problem to be named in unrepairable, and every entry there to still fire.
func TestUnrepairableCitationsAreNamed(t *testing.T) {
	out := runSpeclint(t)
	got := map[string]string{}
	for _, m := range residueRE.FindAllStringSubmatch(out, -1) {
		got[m[1]+": "+m[3]] = m[2]
	}
	if len(got) == 0 {
		t.Fatal("speclint reported no line-range or missing-file problems at all, so this check proves nothing")
	}
	for key, class := range got {
		e, ok := unrepairable[key]
		if !ok {
			t.Errorf("unnamed %s: %s\n\tRepair it by pinning the commit it measured, or name it in "+
				"unrepairable with the reason it cannot be repaired.", class, key)
			continue
		}
		if e.Class != class {
			t.Errorf("%s: named as %s, reported as %s", key, e.Class, class)
		}
	}
	for key, e := range unrepairable {
		if _, ok := got[key]; !ok {
			t.Errorf("%s no longer reports %s, so this entry is stale: %s\n\tIf the citation was repaired, "+
				"drop the entry. If it is a gate-ledger row, the ledger now disagrees with the corpus it records.",
				key, e.Class, e.Why)
		}
	}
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

// datedRecordRE splits a dated spec record into its stem and its date, so a
// citation of a record that does not exist can be checked against the records
// that do.
var datedRecordRE = regexp.MustCompile(`^(docs/specs/.+)-(20\d{2}-\d{2}-\d{2}[a-z]?)\.md$`)

// TestUnrepairableReasonsSurviveTheSiblingCheck fails when an entry explains a
// missing dated spec record without naming the same-stem record that does
// exist.
//
// TestUnrepairableCitationsAreNamed proves every missing-file citation is
// NAMED, both ways -- an unnamed one fails, and a named one that stops firing
// fails. It never reads the reason beside the name. An audit of all eleven
// entries on 2026-09-18 found four reasons false on fact, each one refuted by
// prose in the very record it annotates: a test filed as "never written" was
// written, could not compile, and sits at a path that record names; a probe
// filed as "never written" ran and reported its own bug; and two entries called
// a sibling record "never authored" when it exists one date earlier and this
// tree's own correction banner had said so since e26e322, before the map was
// written.
//
// Only the last of those is mechanizable, and this is it. The others were
// caught by reading, and nothing here would have caught them -- a reason is
// prose, and prose that contradicts a record two lines above the cited line is
// not something a regexp finds. Keep auditing the reasons; this closes one
// third of the hole and is not a substitute for that.
func TestUnrepairableReasonsSurviveTheSiblingCheck(t *testing.T) {
	var checked int
	for key, entry := range unrepairable {
		i := strings.LastIndex(key, ": ")
		if i < 0 {
			t.Fatalf("entry key %q has no cited target", key)
		}
		target := key[i+2:]
		m := datedRecordRE.FindStringSubmatch(target)
		if m == nil {
			continue // not a dated spec record
		}
		if _, err := os.Stat(filepath.Join(repoRoot, target)); err == nil {
			continue // it exists; this entry is not about a missing record
		}
		siblings, err := filepath.Glob(filepath.Join(repoRoot, m[1]+"-*.md"))
		if err != nil {
			t.Fatalf("glob siblings of %s: %v", target, err)
		}
		if len(siblings) == 0 {
			continue // nothing to have meant instead
		}
		checked++
		named := false
		for _, s := range siblings {
			if strings.Contains(entry.Why, filepath.Base(s)) {
				named = true
				break
			}
		}
		if !named {
			var have []string
			for _, s := range siblings {
				have = append(have, filepath.Base(s))
			}
			t.Errorf("%s\n\tcites %s, which does not exist, and the reason does not name any record that does.\n\tSame-stem records present: %v.\n\tReason given: %q",
				key, target, have, entry.Why)
		}
	}
	if checked == 0 {
		t.Fatal("no entry cites a missing dated record that has a same-stem sibling; this gate has no population and would pass on an empty map")
	}
	t.Logf("checked %d entries citing a missing dated record with a sibling present", checked)
}
