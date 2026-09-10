package swiftuiprobe

import (
	"errors"
	"strings"
	"testing"
)

// exitErr stands in for the *exec.ExitError a failing child returns. Only its
// non-nilness is read, so the concrete type does not matter.
var exitErr = errors.New("exit status 1")

// q2rLocalizationVariants is the list the tagged localization run declares. It
// lives here as well so the accounting is exercised at its real width on every
// ordinary go test, not only under the swiftuioracle tag.
var q2rLocalizationVariants = []string{
	"clone", "z4", "z5", "z6", "z7", "ptronly", "lowonly", "metaswap", "suppress", "poison",
}

// TestClassifyQ2RChild plants one child output of every shape the parent has to
// tell apart. The two that matter most are the last two: a child that exits 0
// having said nothing, and a child whose buffer carries some other variant's
// marker, both of which an unscoped "did it print active" check reads as a real
// answer.
func TestClassifyQ2RChild(t *testing.T) {
	tests := []struct {
		name    string
		variant string
		out     string
		err     error
		want    q2rOutcome
		reason  string
	}{
		{"clean success", "clone", "swiftgo Q2R clone active\n", nil, q2rUpdated, "reported active"},
		{"clean red", "suppress", "swiftgo Q2R suppress red\n", nil, q2rStayed, "reported red"},
		{"tooth moved anyway", "poison", "swiftgo Q2R poison moved-anyway\n", exitErr, q2rMoved, "rendered anyway"},
		{
			"ordinary assertion failure", "z5",
			"--- FAIL: TestQ2RegistrarRouteControl\n    variant z5 did not rerender the persistent host (before=8 after=8 bytes)\nFAIL\n",
			exitErr, q2rStayed, "asserted the render did not move",
		},
		{
			"build failure", "z4",
			"# github.com/tmc/swiftgo/internal/swiftuiprobe\n./t41.go:9:2: undefined: nope\nFAIL\tswiftuiprobe [build failed]\n",
			exitErr, q2rUnscreened, "did not build",
		},
		{
			"timeout", "z6",
			"panic: test timed out after 2m0s\n\ngoroutine 1 [running]:\n",
			exitErr, q2rUnscreened, "timed out",
		},
		{
			"crash", "z7",
			"SIGSEGV: segmentation violation\n[signal SIGSEGV: segmentation violation code=0x1 addr=0x0]\n",
			exitErr, q2rUnscreened, "crashed",
		},
		{"silent exit", "metaswap", "", nil, q2rUnscreened, "without a metaswap marker"},
		{"another variant's marker", "z4", "swiftgo Q2R clone active\n", nil, q2rUnscreened, "without a z4 marker"},
		{"failed before reporting", "lowonly", "--- FAIL: TestQ2RegistrarRouteControl\n    dlopen libSystem: no\n", exitErr, q2rUnscreened, "before reporting"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, reason := classifyQ2RChild(tt.variant, []byte(tt.out), tt.err)
			if got != tt.want {
				t.Fatalf("outcome = %v, want %v (reason %q)", got, tt.want, reason)
			}
			if !strings.Contains(reason, tt.reason) {
				t.Fatalf("reason = %q, want it to mention %q", reason, tt.reason)
			}
			if got.screened() != (tt.want != q2rUnscreened) {
				t.Fatalf("screened() = %v for %v", got.screened(), got)
			}
		})
	}
}

// planted builds a table over the declared list, giving each variant a clean
// child output for the outcome named in outcomes; a variant absent from the map
// gets a clean "active".
func planted(t *testing.T, declared []string, outcomes map[string]string) *q2rTable {
	t.Helper()
	tb := newQ2RTable(declared)
	for _, v := range declared {
		word := outcomes[v]
		if word == "" {
			word = "active"
		}
		var err error
		if word != "active" && word != "red" {
			err = exitErr
		}
		tb.add(v, []byte("swiftgo Q2R "+v+" "+word+"\n"), err)
	}
	return tb
}

