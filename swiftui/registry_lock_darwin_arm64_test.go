//go:build darwin && arm64

package swiftui

import (
	"runtime"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/ebitengine/purego"
)

// newTestApp returns an App with empty registries and no runtime. It is enough
// to exercise the registry locking, which is independent of Swift.
func newTestApp() *App {
	return &App{
		views:          make(map[*View]bool),
		hosts:          make(map[*Host]bool),
		bindings:       make(map[*Binding]bool),
		boolBindings:   make(map[*BoolBinding]bool),
		actions:        make(map[uintptr]func()),
		actionContexts: make(map[uintptr]bool),
	}
}

// installTestApp publishes a as runningApp for the duration of the test and
// restores the previous value afterwards.
func installTestApp(t *testing.T, a *App) {
	t.Helper()
	prev := runningApp.Load()
	runningApp.Store(a)
	t.Cleanup(func() { runningApp.Store(prev) })
}

// TestRegistryConcurrentDestroy drives the seam this locking exists for: a
// Swift context destroy arriving while Go is registering actions. Before the
// registries were guarded this was "fatal error: concurrent map writes", which
// is unrecoverable — no recover() catches it — so the regression it guards
// against cannot be caught and reported, only prevented.
//
// It calls buttonContextDestroy, the real body of the destroy callback, rather
// than a copy of its logic.
func TestRegistryConcurrentDestroy(t *testing.T) {
	const iterations = 10000
	a := newTestApp()
	installTestApp(t, a)

	var wg sync.WaitGroup
	wg.Add(3)

	// Registrations, as App.Button makes them.
	go func() {
		defer wg.Done()
		for i := range iterations {
			a.addAction(uintptr(i%64)+1, func() {})
		}
	}()
	// Destroys, as the Swift runtime delivers them.
	go func() {
		defer wg.Done()
		for i := range iterations {
			buttonContextDestroy(uintptr(i%64) + 1)
		}
	}()
	// Concurrent readers: the action lookup and Run's teardown snapshots.
	go func() {
		defer wg.Done()
		for i := range iterations {
			if action := a.action(uintptr(i%64) + 1); action != nil {
				action()
			}
			a.snapshotActionContexts()
		}
	}()
	wg.Wait()
}

// TestRegistryConcurrentLifecycle covers the other four registries, whose
// Close paths reach the map through a different receiver (b.app, h.app,
// v.app) and were therefore easy to miss.
func TestRegistryConcurrentLifecycle(t *testing.T) {
	const iterations = 5000
	a := newTestApp()

	var wg sync.WaitGroup
	wg.Add(4)
	go func() {
		defer wg.Done()
		for range iterations {
			v := &View{app: a}
			a.addView(v)
			v.app.removeView(v)
		}
	}()
	go func() {
		defer wg.Done()
		for range iterations {
			h := &Host{app: a}
			a.addHost(h)
			h.app.removeHost(h)
		}
	}()
	go func() {
		defer wg.Done()
		for range iterations {
			b := &Binding{app: a}
			a.addBinding(b)
			b.app.removeBinding(b)
			bb := &BoolBinding{app: a}
			a.addBoolBinding(bb)
			bb.app.removeBoolBinding(bb)
		}
	}()
	go func() {
		defer wg.Done()
		for range iterations {
			a.snapshotViews()
			a.snapshotHosts()
			a.snapshotBindings()
			a.hostCount()
		}
	}()
	wg.Wait()
}

// TestRunningAppConcurrentPublish hammers the runningApp handoff that Run's
// store and its deferred clear perform against a callback's load.
func TestRunningAppConcurrentPublish(t *testing.T) {
	const iterations = 20000
	a := newTestApp()
	prev := runningApp.Load()
	t.Cleanup(func() { runningApp.Store(prev) })

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for range iterations {
			runningApp.Store(a)
			runningApp.Store(nil)
		}
	}()
	go func() {
		defer wg.Done()
		for i := range iterations {
			buttonContextDestroy(uintptr(i%16) + 1)
		}
	}()
	wg.Wait()
}

