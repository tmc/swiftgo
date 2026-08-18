// This file is carried beside the generated package rather than emitted with
// it, for the reason the A1 and B4 gates are: the counters it reads are the
// fixture's own, and swiftgen cannot know for an arbitrary module which
// declaration counts deinitializations or which one operates a handshake.
//
// It gates the three facts F2's differential cannot see.
//
// The differential compares strings. It establishes that Go and Swift agree on
// what an async call answers when the result travels in a buffer this package
// allocated, on the thrown path as well as the successful one. It is blind to
// what happened to the receiver while the call was in flight, because a call
// that read a freed receiver answers a number too — measured, sometimes the
// right-looking one out of a reused slot. It is blind to a leaked +1, because a
// leak answers correctly. And it never closes a value mid-flight, because a
// differential row is one call.
//
// Measured contract, on DEV, arm64, Swift 6.3.3:
//
//   - the receiver of an async member travels in x20 at entry and NOBODY on
//     the call path retains it. The caller's reference is the entire lifetime
//     guarantee and it must span the completion, not the enqueue.
//   - the +1 the binding takes is given back: after the value is closed, the
//     object deinitializes exactly once. Zero deinitializations is a leaked
//     reference; two is a crash.
//   - on the thrown path an indirect result's buffer is never written, so the
//     binding must not deliver a value at all. It reports the error and
//     discards the buffer without running the type's destroy witness over it.
//
// See docs/specs/f2-coreai-async-route-2026-08-17.md.

package swiftfixture

import (
	"context"
	"testing"
	"time"
)

// f2xBoxHold is the argument F2xBox.stepGated waits on. Only a call that
// passes it is held: this member is bound like any other, so the generated
// differential calls it six times before this file runs, and a member whose
// every call waited on a shared flag would make those six rows wait too.
const f2xBoxHold = -999

