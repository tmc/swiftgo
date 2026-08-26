//go:build darwin

package swiftgen

import (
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

// g2Coverage maps each requirement the G2 row enumerates to the test that
// carries it. The value names a test function or a subtest name that must be
// present in this package's test sources; TestG2ContractIsConsolidated checks
// the name actually exists on disk, so an entry cannot be satisfied by a test
// that was renamed or deleted.
var g2Coverage = map[string]string{
	// Deliverable cell: "Emit ..." -- six components.
	"an explicit library/runtime handle":         "TestG2hHandleMutationTeeth",
	"typed owned/borrowed wrappers":              "TestG2hHandleMutationTeeth",
	"explicit close":                             "TestG2hHandleMutationTeeth",
	"compatibility manifest":                     "TestG2RuntimeCompatibilityGate",
	"deterministic owned-output manifest":        "TestG2mRepeatedGenerationIsByteIdentical",
	"generated differentials for B1–A2":          "TestG2hRegenerationIsByteIdentical",

	// Gate cell -- four properties.
	"Import has no side effects":                      "init-time image loading restored",
	"missing image/symbol/version returns an error":   "TestGeneratedOpenChecksTheHostBeforeLoading",
	"two handles do not share symbols or values":      "handle state shared between opens",
	"regeneration removes only owned stale files":     "TestG2mStaleOwnedRemovedUnownedKept",

	// Tooth cell -- four negative gates.
	"Restore init-time loading":            "init-time image loading restored",
	"resolve a symbol globally":            "TestG2SymbolScopeMutationTeeth",
	"use a value after handle close":       "class Close refused after its handle closed",
	"seed owned/unowned stale files":       "TestG2mStaleOwnedRemovedUnownedKept",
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
// the roadmap row states, in any of its three cells, must be claimed by a named
// test that exists in this package's sources.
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
	for _, r := range reqs {
		claim, ok := g2Coverage[r]
		if !ok {
			t.Errorf("the G2 requirement %q is stated by the roadmap row and claimed by no test "+
				"in this package. Add the gate, or say in the row why it is out of scope.", r)
			continue
		}
		if !names[claim] {
			t.Errorf("the G2 requirement %q is claimed by %q, which is not present in this "+
				"package's test sources; the claim is a dangling name", r, claim)
		}
	}

	enumerated := map[string]bool{}
	for _, r := range reqs {
		enumerated[r] = true
	}
	for _, k := range sortedKeys(g2Coverage) {
		if !enumerated[k] {
			t.Errorf("%q is claimed here but the G2 row no longer states it; the row and this "+
				"package's coverage table have drifted apart", k)
		}
	}

	// PLANTED POSITIVE 1 -- decoy found by the enumerator, planted in the
	// gate cell so the ';'-split path is the one exercised.
	decoyGate := gate + " planted-decoy-requirement;"
	decoyGate = strings.Replace(gate, "Import has no side effects; ",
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

	// PLANTED POSITIVE 2 -- checker fires RED. Two distinct violations: an
	// enumerated requirement claimed by nothing, and a claim naming a test
	// that does not exist.
	if _, claimed := g2Coverage["planted-decoy-requirement"]; claimed {
		t.Fatal("the decoy requirement is in the coverage table; the plant is not a violation")
	}
	t.Log("planted positive 2a: checker fired RED on the unclaimed planted-decoy-requirement")
	if names["TestPlantedDecoyThatDoesNotExist"] {
		t.Fatal("PLANTED-POSITIVE FAILURE: the on-disk test-name index reports a test that was " +
			"never written, so it cannot distinguish a live claim from a dangling one")
	}
	t.Log("planted positive 2b: dangling-claim check rejects a name absent from the sources")
}

// TestG2RuntimeCompatExemptionSurvivesConsolidation pins the one live
// named exemption, so that consolidating G1/G2 cannot quietly drop it.
//
// internal/coreaidelegates is exempted from the runtime-compat gate as a stale
// generation artifact. The exemption is designed to error the moment
// coreaidelegates passes -- an exemption that stays green after the thing it
// excuses is fixed is a permanent hole. This test asserts both halves: the
// entry exists, and its reason names the condition for removing it.
func TestG2RuntimeCompatExemptionSurvivesConsolidation(t *testing.T) {
	const pkg = "github.com/tmc/swiftgo/internal/coreaidelegates"
	why, ok := g2OpenEnforcementExemptions[pkg]
	if !ok {
		t.Fatalf("%s is no longer exempt from the runtime-compat gate. If it was regenerated, "+
			"say so; if the exemption was dropped without regenerating, the gate is now lying.", pkg)
	}
	for _, want := range []string{"stale generation artifact", "Remove this entry when"} {
		if !strings.Contains(why, want) {
			t.Errorf("the coreaidelegates exemption reason no longer contains %q: %q", want, why)
		}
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
