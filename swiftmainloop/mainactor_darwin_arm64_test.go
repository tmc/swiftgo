//go:build darwin && arm64

package swiftmainloop

import (
	"runtime"
	"sync"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
)

// The main-actor gates.
//
// A @MainActor async function's ABI is an ordinary async function's: one
// direct symbol, one Tu, no receiver, no metatype. Nothing in the CALL says
// "main actor". The hop is emitted in the CALLEE's prologue, which asks the
// runtime to switch to the main-actor executor, and that executor enqueues
// onto libdispatch's main queue. So the caller's whole obligation is that
// something drains the main queue — and if nothing does, the call does not
// fail, it never resumes.

const (
	a2MainStepAFP   = "$s12swiftfixture11a2xMainStepyS2iYaFTu"
	a2MainYieldAFP  = "$s12swiftfixture12a2xMainYieldyS2iYaFTu"
	a2MainCancelAFP = "$s12swiftfixture17a2xMainCancelPollyS2iYaFTu"
)

func a2Plan(sym string) swiftcall.AsyncPlan {
	return swiftcall.AsyncPlan{Symbol: sym, Args: 1, Result: swiftcall.AsyncResultInt}
}

// runMainActor starts, enqueues, waits and releases one main-actor call.
// It is enqueued with swift_task_enqueueGlobal — the GLOBAL executor — on
// purpose: the caller does not choose the main actor, the callee does.
func runMainActor(t *testing.T, rt *swiftcall.AsyncRuntime, afp string, arg uintptr) swiftcall.AsyncOutcome {
	t.Helper()
	// Errorf and not Fatalf, for waitCall's reason: this runs on a WORKER
	// goroutine, and Goexit there kills the worker before it can hand its
	// result back, turning a named failure into a hang.
	fn, ok := asyncFnOK(t, afp)
	if !ok {
		return swiftcall.AsyncOutcome{}
	}
	c, err := a2Plan(afp).Start(rt, fn, []uintptr{arg})
	if err != nil {
		t.Errorf("Start %s: %v", afp, err)
		return swiftcall.AsyncOutcome{}
	}
	defer c.Release()
	if err := c.Enqueue(); err != nil {
		t.Errorf("Enqueue %s: %v", afp, err)
		return swiftcall.AsyncOutcome{}
	}
	return waitCall(t, c, afp)
}

// TestA2MainActorRunsOnTheMainThread is the slice's third PASS clause. The
// answer comes from SWIFT: the body asks pthread_main_np on the thread it is
// running on and the counter it moves is read back afterwards. A Go-side
// answer would be about the goroutine that waited.
func TestA2MainActorRunsOnTheMainThread(t *testing.T) {
	rt := asyncRuntime(t)
	callVoid(t, "$s12swiftfixture8a2xResetyyF")

	// The caller is deliberately pinned to a thread that is NOT the main
	// thread, so "it ran on the main thread" cannot be satisfied by the
	// body running wherever the caller happened to be.
	done := make(chan swiftcall.AsyncOutcome, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if OnMainThread() {
			t.Error("the worker goroutine is on the main thread; this gate cannot tell a hop from an accident")
		}
		done <- runMainActor(t, rt, a2MainStepAFP, 41)
	}()
	out := <-done
	if int(out.Value) != 42 {
		t.Errorf("a2xMainStep(41) = %d, want 42", out.Value)
	}
	if got := callInt(t, "$s12swiftfixture15a2xReadMainRunsSiyF"); got != 1 {
		t.Errorf("a2xMainRuns = %d, want 1: the body did not report running on the main thread", got)
	}
	if got := callInt(t, "$s12swiftfixture18a2xReadOffMainRunsSiyF"); got != 0 {
		t.Errorf("a2xOffMainRuns = %d, want 0", got)
	}
}

// TestA2MainActorStaysOnTheMainThreadAcrossASuspension asks the same question
// after a suspension. A hop that happened once and was then lost passes the
// gate above.
func TestA2MainActorStaysOnTheMainThreadAcrossASuspension(t *testing.T) {
	rt := asyncRuntime(t)
	callVoid(t, "$s12swiftfixture8a2xResetyyF")
	const n = 16
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			out := runMainActor(t, rt, a2MainYieldAFP, uintptr(i))
			if int(out.Value) != i+1 {
				t.Errorf("a2xMainYield(%d) = %d, want %d", i, out.Value, i+1)
			}
		}(i)
	}
	wg.Wait()
	if got := callInt(t, "$s12swiftfixture15a2xReadMainRunsSiyF"); got != n {
		t.Errorf("a2xMainRuns = %d, want %d", got, n)
	}
	if got := callInt(t, "$s12swiftfixture18a2xReadOffMainRunsSiyF"); got != 0 {
		t.Errorf("a2xOffMainRuns = %d, want 0", got)
	}
	if got := callInt(t, "$s12swiftfixture020a2xReadMainResumedOnD0SiyF"); got != n {
		t.Errorf("a2xMainResumedOnMain = %d, want %d: the body resumed off the main thread", got, n)
	}
	if got := callInt(t, "$s12swiftfixture021a2xReadMainResumedOffD0SiyF"); got != 0 {
		t.Errorf("a2xMainResumedOffMain = %d, want 0", got)
	}
}
