//go:build darwin && swiftgenmutation

package swiftgen

import "testing"

// TestD1DispatchMutationTeeth is D1's gate over the witness table index, the
// two trailing witness_method arguments, and the self register of a static
// call.
//
// None of these can be run against the generated package: the index
// arithmetic, the trailing arguments and the self-register refusal live in
// swiftdispatch, which nothing generated contains. So each case mutates a copy
// of the whole tree — a tar copy, never a checkout — and runs the swiftdispatch
// gates in that copy. The null control runs first: an unmutated copy must be
// green, or a red mutated one says nothing.
//
// Only the first of the four is caught by an assertion on a number. The reason
// is a property of the mechanism, not of the gates: reading the adjacent slot
// lands on another requirement and returns a wrong integer, while omitting the
// witness table, exchanging it with the metadata, or zeroing the self register
// hands the callee a word it then dereferences and branches through. Those
// three are caught by a fault during the gate, and the runner distinguishes the
// two outcomes in its log.
func TestD1DispatchMutationTeeth(t *testing.T) {
	runTreeMutationTeeth(t, "./swiftdispatch/", []treeMutation{
		{
			// The off-by-one. Every witness table has its
			// conformance descriptor at slot 0 and its requirements
			// after it, so slot+1 stays inside the table for every
			// requirement but the last: nullary's neighbour is
			// twoArgs, which reads two arguments that were never
			// passed and answers with a number. Caught by the
			// comparison against Swift's own entry point.
			name: "the adjacent witness word selected",
			file: "swiftdispatch/swiftdispatch.go",
			gate: "TestD1NullaryWitnessAgreesWithSwift",
			old:  "\treturn int(delta / requirementSize), nil",
			new:  "\treturn int(delta/requirementSize) + 1, nil // the adjacent slot",
		},
		{
			// The Self witness table dropped. Eleven of the twelve
			// requirements of SwiftwitnessyShapes never read it, so
			// this is silent for all of them; chained is satisfied
			// by the protocol extension's generic body, which
			// re-dispatches through the table it was handed, and it
			// reads whatever the register happened to hold.
			name: "the Self witness table omitted from the witness call",
			file: "swiftdispatch/swiftdispatch.go",
			gate: "TestD1WitnessCallsAgreeWithSwift",
			old:  "\tall = append(all, swiftcall.Int(c.metadata), swiftcall.Int(c.table))",
			new:  "\tall = append(all, swiftcall.Int(c.metadata)) // the Self witness table is never appended",
		},
		{
			// The two trailing words exchanged. This is the mutation
			// a fixed-register implementation makes by accident, and
			// it is invisible to every requirement whose witness
			// forwards straight to a concrete method.
			name: "the Self metadata and the Self witness table exchanged",
			file: "swiftdispatch/swiftdispatch.go",
			gate: "TestD1WitnessCallsAgreeWithSwift",
			old:  "\tall = append(all, swiftcall.Int(c.metadata), swiftcall.Int(c.table))",
			new:  "\tall = append(all, swiftcall.Int(c.table), swiftcall.Int(c.metadata)) // exchanged",
		},
		{
			// The refusal removed, so the call is made with a zero
			// self register. Measured: D1xThunkBase.make's dispatch
			// thunk is "ldr x8, [x20, #0x80]; blr x8", so a zero
			// self register faults at 0x80 rather than returning a
			// wrong number. Whether it faults at all depends on the
			// callee: a static requirement witnessed by a struct's
			// own static method never reads the register, so a probe
			// built only on that would report a zero metatype
			// harmless.
			name: "a static member called with a zero self register",
			file: "swiftdispatch/swiftdispatch.go",
			gate: "TestD1StaticMetatypeCallSelectsTheOverride",
			old:  "\tif e.Self == swiftcall.SelfMetatype && self == 0 {",
			new:  "\tif false { // the zero self register refusal is removed",
		},
	})
}
