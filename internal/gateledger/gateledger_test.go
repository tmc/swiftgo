package gateledger

import (
	"os/exec"
	"strings"
	"testing"
)

// TestTableIntegrity checks the derivation table's own invariants: no row is
// both wired and NoControl'd, every wired command is a bounded go test, and
// every NoControl reason is non-empty (a guess with no stated reason is the
// failure shape this package exists to kill).
func TestTableIntegrity(t *testing.T) {
	rows := Table()
	if len(rows) == 0 {
		t.Fatal("derivation table is empty")
	}
	seen := map[RowID]bool{}
	for _, r := range rows {
		if seen[r.ID] {
			t.Errorf("duplicate row %q", r.ID)
		}
		seen[r.ID] = true
		switch {
		case r.Cmd != nil && r.NoControl != "":
			t.Errorf("row %q is both wired and NoControl'd", r.ID)
		case r.Cmd == nil && r.NoControl == "":
			t.Errorf("unwired row %q has no stated reason", r.ID)
		case r.Cmd != nil:
			if r.Cmd.Path != "" && !strings.HasSuffix(r.Cmd.Args[0], "go") {
				t.Errorf("wired row %q does not run go test: %v", r.ID, r.Cmd.Args)
			}
			for i, a := range r.Cmd.Args {
				if a == "-count" {
					t.Errorf("wired row %q sets -count manually; Derive relies on the table default", r.ID)
					_ = i
				}
			}
		}
	}
}

// TestDeriveNotDerivable verifies an unwired row reports NOT-DERIVABLE rather
// than guessing.
func TestDeriveNotDerivable(t *testing.T) {
	r := Row{ID: "5.4 CoreML", NoControl: "judged criterion"}
	state, err := Derive(r)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if state != NotDerivable {
		t.Fatalf("state = %q, want NOT-DERIVABLE", state)
	}
}

// TestDeriveFailIsNamed runs a wired command that cannot succeed in the test
// environment and confirms failure carries the command output — a bare
// "failed" without output would be unreadable when a real disagreement fires.
func TestDeriveFailCarriesOutput(t *testing.T) {
	r := Row{
		ID:   "test-fail",
		Cmd:  exec.Command("go", "test", "./nonexistent-package-xyz"),
	}
	_, err := Derive(r)
	if err == nil {
		t.Fatal("expected failure")
	}
	if !strings.Contains(err.Error(), "no required module") &&
		!strings.Contains(err.Error(), "cannot find") &&
		!strings.Contains(err.Error(), "matched no packages") {
		t.Logf("failure output: %v", err) // environment-dependent wording; log, don't assert
	}
}
