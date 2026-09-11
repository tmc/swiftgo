package swiftuiprobe

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

var (
	exit0  = matchedStatus{exited: true}
	exit1  = matchedStatus{exited: true, code: 1}
	exit2  = matchedStatus{exited: true, code: 2}
	killed = matchedStatus{detail: "child was killed by a signal (signal: segmentation fault)"}
)

// matchedLocalizationVariants is the list the tagged localization run declares. It
// lives here as well so the accounting is exercised at its real width on every
// ordinary go test, not only under the swiftuioracle tag.
var matchedLocalizationVariants = []string{
	"clone", "z4", "z5", "z6", "z7", "ptronly", "lowonly", "metaswap", "suppress", "poison",
}

// TestQ2RStatusOf runs real processes, because the thing being normalized is a
// real *exec.ExitError and the distinction that matters -- exited with a code
// versus killed without one -- is exactly the distinction a hand-made error
// cannot carry. A non-nil error is not by itself an ordinary exit 1.
func TestQ2RStatusOf(t *testing.T) {
	if st := matchedStatusOf(nil); !st.exited || st.code != 0 {
		t.Fatalf("nil error = %+v, want exited code 0", st)
	}
	err := exec.Command("/bin/sh", "-c", "exit 3").Run()
	if st := matchedStatusOf(err); !st.exited || st.code != 3 {
		t.Fatalf("exit 3 = %+v, want exited code 3", st)
	}
	err = exec.Command("/bin/sh", "-c", "kill -SEGV $$").Run()
	st := matchedStatusOf(err)
	if st.exited {
		t.Fatalf("a signalled child reported as exited: %+v", st)
	}
	if !strings.Contains(st.detail, "killed by a signal") {
		t.Fatalf("signal detail = %q", st.detail)
	}
	if st := matchedStatusOf(exec.ErrNotFound); st.exited || !strings.Contains(st.detail, "did not run") {
		t.Fatalf("non-exit error = %+v, want a did-not-run detail", st)
	}
}

// TestClassifyQ2RChild plants one child output of every shape the parent has to
// tell apart. Three groups carry the weight: failure evidence that arrives
// alongside a marker, an observation that is not exactly one marker line for
// the requested variant, and a marker paired with an exit status the child
// never pairs it with.
func TestClassifyQ2RChild(t *testing.T) {
	const crash = "SIGSEGV: segmentation violation\n[signal SIGSEGV: segmentation violation code=0x1 addr=0x0]\n"
	const timeout = "panic: test timed out after 2m0s\n\ngoroutine 1 [running]:\n"
	const build = "# github.com/tmc/swiftgo/internal/swiftuiprobe\n./t41.go:9:2: undefined: nope\nFAIL\tswiftuiprobe [build failed]\n"
	tests := []struct {
		name    string
		variant string
		out     string
		st      matchedStatus
		want    matchedOutcome
		reason  string
	}{
		// Ordinary answers.
		{"clean success", "clone", "swiftgo Q2R clone active\n", exit0, matchedUpdated, "reported active"},
		{"clean red", "suppress", "swiftgo Q2R suppress red\n", exit0, matchedStayed, "reported red"},
		{"tooth moved anyway", "poison", "swiftgo Q2R poison moved-anyway\n", exit1, matchedMoved, "rendered anyway"},
		{
			"ordinary assertion failure", "z5",
			"--- FAIL: TestQ2RegistrarRouteControl\n    variant z5 did not rerender the persistent host (before=8 after=8 bytes)\nFAIL\n",
			exit1, matchedStayed, "asserted the render did not move",
		},

		// Failure evidence dominates a marker that arrived before it.
		{"marker then crash", "clone", "swiftgo Q2R clone active\n" + crash, exit1, matchedUnscreened, "crashed"},
		{"marker then timeout", "z4", "swiftgo Q2R z4 red\n" + timeout, exit1, matchedUnscreened, "timed out"},
		{"marker then build failure", "z6", "swiftgo Q2R z6 active\n" + build, exit1, matchedUnscreened, "did not build"},
		{"marker but signalled", "z7", "swiftgo Q2R z7 active\n", killed, matchedUnscreened, "killed by a signal"},
		{"crash alone", "z7", crash, exit1, matchedUnscreened, "crashed"},
		{"timeout alone", "z6", timeout, exit1, matchedUnscreened, "timed out"},
		{"build failure alone", "z4", build, exit1, matchedUnscreened, "did not build"},

		// The observation has to be exactly one marker line for this variant.
		{"conflicting markers", "clone", "swiftgo Q2R clone active\nswiftgo Q2R clone red\n", exit0, matchedUnscreened, "conflicting markers: active+red"},
		{"suffixed marker", "clone", "swiftgo Q2R clone active-ish\n", exit0, matchedUnscreened, "without a clone marker"},
		{"marker with trailing garbage", "clone", "swiftgo Q2R clone active now\n", exit0, matchedUnscreened, "without a clone marker"},
		{"repeated identical marker", "clone", "swiftgo Q2R clone active\nswiftgo Q2R clone active\n", exit0, matchedUpdated, "reported active"},
		{"another variant's marker", "z4", "swiftgo Q2R clone active\n", exit0, matchedUnscreened, "without a z4 marker"},
		{
			"another variant's assertion", "z5",
			"--- FAIL: TestQ2RegistrarRouteControl\n    variant z6 did not rerender the persistent host (before=8 after=8 bytes)\n",
			exit1, matchedUnscreened, "before reporting",
		},
		{
			"assertion from some other test", "z5",
			"--- FAIL: TestSomethingElse\n    variant z5 did not rerender the persistent host\n",
			exit1, matchedUnscreened, "before reporting",
		},

		// A marker means what it means only at the status it is paired with.
		{"active at exit 1", "clone", "swiftgo Q2R clone active\n", exit1, matchedUnscreened, "active marker at exit status 1"},
		{"red at exit 1", "suppress", "swiftgo Q2R suppress red\n", exit1, matchedUnscreened, "red marker at exit status 1"},
		{"moved-anyway at exit 0", "poison", "swiftgo Q2R poison moved-anyway\n", exit0, matchedUnscreened, "moved-anyway marker at exit status 0"},
		{"unpredicted exit status", "clone", "swiftgo Q2R clone active\n", exit2, matchedUnscreened, "unpredicted status 2"},

		// Nothing at all.
		{"silent exit", "metaswap", "", exit0, matchedUnscreened, "without a metaswap marker"},
		{"failed before reporting", "lowonly", "--- FAIL: TestQ2RegistrarRouteControl\n    dlopen libSystem: no\n", exit1, matchedUnscreened, "before reporting"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, reason := classifyMatchedChild(tt.variant, []byte(tt.out), tt.st)
			if got != tt.want {
				t.Fatalf("outcome = %v, want %v (reason %q)", got, tt.want, reason)
			}
			if !strings.Contains(reason, tt.reason) {
				t.Fatalf("reason = %q, want it to mention %q", reason, tt.reason)
			}
			if got.screened() != (tt.want != matchedUnscreened) {
				t.Fatalf("screened() = %v for %v", got.screened(), got)
			}
		})
	}
}

