//go:build darwin && arm64

package swiftmainloop

import (
	"sync"
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
)

// The actor gates.
//
// An actor's method is NOT reached the way A1's top-level functions are. Under
// library evolution the direct symbol is not exported at all; what is exported
// is the dispatch thunk, Tj, and its own async function pointer, TjTu. Read
// out of the thunk's disassembly on this image:
//
//	ldr x8, [x20]        ; the receiver's metadata
//	ldr x8, [x8, #0x80]  ; the vtable slot: the real callee's async fn ptr
//	ldp w9, w0, [x8]     ; its self-relative entry and its context size
//	bl  swift_task_alloc ; the THUNK allocates the callee's frame
//	...                  ; writes {parent, resume} and tail branches
//
// So the caller allocates the THUNK's context — 32 bytes, from TjTu — and the
// thunk allocates the callee's from a size it reads at run time out of the
// receiver's dynamic type. A1 and F2 refused an actor method on the grounds
// that "no symbol can tell a caller the overridden body's size"; that is true
// and it is not an obstacle, because the caller never needs it. The refusal is
// lifted for this shape and left standing for a protocol requirement and a
// non-final class method, neither of which was run.
//
// Nothing about the hop to the actor's executor is the caller's business
// either: it is emitted in the real callee's prologue, past the thunk.

const (
	a2ActorStepTjTu   = "$s12swiftfixture8A2xActorC4stepyS2iYaFTjTu"
	a2ActorYieldTjTu  = "$s12swiftfixture8A2xActorC9stepYieldyS2iYaFTjTu"
	a2ActorCancelTjTu = "$s12swiftfixture8A2xActorC14stepCancelPollyS2iYaFTjTu"
)

// a2Actor returns a live A2xActor at +1 and the release the caller owes.
func a2Actor(t *testing.T) (self uintptr, release func()) {
	t.Helper()
	var a [7]uintptr
	r, _, _, _, err := swiftcall.Call(sym(t, "$s12swiftfixture11a2xActorNewAA03A2xC0CyF"), 0, &a, 0)
	if err != nil {
		t.Fatalf("a2xActorNew: %v", err)
	}
	if r == 0 {
		t.Fatal("a2xActorNew returned nil")
	}
	h, err := dl.Dlopen("/usr/lib/swift/libswiftCore.dylib", dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatalf("libswiftCore: %v", err)
	}
	rel, err := dl.Dlsym(h, "swift_release")
	if err != nil {
		t.Fatalf("swift_release: %v", err)
	}
	return r, func() {
		var a [7]uintptr
		swiftcall.Call(rel, r, &a, 0)
	}
}

func a2ActorPlan(sym string) swiftcall.AsyncPlan {
	return swiftcall.AsyncPlan{Symbol: sym, Args: 1, Result: swiftcall.AsyncResultInt, Self: true}
}

// runActor starts, enqueues, waits and releases one actor call. The receiver
// is BORROWED for the whole call: nothing on the path retains it, so the
// caller's +1 must outlive the completion, not the enqueue.
//
// Its failures are Errorf and not Fatalf, for waitCall's reason: this runs on a
// WORKER goroutine, and Goexit there kills the worker before it can hand its
// result back, turning a named failure into a hang.
func runActor(t *testing.T, rt *swiftcall.AsyncRuntime, self uintptr, afp string, arg uintptr) swiftcall.AsyncOutcome {
	t.Helper()
	fn, ok := asyncFnOK(t, afp)
	if !ok {
		return swiftcall.AsyncOutcome{}
	}
	c, err := a2ActorPlan(afp).StartWith(rt, fn, self, 0, []uintptr{arg})
	if err != nil {
		t.Errorf("StartWith %s: %v", afp, err)
		return swiftcall.AsyncOutcome{}
	}
	defer c.Release()
	if err := c.Enqueue(); err != nil {
		t.Errorf("Enqueue %s: %v", afp, err)
		return swiftcall.AsyncOutcome{}
	}
	return waitCall(t, c, afp)
}

// TestA2ActorThunkContextSizeIsTheThunksOwn is the control for everything
// below: it says the size the caller allocates comes from the thunk's own
// async function pointer, and that the thunk's entry is the thunk.
func TestA2ActorThunkContextSizeIsTheThunksOwn(t *testing.T) {
	for _, tc := range []struct{ tj, tjtu string }{
		{"$s12swiftfixture8A2xActorC4stepyS2iYaFTj", a2ActorStepTjTu},
		{"$s12swiftfixture8A2xActorC9stepYieldyS2iYaFTj", a2ActorYieldTjTu},
		{"$s12swiftfixture8A2xActorC14stepCancelPollyS2iYaFTj", a2ActorCancelTjTu},
	} {
		fn := asyncFn(t, tc.tjtu)
		if direct := sym(t, tc.tj); fn.Entry != direct {
			t.Errorf("%s: entry %#x, dlsym of the thunk %#x", tc.tjtu, fn.Entry, direct)
		}
		t.Logf("%s contextSize=%d", tc.tj, fn.ContextSize)
	}
	// The direct symbol of an actor method is not exported. If it ever
	// were, this gate would be the place that noticed, because the whole
	// thunk argument above would stop being necessary.
	if _, err := dlsymOptional(libPath, "$s12swiftfixture8A2xActorC4stepyS2iYaF"); err == nil {
		t.Error("the actor method's DIRECT symbol resolved; this image does not need the dispatch thunk and the reasoning above is about a different image")
	}
}

