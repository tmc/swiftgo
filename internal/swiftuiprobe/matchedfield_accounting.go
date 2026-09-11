package swiftuiprobe

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"sort"
	"strings"
)

// Accounting for the Q2R matched-field children.
//
// The Q2R children each run one variant of the registrar-route experiment and
// report a marker on stderr. The parent has to turn a pile of child output into
// a table, and the table is the whole result: the preregistered predictions are
// evaluated against it in the record rather than enforced by the run. That puts
// three obligations on this code that a green test cannot supply by itself.
//
// First, every declared variant has to appear exactly once, and the declaration
// itself has to be a set. The previous version of the table hard-coded its own
// row count, and the count disagreed with the declared list, so a complete run
// reported itself incomplete and an incomplete run could not be distinguished
// from a complete one.
//
// Second, failure evidence dominates. A child that crashed, failed to build,
// timed out, was killed by a signal or exited with a status nobody predicted
// has screened nothing, whatever it printed on its way out: a marker followed
// by a panic is a panic. Such a run is recorded as matchedUnscreened, with the raw
// child output kept, and is never folded into a semantic bucket.
//
// Third, the observation has to be exact. The marker is a whole line, scoped to
// the requested variant, and it has to be the only marker in the buffer; a
// buffer carrying both "active" and "red", or "active-ish", has not made one
// observation and is not read as though it had.

// matchedOutcome is what a single child run established.
type matchedOutcome int

const (
	// matchedUnscreened is the zero value on purpose: an outcome nobody has
	// classified has screened nothing.
	matchedUnscreened matchedOutcome = iota
	matchedUpdated                   // the render moved, marker "<variant> active"
	matchedStayed                    // the render stayed put, marker "<variant> red"
	matchedMoved                     // a no-update tooth moved anyway: the tooth went red
)

func (o matchedOutcome) String() string {
	switch o {
	case matchedUpdated:
		return "UPDATED"
	case matchedStayed:
		return "STAYED"
	case matchedMoved:
		return "MOVED-ANYWAY"
	}
	return "UNSCREENED"
}

// screened reports whether the outcome says anything about the experiment.
func (o matchedOutcome) screened() bool { return o != matchedUnscreened }

// matchedSemanticBaselines are the variants that call willSet/didSet the way the
// compiler emits the call: orig passes the compiled keypath and the compiled
// conformance witness, and suppress makes no call at all. Their outcome is a
// statement about the route.
//
// Nothing else on this list is that. zerowitness passes 0 into the required
// conformance slot, which is not a call the runtime produces however untouched
// the keypath is, so it sits with the diagnostic probes.
var matchedSemanticBaselines = map[string]bool{
	"orig":     true,
	"suppress": true,
}

// matchedExperimentalConstructions copy or hand-build the keypath object. Whether
// such an object is one the runtime would accept is the question the experiment
// asks; it is not an assumption this table gets to make. Their outcomes are
// reported on their own line and stay experimental until the contract has
// evidence of its own.
var matchedExperimentalConstructions = map[string]bool{
	"clone":     true,
	"assembled": true,
}

// Everything else -- zerowitness, zN, ptronly, lowonly, metaswap, poison,
// poisondisc, empty -- is a diagnostic invalid-layout probe. Zeroing a word,
// shifting the encoded offset or blanking the witness builds a call no compiler
// emits; such a probe can trap in Swift teardown, and whether it renders is
// evidence about the layout, never a kill or a qualification. z4 and poison
// have both trapped historically, which is exactly why they are on that side of
// the line.

// matchedStatus is how a child process terminated, as far as the parent can tell.
// A non-nil error from exec is not by itself an ordinary exit 1: a signal, a
// deadline kill and a binary that never started all arrive the same way.
type matchedStatus struct {
	exited bool   // the process ran and exited with a code
	code   int    // that code, meaningful only when exited
	detail string // why there is no code, when there is none
}

// matchedStatusOf normalizes the error an exec'd child returns.
func matchedStatusOf(err error) matchedStatus {
	if err == nil {
		return matchedStatus{exited: true}
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if code := ee.ExitCode(); code >= 0 {
			return matchedStatus{exited: true, code: code}
		}
		return matchedStatus{detail: "child was killed by a signal (" + ee.String() + ")"}
	}
	return matchedStatus{detail: "child did not run to completion: " + err.Error()}
}

