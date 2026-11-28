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
)

// TestMainLoopConcurrentDoBurstAndGuards stress-tests concurrent Do bursts,
// nil callbacks, nil/zero-value receivers, and off-main Run refusals against
// the live main loop under -race.
func TestMainLoopConcurrentDoBurstAndGuards(t *testing.T) {
	const (
		workers      = 24
		opsPerWorker = 16
	)
	var (
		ran        atomic.Int64
		offMain    atomic.Int64
		guardWg    sync.WaitGroup
		burstWg    sync.WaitGroup
		doneBlocks = make(chan struct{}, workers*opsPerWorker)
	)

	// Hammer nil, zero-value, and fresh off-main Loops concurrently.
	for i := range 8 {
		guardWg.Add(1)
		go func(i int) {
			defer guardWg.Done()
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()

			var nilLoop *Loop
			var zero Loop
			for range 16 {
				if nilLoop.Do(func() { t.Errorf("nil Loop.Do executed") }) {
					t.Errorf("nil Loop.Do returned true")
				}
				nilLoop.Stop()
				_ = nilLoop.Running()
				_ = nilLoop.Done()
				_ = nilLoop.Wakes()
				_ = nilLoop.codes()
				_ = nilLoop.Handled()

				if zero.Do(func() { t.Errorf("zero Loop.Do executed") }) {
					t.Errorf("zero Loop.Do returned true")
				}
				zero.Stop()
				if err := zero.Run(); err == nil {
					t.Errorf("zero Loop.Run succeeded")
				}
				_ = zero.Running()
				_ = zero.Done()
				_ = zero.Wakes()
				_ = zero.codes()
				_ = zero.Handled()

				if !OnMainThread() {
					l, err := New()
					if err != nil {
						t.Errorf("worker %d New: %v", i, err)
						return
					}
					if err := l.Run(); err == nil {
						t.Errorf("worker %d off-main Run succeeded", i)
					}
					l.Stop()
					l.Stop()
				}
			}
		}(i)
	}

	// Concurrent burst of Do(fn) and Do(nil) against the running main loop.
	for i := range workers {
		burstWg.Add(1)
		go func(i int) {
			defer burstWg.Done()
			for j := range opsPerWorker {
				if (i+j)%4 == 0 {
					loop.Do(nil)
				}
				loop.Do(func() {
					if !OnMainThread() {
						offMain.Add(1)
					}
					ran.Add(1)
					doneBlocks <- struct{}{}
				})
				_ = loop.Running()
				_ = loop.Wakes()
				_ = loop.Handled()
				_ = loop.codes()
			}
		}(i)
	}

	burstWg.Wait()
	const wantRan = workers * opsPerWorker
	deadline := time.After(10 * time.Second)
	for received := 0; received < wantRan; received++ {
		select {
		case <-doneBlocks:
		case <-deadline:
			t.Fatalf("timed out waiting for Do burst: got %d/%d", received, wantRan)
		}
	}
	guardWg.Wait()

	if got := ran.Load(); got != wantRan {
		t.Fatalf("Do burst executed %d callbacks, want %d", got, wantRan)
	}
	if got := offMain.Load(); got != 0 {
		t.Fatalf("Do burst ran %d callbacks off main thread, want 0", got)
	}
}

// TestMainLoopRapidCyclesAndConcurrentDoStress runs a dedicated child process
// that exercises rapid New/Run/Stop cycles directly on the main thread, proves
// repeated New() calls never exhaust purego's callback table (>2000 Loops),
// stresses concurrent Do bursts + duplicate Stops across cycle boundaries, and
// verifies post-exit Run refusal and pre-stopped Loop behavior under -race.
func TestMainLoopRapidCyclesAndConcurrentDoStress(t *testing.T) {
	if os.Getenv("SWIFTGO_A2_MODE") == "rapidcycles" {
		runRapidCyclesChild(t)
		return
	}

	cmd := exec.Command(os.Args[0], "-test.run", "^"+t.Name()+"$", "-test.v", "-test.timeout", "60s")
	cmd.Env = append(os.Environ(), "SWIFTGO_A2_MODE=rapidcycles")
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "RAPID-CYCLES-OK") {
		t.Fatalf("rapid cycles child failed (err=%v):\n%s", err, out)
	}
}

