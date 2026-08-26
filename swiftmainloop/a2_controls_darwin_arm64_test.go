//go:build darwin && arm64

package swiftmainloop

import (
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tmc/swiftgo/swiftcall"
)

// A2's four teeth, run rather than argued. The roadmap names them: run the
// main-actor call on a worker, bypass actor enqueue, prohibit valid reentry,
// and stop the pump without its wake event. Each must make the gate it serves
// fail, and each below does — in a live run, in this package.
//
// Two of them need the process's main thread to behave differently, so they
// run in a child copy of this test binary with an environment variable
// TestMain reads. Each child prints CONTROL-OK from a correct observation
// before it does the wrong thing, so a child that reports the expected failure
// for an unrelated reason is rejected.

// TestA2ToothBypassActorEnqueue is the second tooth. The same body, the same
// counters, the same Go harness, with the actor isolation removed on the Swift
// side: the overlap counter must fire. If it does not, a2xOverlaps cannot fire
// at all and every zero this slice reports is vacuous.
func TestA2ToothBypassActorEnqueue(t *testing.T) {
	rt := asyncRuntime(t)
	callVoid(t, "$s12swiftfixture8a2xResetyyF")
	const (
		n   = 32
		afp = "$s12swiftfixture17a2xUnisolatedStepyS2iYaFTu"
	)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			c, err := swiftcall.AsyncPlan{Symbol: afp, Args: 1, Result: swiftcall.AsyncResultInt}.Start(rt, asyncFn(t, afp), []uintptr{uintptr(i)})
			if err != nil {
				t.Errorf("Start: %v", err)
				return
			}
			defer c.Release()
			if err := c.Enqueue(); err != nil {
				t.Errorf("Enqueue: %v", err)
				return
			}
			waitCall(t, c, afp)
		}(i)
	}
	wg.Wait()
	if got := callInt(t, "$s12swiftfixture16a2xReadCompletedSiyF"); got != n {
		t.Fatalf("a2xCompleted = %d, want %d", got, n)
	}
	overlaps := callInt(t, "$s12swiftfixture15a2xReadOverlapsSiyF")
	t.Logf("unisolated: a2xOverlaps = %d over %d concurrent calls", overlaps, n)
	if overlaps == 0 {
		t.Fatalf("a2xOverlaps stayed 0 with the isolation removed; the counter cannot fire, so TestA2ActorConcurrentCallsDoNotOverlap proves nothing")
	}
}

// TestA2ToothProhibitValidReentry is the third tooth. Swift actors are
// reentrant, and a binding that serialised whole calls would still pass the
// overlap gate. Here the harness holds one mutex across each call — the
// prohibition — and the reentry counter must go to zero, which is what
// TestA2ActorAdmitsReentry requires to be non-zero.
func TestA2ToothProhibitValidReentry(t *testing.T) {
	rt := asyncRuntime(t)
	self, release := a2Actor(t)
	defer release()
	callVoid(t, "$s12swiftfixture8a2xResetyyF")
	const n = 32
	var mu sync.Mutex
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			mu.Lock()
			defer mu.Unlock()
			runActor(t, rt, self, a2ActorYieldTjTu, uintptr(i))
		}(i)
	}
	wg.Wait()
	if got := callInt(t, "$s12swiftfixture16a2xReadCompletedSiyF"); got != n {
		t.Fatalf("a2xCompleted = %d, want %d", got, n)
	}
	if got := callInt(t, "$s12swiftfixture15a2xReadReentersSiyF"); got != 0 {
		t.Fatalf("a2xReenters = %d with every call serialised; the reentry counter fires without reentry, so TestA2ActorAdmitsReentry is not about reentry", got)
	}
}

// TestA2ToothMainActorCallOnAWorker is the first tooth: a process whose main
// thread does not drain the main queue. The main-actor call is then not slow,
// it does not complete at all, and the gate that says it ran on the main
// thread cannot even be reached.
func TestA2ToothMainActorCallOnAWorker(t *testing.T) {
	runA2Child(t, "nopump", "MAIN-ACTOR-CALL-DID-NOT-COMPLETE")
}

