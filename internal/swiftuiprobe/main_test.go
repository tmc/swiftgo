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
	fatal bool
	text  string
}

type mainT struct {
	t      *testing.T
	errors []string
}

func (t *mainT) Cleanup(f func()) { t.t.Cleanup(f) }
func (t *mainT) Errorf(format string, args ...any) {
	t.errors = append(t.errors, fmt.Sprintf(format, args...))
}
func (t *mainT) Fatal(args ...any) { panic(mainAbort{fatal: true, text: fmt.Sprint(args...)}) }
func (t *mainT) Fatalf(format string, args ...any) {
	panic(mainAbort{fatal: true, text: fmt.Sprintf(format, args...)})
}
func (t *mainT) Helper()                         {}
func (t *mainT) Logf(format string, args ...any) { t.t.Logf(format, args...) }
func (t *mainT) Skip(args ...any)                { panic(mainAbort{text: fmt.Sprint(args...)}) }
func (t *mainT) Skipf(format string, args ...any) {
	panic(mainAbort{text: fmt.Sprintf(format, args...)})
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
				if abort.fatal {
					main.errors = append(main.errors, abort.text)
				} else {
					main.errors = append(main.errors, "skip: "+abort.text)
				}
			}
			done <- main
		}()
		f(main)
	}
	main := <-done
	for _, err := range main.errors {
		if len(err) >= 6 && err[:6] == "skip: " {
			t.Skip(err[6:])
		}
		t.Error(err)
	}
	if len(main.errors) > 0 {
		t.FailNow()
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

// TestOnMainFailureReportingMutation proves a main-thread fatal reaches the
// test goroutine as a prompt, ordinary RED result instead of killing TestMain.
func TestOnMainFailureReportingMutation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestOnMainFailureReporting$", "-test.timeout=10s")
	cmd.Env = append(os.Environ(), "SWIFTUI_ONMAIN_FAIL=1")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("onMain failure mutation unexpectedly passed: %s", out)
	}
	if !bytes.Contains(out, []byte("swiftgo onMain failure mutation active")) {
		t.Fatalf("onMain failure mutation failed before its assertion: %s", out)
	}
	if ctx.Err() != nil {
		t.Fatalf("onMain failure mutation timed out: %s", out)
	}
}