// matchedMarkerWords are the only three things a child says about itself.
var matchedMarkerWords = []string{"active", "red", "moved-anyway"}

// matchedMarker returns the single marker word the buffer states for variant.
// Lines are matched whole, so "active-ish" is not "active", and the marker must
// name this variant. A buffer stating more than one distinct word has not made
// one observation and returns a reason instead.
func matchedMarker(out []byte, variant string) (word, conflict string) {
	seen := map[string]bool{}
	for _, line := range bytes.Split(out, []byte("\n")) {
		s := strings.TrimRight(string(line), "\r")
		for _, w := range matchedMarkerWords {
			if s == "swiftgo Q2R "+variant+" "+w {
				seen[w] = true
			}
		}
	}
	switch len(seen) {
	case 0:
		return "", ""
	case 1:
		for w := range seen {
			return w, ""
		}
	}
	var words []string
	for w := range seen {
		words = append(words, w)
	}
	sort.Strings(words)
	return "", "child stated conflicting markers: " + strings.Join(words, "+")
}

// matchedFailureEvidence reports why the run screened nothing, or "" if the output
// carries no such evidence. It is consulted before any marker.
func matchedFailureEvidence(out []byte) string {
	has := func(s string) bool { return bytes.Contains(out, []byte(s)) }
	switch {
	case has("[build failed]") || has("build failed"):
		return "child did not build"
	case has("test timed out") || has("exceeded the outer deadline"):
		return "child timed out"
	case has("signal SIGSEGV") || has("signal SIGBUS") || has("signal SIGABRT") ||
		has("signal SIGILL") || has("fatal error:") || has("panic:"):
		return "child crashed"
	}
	return ""
}

// matchedAssertedNoRerender reports whether the child's own assertion says this
// variant's render did not move. The message is scoped to the requested variant
// and to the test that makes it, so another variant's failure text, or the same
// sentence from some other test, is not read as this row's answer.
func matchedAssertedNoRerender(out []byte, variant string) bool {
	return bytes.Contains(out, []byte("--- FAIL: TestQ2RegistrarRouteControl")) &&
		bytes.Contains(out, []byte("variant "+variant+" did not rerender the persistent host"))
}

// classifyMatchedChild reads one child's combined output and normalized status.
func classifyMatchedChild(variant string, out []byte, st matchedStatus) (matchedOutcome, string) {
	// Failure evidence dominates the markers. A child that printed "active"
	// and then panicked has screened nothing.
	if reason := matchedFailureEvidence(out); reason != "" {
		return matchedUnscreened, reason
	}
	if !st.exited {
		return matchedUnscreened, st.detail
	}
	if st.code != 0 && st.code != 1 {
		return matchedUnscreened, fmt.Sprintf("child exited with unpredicted status %d", st.code)
	}
	word, conflict := matchedMarker(out, variant)
	if conflict != "" {
		return matchedUnscreened, conflict
	}
	// A marker means what it means only at the exit status the child pairs it
	// with: active and red exit 0, moved-anyway exits 1.
	switch word {
	case "active", "red":
		if st.code != 0 {
			return matchedUnscreened, fmt.Sprintf("%s marker at exit status %d", word, st.code)
		}
		if word == "active" {
			return matchedUpdated, "child reported active"
		}
		return matchedStayed, "child reported red"
	case "moved-anyway":
		if st.code != 1 {
			return matchedUnscreened, fmt.Sprintf("moved-anyway marker at exit status %d", st.code)
		}
		return matchedMoved, "no-update tooth rendered anyway"
	}
	if st.code == 0 {
		return matchedUnscreened, "child exited 0 without a " + variant + " marker"
	}
	if matchedAssertedNoRerender(out, variant) {
		return matchedStayed, "child asserted the render did not move"
	}
	return matchedUnscreened, "child failed before reporting a marker"
}

// matchedRow is one variant's entry in the table.
type matchedRow struct {
	variant  string
	outcome  matchedOutcome
	reason   string
	evidence []byte // raw child output, kept whatever the outcome
}

// matchedTable accumulates rows against a declared variant list.
type matchedTable struct {
	declared []string
	rows     []matchedRow
}

func newMatchedTable(declared []string) *matchedTable {
	return &matchedTable{declared: append([]string(nil), declared...)}
}

