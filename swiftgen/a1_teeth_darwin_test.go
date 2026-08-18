//go:build darwin && swiftgenmutation

package swiftgen

import (
	"testing"
)

// TestA1AsyncMutationTeeth is A1's gate over the generated async bindings.
//
// The five cases are the roadmap's four plus one the measurements added. Each
// is a way the slice could be wrong while every symbol still resolves, every
// plan still validates, and the package still compiles.
//
// Two are caught by an assertion with a number in it — a dropped completion
// wake answers zero, an unreleased call leaves a countable registry entry —
// and three by a fault, because the mistake they make is one the Swift runtime
// diagnoses before any Go assertion runs. Which happened is logged per case
// rather than assumed, and an assertion is the stronger evidence of the two.
//
// None of them is caught by a hang. That was a design constraint rather than
// an outcome: the completion wake is dropped by not waiting for it, which
// returns a wrong number, instead of by never delivering it, which would only
// be observable as a timeout.
//
// The runner is [runB4MutationTeeth]: it names the generated test each case
// must redden, rejects a mutation that stops the package compiling, rejects a
// gate that skipped, re-reads the artifact off disk before believing a
// survivor, and digests the live tree before and after so a case that rewrote
// a tracked source is a failure rather than damage that outlives the run.
func TestA1AsyncMutationTeeth(t *testing.T) {
	runB4MutationTeeth(t, []b4Mutation{
		{
			// M1, the roadmap's "omit the async context setup as
			// measured". The caller allocates the callee's frame at
			// a size read from the callee's own async function
			// pointer; hardcoding it is what async-probe-2026-08-07
			// did from a single observation. Measured on this
			// fixture the sizes are 16, 48 and 80, and the same
			// declaration built at -O and at -Onone gives two
			// different numbers.
			//
			// a1xYield declares 48. Sixteen is the two-word header,
			// which is what a reader who assumed "a context is just
			// Parent and ResumeParent" would allocate.
			name: "the async context size hardcoded instead of read from the callee's async function pointer",
			gate: "TestDifferential",
			old: `	fn, err := swiftcall.ReadAsyncFunction(lib.afpA1xYield)
	if err != nil {
		return 0, fmt.Errorf("swiftfixture: A1xYield: %w", err)
	}`,
			new: `	fn, err := swiftcall.ReadAsyncFunction(lib.afpA1xYield)
	if err != nil {
		return 0, fmt.Errorf("swiftfixture: A1xYield: %w", err)
	}
	fn.ContextSize = 16`,
		},
		{
			// M2, the other half of the roadmap's "omit x22". The
			// symbol is right, the argument is right, and the call
			// is made through the synchronous convention: no task,
			// no frame, and nothing in x22. a1xWrap is the callee
			// that cannot suspend, so this is the async ABI with
			// nothing else in the way — and it still faults,
			// because the callee reads its continuation out of the
			// context register.
			name: "the async entry called through the synchronous convention",
			gate: "TestDifferential",
			// The span names StartWith rather than Start because
			// F2 gave the generated call the two placements that
			// are not ordinary arguments -- a receiver in x20 and
			// an indirect result buffer in x0 -- and every emitted
			// async call now passes them explicitly, zero here.
			// This is the tooth's value changed, not its case:
			// what it mutates is still the whole call, and what it
			// asserts is still that the async entry reached
			// through the synchronous convention does not work.
			old: `	args := make([]uintptr, 0, 1)
	args = append(args, uintptr(a))
	call, err := planA1xWrap.StartWith(lib.async, fn, 0, 0, args)`,
			new: `	if r1, _, _, _, callErr := swiftcall.Call(lib.symA1xWrap, 0, &[7]uintptr{uintptr(a)}, 1); callErr == nil {
		return int(r1), nil
	}
	args := make([]uintptr, 0, 1)
	args = append(args, uintptr(a))
	call, err := planA1xWrap.StartWith(lib.async, fn, 0, 0, args)`,
		},
		{
			// M3, the roadmap's "drop the completion wake". The
			// task is created, enqueued and runs to completion; the
			// binding simply stops waiting for it. Reading the
			// outcome without waiting is a zero rather than a race,
			// because the outcome is written once and before Done
			// is closed — so this is a wrong number, which is
			// stronger evidence than the hang the same mistake
			// would produce if the outcome were read through a
			// blocking channel.
			name: "the completion wake dropped",
			gate: "TestDifferential",
			old: `	if err := call.Enqueue(); err != nil {
		return 0, fmt.Errorf("swiftfixture: A1xYield: %w", err)
	}
	<-call.Done()`,
			new: `	if err := call.Enqueue(); err != nil {
		return 0, fmt.Errorf("swiftfixture: A1xYield: %w", err)
	}`,
		},
		{
			// M4, the roadmap's "complete twice". One task,
			// enqueued twice, so the whole chain runs twice and the
			// resume funclet delivers into the same registry entry
			// twice.
			//
			// The gate is the differential rather than the
			// completion counters, and that is a measurement
			// rather than a preference. Run, the Swift runtime
			// gets there first: the second pass through the chain
			// deallocates a frame that is no longer the top of the
			// task allocator and the process dies with "not all
			// allocations are deallocated" and "freed pointer was
			// not the last allocation" while TestDifferential is
			// still running, so the counter gate never executes.
			// Naming the counter gate here would be naming a test
			// that never ran. That the counter itself can move is
			// established separately and by running it, in
			// swiftcall's TestA1AsyncDoubleCompletionIsCounted.
			name: "the task enqueued twice, so the completion is delivered twice",
			gate: "TestDifferential",
			old: `	if err := call.Enqueue(); err != nil {
		return 0, fmt.Errorf("swiftfixture: A1xCancelPoll: %w", err)
	}`,
			new: `	if err := call.Enqueue(); err != nil {
		return 0, fmt.Errorf("swiftfixture: A1xCancelPoll: %w", err)
	}
	_ = call.Enqueue()`,
		},
		{
			// M5, the roadmap's "cancel without releasing". The
			// call is cancelled and completes correctly; what is
			// dropped is the one statement that gives up the
			// registry entry the resume funclet finds it through.
			// Every value the package returns is still right and
			// the differential still agrees with Swift on every
			// row: the leak is visible only in a counter.
			name: "the cancelled call's registry entry never released",
			gate: "TestA1AsyncShutdownLeavesNoEntry",
			old: `		return 0, fmt.Errorf("swiftfixture: A1xCancelPoll: %w", err)
	}
	defer call.Release()`,
			new: `		return 0, fmt.Errorf("swiftfixture: A1xCancelPoll: %w", err)
	}`,
		},
	})
}