// pinnedSelf wires the calling goroutine to its OS thread for the rest of the
// test and returns that thread's identity. Pinning is what lets a witness test
// claim a worker ran somewhere else: without it the worker goroutine may be
// scheduled onto the very thread the test is running on.
func pinnedSelf(t *testing.T) uint64 {
	t.Helper()
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	var self atomic.Uint64
	recordThread(&self)
	if self.Load() == 0 {
		t.Skip("pthread_self unavailable on this host; the witness cannot be read")
	}
	return self.Load()
}

// TestActionThreadWitness measures which thread a Swift-invoked action
// callback runs on, rather than assuming it is the main thread. It enters
// buttonActionCallback through purego, from a C frame on a dedicated OS
// thread, which is the same way the SwiftUI runtime enters it.
//
// The witness's value is evidence, not a main-thread assertion: the point is
// that "which thread do these arrive on" is now readable at all.
func TestActionThreadWitness(t *testing.T) {
	a := newTestApp()
	installTestApp(t, a)

	var ran atomic.Uint64
	const context = uintptr(0xB0111)
	a.addAction(context, func() { ran.Add(1) })

	mainSelf := pinnedSelf(t)

	lastActionThread.Store(0)
	before := actionInvocations.Load()

	var workerSelf atomic.Uint64
	done := make(chan struct{})
	go func() {
		defer close(done)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		// Read this thread's identity from inside its own frame, then
		// enter the real callback from a C frame on the same thread.
		recordThread(&workerSelf)
		purego.SyscallN(buttonActionCallback, context)
	}()
	<-done

	// The calling goroutine holds its own thread locked, so the worker ran
	// on a different one. If these matched, either the witness is reading a
	// constant or the callback did not run where we think it did — both of
	// which would make every assertion below vacuous.
	if workerSelf.Load() == mainSelf {
		t.Fatalf("worker thread %#x == test thread %#x: the thread reading is not thread-specific", workerSelf.Load(), mainSelf)
	}

	if got := actionInvocations.Load(); got != before+1 {
		t.Fatalf("actionInvocations = %d, want %d: the callback did not run", got, before+1)
	}
	if ran.Load() != 1 {
		t.Errorf("registered action ran %d times, want 1", ran.Load())
	}
	witness := lastActionThread.Load()
	if witness == 0 {
		t.Fatal("lastActionThread = 0 after an action arrived; the witness is not recording")
	}
	if witness != workerSelf.Load() {
		t.Errorf("lastActionThread = %#x, invoking thread = %#x: the witness does not name the thread the callback ran on", witness, workerSelf.Load())
	}
	// Recorded, not asserted: this is the datum the plan wants available.
	t.Logf("action arrived on thread %#x; test main thread is %#x (same=%v)", witness, mainSelf, witness == mainSelf)
}

// TestDestroyThreadWitness is the same measurement for the destroy callback,
// which is the one that genuinely arrives off-thread in production.
func TestDestroyThreadWitness(t *testing.T) {
	a := newTestApp()
	installTestApp(t, a)
	const context = uintptr(0xDE5701)
	a.addAction(context, func() {})

	mainSelf := pinnedSelf(t)

	lastActionDestroyThread.Store(0)
	before := actionDestroys.Load()

	var workerSelf atomic.Uint64
	done := make(chan struct{})
	go func() {
		defer close(done)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		recordThread(&workerSelf)
		buttonContextDestroy(context)
	}()
	<-done

	if workerSelf.Load() == mainSelf {
		t.Fatalf("worker thread %#x == test thread %#x: the thread reading is not thread-specific", workerSelf.Load(), mainSelf)
	}

	if got := actionDestroys.Load(); got != before+1 {
		t.Fatalf("actionDestroys = %d, want %d", got, before+1)
	}
	if witness := lastActionDestroyThread.Load(); witness != workerSelf.Load() || witness == 0 {
		t.Errorf("lastActionDestroyThread = %#x, destroying thread = %#x", witness, workerSelf.Load())
	}
	// The destroy must have unregistered the action on that other thread.
	if action := a.action(context); action != nil {
		t.Error("action still registered after an off-thread destroy")
	}
	t.Logf("destroy arrived on thread %#x; test main thread is %#x (same=%v)",
		lastActionDestroyThread.Load(), mainSelf, lastActionDestroyThread.Load() == mainSelf)
}
