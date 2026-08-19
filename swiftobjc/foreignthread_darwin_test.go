//go:build darwin && arm64

package swiftobjc

import (
	"runtime"
	"testing"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
)

// D2's foreign-thread half: a Go-realized delegate entered from a thread the
// Go runtime did not create.
//
// A different GOROUTINE proves nothing here. The scheduler may run a goroutine
// on any thread it already owns, so a goroutine-based test can pass while every
// entry still arrives on a thread the runtime made and attached itself. The
// threads below come from pthread_create, so the runtime learns of them only
// when the callback is entered.
//
// The delegate OBSERVES its thread rather than returning a constant. That is
// the difference between this and a gate that cannot fail: a method returning a
// fixed number answers correctly from any thread, so the answer would be right
// whether or not the foreign thread was reached. What it returns is its own
// kernel thread id, and the parent compares that against the id it measured
// ITSELF from the pthread_t -- a witness the callback did not produce.

var (
	pthreadCreate   func(*uintptr, uintptr, uintptr, uintptr) int32
	pthreadJoin     func(uintptr, *uintptr) int32
	pthreadThreadID func(uintptr, *uint64) int32
	getMethodImpl   func(uintptr, uintptr) uintptr
	getClassByName  func(string) uintptr
)

func loadThreadFuncs(t *testing.T) {
	t.Helper()
	if pthreadCreate != nil {
		return
	}
	libc, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Fatalf("dlopen libSystem: %v", err)
	}
	purego.RegisterLibFunc(&pthreadCreate, libc, "pthread_create")
	purego.RegisterLibFunc(&pthreadJoin, libc, "pthread_join")
	purego.RegisterLibFunc(&pthreadThreadID, libc, "pthread_threadid_np")
	objc, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Fatalf("dlopen libobjc: %v", err)
	}
	purego.RegisterLibFunc(&getMethodImpl, objc, "class_getMethodImplementation")
	purego.RegisterLibFunc(&getClassByName, objc, "objc_getClass")
}

// threadID is the calling thread's kernel thread id, which is a property of
// the THREAD and not of the goroutine running on it.
func threadID() uint64 {
	var id uint64
	pthreadThreadID(0, &id)
	return id
}

// spawn runs start(arg) on a new pthread and returns the id that thread was
// given, measured by the parent from the pthread_t, together with the value the
// thread returned.
//
// Measuring the id in the parent is what makes the comparison mean something.
// Asking the thread for its own id and then comparing that to itself would
// agree no matter which thread ran.
func spawn(t *testing.T, start, arg uintptr) (id uint64, ret uintptr) {
	t.Helper()
	var th uintptr
	if rc := pthreadCreate(&th, 0, start, arg); rc != 0 {
		t.Fatalf("pthread_create: %d", rc)
	}
	if rc := pthreadThreadID(th, &id); rc != 0 {
		t.Fatalf("pthread_threadid_np: %d", rc)
	}
	if rc := pthreadJoin(th, &ret); rc != 0 {
		t.Fatalf("pthread_join: %d", rc)
	}
	return id, ret
}

// observeSelector is the requirement the delegates below answer with the id of
// whatever thread the implementation runs on.
const observeSelector = "d2fObserveThread"