// TestA2ToothStopWithoutWake is the fourth tooth: the stop flag set with no
// main-queue block behind it. The loop is parked in CFRunLoopRunInMode and
// nothing tells it to look.
func TestA2ToothStopWithoutWake(t *testing.T) {
	runA2Child(t, "stopnowake", "RUN-DID-NOT-RETURN")
}

// a2ChildBudget is how long a child waits for the thing that must not happen.
// It is a bound on an ABSENCE, so a longer budget only makes the control
// stronger and a shorter one weaker; it is not a timing claim about the code.
const a2ChildBudget = 5 * time.Second

func runA2Child(t *testing.T, mode, want string) {
	t.Helper()
	if os.Getenv("SWIFTGO_A2_MODE") == mode {
		a2Child(t, mode)
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run", "^"+t.Name()+"$", "-test.v", "-test.timeout", "5m")
	cmd.Env = append(os.Environ(), "SWIFTGO_A2_MODE="+mode)
	out, err := cmd.CombinedOutput()
	text := string(out)
	if !strings.Contains(text, "CONTROL-OK") {
		t.Fatalf("the child never made its control observation, so what it reports says nothing:\n%s", text)
	}
	if !strings.Contains(text, want) {
		t.Fatalf("the child did not report %q, so this tooth did not bite:\n%s", want, text)
	}
	if err != nil {
		t.Logf("child exited with %v (expected: it reports the failure and fails)", err)
	}
}

func a2Child(t *testing.T, mode string) {
	switch mode {
	case "nopump":
		// TestMain did not start the loop. The control first: the
		// main queue is genuinely undrained, which is shown by a block
		// this process enqueued not running.
		ran := make(chan struct{}, 1)
		loop.Do(func() { ran <- struct{}{} })
		select {
		case <-ran:
			t.Fatal("a main-queue block ran with no pump; this child is not the process it claims to be")
		case <-time.After(time.Second):
		}
		os.Stdout.WriteString("CONTROL-OK\n")
		os.Stdout.Sync()

		rt := asyncRuntime(t)
		const afp = "$s12swiftfixture11a2xMainStepyS2iYaFTu"
		c, err := swiftcall.AsyncPlan{Symbol: afp, Args: 1, Result: swiftcall.AsyncResultInt}.Start(rt, asyncFn(t, afp), []uintptr{41})
		if err != nil {
			t.Fatalf("Start: %v", err)
		}
		defer c.Release()
		if err := c.Enqueue(); err != nil {
			t.Fatalf("Enqueue: %v", err)
		}
		done := make(chan swiftcall.AsyncOutcome, 1)
		go func() { done <- c.Wait() }()
		select {
		case o := <-done:
			t.Fatalf("the main-actor call completed with %d and no pump; the pump is not load-bearing and TestA2MainActorRunsOnTheMainThread is not about it", o.Value)
		case <-time.After(a2ChildBudget):
			os.Stdout.WriteString("MAIN-ACTOR-CALL-DID-NOT-COMPLETE\n")
			os.Stdout.Sync()
		}
		// The call is deliberately left in flight: it cannot be
		// completed in this process. Release above gives up the
		// registry entry; the task itself is abandoned and the process
		// exits.
		t.Fatal("this child exists to report the absence above")

	case "stopnowake":
		// The control: the loop IS running and does drain.
		ran := make(chan struct{}, 1)
		loop.Do(func() { ran <- struct{}{} })
		select {
		case <-ran:
		case <-time.After(a2ChildBudget):
			t.Fatal("the loop did not drain its own block; this child is not the process it claims to be")
		}
		os.Stdout.WriteString("CONTROL-OK\n")
		os.Stdout.Sync()

		loop.stopWithoutWake()
		select {
		case <-a2RunReturned:
			t.Fatal("Run returned with the stop flag alone; the wake event is not load-bearing and TestMain's shutdown says nothing")
		case <-time.After(a2ChildBudget):
			os.Stdout.WriteString("RUN-DID-NOT-RETURN\n")
			os.Stdout.Sync()
		}
		t.Fatal("this child exists to report the absence above")
	}
}
