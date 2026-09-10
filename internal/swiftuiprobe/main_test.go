//go:build darwin && arm64

package swiftuiprobe

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"
)

// The initial goroutine starts on the process main thread. Keep it there and
// have it serve SwiftUI work while Go's test runner uses another goroutine.
func init() { runtime.LockOSThread() }

var mainThread = make(chan func())

// testT is the subset of testing.T used by helpers that run on the main
// thread. Fatal and Skip cannot be called there: testing implements them with
// Goexit, which would terminate TestMain's event pump. onMain supplies a
// proxy that carries those outcomes back to the test goroutine.
type testT interface {
	Cleanup(func())
	Errorf(string, ...any)
	Fatal(...any)
	Fatalf(string, ...any)
	Helper()
	Logf(string, ...any)
	Skip(...any)
	Skipf(string, ...any)
	TempDir() string
}

type mainAbort struct {
	skip bool
	text string
}

type mainT struct {
	t      *testing.T
	errors []string
	skip   string
}

func (t *mainT) Cleanup(f func()) { t.t.Cleanup(f) }
func (t *mainT) Errorf(format string, args ...any) {
	t.errors = append(t.errors, fmt.Sprintf(format, args...))
}
func (t *mainT) Fatal(args ...any) { panic(mainAbort{text: fmt.Sprint(args...)}) }
func (t *mainT) Fatalf(format string, args ...any) {
	panic(mainAbort{text: fmt.Sprintf(format, args...)})
}
func (t *mainT) Helper()                         {}
func (t *mainT) Logf(format string, args ...any) { t.t.Logf(format, args...) }
func (t *mainT) Skip(args ...any)                { panic(mainAbort{skip: true, text: fmt.Sprint(args...)}) }
func (t *mainT) Skipf(format string, args ...any) {
	panic(mainAbort{skip: true, text: fmt.Sprintf(format, args...)})
}
func (t *mainT) TempDir() string { return t.t.TempDir() }

func TestMain(m *testing.M) {
	result := make(chan int, 1)
	go func() { result <- m.Run() }()
	for {
		select {
		case f := <-mainThread:
			f()
		case code := <-result:
			os.Exit(code)
		}
	}
}

// onMain runs f on the process main thread. Fatal and Skip are reported from
// the calling test goroutine, keeping TestMain's pump alive after a failure.
func onMain(t *testing.T, f func(t testT)) {
	t.Helper()
	done := make(chan *mainT, 1)
	mainThread <- func() {
		main := &mainT{t: t}
		defer func() {
			if r := recover(); r != nil {
				abort, ok := r.(mainAbort)
				if !ok {
					panic(r)
				}
				if abort.skip {
					main.skip = abort.text
				} else {
					main.errors = append(main.errors, abort.text)
				}
			}
			done <- main
		}()
		f(main)
	}
	main := <-done
	for _, err := range main.errors {
		t.Error(err)
	}
	if len(main.errors) > 0 {
		t.FailNow()
	}
	if main.skip != "" {
		t.Skip(main.skip)
	}
}

// Budgets for probe children that re-run one test in a subprocess.
//
// childBudget is the child's own -test.timeout and childDeadline the outer
// context that backstops it. The gap matters: a child that hits its own budget
// dies with a Go trace naming the stuck goroutine, while one killed by the
// outer context leaves nothing to read.
//
// Set from measurement, not from taste. Wall clock of the T1 and T7 children
// on this host, each run with a 60s budget so the measurement could not be
// clipped by the thing being measured:
//
//	idle                     T1 0.91-1.25s (30 runs)   T7 0.74-1.23s (20 runs)
//	synthetic all-cores busy T1 1.26-1.63s (20 runs)   T7 1.12-1.20s (20 runs)
//	concurrent build         T1 1.59-10.63s (20 runs)  T7 1.46-7.62s (40 runs)
//
// The build profile is four concurrent swiftc -typecheck loops plus two go
// build loops, at loadavg 22-28. It is the load a second agent compiling in
// the same tree produces, and it is not the same thing as the synthetic loop:
// under it both children are BIMODAL, ~1.6s on most runs and a 4-9s second
// mode on roughly a quarter of them. The synthetic profile never showed that
// mode, which is why the budget it justified was wrong. The T1 10.63s run
// would have failed the 10s budget outright.
//
// 45s is 4.2x the slowest run observed anywhere. The headroom is larger than
// the 6-8x-of-a-narrow-band the synthetic numbers suggested because nothing
// measured here bounds the second mode -- only its frequency is known. An
// over-large budget costs a slow failure when something genuinely hangs; an
// under-sized one converts a loaded host into a red suite that says nothing,
// since every caller below rejects a timeout as a wrong-reason failure.
const (
	childBudget   = 45 * time.Second
	childDeadline = 90 * time.Second
)

