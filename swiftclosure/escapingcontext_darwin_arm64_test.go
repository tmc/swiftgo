//go:build darwin && arm64

package swiftclosure

import (
	"errors"
	"testing"
	"time"

	"github.com/tmc/swiftgo/swiftcall"
)

// copyABSym is the C2b probe declaration: it assigns one closure variable to
// another, which is what copying a closure is at the source level.
const copyABSym = "$s11c2aescaping11c2bCopyAToByyF"

// TestContextMetadataDiffersFromABoxOnlyInDestroy holds the claim the whole
// slice rests on: a context object is a Box<Int> in every respect but one.
// The metadata this package hands swift_allocObject is compared word for word
// against the metadata libswiftCore gives a real box, and exactly one word
// may differ -- the destroy function two words ahead of the metadata pointer.
//
// It is also the measurement. Nothing here is copied from a header file: the
// offset of the destroy word is the one thing this package asserts about the
// layout, and this is where it is checked.
func TestContextMetadataDiffersFromABoxOnlyInDestroy(t *testing.T) {
	if err := initEscaping(); err != nil {
		t.Skipf("escaping closures unavailable: %v", err)
	}
	r, err := swiftcall.Invoke(swiftAllocBoxAddr, 0, 0, []swiftcall.Arg{swiftcall.Int(swiftIntMetadata)})
	if err != nil {
		t.Fatal(err)
	}
	defer swiftcall.Invoke(swiftReleaseAddr, 0, 0, []swiftcall.Arg{swiftcall.Int(r.R1)})
	md := *(*uintptr)(rawPointer(r.R1))

	var diff []int
	for i := -metadataWordsBack; i < metadataWordsAhead; i++ {
		off := uintptr(i * 8)
		box := *(*uintptr)(rawPointer(md + off))
		ours := *(*uintptr)(rawPointer(contextMetadata + off))
		t.Logf("metadata%+4d: box %#016x ours %#016x", i*8, box, ours)
		if box != ours {
			diff = append(diff, i*8)
		}
	}
	if len(diff) != 1 || diff[0] != -16 {
		t.Fatalf("the context metadata differs from a box's at offsets %v, want exactly [-16]", diff)
	}
	if got := *(*uintptr)(rawPointer(contextMetadata - 16)); got == 0 {
		t.Fatal("the destroy word of the context metadata is null")
	}
	// The isolation pair sits at the box's first payload offset (SE-0431
	// @isolated(any)), followed by the 8-byte registry token.
	if boxIsolationObj != r.R2-r.R1 {
		t.Fatalf("the measured isolation offset is %d, but this box's payload is at %d", boxIsolationObj, r.R2-r.R1)
	}
	if boxPayload != boxIsolationObj+16 {
		t.Fatalf("boxPayload = %d, want %d", boxPayload, boxIsolationObj+16)
	}
}

// TestEscapingDestroyHookFires is the anti-vacuity gate every other gate in
// this file rests on. A destroy hook that is never called makes every
// assertion about destruction trivially true, so this one asserts nothing
// about what the hook does -- only that the Swift runtime calls it, once, for
// the context whose last reference has just gone.
//
// Nothing installs the closure here, so the only reference is this package's
// and Close is the release that takes the count to zero.
func TestEscapingDestroyHookFires(t *testing.T) {
	e := lendEscaping(t, func() int { return 1 })
	if e.Destroyed() {
		t.Fatal("the context was reported destroyed before anything released it")
	}
	destroys, live := EscapingDestroyed(), EscapingContextsLive()
	if live < 1 {
		t.Fatalf("EscapingContextsLive = %d with a context outstanding, want at least 1", live)
	}

	e.Close()

	if got := EscapingDestroyed() - destroys; got != 1 {
		t.Fatalf("the destroy hook was called %d times across the last release, want 1: the runtime does not reach this package when a context is freed", got)
	}
	if !e.Destroyed() {
		t.Fatal("the destroy hook ran but the closure was not told")
	}
	if got := EscapingContextsLive(); got != live-1 {
		t.Fatalf("EscapingContextsLive = %d after the context was freed, want %d", got, live-1)
	}
}

