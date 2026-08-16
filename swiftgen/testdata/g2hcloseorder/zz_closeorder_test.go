// Copied into the generated package by the swiftgen tests. It is not
// generated: the counters it reads are the fixture's own, so it is the
// fixture's gate over the generated API rather than something swiftgen can
// write for an arbitrary module.
//
// The file name sorts after the generated differential's, which is what makes
// these cases run after it. getDestroyCount is itself a binding the
// differential checks against a value recorded when the package was generated,
// and destroying anything before that comparison changes the answer. A rename
// that reorders this file does not go unnoticed: the differential fails.

package swiftfixture

import (
	"errors"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
)

// A g2hTracker names one owned-value shape and the Swift counter that reports
// its destruction: AccClass increments a deinit count when its last reference
// is released, and NonTrivialValue holds a DestroyTracker whose deinit runs
// when the value's destroy witness does. Without a counter, a Close that ends
// nothing is indistinguishable from one that works — every other test in this
// package passes either way.
type g2hTracker struct {
	name  string
	count func(h *Handle) (int, error)
	open  func(h *Handle) (interface{ Close() error }, error)
}

var g2hTrackers = []g2hTracker{
	{
		name:  "class",
		count: func(h *Handle) (int, error) { return h.SwiftaccxClassDeinitCount() },
		open: func(h *Handle) (interface{ Close() error }, error) {
			return h.NewAccClass(3, 4)
		},
	},
	{
		name:  "resilient value",
		count: func(h *Handle) (int, error) { return h.GetDestroyCount() },
		open: func(h *Handle) (interface{ Close() error }, error) {
			return h.NewNonTrivialValue(7)
		},
	},
}

