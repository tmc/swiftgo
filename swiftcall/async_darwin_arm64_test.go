//go:build darwin && arm64

package swiftcall

import (
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/internal/fixture"
)

// The A1 gates. Every one of them drives a real Swift async function to
// completion from Go through the two funclets in async_darwin_arm64.s: no
// Swift on the call path, no adapter, no takeover of the process's global
// executor.
//
// Read TestA1AsyncFunctionPointerResolves and TestA1AsyncWrapCompletes first.
// They are the controls: the first says the entry the async function pointer
// names is the entry dlsym gives for the direct symbol, and the second says a
// call through this machinery returns the right answer. A fault reported by
// any gate below is only evidence because those two pass in the same binary.

func asyncRuntime(t *testing.T) *AsyncRuntime {
	t.Helper()
	h, err := dl.Dlopen("/usr/lib/swift/libswift_Concurrency.dylib", dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Skipf("libswift_Concurrency: %v", err)
	}
	sym := func(n string) uintptr {
		p, err := dl.Dlsym(h, n)
		if err != nil {
			t.Fatalf("Dlsym(%s): %v", n, err)
		}
		return p
	}
	return &AsyncRuntime{
		TaskCreate:        sym("swift_task_create"),
		TaskEnqueueGlobal: sym("swift_task_enqueueGlobal"),
		TaskAlloc:         sym("swift_task_alloc"),
		TaskDealloc:       sym("swift_task_dealloc"),
		TaskCancel:        sym("swift_task_cancel"),
	}
}

// asyncFn resolves a callee's async function pointer.
func asyncFn(t *testing.T, afp string) AsyncFunction {
	t.Helper()
	fn, err := ReadAsyncFunction(getSymbol(t, libPath, afp))
	if err != nil {
		t.Fatalf("%s: %v", afp, err)
	}
	return fn
}

// callSyncInt calls a no-argument Swift function returning Int.
func callSyncInt(t *testing.T, sym string) uintptr {
	t.Helper()
	var a [7]uintptr
	r1, _, _, _, err := Call(getSymbol(t, libPath, sym), 0, &a, 0)
	if err != nil {
		t.Fatalf("%s: %v", sym, err)
	}
	return r1
}

// runAsync starts, enqueues, waits and releases one call. Release is in a
// defer rather than after the wait so that a failing gate still gives up the
// registry entry: the shutdown gate reads the registry, and a leak left by an
// unrelated failure would be reported as this one's.
func runAsync(t *testing.T, rt *AsyncRuntime, p AsyncPlan, afp string, args ...uintptr) AsyncOutcome {
	t.Helper()
	c, err := p.Start(rt, asyncFn(t, afp), args)
	if err != nil {
		t.Fatalf("Start %s: %v", p.Symbol, err)
	}
	defer c.Release()
	if err := c.Enqueue(); err != nil {
		t.Fatalf("Enqueue %s: %v", p.Symbol, err)
	}
	return c.Wait()
}

// TestA1AsyncFunctionPointerResolves is the first control: the entry an async
// function pointer names is the entry dlsym gives for the direct symbol, and
// the declared context size is per-callee rather than a constant.
func TestA1AsyncFunctionPointerResolves(t *testing.T) {
	sizes := map[uint32]int{}
	for _, tc := range []struct{ direct, afp string }{
		{"$s12swiftfixture7a1xWrapyS2iYaF", "$s12swiftfixture7a1xWrapyS2iYaFTu"},
		{"$s12swiftfixture8a1xYieldyS2iYaF", "$s12swiftfixture8a1xYieldyS2iYaFTu"},
		{"$s12swiftfixture7a1xVoidyySiYaF", "$s12swiftfixture7a1xVoidyySiYaFTu"},
		{"$s12swiftfixture9a1xThrowsyS2iYaKF", "$s12swiftfixture9a1xThrowsyS2iYaKFTu"},
		{"$s12swiftfixture13a1xCancelPollyS2iYaF", "$s12swiftfixture13a1xCancelPollyS2iYaFTu"},
		{"$s12swiftfixture14a1xYieldThreadyS2iYaF", "$s12swiftfixture14a1xYieldThreadyS2iYaFTu"},
	} {
		direct := getSymbol(t, libPath, tc.direct)
		fn := asyncFn(t, tc.afp)
		if fn.Entry != direct {
			t.Errorf("%s: entry %#x, dlsym of the direct symbol %#x", tc.afp, fn.Entry, direct)
		}
		sizes[fn.ContextSize]++
		t.Logf("%s entry=%#x size=%d", tc.direct, fn.Entry, fn.ContextSize)
	}
	// The size is a property of the callee's body. If every fixture agreed
	// on one number, hardcoding it would pass this suite, and the mutation
	// tooth that hardcodes it would prove nothing.
	if len(sizes) < 2 {
		t.Fatalf("every async fixture declares the same context size %v; nothing here can tell a read size from a hardcoded one", sizes)
	}
}