// TestDelegateOnAForeignThread is D2's foreign-thread gate.
//
// Three entries, each from a thread pthread_create made, plus a same-thread
// control. The three separate the THREAD from the ROUTING, which is the
// question this gate exists to answer and which a single case cannot:
//
//	msgSend    the pthread's first frame is a Go callback, which then sends
//	           the selector -- the delegate is the second Go entry
//	direct     the method implementation IS the pthread's start routine, so
//	           the delegate is the FIRST frame on a thread the runtime never
//	           created, with no Go frame above it and no objc_msgSend at all
//	swift      compiled Swift, called on the foreign thread, sends the
//	           selector to the object -- the whole route, foreign end to end
//
// [PROVED] All three reach the Go implementation and it reports the foreign
// thread's id, five runs out of five in a probe taken before this was written.
//
// The verdict for each foreign case is a CONJUNCTION, never any two: the answer
// is nonzero; it equals the id the PARENT measured from the pthread_t; and it
// differs from the parent's own thread id. Dropping the third would pass if the
// call never left the parent thread, and dropping the second would pass on any
// thread at all.
func TestDelegateOnAForeignThread(t *testing.T) {
	loadThreadFuncs(t)

	m := Method{Selector: observeSelector, Args: 0, Result: true}
	plan := DelegatePlan{Class: "GoDelegate_foreignthread", Methods: []Method{m}}
	d, err := plan.Realize(map[string]Impl{
		observeSelector: func([]uintptr) uintptr { return uintptr(threadID()) },
	})
	if err != nil {
		t.Fatalf("Realize: %v", err)
	}
	defer d.Close()
	obj, err := d.Pointer()
	if err != nil {
		t.Fatal(err)
	}
	send := Plan{Class: plan.Class, Selector: observeSelector, Args: 0, Result: true}

	// The same-thread control runs first and must report the SENDING
	// thread. If it reported anything else the delegate is not observing
	// its thread, and every comparison below would be against a number
	// that means nothing.
	//
	// It is also what tells a thread failure from a routing failure: a
	// broken route reddens this control too, a thread that was never
	// reached leaves it green.
	parent := currentThreadLocked(t)
	if got, err := send.Send(obj); err != nil {
		t.Fatalf("same-thread control: %v", err)
	} else if uint64(got) != parent {
		t.Fatalf("the same-thread control observed thread %d, want the sending thread %d; "+
			"the implementation is not reporting the thread it ran on and nothing below is a measurement",
			got, parent)
	}

	t.Run("msgSend", func(t *testing.T) {
		var sendErr error
		start := purego.NewCallback(func(recv uintptr) uintptr {
			r, err := send.Send(recv)
			sendErr = err
			return r
		})
		id, got := spawn(t, start, obj)
		if sendErr != nil {
			t.Fatalf("objc_msgSend on the foreign thread: %v", sendErr)
		}
		checkForeign(t, uint64(got), id, parent)
	})

	t.Run("direct", func(t *testing.T) {
		// The implementation address, used as the pthread start routine.
		// pthread_create calls it with one argument, so the receiver
		// lands in x0 exactly where a message send would put it and the
		// selector word in x1 is whatever was already there -- which a
		// nullary implementation never reads.
		cls := getClassByName(plan.Class)
		if cls == 0 {
			t.Fatalf("objc_getClass(%s) returned nil after the class was registered", plan.Class)
		}
		sel, err := Selector(observeSelector)
		if err != nil {
			t.Fatal(err)
		}
		imp := getMethodImpl(cls, sel)
		if imp == 0 {
			t.Fatal("class_getMethodImplementation returned nil")
		}
		id, got := spawn(t, imp, obj)
		checkForeign(t, uint64(got), id, parent)
	})

	t.Run("swift", func(t *testing.T) {
		if libPath == "" {
			t.Skipf("fixture unavailable: %v", fixtureErr)
		}
		h, err := dl.Dlopen(libPath, dl.RTLD_NOW|dl.RTLD_GLOBAL)
		if err != nil {
			t.Fatalf("Dlopen: %v", err)
		}
		sym, err := dl.Dlsym(h, t2axCallObjCSymbol)
		if err != nil {
			t.Fatalf("dlsym %s: %v", t2axCallObjCSymbol, err)
		}
		// A second plan, because this one must satisfy the fixture's own
		// @objc protocol: Swift is the sender here and it sends the
		// selector its protocol declares, not the one above.
		sm := Method{Selector: "t2axObjCCode", Args: 0, Result: true}
		sp := DelegatePlan{
			Class:    "GoDelegate_foreignthread_swift",
			Protocol: ObjCProtocolName("swiftfixture", "T2axObjC"),
			Methods:  []Method{sm},
		}
		sd, err := sp.Realize(map[string]Impl{
			sm.Selector: func([]uintptr) uintptr { return uintptr(threadID()) },
		})
		if err != nil {
			t.Fatalf("Realize: %v", err)
		}
		defer sd.Close()
		sobj, err := sd.Pointer()
		if err != nil {
			t.Fatal(err)
		}
		var callErr error
		start := purego.NewCallback(func(recv uintptr) uintptr {
			args := [7]uintptr{recv}
			r, _, _, _, err := swiftcall.Call(sym, 0, &args, 0)
			callErr = err
			return r
		})
		id, got := spawn(t, start, sobj)
		if callErr != nil {
			t.Fatalf("t2axCallObjC on the foreign thread: %v", callErr)
		}
		checkForeign(t, uint64(got), id, parent)
	})
}

// checkForeign is the three-part conjunction every foreign case must satisfy.
func checkForeign(t *testing.T, got, foreign, parent uint64) {
	t.Helper()
	if got == 0 {
		t.Fatalf("the delegate answered 0, which is what an unknown receiver answers; "+
			"the implementation was not reached on thread %d", foreign)
	}
	if got != foreign {
		t.Fatalf("the delegate ran on thread %d, but the message was delivered on thread %d "+
			"as measured by the parent from the pthread_t", got, foreign)
	}
	if got == parent {
		t.Fatalf("the delegate ran on the parent's own thread %d, so nothing about a foreign "+
			"thread was exercised", parent)
	}
}

// currentThreadLocked returns the calling thread's id with the goroutine wired
// to it for the rest of the test.
//
// Without the lock the parent's id is a value read once from whatever thread
// the goroutine happened to occupy, and a later comparison against it would be
// comparing to a thread this test no longer runs on.
func currentThreadLocked(t *testing.T) uint64 {
	t.Helper()
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	return threadID()
}
