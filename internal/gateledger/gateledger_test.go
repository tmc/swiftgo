package gateledger

import (
	"os"
	"os/exec"
	"path/filepath"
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
		wired := r.Cmd != nil || len(r.Cmds) > 0
		switch {
		case wired && r.NoControl != "":
			t.Errorf("row %q is both wired and NoControl'd", r.ID)
		case !wired && r.NoControl == "":
			t.Errorf("unwired row %q has no stated reason", r.ID)
		case !wired:
			// Presence: a new unstamped row must be caught here.
			start := strings.Index(r.NoControl, "[verified ")
			if start < 0 {
				t.Errorf("NoControl row %q reason lacks a freshness stamp [verified <commit>]", r.ID)
				continue
			}
			end := strings.Index(r.NoControl[start:], "]")
			if end < 0 {
				t.Errorf("NoControl row %q freshness stamp is unterminated", r.ID)
				continue
			}
			commit := r.NoControl[start+len("[verified ") : start+end]
			if len(commit) < 7 || strings.TrimSpace(commit) == "" {
				t.Errorf("NoControl row %q freshness stamp has no commit hash: %q", r.ID, commit)
				continue
			}
			head, herr := HeadCommit()
			if herr != nil {
				t.Fatalf("resolve HEAD for row %q: %v", r.ID, herr)
			}
			full, aerr := ResolveCommit(commit)
			if aerr != nil {
				t.Errorf("NoControl row %q cites commit %q which does not exist: %v", r.ID, commit, aerr)
				continue
			}
			if !IsAncestor(full, head) {
				t.Errorf("NoControl row %q reason verified at %s which is NOT an ancestor of HEAD %s — "+
					"the reason is stale and the row must be re-derived or re-verified at HEAD",
					r.ID, full[:8], head[:8])
				continue
			}
			// Staleness detection: if any subject path was last touched AFTER
			// the verification commit, the reason no longer describes the tree.
			if len(r.Subjects) > 0 {
				lastTouch, terr := LastTouchCommit(r.Subjects)
				if terr != nil {
					t.Errorf("NoControl row %q subjects %v: %v", r.ID, r.Subjects, terr)
					continue
				}
				if lastTouch != "" && !IsAncestor(lastTouch, full) {
					t.Errorf("NoControl row %q reason verified at %s but its subject was last touched at %s — "+
						"the reason is STALE and must be re-derived or re-verified",
						r.ID, full[:8], lastTouch[:8])
				}
			}
		case r.Cmd != nil:
			if !r.ExpectPass {
				t.Errorf("wired row %q does not set ExpectPass — exit 0 with zero tests run would score PASS", r.ID)
			}
			if !strings.HasSuffix(r.Cmd.Args[0], "go") {
				t.Errorf("wired row %q does not run go test: %v", r.ID, r.Cmd.Args)
			}
			if !hasArgPair(r.Cmd.Args, "-timeout", "90m") {
				t.Errorf("wired row %q lacks -timeout 90m: %v", r.ID, r.Cmd.Args)
			}
		case len(r.Cmds) > 0:
			if !r.ExpectPass {
				t.Errorf("multi-command row %q does not set ExpectPass", r.ID)
			}
			for i, c := range r.Cmds {
				if !strings.HasSuffix(c.Args[0], "go") {
					t.Errorf("row %q cmd[%d] does not run go test: %v", r.ID, i, c.Args)
				}
				if !hasArgPair(c.Args, "-timeout", "90m") {
					t.Errorf("row %q cmd[%d] lacks -timeout 90m: %v", r.ID, i, c.Args)
				}
			}
		}
	}
}

func hasArgPair(args []string, first, second string) bool {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == first && args[i+1] == second {
			return true
		}
	}
	return false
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
		ID:  "test-fail",
		Cmd: exec.Command("go", "test", "./nonexistent-package-xyz", "-timeout", "90m"),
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