// TestA1AsyncWrapCompletes is the second control. a1xWrap is the async callee
// that cannot suspend: a call-free body the compiler lowers to a single
// funclet with a 16-byte frame and no runtime call at all. It is the async ABI
// with nothing else in the way.
func TestA1AsyncWrapCompletes(t *testing.T) {
	rt := asyncRuntime(t)
	p := AsyncPlan{Symbol: "$s12swiftfixture7a1xWrapyS2iYaF", Args: 1, Result: AsyncResultInt}
	out := runAsync(t, rt, p, "$s12swiftfixture7a1xWrapyS2iYaFTu", 41)
	if out.Value != 42 {
		t.Fatalf("a1xWrap(41) = %d, want 42", out.Value)
	}
}

// TestA1AsyncYieldCompletes is the other half of the suspension question.
// a1xYield awaits Task.yield, so it returns nothing to its caller and its
// continuation is enqueued on the global executor. A binding correct for
// a1xWrap and not for this one would pass a suite containing only a1xWrap.
func TestA1AsyncYieldCompletes(t *testing.T) {
	rt := asyncRuntime(t)
	p := AsyncPlan{Symbol: "$s12swiftfixture8a1xYieldyS2iYaF", Args: 1, Result: AsyncResultInt}
	out := runAsync(t, rt, p, "$s12swiftfixture8a1xYieldyS2iYaFTu", 7)
	if out.Value != 22 {
		t.Fatalf("a1xYield(7) = %d, want 22", out.Value)
	}
}

// TestA1AsyncVoidCompletes is the void result. There is no result register to
// read, so ran-or-did-not-run is the whole observable and it lives only in the
// fixture's own counter.
func TestA1AsyncVoidCompletes(t *testing.T) {
	rt := asyncRuntime(t)
	before := callSyncInt(t, "$s12swiftfixture16a1xReadVoidCountSiyF")
	p := AsyncPlan{Symbol: "$s12swiftfixture7a1xVoidyySiYaF", Args: 1, Result: AsyncResultNone}
	runAsync(t, rt, p, "$s12swiftfixture7a1xVoidyySiYaFTu", 5)
	after := callSyncInt(t, "$s12swiftfixture16a1xReadVoidCountSiyF")
	if after-before != 5 {
		t.Fatalf("a1xVoid(5) moved the fixture counter by %d, want 5", after-before)
	}
}

// TestA1AsyncThrowsBothPathsAndBalances is the throwing case, and it is a
// correction rather than a reuse: the error of an async callee arrives in x20,
// not the x21 slice B4 landed for a synchronous throw. A binding that reused
// B4's register would read zero on every thrown async call, report success,
// and hand the caller x0 — which on the thrown path held a text-segment
// address at -O and 1 at -Onone for the same declaration.
//
// The success path is checked in the same test as the thrown one because a
// binding that reported every call as thrown would pass a thrown-only gate.
// The +1 error box is balanced against the fixture's own deinit counter, which
// is the only thing that can tell a leaked box from a released one.
func TestA1AsyncThrowsBothPathsAndBalances(t *testing.T) {
	rt := asyncRuntime(t)
	errRelease := getSymbol(t, "/usr/lib/swift/libswiftCore.dylib", "swift_errorRelease")
	p := AsyncPlan{Symbol: "$s12swiftfixture9a1xThrowsyS2iYaKF", Args: 1, Result: AsyncResultInt, Throws: true}

	out := runAsync(t, rt, p, "$s12swiftfixture9a1xThrowsyS2iYaKFTu", 8)
	if out.Err != 0 {
		t.Fatalf("a1xThrows(8) reported error %#x, want none", out.Err)
	}
	if out.Value != 41 {
		t.Fatalf("a1xThrows(8) = %d, want 41", out.Value)
	}

	before := callSyncInt(t, "$s12swiftfixture15a1xBoxedDeinitsSiyF")
	out = runAsync(t, rt, p, "$s12swiftfixture9a1xThrowsyS2iYaKFTu", ^uintptr(0)) // -1
	if out.Err == 0 {
		t.Fatalf("a1xThrows(-1) reported no error; the thrown path is invisible")
	}
	if out.Value != 0 {
		t.Fatalf("a1xThrows(-1) populated Value=%#x alongside Err=%#x, want 0", out.Value, out.Err)
	}
	var a [7]uintptr
	a[0] = out.Err
	if _, _, _, _, err := Call(errRelease, 0, &a, 1); err != nil {
		t.Fatalf("swift_errorRelease: %v", err)
	}
	after := callSyncInt(t, "$s12swiftfixture15a1xBoxedDeinitsSiyF")
	if after-before != 1 {
		t.Fatalf("one thrown async error and one swift_errorRelease moved A1xBoxed.deinitCount by %d, want 1", after-before)
	}
}