// TestQ2RTableAccountsForEveryDeclaredVariant is the tooth for the bug this
// file exists to fix: the expected row count is the declared list, so a run
// that reports all ten rows audits clean and one that drops, doubles or invents
// a row does not.
func TestQ2RTableAccountsForEveryDeclaredVariant(t *testing.T) {
	if len(q2rLocalizationVariants) != 10 {
		t.Fatalf("declared list is %d variants; the planted controls below assume ten", len(q2rLocalizationVariants))
	}
	tb := planted(t, q2rLocalizationVariants, nil)
	if err := tb.audit(); err != nil {
		t.Fatalf("complete ten-row table failed its audit: %v", err)
	}

	short := newQ2RTable(q2rLocalizationVariants)
	for _, v := range q2rLocalizationVariants[:9] {
		short.add(v, []byte("swiftgo Q2R "+v+" active\n"), nil)
	}
	err := short.audit()
	if err == nil || !strings.Contains(err.Error(), "missing poison") {
		t.Fatalf("nine-row table audited as %v, want a missing-poison failure", err)
	}

	dup := planted(t, q2rLocalizationVariants, nil)
	dup.add("clone", []byte("swiftgo Q2R clone active\n"), nil)
	if err := dup.audit(); err == nil || !strings.Contains(err.Error(), "duplicate clone×2") {
		t.Fatalf("duplicated row audited as %v, want a duplicate failure", err)
	}

	extra := planted(t, q2rLocalizationVariants, nil)
	extra.add("empty", []byte("swiftgo Q2R empty active\n"), nil)
	if err := extra.audit(); err == nil || !strings.Contains(err.Error(), "undeclared empty") {
		t.Fatalf("undeclared row audited as %v, want an undeclared failure", err)
	}
}

// TestQ2RTableSeparatesProbesFromControls requires the rendered table to keep
// the invalid-layout probes on their own line and to name every unscreened row
// as unscreened, with its reason, rather than letting a trap read as a stay.
func TestQ2RTableSeparatesProbesFromControls(t *testing.T) {
	tb := planted(t, q2rLocalizationVariants, map[string]string{
		"suppress": "red",
		"z4":       "moved-anyway", // a trap shape: exits nonzero, no clean marker
		"poison":   "red",
	})
	lines := strings.Join(tb.report(), "\n")

	control := ""
	probe := ""
	for _, l := range tb.report() {
		switch {
		case strings.HasPrefix(l, "q2r semantic controls:"):
			control = l
		case strings.HasPrefix(l, "q2r diagnostic invalid-layout probes"):
			probe = l
		}
	}
	if control == "" || probe == "" {
		t.Fatalf("report did not split controls from probes:\n%s", lines)
	}
	if !strings.Contains(control, "clone=UPDATED") || !strings.Contains(control, "suppress=STAYED") {
		t.Fatalf("semantic controls line lost a control: %q", control)
	}
	for _, v := range []string{"z4", "z5", "z6", "z7", "ptronly", "lowonly", "metaswap", "poison"} {
		if !strings.Contains(probe, v+"=") {
			t.Fatalf("probe %s is missing from the probe line: %q", v, probe)
		}
		if strings.Contains(control, v+"=") {
			t.Fatalf("probe %s was reported as a semantic control: %q", v, control)
		}
	}
	if !strings.Contains(lines, "no semantic credit") {
		t.Fatalf("probe line does not disclaim semantic credit:\n%s", lines)
	}
}

// TestQ2RTableKeepsUnscreenedEvidence requires an unscreened row to stay
// unscreened in the count, in the rendered cell and in the retained output. A
// crashed child that gets folded into STAYED is the failure this prevents.
func TestQ2RTableKeepsUnscreenedEvidence(t *testing.T) {
	tb := newQ2RTable([]string{"clone", "z4"})
	tb.add("clone", []byte("swiftgo Q2R clone active\n"), nil)
	crash := "SIGSEGV: segmentation violation\n[signal SIGSEGV: segmentation violation code=0x1 addr=0x0]\n"
	tb.add("z4", []byte(crash), exitErr)

	if err := tb.audit(); err != nil {
		t.Fatalf("two-row table failed its audit: %v", err)
	}
	if got := tb.outcome("z4"); got != q2rUnscreened {
		t.Fatalf("crashed child classified %v, want UNSCREENED", got)
	}
	bad := tb.unscreened()
	if len(bad) != 1 || bad[0].variant != "z4" {
		t.Fatalf("unscreened() = %v, want exactly z4", bad)
	}
	if string(bad[0].evidence) != crash {
		t.Fatalf("raw child output was not preserved: %q", bad[0].evidence)
	}
	lines := strings.Join(tb.report(), "\n")
	if !strings.Contains(lines, "1 unscreened") || !strings.Contains(lines, "z4=UNSCREENED(child crashed)") {
		t.Fatalf("report hid the unscreened row:\n%s", lines)
	}
	if tb.outcome("nosuchvariant") != q2rUnscreened {
		t.Fatal("a variant with no row must read as UNSCREENED")
	}
}
