//go:build darwin && arm64

package swiftmainloop

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"weak"
)

// TestMainLoopDoPanicRecoveredAndMainQueueHealthy verifies that a panic inside
// Loop.Do is recovered inside dispatchTrampoline rather than unwinding through
// libdispatch/CFRunLoopRunInMode C frames or wedging _dispatch_main_q for the
// current or subsequent Loops.
func TestMainLoopDoPanicRecoveredAndMainQueueHealthy(t *testing.T) {
	if os.Getenv("SWIFTGO_A2_MODE") == "rapidcycles" {
		runDoPanicRegressionChild(t)
		return
	}

	cmd := exec.Command(os.Args[0], "-test.run", "^"+t.Name()+"$", "-test.v", "-test.timeout", "30s")
	cmd.Env = append(os.Environ(), "SWIFTGO_A2_MODE=rapidcycles")
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "DO-PANIC-REGRESSION-OK") {
		t.Fatalf("do-panic child failed (err=%v):\n%s", err, out)
	}
}

func runDoPanicRegressionChild(t *testing.T) {
	l1, err := New()
	if err != nil {
		t.Fatalf("New l1: %v", err)
	}
	l1Err := make(chan error, 1)
	mainThreadTasks <- func() {
		l1Err <- l1.Run()
	}
	deadline := time.Now().Add(2 * time.Second)
	for !l1.Running() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !l1.Running() {
		t.Fatal("l1 never entered Running state")
	}

	l1.Do(func() {
		panic("boom inside Loop.Do")
	})

	// A follow-up callback on the same Loop must still run on the main thread.
	afterPanic := make(chan bool, 1)
	l1.Do(func() {
		afterPanic <- OnMainThread()
	})
	select {
	case ok := <-afterPanic:
		if !ok {
			t.Fatal("follow-up Do ran off main thread")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("main queue wedged after panic inside l1.Do")
	}
	if got := l1.panics.Load(); got != 1 {
		t.Fatalf("l1.panics = %d, want 1", got)
	}

	l1.Stop()
	select {
	case err := <-l1Err:
		if err != nil {
			t.Fatalf("l1.Run returned error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("l1.Run did not exit after Stop")
	}

	// A subsequent Loop must also drain the main queue cleanly.
	l2, err := New()
	if err != nil {
		t.Fatalf("New l2: %v", err)
	}
	l2Err := make(chan error, 1)
	mainThreadTasks <- func() {
		l2Err <- l2.Run()
	}
	deadline = time.Now().Add(2 * time.Second)
	for !l2.Running() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	l2Ran := make(chan struct{}, 1)
	l2.Do(func() { l2Ran <- struct{}{} })
	select {
	case <-l2Ran:
	case <-time.After(5 * time.Second):
		t.Fatal("l2 main queue wedged after l1 Do panic")
	}
	l2.Stop()
	select {
	case err := <-l2Err:
		if err != nil {
			t.Fatalf("l2.Run returned error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("l2.Run did not exit after Stop")
	}

	os.Stdout.WriteString("DO-PANIC-REGRESSION-OK\n")
	os.Stdout.Sync()
}

// TestMainLoopDoAfterStopNoLeakAndNoCrossLoop verifies that calling Loop.Do
// after Stop or exit does not leak closures in dispatchWork.m and never causes
// stale callbacks to execute on an unrelated subsequent Loop.
func TestMainLoopDoAfterStopNoLeakAndNoCrossLoop(t *testing.T) {
	if os.Getenv("SWIFTGO_A2_MODE") == "rapidcycles" {
		runDoAfterStopRegressionChild(t)
		return
	}

	cmd := exec.Command(os.Args[0], "-test.run", "^"+t.Name()+"$", "-test.v", "-test.timeout", "30s")
	cmd.Env = append(os.Environ(), "SWIFTGO_A2_MODE=rapidcycles")
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "DO-AFTER-STOP-OK") {
		t.Fatalf("do-after-stop child failed (err=%v):\n%s", err, out)
	}
}

func runDoAfterStopRegressionChild(t *testing.T) {
	l1, err := New()
	if err != nil {
		t.Fatalf("New l1: %v", err)
	}
	l1Err := make(chan error, 1)
	mainThreadTasks <- func() {
		l1Err <- l1.Run()
	}
	deadline := time.Now().Add(2 * time.Second)
	for !l1.Running() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	l1.Stop()
	select {
	case err := <-l1Err:
		if err != nil {
			t.Fatalf("l1.Run: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("l1.Run did not exit")
	}

	type bigObj struct{ buf [1 << 20]byte }
	var staleRan atomic.Bool
	wakesBefore := l1.Wakes()

	enqueueAfterExit := func() weak.Pointer[bigObj] {
		obj := new(bigObj)
		wp := weak.Make(obj)
		l1.Do(func() {
			_ = obj.buf[0]
			staleRan.Store(true)
		})
		return wp
	}
	wpPostExit := enqueueAfterExit()

	if got := l1.Wakes(); got != wakesBefore {
		t.Fatalf("post-exit l1.Do incremented Wakes from %d to %d", wakesBefore, got)
	}

	// Also verify a pre-Stop queued callback on an unstarted Loop is purged on
	// Stop and neither leaks nor runs on l2.
	lPre, err := New()
	if err != nil {
		t.Fatalf("New lPre: %v", err)
	}
	enqueueBeforeStop := func() weak.Pointer[bigObj] {
		obj := new(bigObj)
		wp := weak.Make(obj)
		lPre.Do(func() {
			_ = obj.buf[0]
			staleRan.Store(true)
		})
		return wp
	}
	wpPreStop := enqueueBeforeStop()
	lPre.Stop()

	for range 8 {
		runtime.GC()
	}
	if wpPostExit.Value() != nil {
		t.Fatal("post-exit l1.Do leaked closure in dispatchWork.m")
	}
	if wpPreStop.Value() != nil {
		t.Fatal("stopped lPre.Do leaked closure in dispatchWork.m")
	}

	// Start an unrelated second Loop l2 and drain a barrier callback.
	l2, err := New()
	if err != nil {
		t.Fatalf("New l2: %v", err)
	}
	l2Err := make(chan error, 1)
	mainThreadTasks <- func() {
		l2Err <- l2.Run()
	}
	deadline = time.Now().Add(2 * time.Second)
	for !l2.Running() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	barrier := make(chan struct{}, 1)
	l2.Do(func() { barrier <- struct{}{} })
	select {
	case <-barrier:
	case <-time.After(5 * time.Second):
		t.Fatal("l2 barrier timed out")
	}
	l2.Stop()
	select {
	case err := <-l2Err:
		if err != nil {
			t.Fatalf("l2.Run: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("l2.Run did not exit")
	}

	if staleRan.Load() {
		t.Fatal("stale callback from stopped/exited Loop executed on unrelated Loop l2")
	}

	os.Stdout.WriteString("DO-AFTER-STOP-OK\n")
	os.Stdout.Sync()
}