// TestA1AsyncNonThrowingCalleeLeavesX20Alone is why Throws is a field of the
// plan rather than something read unconditionally. x20 is defined only for a
// callee declared throws; a non-throwing callee never writes it, so whatever
// the register held survives. The gate is that the plan's Throws=false keeps
// that leftover out of the outcome.
func TestA1AsyncNonThrowingCalleeLeavesX20Alone(t *testing.T) {
	rt := asyncRuntime(t)
	// Run a throwing call that actually throws first, so that whatever x20
	// holds when the non-throwing callee resumes is at least plausibly
	// non-zero rather than a freshly zeroed register.
	throwing := AsyncPlan{Symbol: "$s12swiftfixture9a1xThrowsyS2iYaKF", Args: 1, Result: AsyncResultInt, Throws: true}
	thrown := runAsync(t, rt, throwing, "$s12swiftfixture9a1xThrowsyS2iYaKFTu", ^uintptr(0))
	if thrown.Err != 0 {
		errRelease := getSymbol(t, "/usr/lib/swift/libswiftCore.dylib", "swift_errorRelease")
		var a [7]uintptr
		a[0] = thrown.Err
		if _, _, _, _, err := Call(errRelease, 0, &a, 1); err != nil {
			t.Fatalf("swift_errorRelease: %v", err)
		}
	}
	p := AsyncPlan{Symbol: "$s12swiftfixture8a1xYieldyS2iYaF", Args: 1, Result: AsyncResultInt}
	out := runAsync(t, rt, p, "$s12swiftfixture8a1xYieldyS2iYaFTu", 7)
	if out.Err != 0 {
		t.Fatalf("a non-throwing callee reported error %#x", out.Err)
	}
	if out.Value != 22 {
		t.Fatalf("a1xYield(7) = %d, want 22", out.Value)
	}
}

// TestA1AsyncCancellationCompletes is A6 of docs/specs/concurrency.md, as far
// as this slice reaches it. Cancellation is cooperative and never severs the
// completion: the call still completes, with the answer the callee chose.
//
// The cancel happens before Enqueue, which is why Start and Enqueue are
// separate calls: a cancel racing the callee's own Task.isCancelled read would
// make the gate's expected value depend on which won.
func TestA1AsyncCancellationCompletes(t *testing.T) {
	rt := asyncRuntime(t)
	p := AsyncPlan{Symbol: "$s12swiftfixture13a1xCancelPollyS2iYaF", Args: 1, Result: AsyncResultInt}

	c, err := p.Start(rt, asyncFn(t, "$s12swiftfixture13a1xCancelPollyS2iYaFTu"), []uintptr{40})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Release()
	if err := c.Cancel(); err != nil {
		t.Fatal(err)
	}
	if err := c.Enqueue(); err != nil {
		t.Fatal(err)
	}
	if out := c.Wait(); out.Value != ^uintptr(0) {
		t.Fatalf("a cancelled a1xCancelPoll(40) = %d, want -1", int(out.Value))
	}

	// The control: the same call not cancelled answers differently. Without
	// it, a gate reading -1 could not tell cancellation from a binding that
	// always returns -1.
	uncancelled := runAsync(t, rt, p, "$s12swiftfixture13a1xCancelPollyS2iYaFTu", 40)
	if uncancelled.Value != 42 {
		t.Fatalf("an uncancelled a1xCancelPoll(40) = %d, want 42", int(uncancelled.Value))
	}
}

