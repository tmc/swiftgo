//go:build darwin

// Package swiftmainloop runs the main thread's CFRunLoop so that Swift work
// isolated to the main actor executes.
//
// Swift's main-actor executor does not own a thread. It enqueues onto
// libdispatch's main queue, and the main queue runs only while something on
// the main thread drains it. A process that never drains it does not fail: a
// main-actor call enqueued from Go simply never resumes, and the goroutine
// waiting for its completion blocks forever. That is the failure this package
// exists to remove, and it is why every gate that drives a main-actor call
// through it has a bounded wait rather than an unbounded one.
//
// A bounded wait is only a bound if the deadline can fail the test. From the
// A2 landing until this was fixed it could not: the gates wait on a WORKER
// goroutine, and the deadline reported with testing.T.Fatalf, whose
// runtime.Goexit killed the worker before it sent its result, leaving the test
// goroutine's receive blocked. Measured with the drain below replaced by a
// sleep: no failure at the 60 s bound and a hang to `go test -timeout`. The
// deadline now reports with Errorf and returns, and the same mutation goes red
// in 60.03 s. See waitCall in main_darwin_arm64_test.go.
//
// The loop is a CFRunLoop and not a call to dispatch_main. dispatch_main never
// returns, so a process that called it could not shut down, and the roadmap
// slice this package serves must pass a shutdown gate. It is also not an
// NSApplication run loop: nothing here creates, activates or focuses an
// application, so a test that drives main-actor work does not steal the user's
// keyboard focus.
//
// Ownership: this package owns the CALLER's run loop while [Loop.Run] is on
// the stack, and nothing else. It installs no executor hook, replaces no
// global executor, and does not call swift_task_donateThreadToGlobalExecutor;
// the main-actor executor stays the runtime's own and reaches this loop by the
// main queue it already uses.
package swiftmainloop

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
)

var (
	initOnce sync.Once
	initErr  error

	cfRunLoopRunInMode func(mode uintptr, seconds float64, returnAfterSourceHandled bool) int32
	cfRunLoopGetMain   func() uintptr
	dispatchAsyncF     func(queue, ctx, fn uintptr)
	pthreadMainNp      func() int32

	defaultMode uintptr // kCFRunLoopDefaultMode, dereferenced
	mainQueue   uintptr // &_dispatch_main_q
	dispatchCB  uintptr // single process-wide purego callback for dispatch_async_f

	dispatchWork struct {
		mu   sync.Mutex
		next uintptr
		m    map[uintptr]func()
	}
)

// CFRunLoopRunInMode's result codes.
const (
	runFinished      int32 = 1
	runStopped       int32 = 2
	runTimedOut      int32 = 3
	runHandledSource int32 = 4
)

func initRuntime() error {
	initOnce.Do(func() {
		cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			initErr = fmt.Errorf("swiftmainloop: CoreFoundation: %w", err)
			return
		}
		sys, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			initErr = fmt.Errorf("swiftmainloop: libSystem: %w", err)
			return
		}
		purego.RegisterLibFunc(&cfRunLoopRunInMode, cf, "CFRunLoopRunInMode")
		purego.RegisterLibFunc(&cfRunLoopGetMain, cf, "CFRunLoopGetMain")
		purego.RegisterLibFunc(&dispatchAsyncF, sys, "dispatch_async_f")
		purego.RegisterLibFunc(&pthreadMainNp, sys, "pthread_main_np")

		// kCFRunLoopDefaultMode is a CFStringRef VARIABLE. dlsym gives
		// the address of the variable; the mode is the pointer stored
		// in it. Passing the variable's own address would name no mode
		// at all and CFRunLoopRunInMode would return kCFRunLoopRunFinished
		// immediately, which reads exactly like an empty run loop.
		p, err := purego.Dlsym(cf, "kCFRunLoopDefaultMode")
		if err != nil || p == 0 {
			initErr = fmt.Errorf("swiftmainloop: kCFRunLoopDefaultMode: %v", err)
			return
		}
		defaultMode = *(*uintptr)(unsafe.Add(nil, p))
		if defaultMode == 0 {
			initErr = errors.New("swiftmainloop: kCFRunLoopDefaultMode is nil")
			return
		}

		// dispatch_get_main_queue() is documented to be &_dispatch_main_q,
		// and the symbol is the queue object itself, not a pointer to
		// it. dlsym's address IS the queue.
		q, err := purego.Dlsym(sys, "_dispatch_main_q")
		if err != nil || q == 0 {
			initErr = fmt.Errorf("swiftmainloop: _dispatch_main_q: %v", err)
			return
		}
		mainQueue = q
		dispatchWork.m = make(map[uintptr]func())
		dispatchCB = purego.NewCallback(dispatchTrampoline)
	})
	return initErr
}

// dispatchTrampoline is what libdispatch calls on the main thread. It looks
// the Go closure up by token in the process-wide table rather than passing a
// Go pointer through C or allocating one purego callback slot per Loop. Token
// 0 is reserved for lightweight no-op wakes.
func dispatchTrampoline(token uintptr) {
	if token == 0 {
		return
	}
	dispatchWork.mu.Lock()
	f := dispatchWork.m[token]
	delete(dispatchWork.m, token)
	dispatchWork.mu.Unlock()
	if f != nil {
		f()
	}
}

// OnMainThread reports whether the calling goroutine is on the process's main
// thread right now. It asks pthread_main_np, which is the same question the
// Swift fixture asks on its side, so the two answers are about one thread and
// not about two different notions of "main".
//
// A goroutine that has not called runtime.LockOSThread can be moved between
// threads, so a true answer is about this instant only.
func OnMainThread() bool {
	if err := initRuntime(); err != nil {
		return false
	}
	return pthreadMainNp() != 0
}

