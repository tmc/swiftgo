// This file is carried beside the generated package rather than emitted with
// it, for the reason the close-order gate is: the counters it reads are the
// fixture's own. swiftgen cannot know, for an arbitrary module, which
// declaration counts error-box destructions.
//
// It gates the two facts the differential cannot see.
//
// The differential compares strings: it establishes that Go and Swift agree on
// whether a call threw and on what an inout call wrote back. It is blind to
// what happened to the error box afterwards, because a leaked box and a
// released one produce the same string, and it is blind to how many times the
// writeback ran, because copying the same word twice produces the same number.
//
// Measured contract for an untyped throw: the box arrives at +1 owned by the
// caller and exactly one swift_errorRelease destroys it. Both neighbours are
// observably wrong — zero releases leaves the deinit counter flat, two
// releases segfault — so a counter that moves by exactly one per thrown call
// is the property, not a proxy for it.

package swiftfixture

import (
	"errors"
	"testing"

	"github.com/tmc/swiftgo/swiftruntime"
)

// TestB4ThrownErrorReleasedExactlyOnce requires the error box of every thrown
// call to be destroyed, once, by the time the binding returns.
func TestB4ThrownErrorReleasedExactlyOnce(t *testing.T) {
	before, err := lib.SwifterrorxBoxedDeinits()
	if err != nil {
		t.Fatal(err)
	}
	const throws = 32
	for i := 0; i < throws; i++ {
		got, err := lib.SwifterrorxBoxed(-1 - i)
		if err == nil {
			t.Fatalf("SwifterrorxBoxed(%d) = %d, want a thrown error", -1-i, got)
		}
		var thrown *swiftruntime.SwiftError
		if !errors.As(err, &thrown) {
			t.Fatalf("SwifterrorxBoxed(%d) error = %v, want a *swiftruntime.SwiftError", -1-i, err)
		}
		if thrown.Ptr == 0 {
			t.Fatalf("SwifterrorxBoxed(%d) reported a thrown error with a nil box", -1-i)
		}
	}
	after, err := lib.SwifterrorxBoxedDeinits()
	if err != nil {
		t.Fatal(err)
	}
	if after-before != throws {
		t.Errorf("%d thrown calls destroyed %d error boxes, want %d", throws, after-before, throws)
	}
}

// TestB4SuccessfulCallReleasesNothing requires a call that did not throw to
// destroy no error box. x21 is zero there, and a binding that released
// whatever it found would be following a different contract that happens to
// look the same when the register is zero.
func TestB4SuccessfulCallReleasesNothing(t *testing.T) {
	before, err := lib.SwifterrorxBoxedDeinits()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 32; i++ {
		got, err := lib.SwifterrorxBoxed(i)
		if err != nil {
			t.Fatalf("SwifterrorxBoxed(%d): %v", i, err)
		}
		if got != i*2 {
			t.Fatalf("SwifterrorxBoxed(%d) = %d, want %d", i, got, i*2)
		}
	}
	after, err := lib.SwifterrorxBoxedDeinits()
	if err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Errorf("32 successful calls destroyed %d error boxes, want 0", after-before)
	}
}

// TestB4VoidThrowDiscriminator requires a Void throwing call to report
// threw-or-not, which for it is the whole answer: there is no result register
// to read and the success path never writes one.
func TestB4VoidThrowDiscriminator(t *testing.T) {
	for _, tc := range []struct {
		code  int
		threw bool
	}{{0, false}, {1, false}, {1 << 40, false}, {-1, true}, {-(1 << 40), true}} {
		err := lib.SwifterrorxVoid(tc.code)
		if (err != nil) != tc.threw {
			t.Errorf("SwifterrorxVoid(%d) error = %v, want threw = %v", tc.code, err, tc.threw)
		}
	}
}

// TestB4InOutWritebackHappensOncePerCall requires the caller's storage to
// advance by exactly one callee effect per call.
//
// A writeback that never ran leaves the variable at its initial value; one
// that ran but wrote the pre-call word leaves it there too; one driven by a
// call issued twice advances by two. Running a known number of calls and
// requiring the exact total separates all three from the correct answer, which
// a single call cannot: 41 -> 42 is what a correct binding and a binding that
// called twice-and-wrote-back-once would both produce if the callee's effect
// were idempotent.
func TestB4InOutWritebackHappensOncePerCall(t *testing.T) {
	v := 41
	const calls = 17
	for i := 0; i < calls; i++ {
		if err := lib.IncrementScalarInout(&v); err != nil {
			t.Fatal(err)
		}
	}
	if v != 41+calls {
		t.Errorf("%d calls of IncrementScalarInout(&v) left v = %d, want %d", calls, v, 41+calls)
	}
}

// TestB4InOutBesideAnOrdinaryArgument requires the address and the value to
// reach the registers the plan names, in that order. With one argument an
// address and a value are indistinguishable at the call site; with two, a
// binding that swapped them hands the callee a value where it dereferences.
func TestB4InOutBesideAnOrdinaryArgument(t *testing.T) {
	v := 100
	if err := lib.SwiftinoutxAddTo(&v, 5); err != nil {
		t.Fatal(err)
	}
	if v != 105 {
		t.Errorf("SwiftinoutxAddTo(&100, 5) left v = %d, want 105", v)
	}
	if err := lib.SwiftinoutxAddTo(&v, -205); err != nil {
		t.Fatal(err)
	}
	if v != -100 {
		t.Errorf("SwiftinoutxAddTo(&105, -205) left v = %d, want -100", v)
	}
}

// TestB4NonTrivialInOutDestroysOnce constructs a value through the generated
// initializer, replaces it through the generated inout binding, and observes
// both its accessor value and the fixture's destroy counter. Calling the
// binding twice with the same replacement leaves Val unchanged but destroys
// two old trackers, so the counter is the ownership oracle rather than a proxy
// for the call's visible value.
func TestB4NonTrivialInOutDestroysOnce(t *testing.T) {
	before, err := lib.GetDestroyCount()
	if err != nil {
		t.Fatal(err)
	}
	v, err := lib.NewNonTrivialValue(7)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := v.Close(); err != nil {
			t.Error(err)
		}
	}()
	if got, err := v.Val(); err != nil || got != 7 {
		t.Fatalf("initial Val() = %d, %v, want 7, nil", got, err)
	}
	if err := lib.SwiftinoutxReplaceTracker(v, 41); err != nil {
		t.Fatal(err)
	}
	if got, err := v.Val(); err != nil || got != 41 {
		t.Fatalf("replaced Val() = %d, %v, want 41, nil", got, err)
	}
	after, err := lib.GetDestroyCount()
	if err != nil {
		t.Fatal(err)
	}
	if got := after - before; got != 1 {
		t.Fatalf("one non-trivial inout replacement destroyed %d trackers, want 1", got)
	}
}

// TestB4InOutRejectsNilStorage requires a nil pointer to be an error rather
// than an address the callee dereferences.
func TestB4InOutRejectsNilStorage(t *testing.T) {
	if err := lib.IncrementScalarInout(nil); err == nil {
		t.Error("IncrementScalarInout(nil) returned no error")
	}
	if err := lib.SwiftinoutxAddTo(nil, 1); err == nil {
		t.Error("SwiftinoutxAddTo(nil, 1) returned no error")
	}
}
