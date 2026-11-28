//go:build darwin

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
		m    map[uintptr]dispatchEntry
	}
)

type dispatchEntry struct {
	loop *Loop
	fn   func()
}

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
		if err != nil {
			initErr = fmt.Errorf("swiftmainloop: kCFRunLoopDefaultMode: %w", err)
			return
		}
		if p == 0 {
			initErr = errors.New("swiftmainloop: kCFRunLoopDefaultMode address is zero")
			return
		}
		defaultMode = *(*uintptr)(rawPointer(p))
		if defaultMode == 0 {
			initErr = errors.New("swiftmainloop: kCFRunLoopDefaultMode is nil")
			return
		}

		// dispatch_get_main_queue() is documented to be &_dispatch_main_q,
		// and the symbol is the queue object itself, not a pointer to
		// it. dlsym's address IS the queue.
		q, err := purego.Dlsym(sys, "_dispatch_main_q")
		if err != nil {
			initErr = fmt.Errorf("swiftmainloop: _dispatch_main_q: %w", err)
			return
		}
		if q == 0 {
			initErr = errors.New("swiftmainloop: _dispatch_main_q address is zero")
			return
		}
		mainQueue = q
		dispatchWork.m = make(map[uintptr]dispatchEntry)
		dispatchCB = purego.NewCallback(dispatchTrampoline)
	})
	return initErr
}