// childDriftAlarm is the duration at which a child stops being slow and starts
// being evidence that this host is not the host the budget was measured on.
//
// It sits at roughly 2x the slowest run ever observed (10.63s) and well under
// childBudget, so it cannot cause the wrong-reason timeout failures the budget
// exists to prevent. It is deliberately a RED, not a log line, because a red is
// the only thing go test shows without -test.v.
//
// If it fires, re-measure and re-derive childBudget. Do not raise this number
// to match the observation -- that is the fit-the-number-to-the-outcome move
// this whole mechanism exists to prevent.
const childDriftAlarm = 20 * time.Second

// driftAlarm is childDriftAlarm, overridable so the alarm itself can be made
// to fire. An alarm with no way to go red is prose, not a check.
func driftAlarm(t testT) time.Duration {
	if v := os.Getenv("SWIFTGO_PROBE_DRIFT_ALARM"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			t.Fatalf("SWIFTGO_PROBE_DRIFT_ALARM=%q: %v", v, err)
		}
		return d
	}
	return childDriftAlarm
}

// childDurationsPath is where every child's wall clock is recorded.
//
// A file, because go test discards a passing package's output entirely unless
// -test.v is passed, so the stderr line below is invisible on exactly the runs
// that establish the baseline. That was a real defect in the first version of
// this mechanism: it was built to make drift visible and then could not be seen
// in the ordinary green run. The file is always written and always readable.
//
// ~/tmp rather than /tmp: macOS sweeps /tmp, and a drift record that evaporates
// is the same defect again.
func childDurationsPath() string {
	if p := os.Getenv("SWIFTGO_PROBE_DURATIONS"); p != "" {
		return p
	}
	return filepath.Join(os.Getenv("HOME"), "tmp", "swiftgo", "probe-child-durations.jsonl")
}

// recordChildDuration appends one measurement to the durations file.
//
// A failure to write is a test failure rather than a best-effort miss. A
// silently broken recorder is indistinguishable from a host that never drifts,
// which is the failure mode this file is here to close.
func recordChildDuration(t testT, name string, elapsed time.Duration, failed bool) {
	t.Helper()
	path := childDurationsPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("child-duration record directory: %v", err)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatalf("child-duration record: %v", err)
	}
	defer f.Close()
	line, err := json.Marshal(struct {
		Child    string  `json:"child"`
		Seconds  float64 `json:"seconds"`
		BudgetS  float64 `json:"budget_seconds"`
		Failed   bool    `json:"child_failed"`
		UnixNano int64   `json:"unix_nano"`
	}{name, elapsed.Seconds(), childBudget.Seconds(), failed, time.Now().UnixNano()})
	if err != nil {
		t.Fatalf("child-duration encode: %v", err)
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		t.Fatalf("child-duration write: %v", err)
	}
}

// runChild runs one probe child and reports its wall clock on every run, pass
// or fail.
//
// Three places, because each is invisible somewhere. The stderr line is there
// for a failing or -test.v run and is the one a human reads. The JSONL record
// is there for the ordinary green run, where go test discards package output
// and the stderr line does not exist as far as anyone can tell. The drift alarm
// is there because a file nobody opens shows drift no better than a log line
// nobody sees -- past childDriftAlarm the suite goes red and says why.
func runChildWithDeadline(t testT, name string, deadline time.Duration, fatalOnDeadline bool, env []string, args ...string) ([]byte, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), deadline)
	defer cancel()
	argv := append([]string{"-test.timeout=" + childBudget.String()}, args...)
	cmd := exec.CommandContext(ctx, os.Args[0], argv...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process != nil && cmd.Process.Pid > 0 {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			return cmd.Process.Kill()
		}
		return nil
	}
	cmd.WaitDelay = 200 * time.Millisecond
	cmd.Env = append(os.Environ(), env...)
	start := time.Now()
	out, err := cmd.CombinedOutput()
	elapsed := time.Since(start)
	fmt.Fprintf(os.Stderr, "swiftgo child-duration %s %s budget=%s\n",
		name, elapsed.Round(10*time.Millisecond), childBudget)
	recordChildDuration(t, name, elapsed, err != nil)
	if ctx.Err() != nil {
		out = append(out, []byte(fmt.Sprintf("\nchild %s exceeded the outer deadline %s after %s\n", name, deadline, elapsed))...)
		err = fmt.Errorf("child %s exceeded the outer deadline %s after %s: %w", name, deadline, elapsed, ctx.Err())
		if fatalOnDeadline {
			t.Fatalf("child %s exceeded the outer deadline %s after %s: %s", name, deadline, elapsed, out)
		}
		return out, err
	}
	if alarm := driftAlarm(t); elapsed > alarm {
		t.Errorf("CHILD DRIFT: %s took %s, past the %s alarm (budget %s). The budgets in "+
			"main_test.go were measured at 1.5-10.6s; this host is not that host. Re-measure and "+
			"re-derive childBudget rather than raising the alarm. Full record: %s",
			name, elapsed.Round(10*time.Millisecond), alarm, childBudget, childDurationsPath())
	}
	return out, err
}

