//go:build darwin && swiftgenmutation

package swiftgen

import "testing"

// TestB1PlanMutationTeeth is the roadmap B1 tooth. The plan is the
// framework-neutral description of one call; each mutation alters one ABI
// fact in the generated plan or the call it drives, and the differential
// must fail. The teeth are the things the plan pins down that can
// go wrong without faulting: the self register (x20), the indirect result
// register (x8), the result register (F[0][0] vs R1), and a stack slot.
//
// The fourth of those, the F[0][0]-versus-R1 read, is not repeated here: it
// is byte-identical, old and new, to the case "Double result read from
// integer register" in TestDifferentialCatchesAWrongBinding
// (mutationteeth_darwin_test.go), which is recorded in mutationManifest. Two
// copies of one rewrite are one tooth, and the manifest's anchor uniqueness
// check cannot tell them apart.
//
// It regenerates the fixture package and runs a child `go test` for every
// case, so it is built only under the swiftgenmutation tag, like the other
// regenerate-and-child-test teeth. runMutationTeeth supplies the null
// control and separates a caught mutation from a build error.
func TestB1PlanMutationTeeth(t *testing.T) {
	runMutationTeeth(t, []mutation{
		{
			// drop x20: a receiver method reads its receiver from x20.
			// Removing the self assignment makes the callee read a null
			// or stale receiver, so the method returns a wrong value or
			// faults. The plan's Self field is what assigns x20.
			name: "drop x20",
			old:  "planAccS1Weighted = swiftcall.Plan{\n\tSymbol: \"$s12swiftfixture5AccS1V8weightedyS2iF\",\n\tSelf:   swiftcall.SelfPointer,",
			new:  "planAccS1Weighted = swiftcall.Plan{\n\tSymbol: \"$s12swiftfixture5AccS1V8weightedyS2iF\",\n\tSelf:   swiftcall.SelfNone,",
		},
		{
			// change x8: a struct initializer writes its result through
			// the address in x8. Dropping the indirect-result flag makes
			// the executor leave x8 unset, so the initializer writes to a
			// null or stale buffer and the value is lost or faults.
			name: "change x8",
			old:  "planAccS1Init = swiftcall.Plan{\n\tSymbol:         \"$s12swiftfixture5AccS1V1aACSi_tcfC\",\n\tSelf:           swiftcall.SelfMetatype,\n\tIndirectResult: true,",
			new:  "planAccS1Init = swiftcall.Plan{\n\tSymbol:         \"$s12swiftfixture5AccS1V1aACSi_tcfC\",\n\tSelf:           swiftcall.SelfMetatype,\n\tIndirectResult: false,",
		},
		{
			// shift one stack slot: abiSumTenDoubles puts its ninth and
			// tenth doubles on the stack at slots 0 and 1. Moving the
			// ninth to slot 1 collides with the tenth, so one weighted
			// term reads the wrong value.
			name: "shift one stack slot",
			old:  "{Kind: swiftcall.KindFloat, Width: 8, Align: 8, Reg: -1, Stack: 0},",
			new:  "{Kind: swiftcall.KindFloat, Width: 8, Align: 8, Reg: -1, Stack: 1},",
		},
	})
}
