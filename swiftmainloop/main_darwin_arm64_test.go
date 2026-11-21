//go:build darwin && arm64

package swiftmainloop

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/tmc/swiftgo/internal/dl"
	fixturebuild "github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
)

// The A2 slice runs in this package because a main-actor call needs a main
// thread that is draining the main queue, and that is a property of the
// PROCESS, not of a test. TestMain below takes the main thread, starts the
// loop on it, and runs the suite on another goroutine.
//
// init locks the main goroutine to the main thread before anything else can
// move it. Without it the goroutine TestMain runs on is free to be rescheduled
// onto another thread, and Loop.Run would refuse — correctly, but for a reason
// that would look like a bug in the loop.

func init() { runtime.LockOSThread() }

var (
	libPath string
	loop    *Loop
)

func TestMain(m *testing.M) {
	runtime.LockOSThread()
	mode := os.Getenv("SWIFTGO_A2_MODE")
	if mode != "rapidcycles" && mode != "idleshutdown" {
		dir, err := fixturebuild.Build()
		if err != nil {
			fmt.Fprintf(os.Stderr, "fixture: %v\n", err)
			os.Exit(1)
		}
		libPath = filepath.Join(dir, "libswiftfixture.dylib")
	}

	var err error
	loop, err = New()
	if err != nil {
		fmt.Fprintf(os.Stderr, "swiftmainloop: %v\n", err)
		os.Exit(1)
	}

	code := make(chan int, 1)
	go func() {
		c := m.Run()
		if os.Getenv("SWIFTGO_A2_MODE") == "rapidcycles" {
			close(mainThreadTasks)
		} else {
			// Stop through the loop's own wake event. A test that left the
			// loop running would hang the process here rather than report,
			// which is why the shutdown gate is a gate and not a comment.
			loop.Stop()
		}
		code <- c
	}()

	// SWIFTGO_A2_MODE names a child process that is deliberately not the
	// process the gates assume. "nopump" is the first tooth: the main
	// thread never drains the main queue, so a main-actor call never
	// resumes. "rapidcycles" hands the main thread to a task channel so
	// rapid New/Run/Stop stress tests can drive multiple sequential Loops
	// directly on the real main thread.
	switch os.Getenv("SWIFTGO_A2_MODE") {
	case "nopump":
		os.Exit(<-code)
	case "rapidcycles":
		for fn := range mainThreadTasks {
			fn()
		}
		os.Exit(<-code)
	}

	if err := loop.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "swiftmainloop: Run: %v\n", err)
		os.Exit(1)
	}
	close(a2RunReturned)
	os.Exit(<-code)
}

// a2RunReturned is closed when Loop.Run returns. The fourth tooth needs to
// observe that it did NOT, and an absence needs something that would have
// been present.
var (
	a2RunReturned   = make(chan struct{})
	mainThreadTasks = make(chan func())
)

var mainSymCache struct {
	mu     sync.Mutex
	handle uintptr
	syms   map[string]uintptr
}

func sym(t *testing.T, name string) uintptr {
	t.Helper()
	mainSymCache.mu.Lock()
	defer mainSymCache.mu.Unlock()
	if mainSymCache.handle == 0 {
		h, err := dl.Dlopen(libPath, dl.RTLD_NOW|dl.RTLD_GLOBAL)
		if err != nil {
			t.Fatalf("Dlopen: %v", err)
		}
		mainSymCache.handle = h
		mainSymCache.syms = make(map[string]uintptr)
	}
	if p, ok := mainSymCache.syms[name]; ok {
		return p
	}
	p, err := dl.Dlsym(mainSymCache.handle, name)
	if err != nil {
		t.Fatalf("Dlsym(%s): %v", name, err)
	}
	mainSymCache.syms[name] = p
	return p
}

func asyncRuntime(t *testing.T) *swiftcall.AsyncRuntime {
	t.Helper()
	h, err := dl.Dlopen("/usr/lib/swift/libswift_Concurrency.dylib", dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Skipf("libswift_Concurrency: %v", err)
	}
	s := func(n string) uintptr {
		p, err := dl.Dlsym(h, n)
		if err != nil {
			t.Fatalf("Dlsym(%s): %v", n, err)
		}
		return p
	}
	return &swiftcall.AsyncRuntime{
		TaskCreate:        s("swift_task_create"),
		TaskEnqueueGlobal: s("swift_task_enqueueGlobal"),
		TaskAlloc:         s("swift_task_alloc"),
		TaskDealloc:       s("swift_task_dealloc"),
		TaskCancel:        s("swift_task_cancel"),
	}
}

