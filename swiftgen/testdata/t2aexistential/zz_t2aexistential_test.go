// Copied into the generated package by the swiftgen tests. It is not
// generated: the deinit counter it reads is the fixture's own, so it is the
// fixture's gate over the generated existential API rather than something
// swiftgen can write for an arbitrary module.
//
// What it gates is everything the differential cannot see. Every call through
// a container returns the right number whether or not the container was
// destroyed once, twice, or never, so the differential is blind to the whole
// of this slice's real risk. Only a Swift-side lifetime count can tell a leak
// from a correct release.
//
// The file name sorts after the generated differential's, which is what makes
// these cases run after it: they move T2axTracker.gone, and the differential
// does not read that counter but the ordering rule is the one zz_closeorder
// already established.

package swiftfixture

import (
	"strings"
	"testing"
)

// The three payloads the fixture produces a container of, and what each one is
// for.
//
// The pair that matters is inline against boxed-at-the-same-size. T2axInline
// and T2axWeak are both sixteen bytes and land on opposite sides of the
// residency decision, because a weak reference cannot be taken bitwise and a
// value that cannot be taken bitwise cannot live in the container's inline
// buffer. Any rule that sorted these by size would get T2axWeak wrong and read
// its box pointer as the payload, which is a plausible integer and no fault.
var t2aResidencies = []struct {
	name string
	// make produces a container holding this payload, at +1.
	make func(int) (*T2axValueExistential, error)
	// payload is the dynamic type the container must report.
	payload string
	// boxed is the residency the payload's value witness flag must report.
	boxed bool
	// tracked says the payload holds a T2axTracker, so destroying one
	// container of it is exactly one deinit. T2axWeak holds none.
	tracked bool
}{
	{name: "inline", make: func(n int) (*T2axValueExistential, error) { return lib.T2axMakeInline(n) },
		payload: "swiftfixture.T2axInline", boxed: false, tracked: true},
	{name: "boxed", make: func(n int) (*T2axValueExistential, error) { return lib.T2axMakeBoxed(n) },
		payload: "swiftfixture.T2axBoxed", boxed: true, tracked: true},
	{name: "boxed at the inline candidate's own size", make: func(n int) (*T2axValueExistential, error) { return lib.T2axMakeWeak(n) },
		payload: "swiftfixture.T2axWeak", boxed: true, tracked: false},
}

// t2aGone reads the fixture's own deinit counter through the generated
// binding.
func t2aGone(t *testing.T) int {
	t.Helper()
	n, err := lib.T2axGoneCount()
	if err != nil {
		t.Fatalf("T2axGoneCount: %v", err)
	}
	return n
}

// t2aReset clears the counter so each case's arithmetic starts from zero and
// does not depend on the order the cases ran in.
func t2aReset(t *testing.T) {
	t.Helper()
	if _, err := lib.T2axResetCount(); err != nil {
		t.Fatalf("T2axResetCount: %v", err)
	}
	if n := t2aGone(t); n != 0 {
		t.Fatalf("the counter reads %d after being reset, so nothing below is arithmetic", n)
	}
}

// TestT2aBothResidenciesExecute requires that the generated bindings produce a
// container of each residency, that which one a payload lands in is read from
// its value witness flag, and that the two candidates land on opposite sides.
//
// A slice that bound two values which turn out to share a residency has tested
// one case, so the disagreement is asserted rather than hoped for.
func TestT2aBothResidenciesExecute(t *testing.T) {
	seen := map[bool]string{}
	for _, c := range t2aResidencies {
		t.Run(c.name, func(t *testing.T) {
			v, err := c.make(1)
			if err != nil {
				t.Fatalf("make: %v", err)
			}
			defer func() {
				if err := v.Close(); err != nil {
					t.Errorf("Close: %v", err)
				}
			}()
			payload, err := v.PayloadType()
			if err != nil {
				t.Fatalf("PayloadType: %v", err)
			}
			if payload != c.payload {
				t.Fatalf("payload = %q, want %q", payload, c.payload)
			}
			boxed, err := v.Boxed()
			if err != nil {
				t.Fatalf("Boxed: %v", err)
			}
			if boxed != c.boxed {
				t.Errorf("boxed = %v, want %v", boxed, c.boxed)
			}
			seen[boxed] = c.name
		})
	}
	if len(seen) != 2 {
		t.Fatalf("every candidate landed on the same side (%v); a pair that shares a residency has tested one case", seen)
	}
}

