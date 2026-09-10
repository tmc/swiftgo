package swiftuiprobe

import (
	"bytes"
	"fmt"
	"sort"
	"strings"
)

// Accounting for the Q2R matched-field children.
//
// The Q2R children each run one variant of the registrar-route experiment and
// report a marker on stderr. The parent has to turn a pile of child output into
// a table, and the table is the whole result: the preregistered predictions are
// evaluated against it in the record rather than enforced by the run. That puts
// two obligations on this code that a green test cannot supply by itself.
//
// First, every declared variant has to appear exactly once. The previous
// version of the table hard-coded its own row count, and the count disagreed
// with the declared list, so a complete run reported itself incomplete and an
// incomplete run could not be distinguished from a complete one.
//
// Second, a child that crashed, failed to build, timed out or exited without
// saying anything has screened nothing. It is not a negative result and it
// cannot pay for a prediction in either direction. It is recorded as
// q2rUnscreened, with the raw child output kept, and it is never folded into a
// semantic bucket.

// q2rOutcome is what a single child run established.
type q2rOutcome int

const (
	// q2rUnscreened is the zero value on purpose: an outcome nobody has
	// classified has screened nothing.
	q2rUnscreened q2rOutcome = iota
	q2rUpdated               // the render moved, marker "<variant> active"
	q2rStayed                // the render stayed put, marker "<variant> red"
	q2rMoved                 // a no-update tooth moved anyway: the tooth went red
)

func (o q2rOutcome) String() string {
	switch o {
	case q2rUpdated:
		return "UPDATED"
	case q2rStayed:
		return "STAYED"
	case q2rMoved:
		return "MOVED-ANYWAY"
	}
	return "UNSCREENED"
}

// screened reports whether the outcome says anything about the experiment.
func (o q2rOutcome) screened() bool { return o != q2rUnscreened }

// q2rSemanticControls are the variants whose outcome carries semantic weight:
// each mutates the keypath object into a shape the runtime itself produces, or
// leaves it alone, so a definite outcome is a statement about the route.
//
// Everything else is a diagnostic invalid-layout probe. Zeroing a word or
// shifting the encoded offset builds an object no compiler emits; such a probe
// can trap in Swift teardown, and whether it renders is evidence about the
// layout, never a kill or a qualification. z4 and poison have both trapped
// historically, which is exactly why they are on this side of the line.
var q2rSemanticControls = map[string]bool{
	"orig":        true,
	"zerowitness": true,
	"clone":       true,
	"assembled":   true,
	"suppress":    true,
}

// classifyQ2RChild reads one child's combined output and exit error.
//
// The marker is variant-scoped so a stray marker from another variant in the
// same buffer cannot be read as this variant's answer. Build failure, timeout,
// crash and silence all land on q2rUnscreened with the reason kept; only the
// child's own two markers, its moved-anyway report, and the one assertion it
// makes about the render produce a screened outcome.
func classifyQ2RChild(variant string, out []byte, err error) (q2rOutcome, string) {
	has := func(s string) bool { return bytes.Contains(out, []byte(s)) }
	marker := func(word string) bool { return has("swiftgo Q2R " + variant + " " + word) }

	if err == nil {
		switch {
		case marker("active"):
			return q2rUpdated, "child reported active"
		case marker("red"):
			return q2rStayed, "child reported red"
		}
		return q2rUnscreened, "child exited 0 without a " + variant + " marker"
	}
	switch {
	case marker("moved-anyway"):
		return q2rMoved, "no-update tooth rendered anyway"
	case has("[build failed]") || has("build failed"):
		return q2rUnscreened, "child did not build"
	case has("test timed out") || has("exceeded the outer deadline"):
		return q2rUnscreened, "child timed out"
	case has("signal SIGSEGV") || has("signal SIGBUS") || has("signal SIGABRT") ||
		has("fatal error:") || has("panic:"):
		return q2rUnscreened, "child crashed"
	case has("did not rerender the persistent host"):
		return q2rStayed, "child asserted the render did not move"
	}
	return q2rUnscreened, "child failed before reporting a marker"
}

// q2rRow is one variant's entry in the table.
type q2rRow struct {
	variant  string
	outcome  q2rOutcome
	reason   string
	evidence []byte // raw child output, kept whatever the outcome
}

// q2rTable accumulates rows against a declared variant list.
type q2rTable struct {
	declared []string
	rows     []q2rRow
}

func newQ2RTable(declared []string) *q2rTable {
	return &q2rTable{declared: append([]string(nil), declared...)}
}

// add classifies one child run and records it.
func (tb *q2rTable) add(variant string, out []byte, err error) {
	o, reason := classifyQ2RChild(variant, out, err)
	tb.rows = append(tb.rows, q2rRow{variant: variant, outcome: o, reason: reason, evidence: out})
}

// audit reports whether the table accounts for the declared list exactly: one
// row per declared variant, no duplicates, nothing undeclared. The expected set
// is the declared list itself, so adding a variant to the run cannot leave a
// count behind.
func (tb *q2rTable) audit() error {
	seen := map[string]int{}
	for _, r := range tb.rows {
		seen[r.variant]++
	}
	var missing, dup, extra []string
	want := map[string]bool{}
	for _, v := range tb.declared {
		want[v] = true
		switch seen[v] {
		case 0:
			missing = append(missing, v)
		case 1:
		default:
			dup = append(dup, fmt.Sprintf("%s×%d", v, seen[v]))
		}
	}
	for v := range seen {
		if !want[v] {
			extra = append(extra, v)
		}
	}
	sort.Strings(extra)
	var problems []string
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
func (tb *q2rTable) row(variant string) (q2rRow, bool) {
	for _, r := range tb.rows {
		if r.variant == variant {
			return r, true
		}
	}
	return q2rRow{}, false
}

// outcome returns a variant's outcome, or q2rUnscreened if it has no row.
func (tb *q2rTable) outcome(variant string) q2rOutcome {
	r, ok := tb.row(variant)
	if !ok {
		return q2rUnscreened
	}
	return r.outcome
}

// unscreened returns the rows that screened nothing, in run order.
func (tb *q2rTable) unscreened() []q2rRow {
	var out []q2rRow
	for _, r := range tb.rows {
		if !r.outcome.screened() {
			out = append(out, r)
		}
	}
	return out
}

// report renders the table as log lines, with the semantic controls and the
// diagnostic invalid-layout probes on separate lines so a probe's outcome is
// never read as a result about the route.
func (tb *q2rTable) report() []string {
	var controls, probes []string
	for _, r := range tb.rows {
		cell := r.variant + "=" + r.outcome.String()
		if !r.outcome.screened() {
			cell += "(" + r.reason + ")"
		}
		if q2rSemanticControls[r.variant] {
			controls = append(controls, cell)
		} else {
			probes = append(probes, cell)
		}
	}
	lines := []string{
		fmt.Sprintf("q2r accounting: %d declared, %d rows, %d unscreened",
			len(tb.declared), len(tb.rows), len(tb.unscreened())),
	}
	if len(controls) > 0 {
		lines = append(lines, "q2r semantic controls: "+strings.Join(controls, " "))
	}
	if len(probes) > 0 {
		lines = append(lines, "q2r diagnostic invalid-layout probes (no semantic credit): "+
			strings.Join(probes, " "))
	}
	return lines
}
