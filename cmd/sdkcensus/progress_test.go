package main

import (
	"strings"
	"testing"
	"time"
)

// TestProvenLedgerIsInternallyConsistent is the gate that keeps 378 from
// rotting unnoticed. The ledger is hand-adjudicated prose with counts, so
// nothing can check that a bucket's proof is still valid -- but a bucket
// edited without its total updated is exactly how a hand-maintained count
// drifts, and that is checkable.
func TestProvenLedgerIsInternallyConsistent(t *testing.T) {
	l, err := loadProvenLedger()
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Buckets) == 0 {
		t.Fatal("ledger has no buckets")
	}
	proven, scoped := 0, 0
	for _, b := range l.Buckets {
		if b.Name == "" {
			t.Errorf("bucket with no name: %+v", b)
		}
		if b.Proven > b.Scoped {
			t.Errorf("bucket %q: proven %d exceeds scoped %d", b.Name, b.Proven, b.Scoped)
		}
		proven += b.Proven
		scoped += b.Scoped
	}
	if proven != l.TotalProven {
		t.Errorf("buckets sum to %d proven, total_proven = %d", proven, l.TotalProven)
	}
	if scoped != l.TotalScoped {
		t.Errorf("buckets sum to %d scoped, total_scoped = %d", scoped, l.TotalScoped)
	}
	if _, err := time.Parse("2006-01-02", l.Updated); err != nil {
		t.Errorf("updated %q is not a date: %v; the report cannot age a ledger it cannot parse", l.Updated, err)
	}
	if l.Reachable == 0 {
		t.Error("ledger records no reachable denominator; its rate would be uncomputable")
	}
}

// TestProgressRefusesToPrintAcceptedAlone holds the one thing this report
// exists for. An accepted count printed without the proven count beside it
// reads as coverage, and it is not: it says a binding was emitted. The
// denominator caveat is load-bearing too -- the two rates are computed
// against different reachable counts and subtracting them is wrong.
func TestProgressRefusesToPrintAcceptedAlone(t *testing.T) {
	summary := Summary{Accepted: 3198, ReachableDenominator: 41166, ReachablePct: 7.77}
	l := provenLedger{
		Updated: "2026-09-05", Reachable: 42840, TotalProven: 378, TotalScoped: 1304,
		Buckets: []provenBucket{{Name: "pre-existing path", Proven: 102, Scoped: 174}},
	}
	got := progressReport(summary, l, time.Date(2026, 9, 21, 0, 0, 0, 0, time.UTC))
	for _, want := range []string{
		"3198", "378",
		"ceiling, not a rate",
		"unproven by\n  construction",
		"16 days old",
		"42840 reachable and today's is 41166",
		"not on one scale",
		"counts, not\n  identities",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("report is missing %q:\n%s", want, got)
		}
	}
	// The two headline lines carry different amounts of number, so their
	// trailing glosses only line up if the left column is padded to a
	// common width. Misaligned, the proven line reads as a footnote to
	// the accepted one rather than its equal.
	lines := strings.Split(got, "\n")
	a, p := lineWith(lines, "a binding exists"), lineWith(lines, "an executed differential ran")
	if a == "" || p == "" {
		t.Fatalf("report is missing a headline line:\n%s", got)
	}
	if strings.Index(a, "a binding exists") != strings.Index(p, "an executed differential ran") {
		t.Errorf("headline glosses are not aligned:\n%s\n%s", a, p)
	}
}

func lineWith(lines []string, substr string) string {
	for _, l := range lines {
		if strings.Contains(l, substr) {
			return l
		}
	}
	return ""
}