// callInt calls a synchronous no-argument Swift function returning Int. Every
// counter this slice reads comes back through one of these.
func callInt(t *testing.T, name string) int {
	t.Helper()
	var a [7]uintptr
	r, _, _, _, err := swiftcall.Call(sym(t, name), 0, &a, 0)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return int(r)
}

func callVoid(t *testing.T, name string) {
	t.Helper()
	var a [7]uintptr
	if _, _, _, _, err := swiftcall.Call(sym(t, name), 0, &a, 0); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
}

func asyncFn(t *testing.T, afp string) swiftcall.AsyncFunction {
	t.Helper()
	fn, err := swiftcall.ReadAsyncFunction(sym(t, afp))
	if err != nil {
		t.Fatalf("%s: %v", afp, err)
	}
	return fn
}

// asyncFnOK is asyncFn for a caller on a WORKER goroutine. It reports with
// Errorf and returns ok=false rather than calling Fatalf, whose runtime.Goexit
// would kill the worker before it could hand a result back — see waitCall. The
// caller must not start a call with the zero AsyncFunction.
func asyncFnOK(t *testing.T, afp string) (swiftcall.AsyncFunction, bool) {
	t.Helper()
	h, err := dl.Dlopen(libPath, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Errorf("Dlopen: %v", err)
		return swiftcall.AsyncFunction{}, false
	}
	p, err := dl.Dlsym(h, afp)
	if err != nil {
		t.Errorf("Dlsym(%s): %v", afp, err)
		return swiftcall.AsyncFunction{}, false
	}
	fn, err := swiftcall.ReadAsyncFunction(p)
	if err != nil {
		t.Errorf("%s: %v", afp, err)
		return swiftcall.AsyncFunction{}, false
	}
	return fn, true
}

// a2Wait is the bounded wait every gate here uses. It is a LIVENESS bound, not
// a timing claim: the failure this slice exists to remove — a main-actor call
// enqueued into a main queue nobody drains — is invisible as anything but a
// hang, and a hang inside `go test` is a timeout with no name attached.
const a2Wait = 60 * time.Second

// waitCall waits for one call's completion or reports which one hung.
//
// It reports the timeout with Errorf and RETURNS a zero outcome; it must not
// use Fatalf. Most callers here run on a WORKER goroutine — see
// TestA2MainActorRunsOnTheMainThread, whose worker sends this function's result
// on a channel the test goroutine receives. Fatalf outside the test goroutine
// calls runtime.Goexit, which kills the worker before it can send, so the
// receive blocks forever and the a2Wait bound above is defeated: the package
// hangs to `go test -timeout` instead of failing at a2Wait. Measured with the
// drain in Loop.Run replaced by a sleep, running only this file's
// TestA2MainActorRunsOnTheMainThread: with Fatalf there was no failure at 60 s
// and the binary hung to -timeout=180s (FAIL at 180.3 s, no test named); with
// Errorf the gate goes red in 60.03 s, naming the call that hung.
//
// Returning a zero outcome means the caller's own assertions also fail. That is
// intended — the first failure names the call that hung, and the rest are its
// consequences.
func waitCall(t *testing.T, c *swiftcall.AsyncCall, what string) swiftcall.AsyncOutcome {
	t.Helper()
	type res struct{ o swiftcall.AsyncOutcome }
	ch := make(chan res, 1)
	go func() { ch <- res{c.Wait()} }()
	select {
	case r := <-ch:
		return r.o
	case <-time.After(a2Wait):
		t.Errorf("%s did not complete within %v; a main-actor call whose main queue is not drained never resumes", what, a2Wait)
		return swiftcall.AsyncOutcome{}
	}
}

// TestA2LoopIsOnTheMainThread is the first control. Everything else in this
// file is about work reaching the main thread, and none of it is evidence if
// the loop is not on the main thread to begin with.
func TestA2LoopIsOnTheMainThread(t *testing.T) {
	if !loop.running.Load() {
		t.Fatal("the loop is not running; every main-actor gate in this package would then be measuring a hang")
	}
	done := make(chan bool, 1)
	loop.Do(func() { done <- OnMainThread() })
	select {
	case ok := <-done:
		if !ok {
			t.Fatal("the loop ran a block off the main thread")
		}
	case <-time.After(a2Wait):
		t.Fatalf("the loop did not run a block within %v", a2Wait)
	}
	// Handled is incremented after CFRunLoopRunInMode RETURNS, and the
	// block above ran inside it, so this is read with a bounded retry
	// rather than immediately.
	deadline := time.Now().Add(a2Wait)
	for loop.Handled() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if loop.Handled() == 0 {
		t.Fatal("the loop handled no source; it drained nothing and any pass here is vacuous")
	}
}