func runRapidCyclesChild(t *testing.T) {
	runOnMain := func(fn func()) {
		done := make(chan struct{})
		mainThreadTasks <- func() {
			defer close(done)
			fn()
		}
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatal("main-thread task timed out")
		}
	}

	// 1. Allocate >2000 Loops to prove New() shares one process-wide purego
	// callback instead of exhausting purego's fixed 2000-callback table.
	const allocCount = 2500
	for i := range allocCount {
		l, err := New()
		if err != nil {
			t.Fatalf("New() #%d failed: %v", i, err)
		}
		if l.Running() {
			t.Fatalf("fresh Loop #%d reported Running=true", i)
		}
	}

	// 2. Pre-stopped Loop: Stop before Run must exit immediately, close Done,
	// and refuse a subsequent Run call.
	preStopped, err := New()
	if err != nil {
		t.Fatalf("New(preStopped): %v", err)
	}
	preStopped.Stop()
	var preErr, secondErr error
	runOnMain(func() {
		preErr = preStopped.Run()
		secondErr = preStopped.Run()
	})
	if preErr != nil {
		t.Fatalf("pre-stopped Run = %v, want nil", preErr)
	}
	if secondErr == nil {
		t.Fatal("second Run on exited pre-stopped Loop succeeded, want error")
	}
	select {
	case <-preStopped.Done():
	default:
		t.Fatal("pre-stopped Loop.Done() not closed after Run returned")
	}
	if preStopped.Running() {
		t.Fatal("pre-stopped Loop still Running after exit")
	}

	// 3. Rapid New/Run/Do-burst/concurrent-Stop cycles on the real main thread.
	const (
		cycles  = 48
		workers = 12
		perWork = 4
	)
	var totalCallbacks atomic.Int64
	var offMain atomic.Int64

	for c := range cycles {
		l, err := New()
		if err != nil {
			t.Fatalf("cycle %d: New: %v", c, err)
		}

		runErrCh := make(chan error, 1)
		mainThreadTasks <- func() {
			runErrCh <- l.Run()
		}

		// Wait briefly for Run to enter on the main thread (or enqueue Do
		// immediately on alternating cycles to also test pre-Run Do + Stop races).
		if c%2 == 0 {
			deadline := time.Now().Add(2 * time.Second)
			for !l.Running() && time.Now().Before(deadline) {
				runtime.Gosched()
			}
		}

		var blockDone sync.WaitGroup
		var submitWg sync.WaitGroup
		for w := range workers {
			submitWg.Add(1)
			go func(w int) {
				defer submitWg.Done()
				for j := range perWork {
					if (w+j)%3 == 0 {
						l.Do(nil)
					}
					blockDone.Add(1)
					l.Do(func() {
						defer blockDone.Done()
						if !OnMainThread() {
							offMain.Add(1)
						}
						totalCallbacks.Add(1)
					})
				}
			}(w)
		}
		submitWg.Wait()

		// Wait for all submitted Do callbacks to run on the main thread before
		// racing concurrent Stop() calls from multiple goroutines.
		drained := make(chan struct{})
		go func() {
			blockDone.Wait()
			close(drained)
		}()
		select {
		case <-drained:
		case <-time.After(10 * time.Second):
			t.Fatalf("cycle %d: Do burst did not drain within 10s", c)
		}

		// Concurrent duplicate Stop() calls.
		var stopWg sync.WaitGroup
		for range 4 {
			stopWg.Add(1)
			go func() {
				defer stopWg.Done()
				l.Stop()
			}()
		}
		stopWg.Wait()

		select {
		case err := <-runErrCh:
			if err != nil {
				t.Fatalf("cycle %d: Run returned error: %v", c, err)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("cycle %d: Run did not exit after Stop", c)
		}

		select {
		case <-l.Done():
		default:
			t.Fatalf("cycle %d: Done() not closed after Run returned", c)
		}
		if l.Running() {
			t.Fatalf("cycle %d: Running() still true after exit", c)
		}

		// Post-exit Stop must be an idempotent no-op (no extra wakes).
		wakesAfter := l.Wakes()
		l.Stop()
		l.Stop()
		if got := l.Wakes(); got != wakesAfter {
			t.Fatalf("cycle %d: post-exit Stop changed Wakes from %d to %d", c, wakesAfter, got)
		}

		// Second Run on an exited Loop must fail cleanly on the main thread.
		var rerunErr error
		runOnMain(func() {
			rerunErr = l.Run()
		})
		if rerunErr == nil {
			t.Fatalf("cycle %d: second Run on exited Loop succeeded, want error", c)
		}
	}

	const wantTotal = cycles * workers * perWork
	if got := totalCallbacks.Load(); got != wantTotal {
		t.Fatalf("totalCallbacks = %d, want %d", got, wantTotal)
	}
	if got := offMain.Load(); got != 0 {
		t.Fatalf("offMain = %d, want 0", got)
	}

	os.Stdout.WriteString("RAPID-CYCLES-OK\n")
	os.Stdout.Sync()
}