// TestF2AsyncMemberMatchesSwiftsOwnAnswer is the control every gate below
// rests on. Swift's answer is computed by Swift: f2xBoxStepBySwift creates a
// receiver, awaits the member itself and returns what it got. Go arrives at
// the same number through a task it created, a frame it allocated from the
// callee's own async function pointer, a receiver it put in x20 and a resume
// funclet it wrote.
func TestF2AsyncMemberMatchesSwiftsOwnAnswer(t *testing.T) {
	requireImage(t)
	ctx := context.Background()
	for _, tc := range []struct{ v, x int }{{5, 3}, {0, 0}, {-7, 11}} {
		box, err := lib.NewF2xBox(tc.v)
		if err != nil {
			t.Fatal(err)
		}
		got, err := box.Step(ctx, tc.x)
		if err != nil {
			t.Fatalf("F2xBox(%d).Step(%d): %v", tc.v, tc.x, err)
		}
		want, err := lib.F2xBoxStepBySwift(tc.v, tc.x)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("F2xBox(%d).Step(%d) = %d, Swift's own awaited answer is %d", tc.v, tc.x, got, want)
		}
		if err := box.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

// TestF2AsyncReceiverKeepaliveBalances is the ownership balance, in both
// directions.
//
// Forward: after a value that made async calls is closed, its object
// deinitializes exactly once. A binding that took a +1 and never gave it back
// would leave the count flat while every call still answered correctly.
//
// Backward: the count does not move while the value is open, however many
// calls it makes. A binding that released a reference it did not own would
// show up here as an early deinitialization rather than as a crash later.
func TestF2AsyncReceiverKeepaliveBalances(t *testing.T) {
	requireImage(t)
	ctx := context.Background()
	before, err := lib.F2xBoxDeinits()
	if err != nil {
		t.Fatal(err)
	}
	box, err := lib.NewF2xBox(9)
	if err != nil {
		t.Fatal(err)
	}
	const calls = 16
	for i := 0; i < calls; i++ {
		if got, err := box.Step(ctx, i); err != nil || got != 90+i {
			t.Fatalf("F2xBox(9).Step(%d) = %d, %v; want %d, nil", i, got, err, 90+i)
		}
	}
	during, err := lib.F2xBoxDeinits()
	if err != nil {
		t.Fatal(err)
	}
	if during != before {
		t.Fatalf("%d async calls on an open value deinitialized %d receivers, want 0", calls, during-before)
	}
	if err := box.Close(); err != nil {
		t.Fatal(err)
	}
	after, err := lib.F2xBoxDeinits()
	if err != nil {
		t.Fatal(err)
	}
	if after-before != 1 {
		t.Fatalf("closing the value after %d async calls deinitialized %d receivers, want exactly 1: "+
			"zero is a reference the binding took and never gave back", calls, after-before)
	}
}

// TestF2AsyncReceiverSurvivesCloseDuringCall is the case that can show the
// mistake, and it is written so that the mistake is an assertion with a number
// rather than a crash.
//
// The arrangement is a handshake and not a duration. The gated member
// announces that it has entered and then waits to be let go; the test waits
// for that announcement, closes the value — dropping the only reference
// outside the binding — and then asks whether the receiver died. With the
// binding's own +1 held across the call it has not; without it the deinit runs
// while the callee is still suspended, which is what the assertion reads.
//
// Measured, and the reason the assertion is where it is: the same mistake
// presents two different ways on one binary. In three runs of a Swift probe it
// was one segfault and two wrong answers, and the wrong answer was a zero read
// out of a reused allocator slot rather than the poison the deinit wrote. A
// gate keyed on the crash, or on the poison, would be flaky in both
// directions. What is deterministic is that the deinitializer runs before the
// completion arrives, so that is what is asserted, with the returned value as
// the corroborating second number.
//
// THE THREE BOUNDS IN THIS TEST ARE LIVENESS BUDGETS, NOT MEASUREMENTS, and
// each is stated with the condition it holds under rather than as a property
// of the code. Nothing here asserts that anything took a particular time.
//
//   - the announcement poll: at most 600 iterations of 10ms, so 6s. Measured on
//     an unloaded DEV host (macOS 26.6.1, arm64, Swift 6.3.3) the announcement
//     is there on the first iteration; the whole test runs in 0.01s. The bound
//     exists so that a fixture which never entered fails as a fixture instead
//     of hanging.
//   - the completion wait after the gate is opened: 30s. Same condition, same
//     reason.
//   - the fixture's own spin, inside stepGated: at most 20000 iterations of
//     1ms, so about 20s, after which it returns -1 WITHOUT touching self. That
//     one is the fixture's and it is what keeps a failed handshake from
//     becoming a hang or a fault on the way out.
//
// On a loaded host any of the three could expire, and each expiry is a loud
// named failure rather than a wrong answer.
func TestF2AsyncReceiverSurvivesCloseDuringCall(t *testing.T) {
	requireImage(t)
	ctx := context.Background()
	if _, err := lib.F2xBoxResetEntered(); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.F2xBoxCloseGate(); err != nil {
		t.Fatal(err)
	}
	// Whatever happens below, the gate is left open: a later test that
	// called the gated member would otherwise wait out its own bound.
	defer func() {
		if _, err := lib.F2xBoxOpenGate(); err != nil {
			t.Error(err)
		}
	}()

	before, err := lib.F2xBoxDeinits()
	if err != nil {
		t.Fatal(err)
	}
	box, err := lib.NewF2xBox(7)
	if err != nil {
		t.Fatal(err)
	}
	type result struct {
		got int
		err error
	}
	done := make(chan result, 1)
	go func() {
		got, err := box.StepGated(ctx, f2xBoxHold)
		done <- result{got, err}
	}()

	entered := false
	for i := 0; i < 600; i++ {
		n, err := lib.F2xBoxEntered()
		if err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			entered = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !entered {
		t.Fatal("the gated member never announced that it had entered; the case cannot show the mistake and its result is not evidence")
	}

	// The only reference outside the binding, dropped while the callee is
	// suspended.
	if err := box.Close(); err != nil {
		t.Fatal(err)
	}
	mid, err := lib.F2xBoxDeinits()
	if err != nil {
		t.Fatal(err)
	}
	if mid != before {
		t.Fatalf("the receiver was deinitialized while the call was still suspended (%d deinitializations): "+
			"the binding did not hold a reference across the completion, and the resumed body reads freed memory", mid-before)
	}

	if _, err := lib.F2xBoxOpenGate(); err != nil {
		t.Fatal(err)
	}
	select {
	case r := <-done:
		if r.err != nil {
			t.Fatalf("StepGated after the value was closed: %v", r.err)
		}
		if want := 7*100 + f2xBoxHold; r.got != want {
			t.Fatalf("StepGated returned %d, want %d = 7*100+(%d); the resumed body did not read the receiver this call held", r.got, want, f2xBoxHold)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the gated call did not complete after the gate was opened")
	}

	after, err := lib.F2xBoxDeinits()
	if err != nil {
		t.Fatal(err)
	}
	if after-before != 1 {
		t.Fatalf("after the call completed the receiver was deinitialized %d times, want exactly 1", after-before)
	}
}

// TestF2AsyncThrownPathDeliversNoValue is the ordering gate. On the thrown
// path the callee writes nothing at all into the result buffer — measured over
// poison, every byte comes back unchanged — so a binding that read the buffer
// before checking the error register would report whatever the buffer held,
// with no diagnostic. This requires the error and requires no value.
//
// Both directions are here. The success direction runs first, so the buffer is
// known to be written at all before anything is concluded from a call that
// returns none.
func TestF2AsyncThrownPathDeliversNoValue(t *testing.T) {
	requireImage(t)
	ctx := context.Background()
	ok, err := lib.F2xPointThrows(ctx, 6, 8)
	if err != nil {
		t.Fatalf("F2xPointThrows(6, 8): %v", err)
	}
	code, err := ok.Code()
	if err != nil {
		t.Fatal(err)
	}
	if code != 12*1000+16 {
		t.Fatalf("F2xPointThrows(6, 8).Code() = %d, want %d", code, 12*1000+16)
	}
	if err := ok.Close(); err != nil {
		t.Fatal(err)
	}

	got, err := lib.F2xPointThrows(ctx, -1, 8)
	if err == nil {
		t.Fatalf("F2xPointThrows(-1, 8) returned a value; the callee wrote nothing into that buffer")
	}
	if got != nil {
		t.Fatalf("F2xPointThrows(-1, 8) reported an error AND a value; the buffer on the thrown path holds whatever it held before the call")
	}
}

// TestF2AsyncThrownErrorReleasedExactlyOnce balances the +1 error box an
// indirect-result throwing call delivers. It is a separate balance from A1's:
// the composition is what F2 landed, and a binding that discarded the buffer
// and forgot the box would still pass every gate above.
func TestF2AsyncThrownErrorReleasedExactlyOnce(t *testing.T) {
	requireImage(t)
	ctx := context.Background()
	before, err := lib.A1xBoxedDeinits()
	if err != nil {
		t.Fatal(err)
	}
	const throws = 24
	for i := 0; i < throws; i++ {
		if got, err := lib.F2xPointThrows(ctx, -1-i, 3); err == nil {
			t.Fatalf("F2xPointThrows(%d, 3) = %v, want a thrown error", -1-i, got)
		}
	}
	after, err := lib.A1xBoxedDeinits()
	if err != nil {
		t.Fatal(err)
	}
	if after-before != throws {
		t.Errorf("%d thrown indirect-result calls destroyed %d error boxes, want %d", throws, after-before, throws)
	}
	// The other direction: a call that did not throw destroys nothing.
	before = after
	for i := 0; i < throws; i++ {
		v, err := lib.F2xPointThrows(ctx, i, 3)
		if err != nil {
			t.Fatalf("F2xPointThrows(%d, 3): %v", i, err)
		}
		if err := v.Close(); err != nil {
			t.Fatal(err)
		}
	}
	after, err = lib.A1xBoxedDeinits()
	if err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Errorf("%d successful indirect-result calls destroyed %d error boxes, want 0", throws, after-before)
	}
}

// TestF2AsyncDefaultedArgumentIsRequired is the defaulted-argument contract,
// stated as a signature rather than as prose: the binding takes every argument
// the declaration has, defaulted or not.
//
// Measured, and the reason there is no third option: the default-argument
// generator is a LOCAL symbol of the declaring library and dlsym does not
// resolve it, under library evolution and at both optimisation levels. The
// value crosses the module boundary as a literal printed in the interface, and
// swiftc re-emits a generator into every calling image. So a binding either
// requires the argument or fabricates the value; this one requires it, and the
// number below is what the callee answers when it is given.
func TestF2AsyncDefaultedArgumentIsRequired(t *testing.T) {
	requireImage(t)
	ctx := context.Background()
	got, err := lib.F2xDefaults(ctx, 5, 424242)
	if err != nil {
		t.Fatal(err)
	}
	if want := 5*1000000 + 424242; got != want {
		t.Fatalf("F2xDefaults(5, 424242) = %d, want %d", got, want)
	}
	// A value that is not the default, so the row above cannot be
	// satisfied by a binding that ignored the argument and let the callee
	// find whatever the trampoline left in the register.
	got, err = lib.F2xDefaults(ctx, 5, 1)
	if err != nil {
		t.Fatal(err)
	}
	if want := 5*1000000 + 1; got != want {
		t.Fatalf("F2xDefaults(5, 1) = %d, want %d", got, want)
	}
}
