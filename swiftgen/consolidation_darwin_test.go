//go:build darwin

package swiftgen

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// G1 and G2 both graded PARTIAL for the same reason: every COMPONENT gate
// exists and passes, and nothing gates the WHOLE. A conjunction of parts is a
// different claim from a claim over the set, and the difference is exactly the
// place a missing dimension hides -- because nothing enumerates the dimensions.
//
// The concrete failure this file is built against: G1's fact list and G2's
// component list live in the roadmap, on disk. The teeth for them live here, in
// hand-written tables. Nothing joined the two. Add an eleventh retained fact to
// the roadmap row and every existing test still passes; the gate silently
// shrinks from "all facts" to "the facts someone remembered".
//
// So the enumerator is the SPEC ROW, read from disk at test time, and the
// checker requires every enumerated item to be claimed by something in this
// package. An item nobody claims is RED. A claim naming an item the spec no
// longer has is also RED, so the table cannot rot in the other direction
// either.
//
// PLANTED POSITIVES (internal/plantedpositive's rule, applied in-process): a
// gate may not report PASS unless in the SAME run its enumerator found a
// planted decoy AND its checker fired RED on a planted violation. Both plants
// are run below against a COPY of the row text, so the enumerator is exercised
// on input it has never seen and the checker is exercised on a genuine
// violation. A gate that passes by enumerating nothing cannot survive that.

// roadmapPath is the on-disk spec both G1 and G2 are graded against.
const roadmapPath = "../docs/specs/generic-interop-roadmap-2026-08-14.md"

// roadmapRow returns the three cells (deliverable, gate, tooth) of the roadmap
// table row whose first cell begins with prefix.
//
// The row is found by its NAME, never by line number: a dated correction banner
// prepended to the spec shifts every line below it and nothing would fail.
func roadmapRow(t *testing.T, text, prefix string) (deliverable, gate, tooth string) {
	t.Helper()
	for _, line := range strings.Split(text, "\n") {
		if !strings.HasPrefix(line, "| "+prefix) {
			continue
		}
		cells := strings.Split(strings.Trim(line, "|"), " | ")
		if len(cells) < 4 {
			t.Fatalf("row %q has %d cells, want at least 4: %q", prefix, len(cells), line)
		}
		return strings.TrimSpace(cells[1]), strings.TrimSpace(cells[2]), strings.TrimSpace(cells[3])
	}
	t.Fatalf("no roadmap row starting %q in %s; the row was renamed or the file moved, "+
		"and a gate that enumerates from a row it cannot find would pass by finding nothing",
		prefix, roadmapPath)
	return "", "", ""
}

var provenanceTag = regexp.MustCompile(`\[(READ|INFERRED)[^\]]*\]`)