func runChild(t testT, name string, env []string, args ...string) ([]byte, error) {
	t.Helper()
	return runChildWithDeadline(t, name, childDeadline, true, env, args...)
}

// runChildAccounting runs a child process for accounting suites (such as Q2R),
// preserving raw output and deadline error rather than failing before row insertion.
func runChildAccounting(t testT, name string, env []string, args ...string) ([]byte, error) {
	t.Helper()
	return runChildWithDeadline(t, name, childDeadline, false, env, args...)
}

// TestChildDurationIsRecordedWithoutV is the tooth for the drift mechanism.
//
// The first version of that mechanism wrote the duration to stderr, reasoning
// that t.Logf is swallowed on a passing test without -test.v. The reasoning was
// right and incomplete: go test discards the whole package's output on a
// passing run too, so in the ordinary green invocation -- the one that
// establishes the baseline, and the one everybody actually uses -- the number
// could not be seen at all. A drift detector nobody can read is not a drift
// detector.
//
// This test runs a real child with the durations file pointed at a temp path
// and requires the measurement to arrive there. It fails if the recorder stops
// recording, which is the one failure the mechanism cannot report about itself.
func TestChildDurationIsRecordedWithoutV(t *testing.T) {
	path := filepath.Join(t.TempDir(), "durations.jsonl")
	t.Setenv("SWIFTGO_PROBE_DURATIONS", path)
	runChild(t, "TestOnMainFailureReportingMutation", []string{"SWIFTUI_ONMAIN_FAIL=1"},
		"-test.run=^TestOnMainFailureReportingMutation$")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("the durations file was not written: %v", err)
	}
	var rec struct {
		Child   string  `json:"child"`
		Seconds float64 `json:"seconds"`
	}
	line, _, _ := bytes.Cut(b, []byte("\n"))
	if err := json.Unmarshal(line, &rec); err != nil {
		t.Fatalf("durations record is not readable: %v: %s", err, line)
	}
	if rec.Child != "TestOnMainFailureReportingMutation" {
		t.Fatalf("durations record names %q, want the child that ran", rec.Child)
	}
	// Zero would be what a recorder that writes the struct but never measures
	// produces, and it would satisfy every check above.
	if rec.Seconds <= 0 {
		t.Fatalf("durations record has no measurement: %+v", rec)
	}
}

// TestOnMainFailureReportingMutation proves a main-thread fatal reaches the
// test goroutine as a prompt, ordinary RED result instead of killing TestMain.
func TestOnMainFailureReportingMutation(t *testing.T) {
	if os.Getenv("SWIFTUI_ONMAIN_FAIL") == "1" {
		onMain(t, func(t testT) {
			t.Fatalf("swiftgo onMain failure mutation active")
		})
		return
	}
	out, err := runChild(t, "TestOnMainFailureReportingMutation", []string{"SWIFTUI_ONMAIN_FAIL=1"},
		"-test.run=^TestOnMainFailureReportingMutation$")
	if err == nil {
		t.Fatalf("onMain failure mutation unexpectedly passed: %s", out)
	}
	if !bytes.Contains(out, []byte("swiftgo onMain failure mutation active")) {
		t.Fatalf("onMain failure mutation failed before its assertion: %s", out)
	}
}

// TestChildDriftAlarmFires is the tooth for the drift alarm.
//
// The alarm is the half of the mechanism that is visible without -test.v,
// because a red is the only thing go test shows on a passing package. It is
// also the half that has never fired on this host, so nothing has ever
// confirmed it can. Squeezing the threshold to zero makes any real child cross
// it, and the child process is a real one -- not a simulated duration.
func TestChildDriftAlarmFires(t *testing.T) {
	if os.Getenv("SWIFTUI_DRIFT_ALARM_CHILD") == "1" {
		runChild(t, "TestOnMainFailureReportingMutation", []string{"SWIFTUI_ONMAIN_FAIL=1"},
			"-test.run=^TestOnMainFailureReportingMutation$")
		return
	}
	out, err := runChild(t, "TestChildDriftAlarmFires/child",
		[]string{"SWIFTUI_DRIFT_ALARM_CHILD=1", "SWIFTGO_PROBE_DRIFT_ALARM=1ns"},
		"-test.run=^TestChildDriftAlarmFires$")
	if err == nil {
		t.Fatalf("drift-alarm child unexpectedly passed: %s", out)
	}
	if !bytes.Contains(out, []byte("CHILD DRIFT")) {
		t.Fatalf("drift alarm did not fire with a 1ns threshold: %s", out)
	}
}
