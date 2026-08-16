// Copied into the generated package by the swiftgen tests. It is not
// generated: it drives the fixture's own install-and-call-later pair, which
// swiftgen cannot know about for an arbitrary module, so it is the fixture's
// gate over the generated escaping-callback API.
//
// The differential cannot see any of this. C2cxInstall answers 0 whether the
// callback dispatches or not, and every case below is about what happens
// after the installing call has returned.

package swiftfixture

import (
	"errors"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftclosure"
)

// c2cClear drops whatever closure the fixture is holding, so one case cannot
// leave a callback installed for the next.
func c2cClear(t *testing.T, h *Handle) {
	t.Helper()
	if _, err := h.C2cxClear(); err != nil {
		t.Fatal(err)
	}
}

// TestC2cCallbackSurvivesTheInstallingCall is the property the slice is for.
// The callback is installed by one call and invoked by a later one, when
// nothing of the installing call's frame is live. A binding that lent the
// closure for the duration of the installing call -- which is how a
// nonescaping one is lent -- answers c2cxCall's -1 instead.
func TestC2cCallbackSurvivesTheInstallingCall(t *testing.T) {
	h, err := Open(libraryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	defer c2cClear(t, h)

	calls := 0
	cb, err := h.NewCallbackIntInt(func(v int) int { calls++; return v*10 + 3 })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.C2cxInstall(cb); err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatalf("the callback ran %d times during the installing call, want 0", calls)
	}
	for _, v := range []int{1, 2, 7} {
		got, err := h.C2cxCall(v)
		if err != nil {
			t.Fatal(err)
		}
		if want := v*10 + 3; got != want {
			t.Fatalf("C2cxCall(%d) = %d, want %d", v, got, want)
		}
	}
	if calls != 3 {
		t.Fatalf("the callback ran %d times, want 3", calls)
	}
	if err := cb.Err(); err != nil {
		t.Fatalf("Err after three dispatches = %v, want nil", err)
	}
	if err := cb.Close(); err != nil {
		t.Fatal(err)
	}
}

// TestC2cCallbackAfterCloseIsANamedError covers both halves of "after Close".
// Passing a closed callback to a binding is refused with ErrCallbackRevoked
// before anything is built; an invocation that arrives from Swift after Close
// runs no Go func, answers zero, and is reported by Err as the same named
// error. Neither is a crash and neither is silence.
func TestC2cCallbackAfterCloseIsANamedError(t *testing.T) {
	h, err := Open(libraryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	defer c2cClear(t, h)

	calls := 0
	cb, err := h.NewCallbackIntInt(func(v int) int { calls++; return v })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.C2cxInstall(cb); err != nil {
		t.Fatal(err)
	}
	if err := cb.Close(); err != nil {
		t.Fatal(err)
	}

	// Swift still holds the closure: the call reaches the trampoline and
	// finds a revoked registration.
	got, err := h.C2cxCall(5)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatalf("the revoked callback ran %d times, want 0", calls)
	}
	if got != 0 {
		t.Fatalf("C2cxCall after Close = %d, want 0 (the shape's zero value)", got)
	}
	if !errors.Is(cb.Err(), ErrCallbackRevoked) {
		t.Fatalf("Err after a revoked invocation = %v, want ErrCallbackRevoked", cb.Err())
	}
	// ErrCallbackRevoked is a closed thing, so a caller that tests for the
	// handle rule's error finds one.
	if !errors.Is(cb.Err(), swiftcall.ErrClosed) {
		t.Fatalf("Err = %v, want it to wrap swiftcall.ErrClosed", cb.Err())
	}

	if _, err := h.C2cxInstall(cb); !errors.Is(err, ErrCallbackRevoked) {
		t.Fatalf("installing a closed callback = %v, want ErrCallbackRevoked", err)
	}
}