// add classifies one child run and records it.
func (tb *matchedTable) add(variant string, out []byte, st matchedStatus) {
	o, reason := classifyMatchedChild(variant, out, st)
	tb.rows = append(tb.rows, matchedRow{variant: variant, outcome: o, reason: reason, evidence: out})
}

// audit reports whether the table accounts for the declared list exactly: the
// declaration is a set, there is one row per declared variant, and nothing
// undeclared was run. The expected rows are the declared list itself, so adding
// a variant to the run cannot leave a count behind.
//
// A repeated declaration is a distinct fault from a repeated run: two visits to
// the same declared name each find one row and each are satisfied, which is how
// a nine-variant experiment can declare ten names and audit clean.
func (tb *matchedTable) audit() error {
	declaredCount := map[string]int{}
	for _, v := range tb.declared {
		declaredCount[v]++
	}
	seen := map[string]int{}
	for _, r := range tb.rows {
		seen[r.variant]++
	}
	var names []string
	for v := range declaredCount {
		names = append(names, v)
	}
	sort.Strings(names)
	var redeclared, missing, dup, extra []string
	for _, v := range names {
		if n := declaredCount[v]; n > 1 {
			redeclared = append(redeclared, fmt.Sprintf("%s×%d", v, n))
			continue
		}
		switch seen[v] {
		case 0:
			missing = append(missing, v)
		case 1:
		default:
			dup = append(dup, fmt.Sprintf("%s×%d", v, seen[v]))
		}
	}
	for v := range seen {
		if _, ok := declaredCount[v]; !ok {
			extra = append(extra, v)
		}
	}
	sort.Strings(extra)
	var problems []string
	if len(redeclared) > 0 {
		problems = append(problems, "redeclared "+strings.Join(redeclared, ","))
	}
	if len(missing) > 0 {
		problems = append(problems, "missing "+strings.Join(missing, ","))
	}
	if len(dup) > 0 {
		problems = append(problems, "duplicate "+strings.Join(dup, ","))
	}
	if len(extra) > 0 {
		problems = append(problems, "undeclared "+strings.Join(extra, ","))
	}
	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("%d declared, %d rows: %s", len(tb.declared), len(tb.rows), strings.Join(problems, "; "))
}

// row returns the recorded row for a variant.
func (tb *matchedTable) row(variant string) (matchedRow, bool) {
	for _, r := range tb.rows {
		if r.variant == variant {
			return r, true
		}
	}
	return matchedRow{}, false
}

// outcome returns a variant's outcome, or matchedUnscreened if it has no row.
func (tb *matchedTable) outcome(variant string) matchedOutcome {
	r, ok := tb.row(variant)
	if !ok {
		return matchedUnscreened
	}
	return r.outcome
}

// unscreened returns the rows that screened nothing, in run order.
func (tb *matchedTable) unscreened() []matchedRow {
	var out []matchedRow
	for _, r := range tb.rows {
		if !r.outcome.screened() {
			out = append(out, r)
		}
	}
	return out
}

// report renders the table as log lines, with the semantic baselines, the
// experimental keypath constructions and the diagnostic invalid-layout probes
// each on their own line, so a probe's outcome is never read as a result about
// the route and a construction's outcome is never read as a settled one.
func (tb *matchedTable) report() []string {
	var baselines, constructions, probes []string
	for _, r := range tb.rows {
		cell := r.variant + "=" + r.outcome.String()
		if !r.outcome.screened() {
			cell += "(" + r.reason + ")"
		}
		switch {
		case matchedSemanticBaselines[r.variant]:
			baselines = append(baselines, cell)
		case matchedExperimentalConstructions[r.variant]:
			constructions = append(constructions, cell)
		default:
			probes = append(probes, cell)
		}
	}
	lines := []string{
		fmt.Sprintf("q2r accounting: %d declared, %d rows, %d unscreened",
			len(tb.declared), len(tb.rows), len(tb.unscreened())),
	}
	if len(baselines) > 0 {
		lines = append(lines, "q2r semantic baselines: "+strings.Join(baselines, " "))
	}
	if len(constructions) > 0 {
		lines = append(lines, "q2r experimental keypath constructions (unqualified): "+
			strings.Join(constructions, " "))
	}
	if len(probes) > 0 {
		lines = append(lines, "q2r diagnostic invalid-layout probes (no semantic credit): "+
			strings.Join(probes, " "))
	}
	return lines
}