// planted builds a table over the declared list, giving each variant a clean
// child output for the outcome named in outcomes; a variant absent from the map
// gets a clean "active".
func planted(t *testing.T, declared []string, outcomes map[string]string) *matchedTable {
	t.Helper()
	tb := newMatchedTable(declared)
	for _, v := range declared {
		word := outcomes[v]
		if word == "" {
			word = "active"
		}
		st := exit0
		if word == "moved-anyway" {
			st = exit1
		}
		tb.add(v, []byte("swiftgo Q2R "+v+" "+word+"\n"), st)
	}
	return tb
}

// TestQ2RTableAccountsForEveryDeclaredVariant is the tooth for the bug this
// file exists to fix: the expected row count is the declared list, so a run
// that reports all ten rows audits clean and one that drops, doubles or invents
// a row does not. A repeated declaration is its own fault: each visit to the
// repeated name finds one row and is satisfied, so counting rows alone cannot
// see it.
func TestQ2RTableAccountsForEveryDeclaredVariant(t *testing.T) {
	if len(matchedLocalizationVariants) != 10 {
		t.Fatalf("declared list is %d variants; the planted controls below assume ten", len(matchedLocalizationVariants))
	}
	tb := planted(t, matchedLocalizationVariants, nil)
	if err := tb.audit(); err != nil {
		t.Fatalf("complete ten-row table failed its audit: %v", err)
	}

	short := newMatchedTable(matchedLocalizationVariants)
	for _, v := range matchedLocalizationVariants[:9] {
		short.add(v, []byte("swiftgo Q2R "+v+" active\n"), exit0)
	}
	if err := short.audit(); err == nil || !strings.Contains(err.Error(), "missing poison") {
		t.Fatalf("nine-row table audited as %v, want a missing-poison failure", err)
	}

	dup := planted(t, matchedLocalizationVariants, nil)
	dup.add("clone", []byte("swiftgo Q2R clone active\n"), exit0)
	if err := dup.audit(); err == nil || !strings.Contains(err.Error(), "duplicate clone×2") {
		t.Fatalf("duplicated row audited as %v, want a duplicate failure", err)
	}

	extra := planted(t, matchedLocalizationVariants, nil)
	extra.add("empty", []byte("swiftgo Q2R empty active\n"), exit0)
	if err := extra.audit(); err == nil || !strings.Contains(err.Error(), "undeclared empty") {
		t.Fatalf("undeclared row audited as %v, want an undeclared failure", err)
	}

	// Ten declared names, nine distinct: one row per name, every visit
	// satisfied, and the experiment is a variant short of what it claims.
	redeclared := newMatchedTable([]string{"clone", "clone", "z4", "z5", "z6", "z7", "ptronly", "lowonly", "metaswap", "suppress"})
	for _, v := range []string{"clone", "z4", "z5", "z6", "z7", "ptronly", "lowonly", "metaswap", "suppress"} {
		redeclared.add(v, []byte("swiftgo Q2R "+v+" active\n"), exit0)
	}
	if err := redeclared.audit(); err == nil || !strings.Contains(err.Error(), "redeclared clone×2") {
		t.Fatalf("repeated declaration audited as %v, want a redeclared failure", err)
	}
}