// A Loop is one main-thread run loop.
//
// The zero value is not usable; call [New].
type Loop struct {
	stop    atomic.Bool
	started atomic.Bool
	running atomic.Bool
	exited  atomic.Bool
	// wakes counts main-queue blocks this loop's own Do and Stop
	// delivered. A loop that returned from Run with this at zero was not
	// woken by its wake event, whatever else it did.
	wakes atomic.Uint64
	// handled counts iterations that ended because a source ran, as
	// opposed to timing out. A run whose iterations all timed out drained
	// nothing.
	handled atomic.Uint64
	// iterationSeconds bounds one CFRunLoopRunInMode call. It is a
	// LIVENESS bound and not a poll interval: the loop is woken by the
	// main queue, and this only bounds how long a lost wake event stays
	// invisible.
	iterationSeconds float64

	codes [4]atomic.Uint64

	cb       uintptr
	done     chan struct{}
	doneOnce sync.Once
}

// New returns a loop. Nothing runs until [Loop.Run] is called on the main
// thread.
func New() (*Loop, error) {
	if err := initRuntime(); err != nil {
		return nil, err
	}
	l := &Loop{
		iterationSeconds: 30,
		cb:               dispatchCB,
		done:             make(chan struct{}),
	}
	return l, nil
}

// Do runs f on the main thread, through the same main queue Swift's main-actor
// executor enqueues onto, and returns as soon as f is enqueued.
//
// It does not require the loop to be running yet: the block sits on the main
// queue until something drains it. It DOES require that something eventually
// will, which is [Loop.Run]. A nil receiver or uninitialized Loop is ignored.
func (l *Loop) Do(f func()) {
	if l == nil || l.cb == 0 {
		return
	}
	var token uintptr
	if f != nil {
		dispatchWork.mu.Lock()
		dispatchWork.next++
		if dispatchWork.next == 0 {
			dispatchWork.next++
		}
		token = dispatchWork.next
		dispatchWork.m[token] = f
		dispatchWork.mu.Unlock()
	}
	l.wakes.Add(1)
	dispatchAsyncF(mainQueue, token, l.cb)
}

// Stop asks the loop to return. The request travels as a lightweight main-queue
// block — the loop's wake event — because setting a flag alone leaves the loop
// parked in CFRunLoopRunInMode with nothing to observe it.
//
// Stop is safe to call multiple times or from multiple goroutines.
func (l *Loop) Stop() {
	if l == nil || l.cb == 0 {
		return
	}
	l.stop.Store(true)
	if l.exited.Load() {
		return
	}
	// Token 0 wakes CFRunLoopRunInMode without inserting into dispatchWork.m.
	l.wakes.Add(1)
	dispatchAsyncF(mainQueue, 0, l.cb)
}

// stopWithoutWake sets the stop flag and delivers nothing. It exists so a gate
// can measure that the wake event is load-bearing rather than assert it.
func (l *Loop) stopWithoutWake() { l.stop.Store(true) }

// Run drains the main queue until [Loop.Stop].
//
// It must be called on the main thread from a goroutine locked to it. Called
// anywhere else it returns an error rather than draining a run loop that is
// not the one the main-actor executor enqueues onto — a main-actor call would
// then never resume, and the caller would see a hang with no reason attached.
func (l *Loop) Run() error {
	if l == nil || l.cb == 0 || l.done == nil {
		return errors.New("swiftmainloop: Run called on uninitialized Loop; call New")
	}
	if !OnMainThread() {
		return errors.New("swiftmainloop: Run was called off the main thread; the main-actor executor enqueues onto the main queue, which only the main thread drains")
	}
	if !l.started.CompareAndSwap(false, true) {
		if l.running.Load() {
			return errors.New("swiftmainloop: Run is already running")
		}
		return errors.New("swiftmainloop: Loop has already exited")
	}
	l.running.Store(true)
	defer func() {
		l.exited.Store(true)
		l.running.Store(false)
		l.doneOnce.Do(func() { close(l.done) })
	}()
	if cfRunLoopGetMain() == 0 {
		return errors.New("swiftmainloop: there is no main run loop")
	}
	for !l.stop.Load() {
		rc := cfRunLoopRunInMode(defaultMode, l.iterationSeconds, true)
		l.codes[rc&3].Add(1)
		switch rc {
		case runHandledSource:
			l.handled.Add(1)
		case runFinished:
			// No sources at all. The main queue's source is
			// installed lazily, so this is reachable before the
			// first Do; treat it as an empty iteration rather than
			// as an end, and let the stop flag be the only exit.
		case runStopped:
			return errors.New("swiftmainloop: the run loop was stopped by something outside this package")
		case runTimedOut:
		}
	}
	return nil
}

// Running reports whether [Loop.Run] is currently active on the main thread.
func (l *Loop) Running() bool {
	if l == nil {
		return false
	}
	return l.running.Load()
}

// Done returns a channel that is closed when [Loop.Run] returns.
func (l *Loop) Done() <-chan struct{} {
	if l == nil {
		return nil
	}
	return l.done
}

// Wakes is how many main-queue blocks this loop enqueued.
func (l *Loop) Wakes() uint64 {
	if l == nil {
		return 0
	}
	return l.wakes.Load()
}

// Codes is the CFRunLoopRunInMode result histogram, indexed by code&3.
func (l *Loop) Codes() [4]uint64 {
	if l == nil {
		return [4]uint64{}
	}
	return [4]uint64{
		l.codes[0].Load(),
		l.codes[1].Load(),
		l.codes[2].Load(),
		l.codes[3].Load(),
	}
}

// Handled is how many run-loop iterations ended because a source ran.
func (l *Loop) Handled() uint64 {
	if l == nil {
		return 0
	}
	return l.handled.Load()
}