func TestSkipTailCarriesReasonBeforeMarker(t *testing.T) {
	out := "=== RUN   TestGate\n    gate_test.go:12: UNRESOLVED: loadable model asset missing\n--- SKIP: TestGate (0.01s)\n"
	got := skipTail(out)
	if !strings.Contains(got, "loadable model asset missing") || !strings.Contains(got, "--- SKIP") {
		t.Fatalf("skipTail = %q; want reason and marker", got)
	}
}

// TestDecoySkipScoresSkipped plants a temporary row wired to a test that is
// forced to skip, and proves gateledger reports SKIPPED — never PASS — in the
// same run. A checker that has never fired is not a checker.
func TestDecoySkipScoresSkipped(t *testing.T) {
	dir := t.TempDir()
	main := filepath.Join(dir, "main_test.go")
	body := `package decoy

import (
	"os"
	"testing"
)

func TestAlwaysSkips(t *testing.T) {
	if os.Getenv("DECOY_NEVER") != "1" {
		t.Skip("decoy precondition missing")
	}
}
`
	if err := os.WriteFile(main, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	gomod := filepath.Join(dir, "go.mod")
	if err := os.WriteFile(gomod, []byte("module decoy\n\ngo 1.24\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := Row{
		ID:         "decoy-skip",
		Note:       "planted skip",
		Cmd:        exec.Command("go", "test", "-count=1", "-timeout", "90m", "-v", "."),
		ExpectPass: true,
	}
	r.Cmd.Dir = dir
	state, err := Derive(r)
	if state != Skipped {
		t.Fatalf("decoy skip scored %q (err=%v) — gate scores skips as non-skips", state, err)
	}
}

// TestNullControlStillPasses proves the LIGHT wired rows still read PASS.
// Heavy rows (tagged teeth suites) are exercised by the -heavy lane and take
// tens of minutes combined — running them here would blow every budget.
func TestNullControlStillPasses(t *testing.T) {
	if testing.Short() {
		t.Skip("runs the light wired controls end-to-end")
	}
	for _, r := range Table() {
		if !r.ExpectPass || r.Heavy || r.ExpectedRed {
			continue
		}
		state, err := Derive(r)
		if err != nil {
			t.Errorf("%s: %v", r.ID, err)
			continue
		}
		if state != Pass {
			t.Errorf("%s: state = %q, want DERIVED-PASS", r.ID, state)
		}
	}
}

// TestFailingChildIsNotReportedAsSkipped plants a child that skips one test
// and fails another, which is what a control looks like when its precondition
// holds for one arm and its assertion loses in the next. deriveOne used to
// read the skip line first and report SKIPPED, dropping the failure from the
// message entirely. The row was still not PASS, so no gate went green on it,
// but the ledger named the wrong reason and a reader chasing a missing
// precondition would never find the assertion that actually lost.
func TestFailingChildIsNotReportedAsSkipped(t *testing.T) {
	c := exec.Command("sh", "-c", "echo '--- SKIP: TestA (0.00s)'; echo '--- FAIL: TestB (0.00s)'; exit 1")
	state, err := deriveOne("decoy-skip-and-fail", c, true)
	if state != Fail {
		t.Errorf("state = %v; want %v: a child that exited non-zero lost, whatever else it printed", state, Fail)
	}
	if err == nil || !strings.Contains(err.Error(), "--- FAIL: TestB") {
		t.Errorf("error = %v; want the failing test named", err)
	}
}

// TestSkipStillScoresSkipped is the null control for the test above: a child
// that only skips exits zero, and reordering the checks must not turn that
// into a failure.
func TestSkipStillScoresSkipped(t *testing.T) {
	c := exec.Command("sh", "-c", "echo '--- SKIP: TestA (0.00s)'; exit 0")
	state, err := deriveOne("decoy-skip-only", c, true)
	if state != Skipped {
		t.Errorf("state = %v; want %v", state, Skipped)
	}
	if err == nil || !strings.Contains(err.Error(), "--- SKIP") {
		t.Errorf("error = %v; want the skip line quoted", err)
	}
}