// rawPointer converts an ABI pointer word to an unsafe.Pointer without pointer
// arithmetic from nil, which -race's checkptr rejects for Go heap addresses.
func rawPointer(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

// dispatchTrampoline is what libdispatch calls on the main thread. It looks
// the Go closure up by token in the process-wide table rather than passing a
// Go pointer through C or allocating one purego callback slot per Loop. Token
// 0 is reserved for lightweight no-op wakes.
//
// Panics in f are recovered here so Go never unwinds through libdispatch or
// CFRunLoopRunInMode C frames (which would crash or permanently wedge
// _dispatch_main_q).
func dispatchTrampoline(token uintptr) {
	if token == 0 {
		return
	}
	dispatchWork.mu.Lock()
	entry, ok := dispatchWork.m[token]
	delete(dispatchWork.m, token)
	dispatchWork.mu.Unlock()
	if !ok || entry.fn == nil {
		return
	}
	if entry.loop != nil && (entry.loop.stop.Load() || entry.loop.exited.Load()) {
		return
	}
	defer func() {
		if recover() != nil && entry.loop != nil {
			entry.loop.panics.Add(1)
		}
	}()
	entry.fn()
}

// OnMainThread reports whether the calling goroutine is currently executing on
// the process's OS main thread (via pthread_main_np).
//
// Unless the calling goroutine has called [runtime.LockOSThread], the Go
// scheduler may migrate it between OS threads at any time, so a true result
// applies only to the instant of the call.
func OnMainThread() bool {
	if err := initRuntime(); err != nil {
		return false
	}
	return pthreadMainNp() != 0
}

// Loop drives macOS's main-thread CFRunLoop to drain libdispatch's main queue.
//
// The zero value is not usable; call [New]. A Loop is single-use: once
// [Loop.Run] returns, calling [Loop.Run] again returns an error. All methods
// on Loop are safe for concurrent use; [Loop.Run] itself must execute on the
// main thread.
type Loop struct {
	stop    atomic.Bool
	started atomic.Bool
	running atomic.Bool
	exited  atomic.Bool
	// wakes counts main-queue blocks enqueued by Do and Stop.
	wakes atomic.Uint64
	// handled counts CFRunLoopRunInMode iterations that handled a source.
	handled atomic.Uint64
	// panics counts Do callbacks whose panics were recovered in dispatchTrampoline.
	panics atomic.Uint64
	// iterationSeconds bounds one CFRunLoopRunInMode call as a liveness timeout.
	iterationSeconds float64

	codeCounts [4]atomic.Uint64

	cb       uintptr
	done     chan struct{}
	doneOnce sync.Once
}

func (l *Loop) clearPending() {
	dispatchWork.mu.Lock()
	for tok, entry := range dispatchWork.m {
		if entry.loop == l {
			delete(dispatchWork.m, tok)
		}
	}
	dispatchWork.mu.Unlock()
}

// New initializes CoreFoundation and libdispatch bindings and returns a [Loop].
// Nothing drains the main queue until [Loop.Run] is called on the main thread.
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

// Do enqueues f onto libdispatch's main queue and returns immediately without
// waiting for f to execute. It reports whether the callback was accepted: it
// returns false on a nil receiver, uninitialized Loop, or Loop that has been
// stopped or exited.
//
// Do may be called from any goroutine, including before [Loop.Run] starts; f
// runs once [Loop.Run] drains the main queue. Passing a nil f still enqueues a
// lightweight wake on the main queue and returns true while the loop is active.
// Panics in f are recovered inside the main-queue trampoline so they never
// unwind across C run-loop frames.
func (l *Loop) Do(f func()) bool {
	if l == nil || l.cb == 0 || l.stop.Load() || l.exited.Load() {
		return false
	}
	var token uintptr
	if f != nil {
		dispatchWork.mu.Lock()
		if l.stop.Load() || l.exited.Load() {
			dispatchWork.mu.Unlock()
			return false
		}
		dispatchWork.next++
		if dispatchWork.next == 0 {
			dispatchWork.next++
		}
		token = dispatchWork.next
		dispatchWork.m[token] = dispatchEntry{loop: l, fn: f}
		dispatchWork.mu.Unlock()
	}
	l.wakes.Add(1)
	dispatchAsyncF(mainQueue, token, l.cb)
	return true
}

// Stop requests that [Loop.Run] exit and enqueues a lightweight no-op wake on
// the main queue so a blocked CFRunLoopRunInMode call observes the request
// promptly.
//
// Stop is idempotent and safe to call from any goroutine or on a nil receiver.
func (l *Loop) Stop() {
	if l == nil || l.cb == 0 {
		return
	}
	l.stop.Store(true)
	l.clearPending()
	if l.exited.Load() {
		return
	}
	// Token 0 wakes CFRunLoopRunInMode without inserting into dispatchWork.m.
	l.wakes.Add(1)
	dispatchAsyncF(mainQueue, 0, l.cb)
}

// stopWithoutWake sets the stop flag without enqueueing a wake event.
// Used by tests to verify that Stop's wake event is what unblocks Run.
func (l *Loop) stopWithoutWake() { l.stop.Store(true) }

// Run drains the main-thread CFRunLoop in default mode until [Loop.Stop] is
// called, then closes the channel returned by [Loop.Done] and returns nil.
//
// Run must be called on the OS main thread from a goroutine locked to it; it
// returns an error if called off the main thread, on a nil or uninitialized
// Loop, if Run is already active or has already exited, or if the run loop is
// stopped externally.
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
		l.clearPending()
		l.running.Store(false)
		l.doneOnce.Do(func() { close(l.done) })
	}()
	if cfRunLoopGetMain() == 0 {
		return errors.New("swiftmainloop: there is no main run loop")
	}
	for !l.stop.Load() {
		rc := cfRunLoopRunInMode(defaultMode, l.iterationSeconds, true)
		l.codeCounts[rc&3].Add(1)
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
// It returns false on a nil receiver.
func (l *Loop) Running() bool {
	if l == nil {
		return false
	}
	return l.running.Load()
}

// Done returns a channel that is closed when [Loop.Run] returns, or nil on a
// nil or uninitialized Loop.
func (l *Loop) Done() <-chan struct{} {
	if l == nil {
		return nil
	}
	return l.done
}

// Wakes reports the number of main-queue blocks enqueued by [Loop.Do] and
// [Loop.Stop]. It returns 0 on a nil receiver.
func (l *Loop) Wakes() uint64 {
	if l == nil {
		return 0
	}
	return l.wakes.Load()
}

// codes returns a histogram of CFRunLoopRunInMode return codes observed by
// [Loop.Run], indexed by code&3. It returns all zeros on a nil receiver.
func (l *Loop) codes() [4]uint64 {
	if l == nil {
		return [4]uint64{}
	}
	return [4]uint64{
		l.codeCounts[0].Load(),
		l.codeCounts[1].Load(),
		l.codeCounts[2].Load(),
		l.codeCounts[3].Load(),
	}
}

// Handled reports the number of CFRunLoopRunInMode iterations that returned
// after handling a source. It returns 0 on a nil receiver.
func (l *Loop) Handled() uint64 {
	if l == nil {
		return 0
	}
	return l.handled.Load()
}
