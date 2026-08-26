//go:build darwin && arm64

package swiftui

import (
	"fmt"
	"os"
	"runtime"
	"testing"
)

func init() {
	runtime.LockOSThread()
}

// testT is the subset of testing.T used by helpers that run on the main
// thread. Fatal and Skip cannot run there: testing implements them with
// Goexit, which would terminate TestMain's event pump.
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

var swiftuiMain = make(chan func())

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
	runtime.LockOSThread()
	result := make(chan int, 1)
	go func() { result <- m.Run() }()
	for {
		select {
		case f := <-swiftuiMain:
			f()
		case code := <-result:
			reportOracleSkips()
			os.Exit(code)
		}
	}
}

func onMain(t *testing.T, f func(t testT)) {
	t.Helper()
	done := make(chan *mainT, 1)
	swiftuiMain <- func() {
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
