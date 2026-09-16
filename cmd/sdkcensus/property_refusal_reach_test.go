package main

import (
	"encoding/json"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// A refusal clause the property path can return is not the same thing as a
// refusal clause anything reaches. Three of the sixteen clauses in
// propertyRefusalSites are what this host's SDK prints; rules were written
// from those three and reported as a table for all sixteen, which is the
// defect 0fba6cd4 fixed. This gate measures the other half of that fact: for
// each clause, whether a declaration reaches it, derived from a live walk
// rather than from reading the branch above it.
//
// Two populations are measured, and the difference between them is the whole
// point. The SDK census is this host's. The swiftfixture ledger is a corpus
// built to exercise shapes the SDK happens not to contain, so a clause absent
// from the first and present in the second is demonstrably reachable and
// merely unreached here.
//
// What this gate does NOT report is a clause nothing can reach. Absence from
// two populations is not proof that no input exists; it is absence from two
// populations. The third bucket is named "unobserved" for that reason, and
// nothing is deleted on the strength of it.

// refusalClauseText resolves a fragment of propertyRefusalSites to the text a
// reason would contain. A quoted literal is its own text; an identifier is
// resolved to its constant, the same way TestPropertyRefusalClausesAreClassified
// resolves one.
func refusalClauseText(t *testing.T, fragment, sources string) (string, bool) {
	t.Helper()
	if fragment == "reason" {
		// ownedGetterSymbol's relay. Its three literals are clauses of
		// their own in this table already, so it has no text to match.
		return "", false
	}
	if strings.HasPrefix(fragment, `"`) {
		text, err := strconv.Unquote(fragment)
		if err != nil {
			t.Fatalf("unquote %s: %v", fragment, err)
		}
		return text, true
	}
	m := constAssignment(fragment).FindStringSubmatch(sources)
	if m == nil {
		t.Fatalf("%s is returned as a refusal but its value is not declared in the sources this gate reads", fragment)
	}
	text, err := strconv.Unquote(m[1])
	if err != nil {
		t.Fatalf("%s = %s: %v", fragment, m[1], err)
	}
	return text, true
}

// longestLiteral returns the longest quoted run of a Go expression, which for
// a composed refusal sentence is the fixed part a census row would contain.
// An expression whose only literal is the shared "owned value property: "
// prefix has no text of its own and returns "".
func longestLiteral(expr string) string {
	best := ""
	for _, m := range regexp.MustCompile(`"(?:[^"\\]|\\.)*"`).FindAllString(expr, -1) {
		text, err := strconv.Unquote(m)
		if err != nil {
			continue
		}
		if text == "owned value property: " {
			continue
		}
		if len(text) > len(best) {
			best = text
		}
	}
	return best
}

// ledgerReasons reads the reason histogram of the swiftfixture ledger, the
// second measured population.
func ledgerReasons(t *testing.T) map[string]int {
	t.Helper()
	var ledger struct {
		Total     int            `json:"total"`
		Histogram map[string]int `json:"reason_histogram"`
	}
	if err := json.Unmarshal([]byte(readRepoFile(t, "../../swiftgen/testdata/swiftfixture.ledger.json")), &ledger); err != nil {
		t.Fatalf("decode swiftfixture ledger: %v", err)
	}
	if len(ledger.Histogram) == 0 {
		t.Fatal("the swiftfixture ledger carries no reason histogram; this gate would report its whole population unreached")
	}
	return ledger.Histogram
}

// TestPropertyRefusalClauseReach reports which refusal clauses anything
// reaches. It asserts almost nothing on purpose: bucket membership is a
// property of the SDK on the machine running it, and pinning it here would
// redden on a host whose SDK is merely different. What it does assert is that
// it looked at something.
func TestPropertyRefusalClauseReach(t *testing.T) {
	sources := readRepoFile(t, "../../swiftgen/bind_member.go") + readRepoFile(t, "../../swiftgen/valuechain.go")

	clauses := map[string]string{} // fragment -> text to look for
	for fragment := range propertyRefusalSites {
		if text, ok := refusalClauseText(t, fragment, sources); ok {
			clauses[fragment] = text
		}
	}
	// The composed half of the population. Rule 89 matched a sentence built
	// here, not one propertyBindingRefusal returns, which is why the first
	// version of this pass could not have found it: it measured the relayed
	// clauses only. The text to look for is the longest literal run of the
	// return expression, derived rather than transcribed.
	for expr := range ownedValueComposed {
		if text := longestLiteral(expr); text != "" {
			clauses[expr] = text
		}
	}
	if len(clauses) == 0 {
		t.Fatal("no clause text resolved; this gate is measuring nothing")
	}

	census, err := partitionCensus()
	if err != nil {
		t.Fatalf("census: %v", err)
	}

	// Vacuity guards. A walk of nothing reaches no clause and would report
	// every one of them unobserved, which reads exactly like a finding.
	if census.Summary.TotalFrameworks < 100 {
		t.Fatalf("census walked %d frameworks, want at least 100: this run is not the SDK", census.Summary.TotalFrameworks)
	}
	if len(census.Details) < 40000 {
		t.Fatalf("census produced %d detail rows, want at least 40000: this run is not the SDK", len(census.Details))
	}

	histogram := ledgerReasons(t)

	sdkHits := map[string]int{}
	sdkExample := map[string]string{}
	for _, row := range census.Details {
		if row.Reason == "" {
			continue
		}
		for fragment, text := range clauses {
			if strings.Contains(row.Reason, text) {
				sdkHits[fragment]++
				if sdkExample[fragment] == "" {
					sdkExample[fragment] = row.Framework + " " + row.Name + ": " + row.Reason
				}
			}
		}
	}

	fixtureHits := map[string]int{}
	fixtureExample := map[string]string{}
	joinedReasons := 0
	for reason, n := range histogram {
		matched := false
		for fragment, text := range clauses {
			if strings.Contains(reason, text) {
				matched = true
				fixtureHits[fragment] += n
				if fixtureExample[fragment] == "" {
					fixtureExample[fragment] = reason
				}
			}
		}
		if matched {
			joinedReasons++
		}
	}

	var reached, fixtureOnly, unobserved []string
	for fragment := range clauses {
		switch {
		case sdkHits[fragment] > 0:
			reached = append(reached, fragment)
		case fixtureHits[fragment] > 0:
			fixtureOnly = append(fixtureOnly, fragment)
		default:
			unobserved = append(unobserved, fragment)
		}
	}
	sort.Strings(reached)
	sort.Strings(fixtureOnly)
	sort.Strings(unobserved)

	t.Logf("populations: %d SDK declarations over %d frameworks, %d distinct fixture reasons; %d clauses measured",
		len(census.Details), census.Summary.TotalFrameworks, len(histogram), len(clauses))

	// Whether the second population can be joined at all. An empty middle
	// bucket has two explanations that look identical from the counts: a
	// corpus that genuinely exercises none of these clauses, and a corpus
	// keyed so differently that no clause could ever match it. This number
	// tells them apart, and without it "0 fixture-only" is true under both.
	t.Logf("fixture join: %d of %d fixture reasons matched a measured clause", joinedReasons, len(histogram))
	if joinedReasons == 0 {
		t.Logf("the fixture join is VACUOUS: the ledger keys its reasons by a classifier prefix of its own " +
			"(\"accessor-coroutine: \", \"actor-isolated: \" and the like) and spells the clauses differently, " +
			"so no clause can match it. Read the result as TWO buckets -- reached here, and unobserved here -- " +
			"with the fixture population unjoinable rather than merely silent. The empty middle bucket below is " +
			"an artifact of that keying, not a fact about reachability.")
	}

	t.Logf("reached by the SDK on this host: %d of %d", len(reached), len(clauses))
	for _, fragment := range reached {
		t.Logf("  %-56s %6d rows  e.g. %s", fragment, sdkHits[fragment], sdkExample[fragment])
	}
	t.Logf("unreached here, reached by the swiftfixture corpus: %d (meaningless while the join is vacuous)", len(fixtureOnly))
	for _, fragment := range fixtureOnly {
		t.Logf("  %-56s %6d rows  e.g. %s", fragment, fixtureHits[fragment], fixtureExample[fragment])
	}
	t.Logf("unobserved in either population: %d (unobserved is not unreachable)", len(unobserved))
	for _, fragment := range unobserved {
		t.Logf("  %s", fragment)
	}

	// The one substantive assertion: if no clause is reached at all, the
	// property path is not being exercised and every number above is noise.
	if len(reached) == 0 {
		t.Fatalf("no property refusal clause was reached by %d declarations; this gate is not measuring the property path",
			len(census.Details))
	}
	if len(reached)+len(fixtureOnly)+len(unobserved) != len(clauses) {
		t.Fatalf("bucketed %d+%d+%d clauses of %d", len(reached), len(fixtureOnly), len(unobserved), len(clauses))
	}
}