// TestQ2RTableSeparatesEligibilityTiers requires the rendered table to keep the
// invalid-layout probes, the hand-built keypath constructions and the two
// semantic baselines on separate lines. zerowitness belongs with the probes: it
// passes 0 into willSet/didSet's required conformance slot, which is not a call
// the runtime produces however untouched the keypath is.
func TestQ2RTableSeparatesEligibilityTiers(t *testing.T) {
	declared := append([]string{"orig", "zerowitness", "assembled"}, matchedLocalizationVariants...)
	tb := planted(t, declared, map[string]string{"suppress": "red", "poison": "red"})

	var baselines, constructions, probes string
	for _, l := range tb.report() {
		switch {
		case strings.HasPrefix(l, "q2r semantic baselines:"):
			baselines = l
		case strings.HasPrefix(l, "q2r experimental keypath constructions"):
			constructions = l
		case strings.HasPrefix(l, "q2r diagnostic invalid-layout probes"):
			probes = l
		}
	}
	if baselines == "" || constructions == "" || probes == "" {
		t.Fatalf("report did not split the three tiers:\n%s", strings.Join(tb.report(), "\n"))
	}
	want := map[string]string{
		"orig": baselines, "suppress": baselines,
		"clone": constructions, "assembled": constructions,
		"zerowitness": probes, "z4": probes, "z5": probes, "z6": probes, "z7": probes,
		"ptronly": probes, "lowonly": probes, "metaswap": probes, "poison": probes,
	}
	for v, line := range want {
		for _, other := range []string{baselines, constructions, probes} {
			if strings.Contains(other, v+"=") != (other == line) {
				t.Fatalf("variant %s is on the wrong line: %q", v, other)
			}
		}
	}
	if !strings.Contains(constructions, "unqualified") || !strings.Contains(probes, "no semantic credit") {
		t.Fatalf("report dropped a disclaimer:\n%s", strings.Join(tb.report(), "\n"))
	}
}

