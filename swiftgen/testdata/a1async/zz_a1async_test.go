// This file is carried beside the generated package rather than emitted with
// it, for the reason the B4 gate is: the counters it reads are the fixture's
// own, and swiftgen cannot know for an arbitrary module which declaration
// counts error-box destructions.
//
// It gates the four facts the differential cannot see.
//
// The differential compares strings. It establishes that Go and Swift agree
// on what an async call answers, on both the success and the thrown path. It
// is blind to what happened to the error box afterwards, because a leaked box
// and a released one produce the same string. It is blind to how many times
// the task completed, because the first completion carries the right value and
// a second one changes nothing it prints. It is blind to a registry entry left
// behind, because a leak answers correctly. And it never cancels anything,
// because a differential row is a call and cancellation is a second call
// against the first.
//
// Measured contract, on DEV, arm64, Swift 6.3.3:
//
//   - a thrown async error arrives in x20 at +1 and exactly one
//     swift_errorRelease destroys it. Zero releases leaves the counter flat;
//     two segfault.
//   - a task completes exactly once. A Swift continuation resumed twice is a
//     segmentation fault with no diagnostic at all, so the count here is the
//     difference between a named failure and a dead process.
//   - cancellation is cooperative and never severs the completion: a cancelled
//     call still completes, with the answer the callee chose.
//
// See docs/specs/a1-async-completion-2026-08-17.md.

package swiftfixture

import (
	"context"
	"errors"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

// TestA1AsyncBothCompletionsReachGo is the control every gate below rests on:
// a success completion and an error completion both arrive, and each carries
// what Swift's own answer is.
//
// Both are in one test because a binding that reported every call as thrown
// would pass a thrown-only gate, and one that never read the error register
// would pass a success-only gate.
func TestA1AsyncBothCompletionsReachGo(t *testing.T) {
	requireImage(t)
	ctx := context.Background()

	// a1xWrap cannot suspend: a call-free body the compiler lowers to a
	// single funclet with a 16-byte frame and no runtime call at all.
	if got, err := lib.A1xWrap(ctx, 41); err != nil || got != 42 {
		t.Fatalf("A1xWrap(41) = %d, %v; want 42, nil", got, err)
	}
	// a1xYield genuinely suspends, so its completion arrives on a thread
	// the caller did not create. A binding correct for a1xWrap and not for
	// this one would pass a suite containing only a1xWrap.
	if got, err := lib.A1xYield(ctx, 7); err != nil || got != 22 {
		t.Fatalf("A1xYield(7) = %d, %v; want 22, nil", got, err)
	}
	if got, err := lib.A1xThrows(ctx, 8); err != nil || got != 41 {
		t.Fatalf("A1xThrows(8) = %d, %v; want 41, nil", got, err)
	}
	got, err := lib.A1xThrows(ctx, -5)
	if err == nil {
		t.Fatalf("A1xThrows(-5) = %d, want a thrown error", got)
	}
	var thrown *swiftruntime.SwiftError
	if !errors.As(err, &thrown) {
		t.Fatalf("A1xThrows(-5) error = %v, want a *swiftruntime.SwiftError", err)
	}
	if thrown.Ptr == 0 {
		t.Fatalf("A1xThrows(-5) reported a thrown error with a nil box")
	}
}

// TestA1AsyncThrownErrorReleasedExactlyOnce balances the +1 error box a
// throwing async call delivers. The register is x20 rather than the x21 a
// synchronous throw uses, so B4's counter cannot stand in for this one.
func TestA1AsyncThrownErrorReleasedExactlyOnce(t *testing.T) {
	requireImage(t)
	ctx := context.Background()
	before, err := lib.A1xBoxedDeinits()
	if err != nil {
		t.Fatal(err)
	}
	const throws = 32
	for i := 0; i < throws; i++ {
		if got, err := lib.A1xThrows(ctx, -1-i); err == nil {
			t.Fatalf("A1xThrows(%d) = %d, want a thrown error", -1-i, got)
		}
	}
	after, err := lib.A1xBoxedDeinits()
	if err != nil {
		t.Fatal(err)
	}
	if after-before != throws {
		t.Errorf("%d thrown async calls destroyed %d error boxes, want %d", throws, after-before, throws)
	}
	// The other direction, in the same test: a call that did not throw
	// destroys nothing. Without it a binding that released something on
	// every call would pass the count above.
	before = after
	for i := 0; i < throws; i++ {
		if _, err := lib.A1xThrows(ctx, i); err != nil {
			t.Fatalf("A1xThrows(%d) = %v, want no error", i, err)
		}
	}
	after, err = lib.A1xBoxedDeinits()
	if err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Errorf("%d successful async calls destroyed %d error boxes, want 0", throws, after-before)
	}
}

// TestA1AsyncCancellationCompletes is A6 of docs/specs/concurrency.md as far
// as this slice reaches it. Cancellation never severs the completion: the call
// still returns, with the answer the callee chose once it was told.
//
// The uncancelled control is in the same test because a gate that only ever
// saw -1 could not tell cancellation from a binding that always answers -1.
func TestA1AsyncCancellationCompletes(t *testing.T) {
	requireImage(t)
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	got, err := lib.A1xCancelPoll(cancelled, 40)
	if err != nil {
		t.Fatalf("a cancelled A1xCancelPoll(40) returned %v; cancellation severed the completion", err)
	}
	if got != -1 {
		t.Fatalf("a cancelled A1xCancelPoll(40) = %d, want -1", got)
	}
	got, err = lib.A1xCancelPoll(context.Background(), 40)
	if err != nil {
		t.Fatal(err)
	}
	if got != 42 {
		t.Fatalf("an uncancelled A1xCancelPoll(40) = %d, want 42", got)
	}
}

// TestA1AsyncShutdownLeavesNoEntry is the shutdown gate. Every async call this
// package makes gives up its registry entry on every path out, so after every
// test above has run there is nothing left holding one, nothing completed
// twice, and no completion delivered for a call that was already released.
//
// The counters are process-wide, and the tests above ran first, so a leak
// anywhere in the package is read here.
func TestA1AsyncShutdownLeavesNoEntry(t *testing.T) {
	requireImage(t)
	if n := swiftcall.AsyncCallsLive(); n != 0 {
		t.Errorf("%d async calls still hold a registry entry", n)
	}
	if n := swiftcall.AsyncDoubleCompletions(); n != 0 {
		t.Errorf("%d async calls were completed more than once", n)
	}
	if n := swiftcall.AsyncOrphanCompletions(); n != 0 {
		t.Errorf("%d completions arrived for an async call that was already released", n)
	}
	// The counter has to be able to move, or the three checks above read
	// constants. One more call, watched from both sides.
	ctx := context.Background()
	if got, err := lib.A1xYield(ctx, 1); err != nil || got != 4 {
		t.Fatalf("A1xYield(1) = %d, %v; want 4, nil", got, err)
	}
	if n := swiftcall.AsyncCallsLive(); n != 0 {
		t.Fatalf("one more completed call left %d registry entries", n)
	}
}