// TestEscapingCopyRetainsTheContext is the copy half, and the retain/release
// balance across a copy and the destroy that ends it.
//
// A thick closure has no per-object copy hook: the metadata this package
// writes carries a destroy function and nothing else that a copy could call.
// What a copy does is retain the context, so the balance is what there is to
// measure -- one retain per copy, one release per drop, and the destroy only
// after the last of them.
func TestEscapingCopyRetainsTheContext(t *testing.T) {
	e := lendEscaping(t, func() int { return 7 })
	ctx := e.Context()
	if got := retainCount(t, ctx); got != 1 {
		t.Fatalf("the context's strong count when lent = %d, want 1", got)
	}
	install(t, installASym, e)
	if got := retainCount(t, ctx); got != 2 {
		t.Fatalf("the context's strong count after the install = %d, want 2", got)
	}

	call0(t, copyABSym)
	if got := retainCount(t, ctx); got != 3 {
		t.Fatalf("the context's strong count after Swift copied the closure = %d, want 3: the copy did not retain the context", got)
	}
	if got := call0(t, callBSym); got != 7 {
		t.Fatalf("the copy answered %d, want 7: it does not name the same Go func", got)
	}

	destroys := EscapingDestroyed()
	call0(t, clearASym)
	if got := retainCount(t, ctx); got != 2 {
		t.Fatalf("the context's strong count after one of the two copies was dropped = %d, want 2", got)
	}
	call0(t, clearBSym)
	if got := retainCount(t, ctx); got != 1 {
		t.Fatalf("the context's strong count after both copies were dropped = %d, want 1: only this package's reference should be left", got)
	}
	if got := EscapingDestroyed() - destroys; got != 0 {
		t.Fatalf("the destroy hook ran %d times while this package still held a reference, want 0", got)
	}

	e.Close()
	if got := EscapingDestroyed() - destroys; got != 1 {
		t.Fatalf("the destroy hook ran %d times across the whole copy and drop, want exactly 1", got)
	}
	if !e.Destroyed() {
		t.Fatal("the context was not reported destroyed after the last release")
	}
}

// TestEscapingContextOutlivesCloseUntilSwiftDestroysIt is the cancellation
// gate: revoking a closure Swift still holds is safe, and the next invocation
// finds a named error rather than freed memory.
//
// Safe is not an inference here. The invocation reads the token out of the
// context object, so if Close had freed it the read would be a use after
// free; the gate requires the object to be provably still alive -- not
// destroyed, still counted, strong count exactly one -- at the moment the
// revoked invocation arrives.
func TestEscapingContextOutlivesCloseUntilSwiftDestroysIt(t *testing.T) {
	runs := 0
	e := lendEscaping(t, func() int { runs++; return 3 })
	ctx := e.Context()
	install(t, installASym, e)
	if got := call0(t, callASym); got != 3 {
		t.Fatalf("the closure answered %d before Close, want 3", got)
	}

	destroys, live := EscapingDestroyed(), EscapingContextsLive()
	e.Close()

	if e.Destroyed() || EscapingDestroyed() != destroys {
		t.Fatal("Close freed the context the callee still holds: the next invocation would be a use after free")
	}
	if got := EscapingContextsLive(); got != live {
		t.Fatalf("EscapingContextsLive = %d after Close with the context outstanding, want %d: an outstanding context stopped being counted", got, live)
	}
	if got := retainCount(t, ctx); got != 1 {
		t.Fatalf("the context's strong count after Close = %d, want 1: the callee's reference", got)
	}

	revoked := EscapingRevoked()
	if got := call0(t, callASym); got != 0 {
		t.Fatalf("the invocation after Close answered %d, want 0", got)
	}
	if got := EscapingRevoked() - revoked; got != 1 {
		t.Fatalf("EscapingRevoked advanced by %d, want 1", got)
	}
	if err := e.Err(); !errors.Is(err, ErrRevoked) {
		t.Fatalf("Err after an invocation of a revoked closure = %v, want ErrRevoked", err)
	}
	if runs != 1 {
		t.Fatalf("the lent func ran %d times, want 1: the revoked invocation reached it", runs)
	}

	// And the Go side learns when the callee finally lets go.
	call0(t, clearASym)
	if got := EscapingDestroyed() - destroys; got != 1 {
		t.Fatalf("the destroy hook ran %d times when the callee dropped the last reference, want 1", got)
	}
	if !e.Destroyed() {
		t.Fatal("the callee dropped the last reference and the closure was not told")
	}
}

// TestEscapingCloseWithAnOutstandingContextSucceeds is the rule this slice
// commits to, stated as a gate: Close with a context Swift still holds
// revokes and succeeds. It does not fail -- Close has no error to return --
// and it does not block waiting for the callee.
//
// It also holds the other half of the rule: Close releases at most once
// however many times it is called, including after the context is gone,
// which is what keeps a second Close from releasing freed memory.
func TestEscapingCloseWithAnOutstandingContextSucceeds(t *testing.T) {
	e := lendEscaping(t, func() int { return 2 })
	ctx := e.Context()
	install(t, installASym, e)

	done := make(chan struct{})
	go func() {
		e.Close()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Close did not return with a context the callee still holds: it blocked")
	}
	if e.Destroyed() {
		t.Fatal("Close destroyed a context the callee still holds")
	}

	e.Close()
	e.Close()
	if got := retainCount(t, ctx); got != 1 {
		t.Fatalf("the context's strong count after three Closes = %d, want 1: Close released more than once", got)
	}

	destroys := EscapingDestroyed()
	call0(t, clearASym)
	if got := EscapingDestroyed() - destroys; got != 1 {
		t.Fatalf("the destroy hook ran %d times when the callee let go, want 1", got)
	}
	// A Close after the context has been freed must not release it again.
	e.Close()
	if got := EscapingDestroyed() - destroys; got != 1 {
		t.Fatalf("the destroy hook ran %d times after a Close that followed the destroy, want 1", got)
	}
}

