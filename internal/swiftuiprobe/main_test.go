//go:build darwin && arm64

package swiftuiprobe

import (
	"os"
	"runtime"
	"testing"
)

// The initial goroutine starts on the process main thread. Keep it there and
// have it serve SwiftUI work while Go's test runner uses another goroutine.
func init() { runtime.LockOSThread() }

var mainThread = make(chan func())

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

// onMain runs f on the process main thread. It preserves a test failure from
// the calling goroutine and makes every SwiftUI call visibly cross this seam.
func onMain(t *testing.T, f func(t *testing.T)) {
	t.Helper()
	done := make(chan struct{})
	mainThread <- func() {
		defer close(done)
		f(t)
	}
	<-done
}
