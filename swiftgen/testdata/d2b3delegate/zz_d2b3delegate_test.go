// Copied into the generated package by the swiftgen tests. It is not
// generated: it is the fixture's gate over the generated Objective-C delegate
// API.
//
// The differential cannot see any of this. t2axCallObjC returns
// v.t2axObjCCode() whatever the delegate's ownership is, so a delegate that
// belongs to another handle, one whose handle already closed, and one that was
// closed itself all answer the right number if nothing refuses them. What
// tells them apart is whether the call is refused, and that is what this file
// asserts.

package swiftfixture

import (
	"errors"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftobjc"
)

// TestD2b3DelegateLifetime is D2b-3's ownership gate.
//
// Each case below is an arrangement in which the delegate object is still a
// real Objective-C instance answering the selector, so the message would
// succeed. What must not succeed is the CALL, and the reason differs per case.
func TestD2b3DelegateLifetime(t *testing.T) {
	h, err := Open(libraryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()

	before := swiftobjc.DelegatesLive()
	d, err := h.NewT2axObjCDelegate(func() int { return 4711 })
	if err != nil {
		t.Fatal(err)
	}
	// The ownership is otherwise unobservable: a Close that never releases
	// returns every right answer, and the object it leaks is not pinned Go
	// memory, so nothing panics. This is a number that moves.
	if got := swiftobjc.DelegatesLive(); got != before+1 {
		t.Fatalf("realizing a delegate moved the live count from %d to %d, want %d",
			before, got, before+1)
	}

	// Control, asserted first. Everything below reads a refusal, and a
	// refusal proves nothing if the accepted arrangement does not work.
	got, err := h.T2axCallObjC(d)
	if err != nil {
		t.Fatalf("the live delegate was refused: %v", err)
	}
	if got != 4711 {
		t.Fatalf("the live delegate answered %d, want 4711", got)
	}

	// A delegate belongs to the handle that realized it. Another handle's
	// object is a valid instance of the same class, so nothing about the
	// message would fail; what makes it wrong is ownership.
	other, err := Open(libraryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if _, err := other.T2axCallObjC(d); !errors.Is(err, swiftcall.ErrForeignHandle) {
		t.Errorf("another handle accepted this handle's delegate: err = %v, want ErrForeignHandle", err)
	}

	// A closed delegate. The Objective-C object may still exist -- a callee
	// that retained it keeps it alive -- so the refusal has to come from
	// the wrapper rather than from a fault.
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := h.T2axCallObjC(d); !errors.Is(err, swiftcall.ErrClosed) {
		t.Errorf("a closed delegate was accepted: err = %v, want ErrClosed", err)
	}
	if got := swiftobjc.DelegatesLive(); got != before {
		t.Errorf("after Close the live count is %d, want %d; the delegate leaked", got, before)
	}
	// Close is idempotent, and a second one must not release twice.
	if err := d.Close(); err != nil {
		t.Errorf("second Close: %v", err)
	}
	if got := swiftobjc.DelegatesLive(); got != before {
		t.Errorf("a second Close moved the live count to %d, want %d", got, before)
	}
}

// TestD2b3DelegateEndsWithItsHandle pins the other half of the contract: a
// delegate the caller never closed ends when the handle does, because the
// handle revokes every callback value it issued.
func TestD2b3DelegateEndsWithItsHandle(t *testing.T) {
	h, err := Open(libraryPath)
	if err != nil {
		t.Fatal(err)
	}
	d, err := h.NewT2axObjCDelegate(func() int { return 4712 })
	if err != nil {
		t.Fatal(err)
	}
	// Control: it works before the handle closes.
	if got, err := h.T2axCallObjC(d); err != nil || got != 4712 {
		t.Fatalf("before Close: got %d, err %v; want 4712 and no error", got, err)
	}
	if err := h.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := h.T2axCallObjC(d); !errors.Is(err, swiftcall.ErrClosed) {
		t.Errorf("a delegate outlived its handle: err = %v, want ErrClosed", err)
	}
}