// TestA1AsyncCompletesOnAThreadTheCallerDidNotCreate is the fact that makes
// this a completion problem rather than a call problem: the body's second half
// runs on a thread the Go program never created, and the resume funclet is
// tail-branched to by the body on that same thread.
//
// The two identities come from one Swift function, so a difference between
// them is a difference of thread rather than of method.
func TestA1AsyncCompletesOnAThreadTheCallerDidNotCreate(t *testing.T) {
	// The caller's OS thread is pinned for the whole gate, so that "this
	// thread" means one thread throughout: Wait parks the goroutine and
	// LockOSThread is what guarantees it comes back to the same one.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	rt := asyncRuntime(t)
	p := AsyncPlan{Symbol: "$s12swiftfixture14a1xYieldThreadyS2iYaF", Args: 1, Result: AsyncResultInt}
	if out := runAsync(t, rt, p, "$s12swiftfixture14a1xYieldThreadyS2iYaFTu", 41); out.Value != 42 {
		t.Fatalf("a1xYieldThread(41) = %d, want 42", out.Value)
	}
	body := callSyncInt(t, "$s12swiftfixture21a1xReadLastBodyThreadSiyF")
	if body == 0 {
		t.Fatalf("the fixture recorded no body thread, so the comparison below is vacuous")
	}
	// Swift is asked the question, on the caller's own pinned thread.
	if same := callSyncInt(t, "$s12swiftfixture22a1xBodyRanOnThisThreadSbyF"); same&1 != 0 {
		t.Fatalf("the resumed body ran on the caller's own thread; this run cannot witness cross-thread delivery")
	}
	t.Logf("resumed body thread %d, which is not the caller's", body)
}

// TestA1AsyncConcurrentCallsAreIndependent runs many calls at once from many
// goroutines. The per-call argument is threaded through the task's own initial
// context rather than through anything shared, which is what makes the delta
// check able to fail: a shared-state bug collapses the deltas rather than the
// count.
func TestA1AsyncConcurrentCallsAreIndependent(t *testing.T) {
	rt := asyncRuntime(t)
	p := AsyncPlan{Symbol: "$s12swiftfixture8a1xYieldyS2iYaF", Args: 1, Result: AsyncResultInt}
	fn := asyncFn(t, "$s12swiftfixture8a1xYieldyS2iYaFTu")

	const n = 64
	got := make([]uintptr, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			c, err := p.Start(rt, fn, []uintptr{uintptr(i)})
			if err != nil {
				t.Errorf("Start %d: %v", i, err)
				return
			}
			defer c.Release()
			if err := c.Enqueue(); err != nil {
				t.Errorf("Enqueue %d: %v", i, err)
				return
			}
			got[i] = c.Wait().Value
		}(i)
	}
	wg.Wait()
	for i := 0; i < n; i++ {
		if want := uintptr(i*3 + 1); got[i] != want {
			t.Fatalf("concurrent a1xYield(%d) = %d, want %d", i, got[i], want)
		}
	}
}

// TestA1AsyncShutdownLeavesNoEntry is the shutdown gate. Every call above
// releases what it started, so by the time this runs the registry is empty and
// no completion has arrived for a released call.
//
// It is ordered after the others by name, which `go test` runs in source
// order within a file; running it alone still passes, because a registry that
// was never used is also empty.
func TestA1AsyncShutdownLeavesNoEntry(t *testing.T) {
	rt := asyncRuntime(t)
	p := AsyncPlan{Symbol: "$s12swiftfixture7a1xWrapyS2iYaF", Args: 1, Result: AsyncResultInt}
	if out := runAsync(t, rt, p, "$s12swiftfixture7a1xWrapyS2iYaFTu", 1); out.Value != 2 {
		t.Fatalf("a1xWrap(1) = %d, want 2", out.Value)
	}
	// The counter has to be able to move, or this gate reads a constant.
	c, err := p.Start(rt, asyncFn(t, "$s12swiftfixture7a1xWrapyS2iYaFTu"), []uintptr{1})
	if err != nil {
		t.Fatal(err)
	}
	if live := AsyncCallsLive(); live != 1 {
		t.Fatalf("one started call leaves %d registry entries, want 1: this gate cannot see a leak", live)
	}
	if err := c.Enqueue(); err != nil {
		t.Fatal(err)
	}
	c.Wait()
	c.Release()

	if live := AsyncCallsLive(); live != 0 {
		t.Fatalf("%d async calls still hold a registry entry after every call was released", live)
	}
	if n := AsyncOrphanCompletions(); n != 0 {
		t.Fatalf("%d completions arrived for a released call", n)
	}
	if n := AsyncDoubleCompletions(); n != 0 {
		t.Fatalf("%d calls were completed twice", n)
	}
}

