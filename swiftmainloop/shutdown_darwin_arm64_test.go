//go:build darwin && arm64

package swiftmainloop

import (
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
)

// Cancellation and shutdown, the slice's fourth PASS clause.
//
// A1 established what cancellation means here and this slice does not widen
// it: only a cancellation delivered BEFORE the enqueue is deterministic,
// because that is the only arrangement in which the callee's first
// Task.isCancelled read has a defined answer, and because a swift_task_cancel
// that lands after the runtime has reclaimed the task writes into whatever now
// occupies the address. Both isolations are checked, because the cancellation
// flag lives in the task and the hop happens after it: an implementation that
// lost the flag across the hop would answer correctly for a non-isolated
// callee and wrongly for these two.

// TestA2CancelBeforeEnqueueIsSeenByTheActor cancels an actor call before it is
// scheduled. The BOTH-POLARITIES form is the point: the same callee, cancelled
// and not, must answer differently, or the gate is satisfied by a callee that
// always answers -1.
func TestA2CancelBeforeEnqueueIsSeenByTheActor(t *testing.T) {
	rt := asyncRuntime(t)
	self, release := a2Actor(t)
	defer release()

	cancelled := func(cancel bool) int {
		c, err := a2ActorPlan(a2ActorCancelTjTu).StartWith(rt, asyncFn(t, a2ActorCancelTjTu), self, 0, []uintptr{5})
		if err != nil {
			t.Fatalf("StartWith: %v", err)
		}
		defer c.Release()
		if cancel {
			if err := c.Cancel(); err != nil {
				t.Fatalf("Cancel: %v", err)
			}
		}
		if err := c.Enqueue(); err != nil {
			t.Fatalf("Enqueue: %v", err)
		}
		return int(waitCall(t, c, a2ActorCancelTjTu).Value)
	}
	if got := cancelled(true); got != -1 {
		t.Errorf("cancelled A2xActor.stepCancelPoll(5) = %d, want -1", got)
	}
	if got := cancelled(false); got != 7 {
		t.Errorf("uncancelled A2xActor.stepCancelPoll(5) = %d, want 7", got)
	}
}

// TestA2CancelBeforeEnqueueIsSeenByTheMainActor is the same, hopped to the
// main thread instead of to an actor's own executor.
func TestA2CancelBeforeEnqueueIsSeenByTheMainActor(t *testing.T) {
	rt := asyncRuntime(t)
	cancelled := func(cancel bool) int {
		c, err := a2Plan(a2MainCancelAFP).Start(rt, asyncFn(t, a2MainCancelAFP), []uintptr{5})
		if err != nil {
			t.Fatalf("Start: %v", err)
		}
		defer c.Release()
		if cancel {
			if err := c.Cancel(); err != nil {
				t.Fatalf("Cancel: %v", err)
			}
		}
		if err := c.Enqueue(); err != nil {
			t.Fatalf("Enqueue: %v", err)
		}
		return int(waitCall(t, c, a2MainCancelAFP).Value)
	}
	if got := cancelled(true); got != -1 {
		t.Errorf("cancelled a2xMainCancelPoll(5) = %d, want -1", got)
	}
	if got := cancelled(false); got != 7 {
		t.Errorf("uncancelled a2xMainCancelPoll(5) = %d, want 7", got)
	}
}

// TestA2ShutdownLeavesNoEntry is the shutdown half. It runs LAST by name
// ordering within the package only by accident, so it does not assert that
// nothing is live at process exit — it asserts that the calls IT started are
// not live, and that no completion was ever delivered twice or delivered to a
// released call, which are the two failures that would be silent.
func TestA2ShutdownLeavesNoEntry(t *testing.T) {
	rt := asyncRuntime(t)
	self, release := a2Actor(t)
	before := swiftcall.AsyncCallsLive()
	for i := 0; i < 8; i++ {
		runActor(t, rt, self, a2ActorStepTjTu, uintptr(i))
		runMainActor(t, rt, a2MainStepAFP, uintptr(i))
	}
	release()
	if got := swiftcall.AsyncCallsLive(); got != before {
		t.Errorf("AsyncCallsLive = %d after sixteen released calls, was %d before", got, before)
	}
	if got := swiftcall.AsyncDoubleCompletions(); got != 0 {
		t.Errorf("AsyncDoubleCompletions = %d, want 0", got)
	}
	if got := swiftcall.AsyncOrphanCompletions(); got != 0 {
		t.Errorf("AsyncOrphanCompletions = %d, want 0", got)
	}
	// The loop is still running here, and TestMain stops it after the
	// suite returns. A loop that could not be stopped would hang the
	// process at exit rather than fail a test, which is why the fourth
	// tooth exists.
	if !loop.running.Load() {
		t.Fatal("the loop stopped before the suite did")
	}
}