// g2hCount reads a tracker through lib, the handle TestMain holds open for the
// whole run. The counters are Swift statics in one mapped image, so a handle
// that is not the one under test still sees them; reading through the handle
// under test would make the handle-then-value order unmeasurable.
func g2hCount(t *testing.T, tr g2hTracker) int {
	t.Helper()
	n, err := tr.count(lib)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// g2hOpen opens one handle for a case, so that closing it cannot disturb any
// other case.
func g2hOpen(t *testing.T, tr g2hTracker) (*Handle, interface{ Close() error }) {
	t.Helper()
	h, err := Open(libraryPath)
	if err != nil {
		t.Fatal(err)
	}
	v, err := tr.open(h)
	if err != nil {
		t.Fatal(err)
	}
	return h, v
}

// g2hCycle is one whole open, allocate, close-value, close-handle cycle on its
// own handle. Cases run it between the value they measure and the close they
// measure it with: a rule that only holds for the newest value, or for a slot
// nothing has reused, passes without an intervening cycle of the same class.
func g2hCycle(t *testing.T, tr g2hTracker) {
	t.Helper()
	before := g2hCount(t, tr)
	h, v := g2hOpen(t, tr)
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	if err := h.Close(); err != nil {
		t.Fatal(err)
	}
	if after := g2hCount(t, tr); after != before+1 {
		t.Fatalf("%s tracker: the intervening cycle destroyed %d, want 1 (%d -> %d)",
			tr.name, after-before, before, after)
	}
}

// TestG2hCloseOrderValueThenHandle is the ordinary order, and the baseline the
// other orders are read against.
func TestG2hCloseOrderValueThenHandle(t *testing.T) {
	for _, tr := range g2hTrackers {
		t.Run(tr.name, func(t *testing.T) {
			h, v := g2hOpen(t, tr)
			g2hCycle(t, tr)
			before := g2hCount(t, tr)
			if err := v.Close(); err != nil {
				t.Fatal(err)
			}
			if err := h.Close(); err != nil {
				t.Fatal(err)
			}
			if after := g2hCount(t, tr); after != before+1 {
				t.Fatalf("%s tracker: closing the value then the handle destroyed %d, want 1 (%d -> %d)",
					tr.name, after-before, before, after)
			}
		})
	}
}

// TestG2hCloseOrderHandleThenValue requires the other order to end the value
// too. The handle's generation is what every ordinary call is checked against,
// and dropping it must not turn Close into a no-op: the value still owns a
// live Swift object, and the image swiftcall keeps mapped for the life of the
// process is what makes ending it legal here.
func TestG2hCloseOrderHandleThenValue(t *testing.T) {
	for _, tr := range g2hTrackers {
		t.Run(tr.name, func(t *testing.T) {
			h, v := g2hOpen(t, tr)
			g2hCycle(t, tr)
			if err := h.Close(); err != nil {
				t.Fatal(err)
			}
			before := g2hCount(t, tr)
			if err := v.Close(); err != nil {
				t.Fatal(err)
			}
			if after := g2hCount(t, tr); after != before+1 {
				t.Fatalf("%s tracker: closing the handle first left %d destroyed, want 1 (%d -> %d)",
					tr.name, after-before, before, after)
			}
		})
	}
}

// TestG2hCloseOrderDoubleClose requires the second Close to end nothing. An
// exemption from the generation check that forgot to clear the value's storage
// would release an object twice, which is a use-after-free with a counter that
// reads two.
func TestG2hCloseOrderDoubleClose(t *testing.T) {
	for _, tr := range g2hTrackers {
		t.Run(tr.name, func(t *testing.T) {
			h, v := g2hOpen(t, tr)
			g2hCycle(t, tr)
			if err := h.Close(); err != nil {
				t.Fatal(err)
			}
			before := g2hCount(t, tr)
			if err := v.Close(); err != nil {
				t.Fatal(err)
			}
			if err := v.Close(); err != nil {
				t.Fatalf("%s tracker: the second Close = %v, want nil", tr.name, err)
			}
			if after := g2hCount(t, tr); after != before+1 {
				t.Fatalf("%s tracker: two Closes destroyed %d, want exactly 1 (%d -> %d)",
					tr.name, after-before, before, after)
			}
		})
	}
}

// TestG2hCloseOrderTwoHandles requires one handle's close to leave the other
// handle's value alone: the exemption is per value, not a licence to destroy
// everything the process holds.
func TestG2hCloseOrderTwoHandles(t *testing.T) {
	for _, tr := range g2hTrackers {
		t.Run(tr.name, func(t *testing.T) {
			first, v1 := g2hOpen(t, tr)
			second, v2 := g2hOpen(t, tr)
			g2hCycle(t, tr)
			before := g2hCount(t, tr)
			if err := first.Close(); err != nil {
				t.Fatal(err)
			}
			if err := v1.Close(); err != nil {
				t.Fatal(err)
			}
			if n := g2hCount(t, tr); n != before+1 {
				t.Fatalf("%s tracker: closing one handle's value destroyed %d, want 1 (%d -> %d)",
					tr.name, n-before, before, n)
			}
			if err := v2.Close(); err != nil {
				t.Fatal(err)
			}
			if n := g2hCount(t, tr); n != before+2 {
				t.Fatalf("%s tracker: the other handle's value destroyed %d in total, want 2 (%d -> %d)",
					tr.name, n-before, before, n)
			}
			if err := second.Close(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestG2hCloseOrderCallsStayClosed requires the exemption to cover destruction
// only: an ordinary call on a value whose handle is closed is still refused,
// and so is one on a value that was closed itself.
func TestG2hCloseOrderCallsStayClosed(t *testing.T) {
	h, err := Open(libraryPath)
	if err != nil {
		t.Fatal(err)
	}
	v, err := h.NewAccClass(3, 4)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Sealed(); !errors.Is(err, swiftcall.ErrClosed) {
		t.Fatalf("call on a value whose handle is closed = %v, want swiftcall.ErrClosed", err)
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Sealed(); !errors.Is(err, swiftcall.ErrClosed) {
		t.Fatalf("call on a closed value = %v, want swiftcall.ErrClosed", err)
	}
}
