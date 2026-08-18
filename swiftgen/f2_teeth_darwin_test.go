//go:build darwin && swiftgenmutation

package swiftgen

import (
	"testing"
)

// TestF2AsyncMutationTeeth is F2's gate over the async shapes this slice
// lifted: an indirect result, an indirect result composed with a throw, a
// receiver in x20, and a defaulted argument the binding requires.
//
// Each case is a way the slice could be wrong while every symbol still
// resolves, every plan still validates, and the package still compiles.
//
// Three of the four are caught by an ASSERTION with a number or a named state,
// and the fourth by a named fault -- the task allocator's "freed pointer was
// not the last allocation", which is what an under-allocated frame produces.
// Which happened is logged per case rather than assumed, and an assertion is
// the stronger evidence of the two.
//
// The receiver case being an assertion was a constraint on how it was written
// rather than an outcome: the same mistake can present as a segfault --
// measured in a Swift probe, one segfault in three runs and two wrong answers
// read out of a reused allocator slot -- so the case is arranged so that the
// deinitializer count is read while the callee is still suspended, before
// anything can dereference the freed receiver.
//
// The runner is [runB4MutationTeeth]: null control first, generation into a
// fresh throwaway directory, the artifact re-read off disk, [build failed] and
// --- SKIP rejected, "=== RUN <gate>" required, and the live tree digested
// before and after.
func TestF2AsyncMutationTeeth(t *testing.T) {
	runB4MutationTeeth(t, []b4Mutation{
		{
			// F1. The indirect result read before the error
			// register. Measured, over 0xAA poison: on the thrown
			// path the callee writes NOTHING into the result area,
			// and the compiler's own resume funclet treats that
			// buffer as uninitialized — it deallocates it without
			// running the type's destroy witness and without
			// reading it.
			//
			// So a binding that wraps the buffer first hands back a
			// value made of whatever the buffer held. Here that is
			// a zeroed Go allocation, so the mistake reports
			// F2xPoint(0, 0) confidently, with no error and no
			// diagnostic. The gate reads the value that must not
			// exist rather than the number it contains, because the
			// number is a property of the allocator and not of the
			// ABI.
			name: "the async indirect result read before the error register",
			gate: "TestF2AsyncThrownPathDeliversNoValue",
			old: `	out := call.Outcome()
	if out.Err != 0 {
		value.Discard()
		thrown := swiftruntime.ExtractError(out.Err)
		lib.runtime.ErrorRelease(out.Err)
		return nil, fmt.Errorf("swiftfixture: F2xPointThrows: %w", thrown)
	}
	value.SetInitialized()
	return &F2xPoint{lib: lib, gen: lib.gen, value: value}, nil`,
			new: `	out := call.Outcome()
	value.SetInitialized()
	got := &F2xPoint{lib: lib, gen: lib.gen, value: value}
	if out.Err != 0 {
		lib.runtime.ErrorRelease(out.Err)
	}
	return got, nil`,
		},
		{
			// F2. The callee's frame allocated from the wrong async
			// function pointer.
			//
			// The roadmap names "a declaration that has both". That
			// case does not exist, and saying so is the result: a
			// declaration exports EITHER the direct pair, whose Tu
			// dlsym resolves, OR the dispatch-thunk pair Tj and
			// TjTu, whose direct Tu is present but local. Measured
			// on a two-module fixture: a non-final class's
			// overridable async member resolves TjTu and not Tu,
			// and a final member of the same class resolves Tu and
			// has no Tj at all. So the closest real mistake is the
			// wrong pointer of a NEIGHBOURING declaration, which is
			// what this case makes.
			//
			// The number is what makes it bite. On this fixture
			// F2xBox.step declares a 96-byte frame and
			// F2xBox.stepGated a 160-byte one, so allocating
			// step's for stepGated under-allocates by 64 bytes and
			// the callee writes past the end of its own frame,
			// through the task allocator's stack.
			// Only the SIZE is taken from the wrong pointer. The
			// entry stays the right one, so this is not "the wrong
			// function was called" wearing the same name: the
			// callee is stepGated, the branch is to stepGated's own
			// entry, and the only thing wrong is how much frame it
			// was given.
			// This is the one case of the four caught by a FAULT
			// rather than by an assertion, and the fault is a named
			// one: the Swift task allocator aborts the process with
			// "freed pointer was not the last allocation", which is
			// the same diagnostic A1 recorded for an out-of-order
			// free. It happens while the differential's first
			// stepGated row is running, so that is the gate named
			// here; a later gate would be a test that never ran.
			name: "the async frame sized from another declaration's async function pointer",
			gate: "TestDifferential",
			old: `	fn, err := swiftcall.ReadAsyncFunction(v.lib.afpF2xBoxStepGated)
	if err != nil {
		return 0, fmt.Errorf("swiftfixture: F2xBox.StepGated: %w", err)
	}`,
			new: `	fn, err := swiftcall.ReadAsyncFunction(v.lib.afpF2xBoxStepGated)
	if err != nil {
		return 0, fmt.Errorf("swiftfixture: F2xBox.StepGated: %w", err)
	}
	if other, otherErr := swiftcall.ReadAsyncFunction(v.lib.afpF2xBoxStep); otherErr == nil {
		fn.ContextSize = other.ContextSize
	}`,
		},
		{
			// F3. The receiver's keepalive dropped. The call still
			// puts the right pointer in x20 and the callee still
			// starts; what is dropped is the +1 that has to span the
			// COMPLETION rather than the enqueue.
			//
			// Measured: nobody on the async path retains the
			// receiver — the module that defines and calls an async
			// instance method imports no swift_retain at all — so
			// the caller's reference is the whole guarantee. The
			// gate closes the Go value while the callee is
			// suspended and reads the deinitializer count before
			// anything can dereference the corpse, which is what
			// makes this an assertion rather than a race between a
			// segfault and a wrong number.
			name: "the receiver's keepalive dropped across the suspension",
			gate: "TestF2AsyncReceiverSurvivesCloseDuringCall",
			old: `	self, err := v.lib.runtime.Retain(v.object)
	if err != nil {
		return 0, fmt.Errorf("swiftfixture: F2xBox.StepGated: %w", err)
	}
	defer v.lib.runtime.Release(self)`,
			new: `	self := v.object`,
		},
		{
			// F4. The defaulted argument omitted. Measured: the
			// default-argument generator is a LOCAL symbol of the
			// declaring library and dlsym does not resolve it, so a
			// binding cannot fetch the value; swiftgo requires
			// every argument instead. This case is the binding that
			// decided it could leave one out.
			//
			// What catches it is swiftcall's own arity check, which
			// is the point: the plan says two and the call site
			// offers one, and the call is refused before any
			// register is written -- "got 1 arguments, plan says
			// 2". Without that check the callee would read the
			// trampoline's zeroed x1 and answer a*1000000 + 0,
			// which is why the fixture's default is a distinctive
			// number rather than zero.
			//
			// The gate is the differential rather than
			// TestF2AsyncDefaultedArgumentIsRequired, and that is a
			// measurement rather than a preference: run, the
			// differential reaches the binding first and its
			// generated helper panics on an error that is not a
			// Swift throw, which ends the test binary before the
			// later gate executes. Naming the later gate would be
			// naming a test that never ran -- the same reason A1's
			// double-enqueue case names the differential.
			name: "the defaulted argument omitted from the outgoing arguments",
			gate: "TestDifferential",
			old: `	args := make([]uintptr, 0, 2)
	args = append(args, uintptr(a))
	args = append(args, uintptr(b))
	call, err := planF2xDefaults.StartWith(lib.async, fn, 0, 0, args)`,
			new: `	args := make([]uintptr, 0, 2)
	args = append(args, uintptr(a))
	call, err := planF2xDefaults.StartWith(lib.async, fn, 0, 0, args)`,
		},
	})
}