// splitClause splits a spec clause written as an English list into its items.
// "a, b, c, and d" yields four items. Provenance tags and the trailing sentence
// punctuation are stripped.
func splitClause(s string) []string {
	s = provenanceTag.ReplaceAllString(s, "")
	s = strings.TrimSpace(s)
	s = strings.TrimRight(s, " .")
	var out []string
	for _, part := range strings.Split(s, ", ") {
		part = strings.TrimSpace(part)
		part = strings.TrimPrefix(part, "and ")
		part = strings.TrimSpace(strings.TrimRight(part, " ."))
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

// between returns the text of s between the first occurrence of open and the
// first occurrence of close after it. found reports whether both anchors hit,
// so a caller can refuse rather than silently enumerate an empty list.
func between(s, open, close string) (mid string, found bool) {
	i := strings.Index(s, open)
	if i < 0 {
		return "", false
	}
	rest := s[i+len(open):]
	j := strings.Index(rest, close)
	if j < 0 {
		return "", false
	}
	return rest[:j], true
}

// ---------------------------------------------------------------------------
// G1: the retained-fact dimension set
// ---------------------------------------------------------------------------

// g1FactClasses enumerates the retained fact classes from the G1 row's
// "Retain ... facts." sentence. It refuses an empty or short enumeration: a
// list this gate reads as empty would make every coverage check vacuously true,
// which is the precise shape of "passes by finding nothing".
func g1FactClasses(t *testing.T, deliverable string) []string {
	t.Helper()
	list, ok := between(deliverable, "Retain ", " facts.")
	if !ok {
		t.Fatalf("the G1 deliverable no longer contains a `Retain ... facts.` sentence, "+
			"so this gate has no enumerator: %q", deliverable)
	}
	facts := splitClause(list)
	for i, f := range facts {
		// The row hyphenates two of them; the teeth name them with a
		// space. Normalize toward the teeth's spelling.
		facts[i] = strings.NewReplacer(
			"opaque-result", "opaque result",
			"interface-header", "interface header",
		).Replace(f)
	}
	return facts
}

// TestG1FactModelIsConsolidated is the gate over the WHOLE G1 fact model.
//
// Every fact class the roadmap row names must be claimed by exactly one of:
//   - a deletion case in factCases (a tooth), or
//   - an entry in g1UngatedFacts (a measured, written-down reason why a
//     deletion tooth against THIS fixture would prove nothing).
//
// A newly-added fact class that has neither makes this RED. That is the
// property the component gates could not have: TestG1RetainedFactsAreConsumed
// iterates its own table, so it is green by construction for any fact nobody
// added to that table.
func TestG1FactModelIsConsolidated(t *testing.T) {
	text := readRoadmap(t)
	deliverable, _, tooth := roadmapRow(t, text, "G1 complete interface and symbol model")

	facts := g1FactClasses(t, deliverable)
	if len(facts) < 10 {
		t.Fatalf("enumerated %d fact classes from the G1 row (%v); the row named ten when this "+
			"gate was written, and an enumerator that shrinks makes the coverage check vacuous",
			len(facts), facts)
	}
	t.Logf("G1 enumerated %d fact classes: %v", len(facts), facts)

	// The tooth cell is what makes these facts gate-bearing at all. If the
	// row's control stops demanding a per-fact deletion, this gate is
	// enforcing a requirement the spec dropped, and that must be visible.
	if !strings.Contains(tooth, "Delete each retained fact from on-disk input in separate tests") {
		t.Errorf("the G1 tooth cell no longer demands a separate on-disk deletion per fact: %q", tooth)
	}

	claims := g1Claims()
	for _, missing := range g1Unclaimed(facts, claims) {
		t.Errorf("the %q fact class is named by the G1 roadmap row and is claimed by neither a "+
			"deletion case in factCases nor a declared entry in g1UngatedFacts. Add a tooth, or "+
			"add a measured reason a tooth against this fixture would prove nothing. Do not "+
			"delete it from the row.", missing)
	}

	// The other rot direction: a claim for a fact the row no longer names.
	enumerated := map[string]bool{}
	for _, f := range facts {
		enumerated[f] = true
	}
	for _, c := range sortedKeys(claims) {
		if finerThanTheRow[c] {
			// Teeth finer-grained than the row's word, kept
			// deliberately. They have no row entry by design; the
			// coarse fact they refine does.
			continue
		}
		if !enumerated[c] {
			t.Errorf("%q is claimed here but the G1 row no longer names it; the row's list and "+
				"this package's teeth have drifted apart", c)
		}
	}

	// PLANTED POSITIVE 1 -- decoy found by the enumerator.
	decoyDeliverable := strings.Replace(deliverable,
		"Retain protocol, ", "Retain protocol, planted-decoy-fact, ", 1)
	if decoyDeliverable == deliverable {
		t.Fatal("could not plant the decoy: the G1 deliverable no longer starts its list with " +
			"`Retain protocol, `, so the plant did not apply and the run proves nothing")
	}
	decoyFacts := g1FactClasses(t, decoyDeliverable)
	if !contains(decoyFacts, "planted-decoy-fact") {
		t.Fatalf("PLANTED-POSITIVE FAILURE: the enumerator did not find the decoy fact class it "+
			"was fed; it enumerated %v. Every PASS this gate reports is therefore unproven.",
			decoyFacts)
	}
	t.Log("planted positive 1: enumerator found planted-decoy-fact")

	// PLANTED POSITIVE 2 -- checker fires RED on the planted violation. The
	// decoy is claimed by nothing, so g1Unclaimed must report it.
	unclaimed := g1Unclaimed(decoyFacts, claims)
	if !contains(unclaimed, "planted-decoy-fact") {
		t.Fatalf("PLANTED-POSITIVE FAILURE: the coverage checker did not fire on an enumerated "+
			"fact class claimed by nothing; it reported %v as unclaimed. The checker cannot go "+
			"RED, so its green is meaningless.", unclaimed)
	}
	t.Log("planted positive 2: checker fired RED on the unclaimed planted-decoy-fact")
}

// finerThanTheRow names teeth that split one of the row's fact classes into a
// sharper case. The row says "protocol"; these two split off the presence of a
// requirement and the NAME of a requirement, the latter being the case that
// moves no accepted identity at all. They are exempt from the drift check
// because the row was never going to name them, not because they are unclaimed.
var finerThanTheRow = map[string]bool{
	"protocol requirement":      true,
	"protocol requirement name": true,
}

// g1Claims is the set of fact classes this package claims, from both tables.
func g1Claims() map[string]string {
	claims := map[string]string{}
	for _, c := range factCases {
		claims[c.fact] = "deletion tooth in factCases"
	}
	for _, u := range g1UngatedFacts {
		claims[u.fact] = "declared ungated: " + u.why
	}
	return claims
}

func g1Unclaimed(facts []string, claims map[string]string) []string {
	var out []string
	for _, f := range facts {
		if _, ok := claims[f]; !ok {
			out = append(out, f)
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// G2: the library-contract dimension set
// ---------------------------------------------------------------------------

// g2Evidence is what a G2 requirement is claimed to be covered BY.
//
// The distinction this type exists to make: the previous version of this table
// mapped a requirement to a test NAME and checked only that the name existed
// on disk. Existence is not coverage. A test can be present, green, and about
// something else entirely, and the join would still report the requirement
// covered. The join was ASSERTED, and its author said so.
//
// An entry is now one of three things, and the checker below distinguishes
// them:
//
//   - MUTATION evidence (mutation != ""): the requirement is carried by a
//     named case of the tagged mutation suite. The case is joined to
//     mutationManifest by name, and BOTH its recorded test and its recorded
//     gate must be the ones claimed here. mutationManifest is in turn pinned
//     to the tagged sources by TestMutationManifestIsTheTaggedSuite, and the
//     tagged runner (runGateTeeth, TestG2mManifestMutationTeeth's loop,
//     runTreeMutationTeeth) fails unless the named gate is what went RED. So
//     the claim "this test tests this property" is discharged by a measurement
//     someone can re-run, not by a name matching.
//
//   - SHARED-CHECKER evidence (shared != ""): the requirement is carried by an
//     untagged in-package mutation tooth. Naming the tooth alone would be the
//     same existence claim as before, so the entry also names the checker
//     FUNCTION, and both the gate's body and the tooth's body must call it.
//     That is what makes the tooth a measurement OF THIS GATE rather than of
//     something adjacent.
//
//   - EXEMPT (exempt != ""): no mutation is available, and the reason is
//     written down per-requirement rather than papered over.
//
// residue is a per-entry note where the mutation is real but narrower than the
// requirement's words. It is not a get-out: it is printed by the gate on every
// run so the gap stays visible.
type g2Evidence struct {
	test     string // the Test function on disk that carries the evidence
	gate     string // what the mutation must turn RED
	mutation string // tagged-suite case name, joined to mutationManifest
	shared   string // checker function both gate and tooth must call
	exempt   string // why no mutation is possible
	residue  string // where the mutation is narrower than the requirement
}

// g2Coverage maps each requirement the G2 row enumerates to its evidence.
var g2Coverage = map[string]g2Evidence{
	// Deliverable cell: "Emit ..." -- six components.
	"an explicit library/runtime handle": {
		test: "TestG2hHandleMutationTeeth", gate: "TestCallAfterClose",
		mutation: "handle generation not checked",
	},
	"typed owned/borrowed wrappers": {
		test: "TestG2hHandleMutationTeeth", gate: "TestCrossHandleValue",
		mutation: "value handle identity not checked",
	},
	"explicit close": {
		test: "TestG2hHandleMutationTeeth", gate: "TestG2hCloseOrderHandleThenValue",
		mutation: "class Close refused after its handle closed",
	},
	"compatibility manifest": {
		test: "TestG2RuntimeCompatibilityMutation", gate: "TestG2RuntimeCompatibilityGate",
		shared: "g2CheckEnforcement",
	},
	"deterministic owned-output manifest": {
		test: "TestG2mManifestMutationTeeth", gate: "TestG2mRepeatedGenerationIsByteIdentical",
		mutation: "the manifest records the directory's previous contents",
	},
	"generated differentials for B1–A2": {
		test: "TestDifferentialCatchesAWrongBinding", gate: "runMutationTeeth",
		mutation: "inverted Bool result",
		residue: "the mutation proves the generated differential HAS teeth (a wrong " +
			"binding is caught); it does not prove the differential spans every slice " +
			"from B1 to A2. The span is carried by the per-slice mutation families in " +
			"mutationManifest, which this entry does not enumerate.",
	},

	// Gate cell -- four properties.
	"Import has no side effects": {
		test: "TestG2hHandleMutationTeeth", gate: "TestImportOpensNothing",
		mutation: "init-time image loading restored",
	},
	"missing image/symbol/version returns an error": {
		test: "TestG2VersionMutationTeeth", gate: "TestGeneratedOpenChecksTheHostBeforeLoading",
		mutation: "the generated Open checks the host after it has loaded the image",
		residue: "only the VERSION third of this clause is mutated. The missing-image and " +
			"missing-symbol thirds are refusals of dlopen/dlsym in swiftcall, and the " +
			"generated Open merely relays them; no mutation of generated output " +
			"distinguishes relaying an error from producing one.",
	},
	"two handles do not share symbols or values": {
		test: "TestG2hHandleMutationTeeth", gate: "TestHandlesAreIndependent",
		mutation: "handle state shared between opens",
	},
	"regeneration removes only owned stale files": {
		test: "TestG2mManifestMutationTeeth", gate: "TestG2mStaleOwnedRemovedUnownedKept",
		mutation: "regeneration sweeps the output directory instead of reading ownership",
	},

	// Tooth cell -- four negative gates.
	"Restore init-time loading": {
		test: "TestG2hHandleMutationTeeth", gate: "TestImportOpensNothing",
		mutation: "init-time image loading restored",
	},
	"resolve a symbol globally": {
		test: "TestG2SymbolScopeMutationTeeth", gate: "TestG2TwoImagesResolveIndependently",
		mutation: "a handle's symbol resolved through the global namespace",
	},
	"use a value after handle close": {
		test: "TestG2hHandleMutationTeeth", gate: "TestValueOutlivesItsHandle",
		mutation: "value generation not checked",
	},
	"seed owned/unowned stale files": {
		test: "TestG2mManifestMutationTeeth", gate: "TestG2mStaleOwnedRemovedUnownedKept",
		mutation: "stale owned files are never removed",
	},
}

// g2ManifestByName indexes the recorded mutation suite by case name.
func g2ManifestByName() map[string]manifestEntry {
	out := make(map[string]manifestEntry, len(mutationManifest))
	for _, e := range mutationManifest {
		out[e.name] = e
	}
	return out
}

// g2Violations is G2's CHECKER, extracted from the test body so that the
// planted violation below can be fed to the same code that grades the real
// run. While it was inline, the planted positive could only inspect the
// coverage table -- which is why the previous "planted positive 2" never
// exercised the checker at all.
//
// It returns one message per violation, in a stable order.
func g2Violations(reqs []string, coverage map[string]g2Evidence, names map[string]bool, bodies map[string]string, manifest map[string]manifestEntry) []string {
	var out []string
	for _, r := range reqs {
		e, ok := coverage[r]
		if !ok {
			out = append(out, "unclaimed requirement: "+r)
			continue
		}
		if !names[e.test] {
			out = append(out, "dangling claim: requirement "+r+" names test "+e.test+", absent from this package's sources")
			continue
		}
		switch {
		case e.exempt != "":
			if e.mutation != "" || e.shared != "" {
				out = append(out, "malformed evidence: requirement "+r+" is both exempt and measured")
			}
		case e.mutation != "":
			m, ok := manifest[e.mutation]
			if !ok {
				out = append(out, "unmeasured claim: requirement "+r+" names mutation "+e.mutation+", which is not in mutationManifest")
				continue
			}
			if m.test != e.test {
				out = append(out, "mismatched claim: mutation "+e.mutation+" lives in "+m.test+", requirement "+r+" claims "+e.test)
			}
			if m.gate != e.gate {
				out = append(out, "mismatched gate: mutation "+e.mutation+" reddens "+m.gate+", requirement "+r+" claims "+e.gate)
			}
		case e.shared != "":
			if !names[e.gate] {
				out = append(out, "dangling gate: requirement "+r+" names gate "+e.gate+", absent from this package's sources")
				continue
			}
			for _, fn := range []string{e.test, e.gate} {
				body, ok := bodies[fn]
				if !ok {
					out = append(out, "unreadable body: "+fn+" (requirement "+r+")")
					continue
				}
				if !strings.Contains(body, e.shared+"(") {
					out = append(out, "unjoined claim: "+fn+" does not call "+e.shared+", so the tooth and the gate for requirement "+r+" are not measuring the same checker")
				}
			}
		default:
			out = append(out, "unmeasured claim: requirement "+r+" names no mutation, no shared checker and no exemption")
		}
	}

	// The other rot direction: a claim for a requirement the row dropped.
	enumerated := map[string]bool{}
	for _, r := range reqs {
		enumerated[r] = true
	}
	for _, k := range sortedKeys(coverage) {
		if !enumerated[k] {
			out = append(out, "drifted claim: "+k+" is claimed here but the G2 row no longer states it")
		}
	}
	return out
}

// g2Requirements enumerates every requirement the G2 row states, across all
// three cells.
func g2Requirements(t *testing.T, deliverable, gate, tooth string) []string {
	t.Helper()
	var out []string

	emit, ok := between(deliverable, "Emit ", ".")
	if !ok {
		t.Fatalf("the G2 deliverable no longer contains an `Emit ...` sentence: %q", deliverable)
	}
	out = append(out, splitClause(emit)...)

	g := provenanceTag.ReplaceAllString(gate, "")
	for _, c := range strings.Split(g, "; ") {
		c = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(c), " ."))
		if c != "" {
			out = append(out, c)
		}
	}

	neg, ok := between(tooth, "", "; each negative gate fails")
	if !ok {
		t.Fatalf("the G2 tooth cell no longer ends `; each negative gate fails`: %q", tooth)
	}
	out = append(out, splitClause(neg)...)

	return out
}

// TestG2ContractIsConsolidated gates the WHOLE G2 contract: every requirement
// the roadmap row states, in any of its three cells, must be MEASURED -- a
// named mutation that a named test applies and a named gate goes red for.
//
// The version this replaced required only that the claimed test's NAME be
// present in this package's sources. That is an existence claim, not coverage:
// a test can be present, green, and about something else, and the join would
// still report the requirement covered. See g2Evidence for what an entry has
// to be now, and g2Violations for the checker.
func TestG2ContractIsConsolidated(t *testing.T) {
	text := readRoadmap(t)
	deliverable, gate, tooth := roadmapRow(t, text, "G2 generated library contract")

	reqs := g2Requirements(t, deliverable, gate, tooth)
	if len(reqs) < 14 {
		t.Fatalf("enumerated %d G2 requirements (%v); the row stated 6 components, 4 gate "+
			"properties and 4 teeth when this gate was written. A shrinking enumerator makes "+
			"the coverage check vacuous.", len(reqs), reqs)
	}
	t.Logf("G2 enumerated %d requirements: %v", len(reqs), reqs)

	names := testNamesOnDisk(t)
	bodies := testBodiesOnDisk(t)
	manifest := g2ManifestByName()
	if len(manifest) < 50 {
		t.Fatalf("the recorded mutation suite has %d cases; an index this small would make every "+
			"mutation join pass or fail for the wrong reason", len(manifest))
	}

	for _, v := range g2Violations(reqs, g2Coverage, names, bodies, manifest) {
		t.Errorf("G2 coverage: %s", v)
	}

	// Non-emptiness of the MEASURED population. A table that quietly turned
	// itself into exemptions would otherwise be green.
	measured, exempt := 0, 0
	for _, r := range reqs {
		e, ok := g2Coverage[r]
		if !ok {
			continue
		}
		switch {
		case e.exempt != "":
			exempt++
			t.Logf("G2 requirement %q is EXEMPT: %s", r, e.exempt)
		case e.mutation != "" || e.shared != "":
			measured++
		}
		if e.residue != "" {
			t.Logf("G2 requirement %q is measured with RESIDUE: %s", r, e.residue)
		}
	}
	t.Logf("G2: %d of %d requirements carry a mutation claim, %d exempt", measured, len(reqs), exempt)
	if measured < len(reqs) {
		t.Errorf("only %d of %d G2 requirements carry a measured claim; G2 is not PROVED while any "+
			"requirement's coverage is asserted rather than measured", measured, len(reqs))
	}

	// PLANTED POSITIVE 1 -- decoy found by the enumerator, planted in the
	// gate cell so the ';'-split path is the one exercised.
	decoyGate := strings.Replace(gate, "Import has no side effects; ",
		"Import has no side effects; planted-decoy-requirement; ", 1)
	if decoyGate == gate {
		t.Fatal("could not plant the decoy: the G2 gate cell no longer starts " +
			"`Import has no side effects; `, so the plant did not apply")
	}
	decoyReqs := g2Requirements(t, deliverable, decoyGate, tooth)
	if !contains(decoyReqs, "planted-decoy-requirement") {
		t.Fatalf("PLANTED-POSITIVE FAILURE: the enumerator did not find the decoy requirement it "+
			"was fed; it enumerated %v", decoyReqs)
	}
	t.Log("planted positive 1: enumerator found planted-decoy-requirement")

	// PLANTED POSITIVE 2 -- the CHECKER is run on planted violations.
	//
	// The version of this gate that shipped with the consolidation did not
	// do this. It asserted that the decoy was absent from the coverage map
	// and that a made-up test name was absent from the on-disk index --
	// two facts about the INPUTS. Neither statement ran g2Violations, so
	// nothing established that the checker can produce a violation at all.
	// Here the checker is called, four ways, and each call must yield the
	// specific message the corresponding real defect would yield.
	plantedCoverage := map[string]g2Evidence{}
	for k, v := range g2Coverage {
		plantedCoverage[k] = v
	}
	plantedCoverage["planted-dangling-test"] = g2Evidence{
		test: "TestPlantedDecoyThatDoesNotExist", gate: "TestImportOpensNothing",
		mutation: "init-time image loading restored",
	}
	plantedCoverage["planted-absent-mutation"] = g2Evidence{
		test: "TestG2hHandleMutationTeeth", gate: "TestImportOpensNothing",
		mutation: "a mutation case nobody ever wrote",
	}
	plantedCoverage["planted-wrong-gate"] = g2Evidence{
		test: "TestG2hHandleMutationTeeth", gate: "TestSomeOtherGateEntirely",
		mutation: "init-time image loading restored",
	}
	plantedReqs := append(append([]string{}, decoyReqs...),
		"planted-dangling-test", "planted-absent-mutation", "planted-wrong-gate")

	got := g2Violations(plantedReqs, plantedCoverage, names, bodies, manifest)
	for _, want := range []string{
		"unclaimed requirement: planted-decoy-requirement",
		"dangling claim: requirement planted-dangling-test names test TestPlantedDecoyThatDoesNotExist",
		"unmeasured claim: requirement planted-absent-mutation names mutation a mutation case nobody ever wrote",
		"mismatched gate: mutation init-time image loading restored reddens TestImportOpensNothing, requirement planted-wrong-gate claims TestSomeOtherGateEntirely",
	} {
		if !containsSubstring(got, want) {
			t.Fatalf("PLANTED-POSITIVE FAILURE: the checker did not fire on a planted violation.\n"+
				"want a violation containing %q\ngot %d violations: %v\n"+
				"A checker that cannot go RED on a violation makes every green it reports meaningless.",
				want, len(got), got)
		}
	}
	t.Logf("planted positive 2: checker fired RED on 4 planted violations (%d messages)", len(got))

	// And the same checker must report NOTHING for the unplanted input, or
	// the four hits above would be a checker that fires on everything.
	if clean := g2Violations(reqs, g2Coverage, names, bodies, manifest); len(clean) != 0 {
		t.Errorf("the checker reports violations on the real table: %v", clean)
	}
}

func containsSubstring(list []string, want string) bool {
	for _, s := range list {
		if strings.Contains(s, want) {
			return true
		}
	}
	return false
}

// TestG2RuntimeCompatExemptionSurvivesConsolidation pins that consolidating
// G1/G2 cannot quietly stop enforcing the deployment-target ordering on
// internal/coreaidelegates.
//
// It used to pin the opposite: that the package's EXEMPTION existed and named
// the condition for removing it. That condition was met. 27480a2 regenerated
// coreaidelegates on macOS 27 with RequireMacOS restored, the exemption's own
// staleness tooth fired, and 0ab3816 removed it. The old test's failure text
// asked for exactly this -- "if it was regenerated, say so" -- so this is that
// answer, not a weakening.
//
// The protection is now the stronger one. Rather than asserting a named
// excuse is present, assert the package is COVERED: it is a member of the
// gate's population, nothing exempts it, and its Open really does enforce the
// recorded target before loading. An exemption that is deleted without the
// underlying fix would fail the third check, so dropping the entry cannot
// silently buy a pass.
func TestG2RuntimeCompatExemptionSurvivesConsolidation(t *testing.T) {
	const pkg = "github.com/tmc/swiftgo/internal/coreaidelegates"
	if why, exempt := g2OpenEnforcementExemptions[pkg]; exempt {
		t.Fatalf("%s is exempt from the runtime-compat gate again: %q. It was regenerated at "+
			"27480a2 with the enforcement emitted, so a new exemption would excuse a package "+
			"that no longer needs excusing.", pkg, why)
	}
	var dir string
	for _, m := range g2Population(t) {
		if m.ImportPath == pkg {
			dir = m.Dir
			break
		}
	}
	if dir == "" {
		t.Fatalf("%s is not in the runtime-compat gate's population, so the gate says nothing "+
			"about it. Losing membership is how consolidation would drop this package without "+
			"any exemption to notice.", pkg)
	}
	failures, err := g2CheckOne(dir, pkg)
	if err != nil {
		t.Fatalf("cannot check %s for the deployment-target ordering: %v", pkg, err)
	}
	for _, f := range failures {
		t.Errorf("%s no longer enforces its recorded target before loading: %v", pkg, f)
	}
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

func readRoadmap(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(roadmapPath)
	if err != nil {
		t.Fatalf("reading the roadmap this gate enumerates from: %v", err)
	}
	return string(b)
}

var funcDecl = regexp.MustCompile(`(?m)^func (Test\w+)\(`)
var subtestName = regexp.MustCompile(`name:\s+"([^"]+)"`)

// testNamesOnDisk indexes every Test function name and every table-driven
// subtest `name:` literal in this package's test sources, so a coverage claim
// can be checked against something that exists rather than against belief.
func testNamesOnDisk(t *testing.T) map[string]bool {
	t.Helper()
	files, err := filepath.Glob("*_test.go")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) < 10 {
		t.Fatalf("globbed %d test files in this package; the index would be nearly empty and "+
			"every dangling-claim check would pass by finding nothing", len(files))
	}
	out := map[string]bool{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range funcDecl.FindAllStringSubmatch(string(b), -1) {
			out[m[1]] = true
		}
		for _, m := range subtestName.FindAllStringSubmatch(string(b), -1) {
			out[m[1]] = true
		}
	}
	if len(out) < 50 {
		t.Fatalf("indexed only %d test names from %d files; too few to be a real index", len(out), len(files))
	}
	return out
}

// testBodiesOnDisk returns the source text of every function declared in this
// package's test sources, keyed by name. It is what lets a shared-checker
// claim be checked: naming a tooth proves the tooth exists, but requiring the
// tooth and the gate to call the SAME checker function is what makes the tooth
// a measurement of that gate.
//
// Parsing ignores build tags, so a tagged file's functions are indexed whether
// or not this run builds them.
func testBodiesOnDisk(t *testing.T) map[string]string {
	t.Helper()
	files, err := filepath.Glob("*_test.go")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, path := range files {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, src, 0)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			out[fn.Name.Name] = string(src[fset.Position(fn.Pos()).Offset:fset.Position(fn.End()).Offset])
		}
	}
	if len(out) < 50 {
		t.Fatalf("indexed only %d function bodies from %d test files; too few to be a real index, "+
			"and every shared-checker join would pass or fail by finding nothing", len(out), len(files))
	}
	return out
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
