//go:build darwin && arm64

package swiftuiprobe

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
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

func TestOnMainFailureReporting(t *testing.T) {
	if os.Getenv("SWIFTUI_ONMAIN_FAIL") != "1" {
		t.Skip("run by TestOnMainFailureReportingMutation")
	}
	onMain(t, func(t testT) {
		t.Fatalf("swiftgo onMain failure mutation active")
	})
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

// runChild runs one probe child and reports its wall clock on every run, pass
// or fail.
//
// The duration goes to stderr rather than t.Logf because t.Logf is swallowed
// on a passing test without -test.v, and a number nobody sees cannot show
// drift. Reporting it is the point: a budget frozen into a constant stops
// describing the host the moment the host changes, and the way that surfaced
// here was a red test on someone else's machine rather than a rising number on
// ours. Grep the suite for "swiftgo child-duration".
func runChild(t testT, name string, env []string, args ...string) ([]byte, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), childDeadline)
	defer cancel()
	argv := append([]string{"-test.timeout=" + childBudget.String()}, args...)
	cmd := exec.CommandContext(ctx, os.Args[0], argv...)
	cmd.Env = append(os.Environ(), env...)
	start := time.Now()
	out, err := cmd.CombinedOutput()
	elapsed := time.Since(start)
	fmt.Fprintf(os.Stderr, "swiftgo child-duration %s %s budget=%s\n",
		name, elapsed.Round(10*time.Millisecond), childBudget)
	// Callers used to carry this check themselves. It has to stay somewhere: a
	// child killed by the outer context has produced no verdict, and every
	// caller below would otherwise read its truncated output as a real answer.
	if ctx.Err() != nil {
		t.Fatalf("child %s exceeded the outer deadline %s after %s: %s", name, childDeadline, elapsed, out)
	}
	return out, err
}

// TestOnMainFailureReportingMutation proves a main-thread fatal reaches the
// test goroutine as a prompt, ordinary RED result instead of killing TestMain.
func TestOnMainFailureReportingMutation(t *testing.T) {
	out, err := runChild(t, "TestOnMainFailureReporting", []string{"SWIFTUI_ONMAIN_FAIL=1"},
		"-test.run=^TestOnMainFailureReporting$")
	if err == nil {
		t.Fatalf("onMain failure mutation unexpectedly passed: %s", out)
	}
	if !bytes.Contains(out, []byte("swiftgo onMain failure mutation active")) {
		t.Fatalf("onMain failure mutation failed before its assertion: %s", out)
	}
}