// TestA1AsyncDoubleCompletionIsCounted proves the double-completion counter
// can move before any gate reads it as zero. A Swift continuation resumed
// twice is a segfault with no diagnostic at all; a swiftgo async call
// completed twice is counted, and this is what says so.
//
// It drives the Go end of the resume funclet directly rather than through
// Swift, because the point is the bookkeeping, not the ABI: the ABI half of
// the same mistake is the swiftgen mutation that enqueues one task twice.
func TestA1AsyncDoubleCompletionIsCounted(t *testing.T) {
	rt := asyncRuntime(t)
	p := AsyncPlan{Symbol: "$s12swiftfixture7a1xWrapyS2iYaF", Args: 1, Result: AsyncResultInt}
	c, err := p.Start(rt, asyncFn(t, "$s12swiftfixture7a1xWrapyS2iYaFTu"), []uintptr{1})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Release()

	before := AsyncDoubleCompletions()
	// The real call first, so the counter is read against a completion the
	// Swift runtime actually delivered rather than against a synthetic one.
	if err := c.Enqueue(); err != nil {
		t.Fatal(err)
	}
	if got := c.Wait().Value; got != 2 {
		t.Fatalf("a1xWrap(1) = %d, want 2", got)
	}
	if n := AsyncDoubleCompletions(); n != before {
		t.Fatalf("the real completion was counted as a double completion")
	}
	asyncDeliver(c.token, 99, 0)
	if n := AsyncDoubleCompletions(); n != before+1 {
		t.Fatalf("a second delivery moved the double-completion count by %d, want 1", n-before)
	}
	if got := c.Outcome().Value; got != 2 {
		t.Fatalf("the second delivery overwrote the outcome: %d, want 2", got)
	}
	// Put the process-wide counter back so the shutdown gate, which reads
	// zero, is not reading this test's deliberate mistake.
	asyncDoubleCompletions.Store(before)
}

// TestA1AsyncRefusesUnmeasuredShapes is the refusal surface. Each of these is
// something this project measured the ABI of but never drove to completion, or
// never measured at all. A plan that accepted them would be guessing.
func TestA1AsyncRefusesUnmeasuredShapes(t *testing.T) {
	for _, tc := range []struct {
		name string
		plan AsyncPlan
	}{
		{"a ninth argument, whose stack slot was read and never run", AsyncPlan{Symbol: "x", Args: 9}},
		{"an unmeasured result kind", AsyncPlan{Symbol: "x", Result: AsyncResultKind(9)}},
	} {
		if err := tc.plan.Validate(); err == nil {
			t.Errorf("%s: accepted", tc.name)
		} else {
			t.Logf("%s: %v", tc.name, err)
		}
	}
	rt := asyncRuntime(t)
	p := AsyncPlan{Symbol: "x", Args: 1, Result: AsyncResultInt}
	if _, err := p.Start(rt, AsyncFunction{Entry: 0x1000, ContextSize: 8}, []uintptr{1}); err == nil {
		t.Errorf("a context smaller than the two-word header was accepted")
	}
	if _, err := p.Start(rt, AsyncFunction{Entry: 0, ContextSize: 48}, []uintptr{1}); err == nil {
		t.Errorf("a null entry was accepted")
	}
	if _, err := p.Start(rt, AsyncFunction{Entry: 0x1000, ContextSize: 48}, nil); err == nil {
		t.Errorf("an argument count disagreeing with the plan was accepted")
	}
	if _, err := ReadAsyncFunction(0); err == nil {
		t.Errorf("a null async function pointer was accepted")
	}
}