func dlsymOptional(lib, name string) (uintptr, error) {
	h, err := dl.Dlopen(lib, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		return 0, err
	}
	return dl.Dlsym(h, name)
}

// TestA2ActorCallReturnsTheActorsAnswer is the smallest actor gate: one call,
// through the thunk, with the receiver in x20.
func TestA2ActorCallReturnsTheActorsAnswer(t *testing.T) {
	rt := asyncRuntime(t)
	self, release := a2Actor(t)
	defer release()
	callVoid(t, "$s12swiftfixture8a2xResetyyF")
	out := runActor(t, rt, self, a2ActorStepTjTu, 7)
	if int(out.Value) != 8 {
		t.Errorf("A2xActor.step(7) = %d, want 8", out.Value)
	}
	if got := callInt(t, "$s12swiftfixture16a2xReadCompletedSiyF"); got != 1 {
		t.Fatalf("a2xCompleted = %d, want 1: the body did not run", got)
	}
}

// TestA2ActorConcurrentCallsDoNotOverlap is the slice's first PASS clause.
//
// What is asserted is MUTUAL EXCLUSION and completeness, not a particular
// interleaving. Swift does not define the order in which independently
// enqueued jobs run, so a gate that pinned one order would be asserting a
// promise nobody made; a2xOrderLog is logged rather than compared for that
// reason.
func TestA2ActorConcurrentCallsDoNotOverlap(t *testing.T) {
	rt := asyncRuntime(t)
	self, release := a2Actor(t)
	defer release()
	callVoid(t, "$s12swiftfixture8a2xResetyyF")
	const n = 32
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			out := runActor(t, rt, self, a2ActorStepTjTu, uintptr(i))
			if int(out.Value) != i+1 {
				t.Errorf("A2xActor.step(%d) = %d, want %d", i, out.Value, i+1)
			}
		}(i)
	}
	wg.Wait()
	if got := callInt(t, "$s12swiftfixture16a2xReadCompletedSiyF"); got != n {
		t.Fatalf("a2xCompleted = %d, want %d; a zero-overlap result is vacuous if the bodies did not run", got, n)
	}
	if got := callInt(t, "$s12swiftfixture15a2xReadOverlapsSiyF"); got != 0 {
		t.Errorf("a2xOverlaps = %d, want 0: two actor bodies were inside at once", got)
	}
	t.Logf("a2xOrderLog = %d (one serial order; not compared)", callInt(t, "$s12swiftfixture15a2xReadOrderLogSiyF"))
}

// TestA2ActorAdmitsReentry is the slice's second PASS clause, and it is the
// one that fails if the binding is MORE exclusive than Swift. A Swift actor is
// reentrant: while one body is parked at a suspension point another may enter.
// A binding that serialised whole calls would pass the overlap gate above and
// deadlock any body that awaited its own actor.
func TestA2ActorAdmitsReentry(t *testing.T) {
	rt := asyncRuntime(t)
	self, release := a2Actor(t)
	defer release()
	const n = 32
	var reenters int
	for wave := 0; wave < 5 && reenters == 0; wave++ {
		callVoid(t, "$s12swiftfixture8a2xResetyyF")
		var readyWg, wg sync.WaitGroup
		start := make(chan struct{})
		for i := 0; i < n; i++ {
			readyWg.Add(1)
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				readyWg.Done()
				<-start
				out := runActor(t, rt, self, a2ActorYieldTjTu, uintptr(i))
				if int(out.Value) != i+1 {
					t.Errorf("A2xActor.stepYield(%d) = %d, want %d", i, out.Value, i+1)
				}
			}(i)
		}
		readyWg.Wait()
		close(start)
		wg.Wait()
		if got := callInt(t, "$s12swiftfixture16a2xReadCompletedSiyF"); got != n {
			t.Fatalf("wave %d: a2xCompleted = %d, want %d", wave, got, n)
		}
		if got := callInt(t, "$s12swiftfixture15a2xReadOverlapsSiyF"); got != 0 {
			t.Errorf("wave %d: a2xOverlaps = %d, want 0: two actor bodies ran at once between suspensions", wave, got)
		}
		reenters = callInt(t, "$s12swiftfixture15a2xReadReentersSiyF")
	}
	if reenters == 0 {
		t.Errorf("a2xReenters = 0 across 5 waves: no call entered while another was suspended, so this run does not show that reentry is admitted at all")
	}
}