// TestT2aOwnershipLedger is the lifetime-count gate.
//
// Five checkpoints per residency, and the arithmetic is the whole of the
// evidence: a copy is a second owned container and moves nothing, a take moves
// the one obligation rather than duplicating it, and the deinit lands on the
// destroy of the last owner. Every call in this test returns the right answer
// under a dropped destroy, a doubled one, or a copy that is secretly an alias.
// Only the count separates them.
func TestT2aOwnershipLedger(t *testing.T) {
	for _, c := range t2aResidencies {
		if !c.tracked {
			continue
		}
		t.Run(c.name, func(t *testing.T) {
			t2aReset(t)

			src, err := c.make(5)
			if err != nil {
				t.Fatalf("make: %v", err)
			}
			if got := t2aGone(t); got != 0 {
				t.Fatalf("after make: gone = %d, want 0", got)
			}

			cp, err := src.Copy()
			if err != nil {
				t.Fatalf("Copy: %v", err)
			}
			if got := t2aGone(t); got != 0 {
				t.Fatalf("after copy: gone = %d, want 0", got)
			}
			// Swift must accept the copy as a container of its own.
			// A copy that shared the source's box without retaining
			// it answers correctly here and is a double free below.
			if got, err := lib.T2axCall(cp); err != nil || got != 5*7+3 {
				t.Fatalf("T2axCall(copy) = %d, %v; want %d", got, err, 5*7+3)
			}

			moved, err := cp.Take()
			if err != nil {
				t.Fatalf("Take: %v", err)
			}
			if got := t2aGone(t); got != 0 {
				t.Fatalf("after take: gone = %d, want 0", got)
			}
			if got, err := lib.T2axCall(moved); err != nil || got != 5*7+3 {
				t.Fatalf("T2axCall(taken) = %d, %v; want %d", got, err, 5*7+3)
			}
			// The container a take moved out of holds nothing. If it
			// still did, closing it below would be a second release
			// of the same value.
			if _, err := cp.PayloadType(); err == nil {
				t.Fatal("the source of a take still reports a payload, so the value was copied rather than moved and both containers own it")
			}
			if err := cp.Close(); err != nil {
				t.Fatalf("Close of a taken-from container: %v", err)
			}
			if got := t2aGone(t); got != 0 {
				t.Fatalf("after closing the taken-from container: gone = %d, want 0", got)
			}

			if err := moved.Close(); err != nil {
				t.Fatalf("Close: %v", err)
			}
			if got := t2aGone(t); got != 0 {
				t.Fatalf("after closing one of the two owned containers: gone = %d, want 0", got)
			}

			if err := src.Close(); err != nil {
				t.Fatalf("Close: %v", err)
			}
			if got := t2aGone(t); got != 1 {
				t.Fatalf("after closing both: gone = %d, want 1", got)
			}
		})
	}
}

// TestT2aArgumentIsGuaranteed measures the convention the generated binding
// passes a container under. The callee does not consume it: it can be called
// twice and the caller still owes exactly one close.
//
// A binding written against the other convention is a double free if the callee
// consumed it and a leak if it did not, and the value the call returns is the
// same either way.
func TestT2aArgumentIsGuaranteed(t *testing.T) {
	for _, c := range t2aResidencies {
		if !c.tracked {
			continue
		}
		t.Run(c.name, func(t *testing.T) {
			t2aReset(t)
			v, err := c.make(11)
			if err != nil {
				t.Fatalf("make: %v", err)
			}
			want := 11*7 + 3
			for i := range 2 {
				got, err := lib.T2axCall(v)
				if err != nil {
					t.Fatalf("call %d: %v", i+1, err)
				}
				if got != want {
					t.Fatalf("call %d = %d, want %d", i+1, got, want)
				}
				if n := t2aGone(t); n != 0 {
					t.Fatalf("after call %d: gone = %d, want 0; the callee consumed the container", i+1, n)
				}
			}
			if err := v.Close(); err != nil {
				t.Fatalf("Close: %v", err)
			}
			if n := t2aGone(t); n != 1 {
				t.Fatalf("after the caller's close: gone = %d, want 1", n)
			}
		})
	}
}

// TestT2aContainerBelongsToItsHandle is the handle rule applied to a container:
// a container of one protocol is a distinct Go type from a container of
// another, so the two cannot be exchanged at compile time, and a container
// whose handle has closed is refused rather than dereferenced.
func TestT2aContainerBelongsToItsHandle(t *testing.T) {
	other, err := Open(libraryPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	v, err := other.T2axMakeInline(2)
	if err != nil {
		t.Fatalf("T2axMakeInline: %v", err)
	}
	if _, err := lib.T2axCall(v); err == nil {
		t.Fatal("a container from another handle was accepted")
	} else if !strings.Contains(err.Error(), "belongs to another handle") {
		t.Errorf("refusal is %q, want one naming another handle", err)
	}
	if err := other.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := other.T2axCall(v); err == nil {
		t.Fatal("a call on a closed handle was accepted")
	}
	// Closing the value after its handle still ends the Swift value: the
	// image stays mapped, so the witness that destroys it is still
	// callable. This is the rule zz_closeorder pins for a receiver.
	if err := v.Close(); err != nil {
		t.Errorf("Close after the handle closed: %v", err)
	}
}