// TestEscapingContextsLiveCountsWhatCloseCannotEnd is the accounting the
// Close rule promises. EscapingLive counts closures, and Close ends those;
// EscapingContextsLive counts contexts, and Close cannot end those. A program
// that must not exit with a callee still holding one of its closures reads
// the second number.
func TestEscapingContextsLiveCountsWhatCloseCannotEnd(t *testing.T) {
	live := EscapingLive()
	contexts := EscapingContextsLive()

	a := lendEscaping(t, func() int { return 1 })
	b := lendEscaping(t, func() int { return 2 })
	install(t, installASym, a)
	install(t, installBSym, b)
	if got := EscapingLive() - live; got != 2 {
		t.Fatalf("EscapingLive advanced by %d, want 2", got)
	}

	a.Close()
	b.Close()
	if got := EscapingLive(); got != live {
		t.Fatalf("EscapingLive = %d after both closures were closed, want %d", got, live)
	}
	if got := EscapingContextsLive() - contexts; got != 2 {
		t.Fatalf("EscapingContextsLive advanced by %d with two contexts the callee still holds, want 2", got)
	}

	call0(t, clearASym)
	call0(t, clearBSym)
	if got := EscapingContextsLive(); got != contexts {
		t.Fatalf("EscapingContextsLive = %d after the callee let go of both, want %d", got, contexts)
	}
	if !a.Destroyed() || !b.Destroyed() {
		t.Fatalf("destroyed reports a=%v b=%v, want both true", a.Destroyed(), b.Destroyed())
	}
}

// TestEscapingDestroyReturnsTheContextToTheAllocator gates the obligation
// destroyContext's comment states: it must free the object, because it has
// replaced the function that would have. Every other gate in this file is
// green with the swift_deallocObject call deleted -- a leak is silent to a
// hook count, to a strong count, and to Destroyed.
//
// What a leak is not silent to is the allocator. Freed memory of one size
// comes back, so a run that lends and destroys many contexts in turn works
// out of a handful of addresses; one that never frees them must take a fresh
// address every time, because malloc does not reuse memory it still owns.
// The gate is therefore on the number of distinct addresses, and each round's
// destroy is after an intervening round of the same class.
func TestEscapingDestroyReturnsTheContextToTheAllocator(t *testing.T) {
	const rounds = 512
	seen := make(map[uintptr]bool)
	for i := 0; i < rounds; i++ {
		e := lendEscaping(t, func() int { return i })
		addr := e.Context()
		if addr == 0 {
			t.Fatalf("round %d: the context address is zero", i)
		}
		destroys := EscapingDestroyed()
		e.Close() // the only reference; this release reaches destroyContext
		if got := EscapingDestroyed() - destroys; got != 1 {
			t.Fatalf("round %d: the destroy hook ran %d times, want 1", i, got)
		}
		seen[addr] = true
	}
	t.Logf("%d contexts lent and destroyed at %d distinct addresses", rounds, len(seen))
	if len(seen) > rounds/8 {
		t.Fatalf("%d contexts were allocated at %d distinct addresses, want at most %d: destroyContext is not returning the object to the allocator, so every context leaks", rounds, len(seen), rounds/8)
	}
	if got := EscapingContextsLive(); got != 0 {
		t.Fatalf("EscapingContextsLive = %d after every context was destroyed, want 0", got)
	}
}

// TestEscapingContextRefusedAfterDestroy gates the one place this package's
// exported surface could hand out freed memory. Once the destroy hook has
// run, the address is the allocator's again -- and, as the previous gate
// shows, is handed straight back out to the next context -- so Context
// refuses rather than answering it.
//
// The refusal is checked after an intervening lend, which is the state that
// makes it matter: by then the address the destroyed closure was built on may
// belong to a different, live closure.
func TestEscapingContextRefusedAfterDestroy(t *testing.T) {
	e := lendEscaping(t, func() int { return 5 })
	ctx := e.Context()
	if ctx == 0 {
		t.Fatal("Context answered zero on a live closure")
	}
	install(t, installASym, e)

	e.Close()
	if e.Destroyed() {
		t.Fatal("Close destroyed a context the callee still holds")
	}
	if got := e.Context(); got != ctx {
		t.Fatalf("Context after Close = %#x, want %#x: the context is alive and must not be refused", got, ctx)
	}

	call0(t, clearASym) // the callee's reference, the last one
	if !e.Destroyed() {
		t.Fatal("the callee let go and the destroy hook did not run")
	}
	if got := e.Context(); got != 0 {
		t.Fatalf("Context after the context was destroyed = %#x, want 0: it hands back a dangling pointer", got)
	}

	// An intervening closure of the same class, which the allocator may
	// build on the very address just freed.
	next := lendEscaping(t, func() int { return 6 })
	defer next.Close()
	if got := next.Context(); got == 0 {
		t.Fatal("Context answered zero on a live closure lent after a destroy")
	}
	if got := e.Context(); got != 0 {
		t.Fatalf("Context on the destroyed closure = %#x after another closure was lent, want 0", got)
	}
}
