//go:build darwin && arm64

package swiftmainloop

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
)

// TestMainLoopZeroValueAndRefusals verifies nil/zero-value safety and off-main
// or duplicate Run refusals without touching libdispatch.
func TestMainLoopZeroValueAndRefusals(t *testing.T) {
	var zero Loop
	if err := zero.Run(); err == nil {
		t.Fatal("zero Loop.Run succeeded, want error")
	}
	if zero.Running() || zero.Done() != nil || zero.Wakes() != 0 || zero.Handled() != 0 {
		t.Fatalf("zero Loop reported non-zero state: running=%v wakes=%d handled=%d", zero.Running(), zero.Wakes(), zero.Handled())
	}
	if codes := zero.codes(); codes != [4]uint64{} {
		t.Fatalf("zero Loop.codes() = %v, want all zero", codes)
	}
	// Do and Stop on zero or nil Loop must be safe no-ops; Do reports false.
	if zero.Do(func() { t.Error("zero Loop.Do unexpectedly executed callback") }) {
		t.Fatal("zero Loop.Do returned true, want false")
	}
	zero.Stop()
	var nilLoop *Loop
	if nilLoop.Do(func() {}) {
		t.Fatal("nil Loop.Do returned true, want false")
	}
	nilLoop.Stop()
	if nilLoop.Running() || nilLoop.Done() != nil || nilLoop.Wakes() != 0 || nilLoop.Handled() != 0 {
		t.Fatal("nil Loop reported non-zero state")
	}

	// Calling Run off the main thread must refuse cleanly.
	offMainErr := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if OnMainThread() {
			offMainErr <- nil
			return
		}
		l, err := New()
		if err != nil {
			offMainErr <- err
			return
		}
		offMainErr <- l.Run()
	}()
	select {
	case err := <-offMainErr:
		if err == nil {
			t.Fatal("Loop.Run off main thread succeeded, want error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("off-main Run check timed out")
	}

	// Calling Run on a Loop that is already running must refuse cleanly.
	alreadyErr := make(chan error, 1)
	loop.Do(func() {
		alreadyErr <- loop.Run()
	})
	select {
	case err := <-alreadyErr:
		if err == nil {
			t.Fatal("re-entrant Loop.Run succeeded, want error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("re-entrant Run check timed out")
	}
}

// TestMainLoopNoAppKitOrGlobalExecutorTakeover proves running the loop and
// main-actor work neither loads AppKit (no focus activation) nor attaches a
// Swift task/global executor to Go threads.
func TestMainLoopNoAppKitOrGlobalExecutorTakeover(t *testing.T) {
	const rtldNoLoad = 0x10
	if h, err := dl.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", rtldNoLoad); err == nil && h != 0 {
		t.Fatalf("AppKit is loaded (%#x); swiftmainloop must not activate NSApplication or steal focus", h)
	}

	h, err := dl.Dlopen("/usr/lib/swift/libswift_Concurrency.dylib", dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatalf("dlopen libswift_Concurrency: %v", err)
	}
	getCurrent, err := dl.Dlsym(h, "swift_task_getCurrent")
	if err != nil {
		t.Fatalf("dlsym swift_task_getCurrent: %v", err)
	}

	// Check both a Go worker thread and the main thread itself.
	var a [7]uintptr
	cur, _, _, _, err := swiftcall.Call(getCurrent, 0, &a, 0)
	if err != nil {
		t.Fatalf("swift_task_getCurrent on worker: %v", err)
	}
	if cur != 0 {
		t.Fatalf("worker swift_task_getCurrent = %#x, want 0", cur)
	}

	mainCur := make(chan uintptr, 1)
	loop.Do(func() {
		var ma [7]uintptr
		v, _, _, _, _ := swiftcall.Call(getCurrent, 0, &ma, 0)
		mainCur <- v
	})
	select {
	case v := <-mainCur:
		if v != 0 {
			t.Fatalf("main thread swift_task_getCurrent = %#x, want 0", v)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("main thread swift_task_getCurrent check timed out")
	}
}

// TestMainLoopShutdownWhileIdle runs a child process where Loop.Run sits idle
// with zero work submitted, then stops cleanly without busy-spinning.
func TestMainLoopShutdownWhileIdle(t *testing.T) {
	if os.Getenv("SWIFTGO_A2_MODE") == "idleshutdown" {
		deadline := time.Now().Add(2 * time.Second)
		for !loop.Running() && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		if !loop.Running() {
			t.Fatal("loop never entered Running state")
		}
		// Stay idle for 100ms; CFRunLoopRunInMode must block rather than spin.
		time.Sleep(100 * time.Millisecond)
		if finished := loop.codes()[runFinished&3]; finished != 0 {
			t.Fatalf("idle loop returned runFinished %d times (busy-spin)", finished)
		}
		loop.Stop()
		select {
		case <-loop.Done():
		case <-time.After(2 * time.Second):
			t.Fatal("idle loop did not exit after Stop")
		}
		if loop.Running() {
			t.Fatal("loop still reports Running after Done closed")
		}
		if loop.Do(func() { t.Error("stopped Loop.Do unexpectedly executed callback") }) {
			t.Fatal("stopped Loop.Do returned true, want false")
		}
		// Repeated Stop calls after exit must be safe idempotent no-ops.
		wakesAfter := loop.Wakes()
		loop.Stop()
		loop.Stop()
		if got := loop.Wakes(); got != wakesAfter {
			t.Fatalf("post-exit Stop incremented Wakes from %d to %d", wakesAfter, got)
		}
		os.Stdout.WriteString("IDLE-SHUTDOWN-OK\n")
		os.Stdout.Sync()
		return
	}

	cmd := exec.Command(os.Args[0], "-test.run", "^"+t.Name()+"$", "-test.v", "-test.timeout", "30s")
	cmd.Env = append(os.Environ(), "SWIFTGO_A2_MODE=idleshutdown")
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "IDLE-SHUTDOWN-OK") {
		t.Fatalf("idle shutdown child failed (err=%v):\n%s", err, out)
	}
}

// TestMainLoopShutdownAfterBurst runs a child process that dispatches a
// concurrent burst of Do blocks and @MainActor async calls from off-main
// goroutines, drains them, and shuts down cleanly with zero leaked entries.
func TestMainLoopShutdownAfterBurst(t *testing.T) {
	if os.Getenv("SWIFTGO_A2_MODE") == "burstshutdown" {
		rt := asyncRuntime(t)
		callVoid(t, "$s12swiftfixture8a2xResetyyF")

		const workers = 32
		var doCount atomic.Int64
		var wg sync.WaitGroup
		for i := range workers {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				runtime.LockOSThread()
				defer runtime.UnlockOSThread()
				if OnMainThread() {
					t.Errorf("worker %d unexpectedly on main thread", i)
					return
				}

				doneDo := make(chan struct{}, 1)
				loop.Do(func() {
					if !OnMainThread() {
						t.Errorf("Do(%d) ran off main thread", i)
					}
					doCount.Add(1)
					doneDo <- struct{}{}
				})
				select {
				case <-doneDo:
				case <-time.After(10 * time.Second):
					t.Errorf("Do(%d) timed out", i)
					return
				}

				out := runMainActor(t, rt, a2MainYieldAFP, uintptr(i))
				if int(out.Value) != i+1 {
					t.Errorf("a2xMainYield(%d) = %d, want %d", i, int(out.Value), i+1)
				}
			}(i)
		}
		wg.Wait()

		if got := doCount.Load(); got != workers {
			t.Fatalf("doCount = %d, want %d", got, workers)
		}
		if got := callInt(t, "$s12swiftfixture15a2xReadMainRunsSiyF"); got != workers {
			t.Fatalf("a2xMainRuns = %d, want %d", got, workers)
		}
		if got := callInt(t, "$s12swiftfixture18a2xReadOffMainRunsSiyF"); got != 0 {
			t.Fatalf("a2xOffMainRuns = %d, want 0", got)
		}
		if got := swiftcall.AsyncCallsLive(); got != 0 {
			t.Fatalf("AsyncCallsLive = %d, want 0", got)
		}
		if got := swiftcall.AsyncDoubleCompletions(); got != 0 {
			t.Fatalf("AsyncDoubleCompletions = %d, want 0", got)
		}
		if got := swiftcall.AsyncOrphanCompletions(); got != 0 {
			t.Fatalf("AsyncOrphanCompletions = %d, want 0", got)
		}

		loop.Stop()
		select {
		case <-loop.Done():
		case <-time.After(2 * time.Second):
			t.Fatal("burst loop did not exit after Stop")
		}
		os.Stdout.WriteString("BURST-SHUTDOWN-OK\n")
		os.Stdout.Sync()
		return
	}

	cmd := exec.Command(os.Args[0], "-test.run", "^"+t.Name()+"$", "-test.v", "-test.timeout", "30s")
	cmd.Env = append(os.Environ(), "SWIFTGO_A2_MODE=burstshutdown")
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "BURST-SHUTDOWN-OK") {
		t.Fatalf("burst shutdown child failed (err=%v):\n%s", err, out)
	}
}
