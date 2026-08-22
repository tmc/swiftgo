//go:build darwin && arm64

package swiftui

import (
	"sync"
	"sync/atomic"

	"github.com/ebitengine/purego"

	"github.com/tmc/swiftgo/swiftcall"
)

var (
	buttonActionCallback   uintptr
	buttonContextDestroyCb uintptr
)

var (
	// lastActionThread and lastActionDestroyThread are the pthread
	// identities the most recent action and destroy read from inside their
	// own frames. A Swift-invoked callback can arrive on any thread,
	// including one the Go runtime never created, and the frame the
	// callback runs in is the only place that identity exists. They are
	// recorded rather than asserted: the package documents main-thread use
	// but does not enforce it, so this is what makes the claim measurable.
	lastActionThread        atomic.Uint64
	lastActionDestroyThread atomic.Uint64

	// actionInvocations and actionDestroys count entries into each
	// callback, so a test can tell "the witness is zero because nothing
	// arrived" from "the witness is zero because reading it failed".
	actionInvocations atomic.Uint64
	actionDestroys    atomic.Uint64

	pthreadSelfOnce sync.Once
	pthreadSelfAddr uintptr
)

// recordThread stores the calling thread's pthread identity in dst. It reads
// the identity through pthread_self inside the caller's own frame; by the time
// the callback returns, the thread that issued it may be gone.
func recordThread(dst *atomic.Uint64) {
	pthreadSelfOnce.Do(func() {
		lib, err := purego.Dlopen(libSystemPath, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}
		pthreadSelfAddr, _ = purego.Dlsym(lib, "pthread_self")
	})
	if pthreadSelfAddr == 0 {
		return
	}
	if r, err := swiftcall.Invoke(pthreadSelfAddr, 0, 0, nil); err == nil {
		dst.Store(uint64(r.R1))
	}
}

// buttonAction is the body of the Swift-invoked action callback. It is a named
// function so that a test can drive the same code the callback runs.
//
// The registered action is looked up under App.mu and invoked after the lock
// is released: it is user code and may reenter App.
func buttonAction(context uintptr) {
	recordThread(&lastActionThread)
	actionInvocations.Add(1)
	a := runningApp.Load()
	if a == nil {
		return
	}
	if action := a.action(context); action != nil {
		action()
	}
}

// buttonContextDestroy is the body of the Swift-invoked context destroy
// callback, minus the deallocation itself. The Swift runtime calls it on
// whichever thread dropped the last reference to the context object, which is
// why the registry mutation below must be guarded.
func buttonContextDestroy(context uintptr) {
	recordThread(&lastActionDestroyThread)
	actionDestroys.Add(1)
	if a := runningApp.Load(); a != nil {
		a.removeAction(context)
	}
}

func init() {
	buttonActionCallback = purego.NewCallback(func(context uintptr) {
		buttonAction(context)
	})
	buttonContextDestroyCb = purego.NewCallback(func(context uintptr) {
		buttonContextDestroy(context)
		if buttonDeallocFn != 0 {
			purego.SyscallN(buttonDeallocFn, context, 32, 7)
		}
	})
}