// TestQ2RTableKeepsUnscreenedEvidence requires an unscreened row to stay
// unscreened in the count, in the rendered cell and in the retained output. A
// crashed child that gets folded into STAYED is the failure this prevents.
func TestQ2RTableKeepsUnscreenedEvidence(t *testing.T) {
	tb := newMatchedTable([]string{"clone", "z4"})
	tb.add("clone", []byte("swiftgo Q2R clone active\n"), exit0)
	crash := "SIGSEGV: segmentation violation\n[signal SIGSEGV: segmentation violation code=0x1 addr=0x0]\n"
	tb.add("z4", []byte(crash), exit1)

	if err := tb.audit(); err != nil {
		t.Fatalf("two-row table failed its audit: %v", err)
	}
	if got := tb.outcome("z4"); got != matchedUnscreened {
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
	if tb.outcome("nosuchvariant") != matchedUnscreened {
		t.Fatal("a variant with no row must read as UNSCREENED")
	}
}

// TestQ2ROuterTimeoutChild is run as a bounded child process by TestQ2ROuterTimeoutAccounting.
func TestQ2ROuterTimeoutChild(t *testing.T) {
	if os.Getenv("SWIFTGO_Q2R_TIMEOUT_CHILD") != "1" {
		t.Skip("skipping outer timeout child; set SWIFTGO_Q2R_TIMEOUT_CHILD=1 to run")
	}
	fmt.Println("swiftgo probe start")
	time.Sleep(5 * time.Second)
	fmt.Println("swiftgo probe finish")
}

type safeRecorderT struct {
	*testing.T
	fatalCalled bool
	fatalMsg    string
}

func (r *safeRecorderT) Fatalf(format string, args ...any) {
	r.fatalCalled = true
	r.fatalMsg = fmt.Sprintf(format, args...)
}

func (r *safeRecorderT) Fatal(args ...any) {
	r.fatalCalled = true
	r.fatalMsg = fmt.Sprint(args...)
}

// TestQ2ROuterTimeoutAccounting executes the production runChildWithDeadline
// path against a real bounded child process that times out, proving:
//  1. The legacy fatal runner path WOULD call Fatalf before return (planted control).
//  2. The accounting runner path (fatalOnDeadline=false) returns cleanly without Fatalf.
//  3. Raw start output is preserved and the deadline reason is classified as UNSCREENED.
//  4. A subsequent row in the table still executes and the table audits clean.
func TestQ2ROuterTimeoutAccounting(t *testing.T) {
	// 1. Planted control: verify that fatalOnDeadline=true calls Fatalf on outer timeout.
	recFatal := &safeRecorderT{T: t}
	_, fatalErr := runChildWithDeadline(recFatal, "TestQ2ROuterTimeoutChild", 80*time.Millisecond, true,
		[]string{"SWIFTGO_Q2R_TIMEOUT_CHILD=1"}, "-test.run=^TestQ2ROuterTimeoutChild$")
	if fatalErr == nil {
		t.Fatal("child did not encounter deadline timeout")
	}
	if !recFatal.fatalCalled {
		t.Fatal("planted fatal runner did not call Fatalf on outer deadline timeout")
	}
	if !strings.Contains(recFatal.fatalMsg, "exceeded the outer deadline") {
		t.Fatalf("fatalMsg = %q, want 'exceeded the outer deadline'", recFatal.fatalMsg)
	}

	// 2. Production accounting path: fatalOnDeadline=false returns out and err without Fatalf.
	recSafe := &safeRecorderT{T: t}
	out, err := runChildWithDeadline(recSafe, "TestQ2ROuterTimeoutChild", 80*time.Millisecond, false,
		[]string{"SWIFTGO_Q2R_TIMEOUT_CHILD=1"}, "-test.run=^TestQ2ROuterTimeoutChild$")
	if err == nil {
		t.Fatal("accounting runner did not return timeout error")
	}
	if recSafe.fatalCalled {
		t.Fatalf("accounting runner called Fatalf unexpectedly: %s", recSafe.fatalMsg)
	}
	if !bytes.Contains(out, []byte("swiftgo probe start")) {
		t.Fatalf("raw evidence missing starting child output: %q", out)
	}
	if !bytes.Contains(out, []byte("exceeded the outer deadline")) {
		t.Fatalf("raw evidence missing deadline notice: %q", out)
	}

	// 3. Normalization and classification into matchedStatus.
	st := matchedStatusOf(err)
	if st.exited {
		t.Fatalf("timed out child reported as exited: %+v", st)
	}
	if !strings.Contains(st.detail, "context deadline exceeded") && !strings.Contains(st.detail, "signal: killed") {
		t.Fatalf("st.detail = %q, want deadline or signal detail", st.detail)
	}
	outcome, reason := classifyMatchedChild("z4", out, st)
	if outcome != matchedUnscreened {
		t.Fatalf("outcome = %v, want UNSCREENED", outcome)
	}
	if reason != "child timed out" {
		t.Fatalf("reason = %q, want 'child timed out'", reason)
	}

	// 4. Insert row into table and prove a subsequent row still executes and records cleanly.
	tb := newMatchedTable([]string{"z4", "clone"})
	tb.add("z4", out, st)
	tb.add("clone", []byte("swiftgo Q2R clone active\n"), exit0)
	if err := tb.audit(); err != nil {
		t.Fatalf("table audit failed after outer timeout: %v", err)
	}
	if got := tb.outcome("z4"); got != matchedUnscreened {
		t.Fatalf("z4 outcome = %v, want UNSCREENED", got)
	}
	if got := tb.outcome("clone"); got != matchedUpdated {
		t.Fatalf("clone outcome = %v, want UPDATED", got)
	}
	unscreened := tb.unscreened()
	if len(unscreened) != 1 || unscreened[0].variant != "z4" {
		t.Fatalf("unscreened rows = %+v, want [z4]", unscreened)
	}
	if unscreened[0].reason != "child timed out" {
		t.Fatalf("unscreened reason = %q, want 'child timed out'", unscreened[0].reason)
	}
	if !bytes.Contains(unscreened[0].evidence, []byte("swiftgo probe start")) {
		t.Fatalf("raw evidence missing starting output: %q", unscreened[0].evidence)
	}
}
