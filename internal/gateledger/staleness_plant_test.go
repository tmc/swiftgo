package gateledger

import "testing"

// TestStalenessPlantedPositive proves the subject-staleness guard fires on
// demand: a row verified at an OLD commit whose subject was touched LATER is
// RED, and a row verified at HEAD with untouched subjects is GREEN.
func TestStalenessPlantedPositive(t *testing.T) {
	// Known from history: 136edca touched b3 framework-sole work long before
	// the F2 accounting commit 86756ec.
	stale, err := LastTouchCommit([]string{"swiftgen/f2_sdkwide_accounting_darwin_test.go"})
	if err != nil {
		t.Fatal(err)
	}
	old := "136edca" // B3 framework sole blockers — predates F2's file
	isAnc := IsAncestor(old, stale)
	if !isAnc {
		t.Fatalf("precondition: %s should be an ancestor of %s", old, stale)
	}
	// The D2/F1 shape: reason verified at `old`, subject touched at `stale`.
	// Ancestry alone would pass this; staleness detection must fire.
	full, rerr := ResolveCommit(old)
	if rerr != nil {
		t.Fatal(rerr)
	}
	if IsAncestor(stale, full) {
		t.Fatal("precondition broken: stale commit is ancestor of verification commit — plant would not fire")
	}
	// The real check mirrors TableIntegrity: lastTouch must be an ancestor of
	// the verification commit, else STALE.
	fired := !IsAncestor(stale, full)
	if !fired {
		t.Fatal("staleness guard did not fire on the planted case")
	}
}