// TestC2cReissuedSlotDoesNotDispatchToTheRevoked is the recycling gate, and
// it is written against the failure mode a clean two-call sequence hides.
// Registry slots are reused, so the callback issued after a Close can name
// the same slot as the one that was closed. If the only thing that
// distinguished them were the slot, an invocation arriving through the
// revoked context -- which Swift still holds -- would dispatch to the new
// callback's Go func.
//
// The intervening registration is the point. cb2 is created between cb1's
// install and cb1's Close, so the free list is not the two-element LIFO a
// close-then-reopen pair produces and the reissued slot is reached by a
// different path.
func TestC2cReissuedSlotDoesNotDispatchToTheRevoked(t *testing.T) {
	h, err := Open(libraryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	defer c2cClear(t, h)

	var ran1, ran2, ran3 int
	cb1, err := h.NewCallbackIntInt(func(v int) int { ran1++; return 1000 + v })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.C2cxInstall(cb1); err != nil {
		t.Fatal(err)
	}
	if got, err := h.C2cxCall(1); err != nil || got != 1001 {
		t.Fatalf("C2cxCall(1) = %d, %v, want 1001, nil", got, err)
	}

	// The intervening registration of the same class.
	cb2, err := h.NewCallbackIntInt(func(v int) int { ran2++; return 2000 + v })
	if err != nil {
		t.Fatal(err)
	}
	defer cb2.Close()

	// cb1 ends. Swift is not told: it still holds cb1's context and its
	// stored closure still points at cb1's trampoline.
	if err := cb1.Close(); err != nil {
		t.Fatal(err)
	}

	// The reissue. It may or may not land on cb1's slot -- that is the
	// registry's business -- and the gate holds either way, because what
	// it requires is that no invocation through cb1's context reaches any
	// live Go func.
	cb3, err := h.NewCallbackIntInt(func(v int) int { ran3++; return 3000 + v })
	if err != nil {
		t.Fatal(err)
	}
	defer cb3.Close()

	before := swiftclosure.EscapingRevoked()
	got, err := h.C2cxCall(9)
	if err != nil {
		t.Fatal(err)
	}
	if ran1 != 1 {
		t.Fatalf("the revoked callback ran %d times in total, want 1 (the one before Close)", ran1)
	}
	if ran2 != 0 || ran3 != 0 {
		t.Fatalf("an invocation through the revoked context reached another callback: cb2 ran %d, cb3 ran %d", ran2, ran3)
	}
	if got != 0 {
		t.Fatalf("C2cxCall through the revoked context = %d, want 0", got)
	}
	if n := swiftclosure.EscapingRevoked() - before; n != 1 {
		t.Fatalf("the revoked invocation was counted %d times, want 1", n)
	}

	// And the reissued callback works when it is the one installed.
	if _, err := h.C2cxInstall(cb3); err != nil {
		t.Fatal(err)
	}
	if got, err := h.C2cxCall(9); err != nil || got != 3009 {
		t.Fatalf("C2cxCall(9) on the reissued callback = %d, %v, want 3009, nil", got, err)
	}
}

// TestC2cCallbackContextBalance measures the retain and release balance
// across the generated boundary with the tracker swiftclosure keeps: one
// context object per callback, allocated when it is issued and freed only
// when this package's reference and every one the callee made are gone.
//
// The window between Close and the callee's release is the interesting part.
// A Close that released twice would free the context while Swift still held
// it; a Close that released not at all would leave it live after the callee
// dropped it. Both are visible here and nowhere else.
func TestC2cCallbackContextBalance(t *testing.T) {
	h, err := Open(libraryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()

	live := swiftclosure.EscapingContextsLive()
	destroyed := swiftclosure.EscapingDestroyed()

	cb, err := h.NewCallbackIntInt(func(v int) int { return v })
	if err != nil {
		t.Fatal(err)
	}
	if got := swiftclosure.EscapingContextsLive(); got != live+1 {
		t.Fatalf("live contexts after issuing one callback = %d, want %d", got, live+1)
	}
	if _, err := h.C2cxInstall(cb); err != nil {
		t.Fatal(err)
	}

	// This package's reference goes; Swift's remains, so the context must
	// still be live and the callback must not report itself destroyed.
	if err := cb.Close(); err != nil {
		t.Fatal(err)
	}
	if got := swiftclosure.EscapingContextsLive(); got != live+1 {
		t.Fatalf("live contexts after Close with the callee still holding = %d, want %d", got, live+1)
	}
	if got := swiftclosure.EscapingDestroyed(); got != destroyed {
		t.Fatalf("the context was destroyed while the callee still held it (destroyed rose to %d)", got)
	}

	// The callee lets go. That is the last reference.
	c2cClear(t, h)
	if got := swiftclosure.EscapingDestroyed(); got != destroyed+1 {
		t.Fatalf("destroyed contexts after the callee dropped the closure = %d, want %d", got, destroyed+1)
	}
	if got := swiftclosure.EscapingContextsLive(); got != live {
		t.Fatalf("live contexts after the last release = %d, want %d", got, live)
	}
}

// TestC2cCallbackDeliversOnAForeignThread is the foreign-thread path through
// the generated API. The fixture spawns a pthread and invokes the stored
// closure on it; the Go runtime did not create that thread and has never seen
// it. Measured, not inferred: the answer is the Go func's own, so the
// callback was entered and returned on that thread.
//
// The wrong-thread failure mode is named by the case after it: there is no
// thread on which a revoked callback becomes live again.
func TestC2cCallbackDeliversOnAForeignThread(t *testing.T) {
	h, err := Open(libraryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	defer c2cClear(t, h)

	calls := 0
	cb, err := h.NewCallbackIntInt(func(v int) int { calls++; return v*7 + 1 })
	if err != nil {
		t.Fatal(err)
	}
	defer cb.Close()
	if _, err := h.C2cxInstall(cb); err != nil {
		t.Fatal(err)
	}
	got, err := h.C2cxCallOnForeignThread(6)
	if err != nil {
		t.Fatal(err)
	}
	if got != 43 {
		t.Fatalf("C2cxCallOnForeignThread(6) = %d, want 43", got)
	}
	if calls != 1 {
		t.Fatalf("the callback ran %d times on the foreign thread, want 1", calls)
	}
	if err := cb.Err(); err != nil {
		t.Fatalf("Err after a foreign-thread delivery = %v, want nil", err)
	}
}

// TestC2cForeignThreadAfterCloseIsRevoked names the wrong-thread failure
// mode. A foreign thread is not a way around the handle rule: an invocation
// that arrives there after Close runs no Go func, answers zero, and is
// reported as ErrCallbackRevoked, exactly as one on the installing thread is.
func TestC2cForeignThreadAfterCloseIsRevoked(t *testing.T) {
	h, err := Open(libraryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	defer c2cClear(t, h)

	calls := 0
	cb, err := h.NewCallbackIntInt(func(v int) int { calls++; return v })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.C2cxInstall(cb); err != nil {
		t.Fatal(err)
	}
	if err := cb.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := h.C2cxCallOnForeignThread(6)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatalf("the revoked callback ran %d times on the foreign thread, want 0", calls)
	}
	if got != 0 {
		t.Fatalf("C2cxCallOnForeignThread after Close = %d, want 0", got)
	}
	if !errors.Is(cb.Err(), ErrCallbackRevoked) {
		t.Fatalf("Err after a revoked foreign-thread invocation = %v, want ErrCallbackRevoked", cb.Err())
	}
}

// TestC2cHandleCloseRevokesItsCallbacks is the handle contract over a value
// that outlives the call. A callback the handle issued is revoked when the
// handle closes -- nothing else would revoke it, because Swift holds it and
// the caller has dropped it.
func TestC2cHandleCloseRevokesItsCallbacks(t *testing.T) {
	other, err := Open(libraryPath)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	cb, err := other.NewCallbackIntInt(func(v int) int { calls++; return v })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.C2cxInstall(cb); err != nil {
		t.Fatal(err)
	}
	if err := other.Close(); err != nil {
		t.Fatal(err)
	}

	// The closure is still installed, and another handle can reach the
	// declaration that invokes it.
	h, err := Open(libraryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	defer c2cClear(t, h)
	got, err := h.C2cxCall(4)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatalf("a callback of a closed handle ran %d times, want 0", calls)
	}
	if got != 0 {
		t.Fatalf("C2cxCall after the issuing handle closed = %d, want 0", got)
	}
	if !errors.Is(cb.Err(), ErrCallbackRevoked) {
		t.Fatalf("Err after the issuing handle closed = %v, want ErrCallbackRevoked", cb.Err())
	}
}

// TestC2cCrossHandleCallbackRefused requires a callback created by one handle
// to be refused by another. Two handles over one image resolve the same
// symbols and the two words would call perfectly well; only the rule
// separates them.
func TestC2cCrossHandleCallbackRefused(t *testing.T) {
	other, err := Open(libraryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	cb, err := other.NewCallbackIntInt(func(v int) int { return v })
	if err != nil {
		t.Fatal(err)
	}
	defer cb.Close()

	if _, err := lib.C2cxInstall(cb); !errors.Is(err, swiftcall.ErrForeignHandle) {
		t.Fatalf("another handle's callback = %v, want swiftcall.ErrForeignHandle", err)
	}
	if _, err := other.C2cxInstall(cb); err != nil {
		t.Fatalf("its own handle's callback = %v, want no error", err)
	}
	if _, err := other.C2cxClear(); err != nil {
		t.Fatal(err)
	}
}

// TestC2cNullaryCallbackSurvivesTheInstallingCall is the same property for
// the other Swift function type C2c lends. It is a separate generated type
// naming a separate trampoline -- the nullary one takes no argument of its
// own, so nothing has to move out of x0 -- and a type nothing calls is a type
// nothing measured.
func TestC2cNullaryCallbackSurvivesTheInstallingCall(t *testing.T) {
	h, err := Open(libraryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	defer func() {
		if _, err := h.C2cxClearNullary(); err != nil {
			t.Error(err)
		}
	}()

	calls := 0
	cb, err := h.NewCallbackInt(func() int { calls++; return 100 + calls })
	if err != nil {
		t.Fatal(err)
	}
	defer cb.Close()
	if _, err := h.C2cxInstallNullary(cb); err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatalf("the callback ran %d times during the installing call, want 0", calls)
	}
	for want := 101; want <= 103; want++ {
		got, err := h.C2cxCallNullary()
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("C2cxCallNullary = %d, want %d", got, want)
		}
	}
	if err := cb.Err(); err != nil {
		t.Fatalf("Err after three dispatches = %v, want nil", err)
	}
}

// TestC2cNullaryCallbackAfterCloseIsANamedError is the revocation half for
// the nullary shape: the two generated callback types share a registry but
// not a trampoline, and a revocation that worked for one says nothing about
// the other.
func TestC2cNullaryCallbackAfterCloseIsANamedError(t *testing.T) {
	h, err := Open(libraryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	defer func() {
		if _, err := h.C2cxClearNullary(); err != nil {
			t.Error(err)
		}
	}()

	calls := 0
	cb, err := h.NewCallbackInt(func() int { calls++; return 7 })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.C2cxInstallNullary(cb); err != nil {
		t.Fatal(err)
	}
	if err := cb.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := h.C2cxCallNullary()
	if err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatalf("the revoked callback ran %d times, want 0", calls)
	}
	if got != 0 {
		t.Fatalf("C2cxCallNullary after Close = %d, want 0", got)
	}
	if !errors.Is(cb.Err(), ErrCallbackRevoked) {
		t.Fatalf("Err after a revoked invocation = %v, want ErrCallbackRevoked", cb.Err())
	}
	if _, err := h.C2cxInstallNullary(cb); !errors.Is(err, ErrCallbackRevoked) {
		t.Fatalf("installing a closed nullary callback = %v, want ErrCallbackRevoked", err)
	}
}