// TestA1AsyncWaitDoesNotPinAThread says what Wait costs. The goroutine parks
// on a channel; the delivering thread is one the Go scheduler never sees. The
// gate is that many more calls than GOMAXPROCS can be in flight at once, which
// a design that blocked an OS thread per call could not do.
//
// The bound is a range with a named condition rather than a number: on an
// otherwise-idle DEV 256 concurrent calls completed in well under the 30s
// budget below, but the budget is a liveness bound, not a timing claim.
func TestA1AsyncWaitDoesNotPinAThread(t *testing.T) {
	rt := asyncRuntime(t)
	p := AsyncPlan{Symbol: "$s12swiftfixture8a1xYieldyS2iYaF", Args: 1, Result: AsyncResultInt}
	fn := asyncFn(t, "$s12swiftfixture8a1xYieldyS2iYaFTu")

	const n = 256
	done := make(chan uintptr, n)
	for i := 0; i < n; i++ {
		go func(i int) {
			c, err := p.Start(rt, fn, []uintptr{uintptr(i)})
			if err != nil {
				done <- 0
				return
			}
			defer c.Release()
			if err := c.Enqueue(); err != nil {
				done <- 0
				return
			}
			done <- c.Wait().Value
		}(i)
	}
	deadline := time.After(30 * time.Second)
	sum := uintptr(0)
	for i := 0; i < n; i++ {
		select {
		case v := <-done:
			sum += v
		case <-deadline:
			t.Fatalf("only %d of %d concurrent calls completed within 30s", i, n)
		}
	}
	// sum of 3i+1 for i in [0,n)
	if want := uintptr(3*(n*(n-1)/2) + n); sum != want {
		t.Fatalf("the %d concurrent calls summed to %d, want %d", n, sum, want)
	}
}

// TestAsyncTrampolinePCsAreABI0 verifies that the async funclet PCs resolve
// directly to the assembly ABI0 entries in async_darwin_arm64.s rather than
// compiler-generated ABIInternal wrappers (which -cover and -fuzz instrument
// and clobber Swift registers with).
func TestAsyncTrampolinePCsAreABI0(t *testing.T) {
	for _, tc := range []struct {
		name string
		pc   uintptr
		want string
	}{
		{"entry", asyncEntryTrampolinePC(), "github.com/tmc/swiftgo/swiftcall.asyncEntryTrampoline"},
		{"resume", asyncResumeTrampolinePC(), "github.com/tmc/swiftgo/swiftcall.asyncResumeTrampoline"},
	} {
		if tc.pc == 0 {
			t.Fatalf("%s trampoline PC is zero", tc.name)
		}
		fn := runtime.FuncForPC(tc.pc)
		if fn == nil {
			t.Fatalf("%s trampoline PC %#x has no runtime.Func", tc.name, tc.pc)
		}
		if fn.Entry() != tc.pc {
			t.Errorf("%s trampoline PC %#x != func entry %#x (%s)", tc.name, tc.pc, fn.Entry(), fn.Name())
		}
		if got := fn.Name(); got != tc.want && got != tc.want+".abi0" {
			t.Errorf("%s trampoline symbol = %q, want %q", tc.name, got, tc.want)
		}
		file, _ := fn.FileLine(tc.pc)
		if !strings.HasSuffix(file, "async_darwin_arm64.s") {
			t.Errorf("%s trampoline file = %q, want suffix async_darwin_arm64.s (ABIInternal wrapper?)", tc.name, file)
		}
	}

	rt := asyncRuntime(t)
	if err := asyncInit(rt); err != nil {
		t.Fatalf("asyncInit: %v", err)
	}
	if asyncEntryAddr != asyncEntryTrampolinePC() {
		t.Errorf("asyncEntryAddr = %#x, want %#x", asyncEntryAddr, asyncEntryTrampolinePC())
	}
	if asyncResumeAddr != asyncResumeTrampolinePC() {
		t.Errorf("asyncResumeAddr = %#x, want %#x", asyncResumeAddr, asyncResumeTrampolinePC())
	}
	afp, err := ReadAsyncFunction(uintptr(unsafe.Pointer(&asyncEntryPointer[0])))
	if err != nil {
		t.Fatalf("ReadAsyncFunction(asyncEntryPointer): %v", err)
	}
	if afp.Entry != asyncEntryTrampolinePC() {
		t.Errorf("asyncEntryPointer.Entry = %#x, want %#x", afp.Entry, asyncEntryTrampolinePC())
	}
	if afp.ContextSize != asyncCtxTotal {
		t.Errorf("asyncEntryPointer.ContextSize = %d, want %d", afp.ContextSize, asyncCtxTotal)
	}
}

