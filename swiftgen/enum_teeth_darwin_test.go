//go:build darwin && swiftgenmutation

package swiftgen

import "testing"

// TestB3aEnumMutationTeeth is roadmap B3a's mutation gate. Each mutation makes
// one of the two enum layouts wrong in the way an implementation that assumed a
// single layout would be wrong: the tag read from the wrong place, a tag word
// assumed where the payload carries the tag in its spare bits, a spare-bit
// value assumed where the payload fills its word, and .none confused with a
// zero payload in both directions.
//
// Every one must make the generated differential fail. A layout that can be
// exchanged for the other without being noticed was never measured.
func TestB3aEnumMutationTeeth(t *testing.T) {
	runMutationTeeth(t, []mutation{
		{
			// The spare-bit optional is one word, so its tag is in
			// x0. Reading x1 reads a register the callee never
			// wrote.
			name: "spare-bit tag read from the second result register",
			old:  "\treturn OptionalSimpleEnumFromSpare(result.R1), nil\n",
			new:  "\treturn OptionalSimpleEnumFromSpare(result.R2), nil\n",
		},
		{
			// .none is the spare value 3, which is the first value
			// the three-case payload cannot take. Encoding it as 0
			// spells .some(alpha) instead, which is the classic
			// confusion of nil with a zero payload.
			name: "spare-bit none encoded as a zero payload",
			old:  "\tw0 := uintptr(3)\n\tif a.Some {\n\t\tw0 = uintptr(a.Value)\n\t}\n",
			new:  "\tw0 := uintptr(0)\n\tif a.Some {\n\t\tw0 = uintptr(a.Value)\n\t}\n",
		},
		{
			// Assuming a tag byte where the payload has spare bits:
			// the value takes two words instead of one, so the
			// callee reads its tag out of x1 and the plan and the
			// argument have to move together for the executor to
			// accept the call at all.
			name: "spare-bit optional passed as a payload word and a tag word",
			old: `	Symbol: "$s12swiftfixture12b3axSpareTagySiAA10SimpleEnumOSgF",
	Args: []swiftcall.ArgSpec{
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
	},`,
			new: `	Symbol: "$s12swiftfixture12b3axSpareTagySiAA10SimpleEnumOSgF",
	Args: []swiftcall.ArgSpec{
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1, Count: 2},
	},`,
			then: &mutation{
				old: "\tw0 := uintptr(3)\n\tif a.Some {\n\t\tw0 = uintptr(a.Value)\n\t}\n\targs = append(args, swiftcall.Int(w0))\n",
				new: "\tw0, t0 := uintptr(0), uintptr(1)\n\tif a.Some {\n\t\tw0, t0 = uintptr(a.Value), 0\n\t}\n\targs = append(args, swiftcall.Arg{Lo: w0, Hi: t0, Kind: swiftcall.KindInt})\n",
			},
		},
		{
			// The tag-word optional's .none carries no payload, so
			// decoding it as .some(0) is the same confusion the
			// other way round.
			name: "tag-word none decoded as a zero payload",
			old:  "\tif tag&0xff == 1 {\n\t\treturn OptionalInt64{}\n\t}\n",
			new:  "\tif tag&0xff == 1 {\n\t\treturn OptionalInt64{Value: 0, Some: true}\n\t}\n",
		},
		{
			// The tag word is a whole register of its own, so a
			// following argument starts two registers along. Moving
			// the third argument to x2 has it read the tag.
			name: "tag word not counted against the register file",
			old: `		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1, Count: 2},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 3, Stack: -1},`,
			new: `		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1, Count: 2},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 2, Stack: -1},`,
		},
		{
			// A tag-word optional of a frozen struct returns the
			// field in x0 and the tag in x1. Reading the tag out of
			// x0 makes every .some look like whatever its own field
			// value says.
			name: "struct optional tag read from the payload register",
			old:  "\treturn OptionalAccF1FromTag(result.R1, result.R2), nil\n",
			new:  "\treturn OptionalAccF1FromTag(result.R1, result.R1), nil\n",
		},
		{
			// The bare enum's tag is the case's declaration index.
			// Offsetting it by one is the mistake an implementation
			// that passed the raw value would make in miniature.
			name: "bare enum tag offset by one",
			old:  "\treturn SimpleEnum(result.R1), nil\n",
			new:  "\treturn SimpleEnum(result.R1 + 1), nil\n",
		},
	})
}