func TestAsyncEnqueueGuardsAndUnenqueuedRelease(t *testing.T) {
	rt := asyncRuntime(t)
	p := AsyncPlan{Symbol: "$s12swiftfixture8a1xYieldyS2iYaF", Args: 1, Result: AsyncResultInt}
	fn := asyncFn(t, "$s12swiftfixture8a1xYieldyS2iYaFTu")

	// 1. Double-enqueue and post-Wait enqueue must return errors, never UAF.
	for i := range 20 {
		c, err := p.Start(rt, fn, []uintptr{uintptr(i)})
		if err != nil {
			t.Fatalf("Start %d: %v", i, err)
		}
		if err := c.Enqueue(); err != nil {
			c.Release()
			t.Fatalf("first Enqueue %d: %v", i, err)
		}
		if err := c.Enqueue(); err == nil {
			c.Wait()
			c.Release()
			t.Fatalf("second immediate Enqueue %d succeeded, want error", i)
		}
		out := c.Wait()
		if want := uintptr(i*3 + 1); out.Value != want {
			c.Release()
			t.Fatalf("Wait %d = %d, want %d", i, out.Value, want)
		}
		if err := c.Enqueue(); err == nil {
			c.Release()
			t.Fatalf("post-Wait Enqueue %d succeeded, want error", i)
		}
		c.Release()
		if err := c.Enqueue(); err == nil {
			t.Fatalf("post-Release Enqueue %d succeeded, want error", i)
		}
	}

	// 2. Enqueue or Cancel on an un-enqueued, already-released call must fail closed.
	c, err := p.Start(rt, fn, []uintptr{7})
	if err != nil {
		t.Fatalf("Start un-enqueued: %v", err)
	}
	c.Release()
	c.Release() // idempotent
	if err := c.Enqueue(); err == nil {
		t.Fatal("Enqueue on released un-enqueued call succeeded, want error")
	}
	if err := c.Cancel(); err == nil {
		t.Fatal("Cancel on released un-enqueued call succeeded, want error")
	}

	// 3. Releasing an un-enqueued AsyncCall must release c.task without leaking
	// Swift AsyncTask memory.
	fixture.Balance(t, 200, func(n int) {
		for range n {
			call, err := p.Start(rt, fn, []uintptr{1})
			if err != nil {
				t.Fatalf("Start balanced: %v", err)
			}
			call.Release()
		}
	}, func(n int) {
		for range n {
			var a [7]uintptr
			a[3] = uintptr(unsafe.Pointer(&asyncEntryPointer[0]))
			task, _, _, _, err := Call(rt.TaskCreate, 0, &a, 5)
			if err != nil || task == 0 {
				t.Fatalf("raw swift_task_create = (%#x, %v)", task, err)
			}
		}
	})

	// 4. asyncDeliver must leave Outcome.Value zero when a throwing call throws.
	tp := AsyncPlan{Symbol: "$s12swiftfixture9a1xThrowsyS2iYaKF", Args: 1, Result: AsyncResultInt, Throws: true}
	tc, err := tp.Start(rt, asyncFn(t, "$s12swiftfixture9a1xThrowsyS2iYaKFTu"), []uintptr{1})
	if err != nil {
		t.Fatalf("Start throwing: %v", err)
	}
	defer tc.Release()
	// Drive asyncDeliver directly with non-zero stale x0 value + non-zero errBox.
	asyncDeliver(tc.token, 0xdeadbeef, 0x1234)
	out := tc.Wait()
	if out.Err != 0x1234 {
		t.Fatalf("Outcome.Err = %#x, want 0x1234", out.Err)
	}
	if out.Value != 0 {
		t.Fatalf("Outcome.Value = %#x when Err != 0, want 0", out.Value)
	}
}
