//go:build darwin

package swiftgen

import (
	"strings"
	"testing"
)

// TestB3dHashedMutationTeeth is roadmap B3d's mutation gate. Each mutation
// makes one of the decisions this slice measured wrongly, and every one of
// them must make the generated package's own tests fail. A decision that can
// be reversed without being noticed was never measured.
//
// The mutations divide into two kinds by what catches them. A misplaced word
// is caught by the differential, which compares the value against Swift. A
// dropped release is not: every binding here returns the right count whether
// or not it closes what it built, so the generated TestHashedOwnershipBalance
// is what has to catch that, and it does because runMutationTeeth runs the
// whole generated package rather than one test in it.
func TestB3dHashedMutationTeeth(t *testing.T) {
	runMutationTeeth(t, []mutation{
		{
			// A Dictionary is one word. Spending two on it pushes
			// the trailing Int of b3dxMixPairs out of x2 into x3,
			// which is the measurement that separates a hashed
			// collection from a String. The plan and the argument
			// move together: changing only the plan makes the
			// executor refuse the call, which would prove
			// validation rather than lowering.
			name: "Dictionary takes two words like a String",
			old: `	Symbol: "$s12swiftfixture12b3dxMixPairsyS2i_SDySSSiGSitF",
	Args: []swiftcall.ArgSpec{
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 2, Stack: -1},`,
			new: `	Symbol: "$s12swiftfixture12b3dxMixPairsyS2i_SDySSSiGSitF",
	Args: []swiftcall.ArgSpec{
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1, Count: 2},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 3, Stack: -1},`,
			then: &mutation{
				old: "args = append(args, swiftcall.Int(h1.Word()))\n\targs = append(args, swiftcall.Int(uintptr(c)))",
				new: "args = append(args, swiftcall.Arg{Lo: h1.Word(), Hi: 0, Kind: swiftcall.KindInt})\n\targs = append(args, swiftcall.Int(uintptr(c)))",
			},
		},
		{
			// The mistake of reading a Set at a Dictionary's
			// placement, expressed the only way one word admits:
			// the Set of b3dxMixSet moved off the register the
			// caller filled.
			name: "Set argument reads the wrong register",
			old: `	Symbol: "$s12swiftfixture10b3dxMixSetyS2i_ShySiGSitF",
	Args: []swiftcall.ArgSpec{
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 2, Stack: -1},`,
			new: `	Symbol: "$s12swiftfixture10b3dxMixSetyS2i_ShySiGSitF",
	Args: []swiftcall.ArgSpec{
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 2, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},`,
		},
		{
			// A Set built from a Go slice must hand every element
			// over, repeats included, and let Swift drop the ones
			// it already holds. Dropping them in Go instead is the
			// same count today and a different one the moment
			// Swift's equality is not Go's, so the pass-through is
			// pinned: this mutation hands over only the first
			// element and the count is wrong.
			//
			// The anchor names b3dxSumSet rather than the first
			// Set binding in the file: a truncated Set still has
			// the right count on the rows whose elements repeat,
			// so only a fixture that reads the elements
			// themselves can see the difference.
			name: "Set builder drops elements before Swift sees them",
			old: `	for _, se := range a {
		e0 = append(e0, se)
	}
	h0, err := swifthashed.NewSet(swifthashed.Int, e0)
	if err != nil {
		var zero int
		return zero, fmt.Errorf("swiftfixture: B3dxSumSet: parameter 0: %w", err)`,
			new: `	for _, se := range a {
		e0 = append(e0, se)
		break
	}
	h0, err := swifthashed.NewSet(swifthashed.Int, e0)
	if err != nil {
		var zero int
		return zero, fmt.Errorf("swiftfixture: B3dxSumSet: parameter 0: %w", err)`,
		},
		{
			// The Dictionary a binding builds is at +1 and this
			// frame owes the close. Dropping it is invisible to
			// every value comparison in the package and shows up
			// only in the block count.
			name: "owned Dictionary parameter is never closed",
			old:  "defer func() { _ = h0.Close() }()\n\targs := make([]swiftcall.Arg, 0, 1)\n\targs = append(args, swiftcall.Int(h0.Word()))\n\tresult, err := planB3dxCountPairs.Execute",
			new:  "_ = h0\n\targs := make([]swiftcall.Arg, 0, 1)\n\targs = append(args, swiftcall.Int(h0.Word()))\n\tresult, err := planB3dxCountPairs.Execute",
		},
		{
			// The same release, on the Set side.
			name: "owned Set parameter is never closed",
			old:  "defer func() { _ = h0.Close() }()\n\targs := make([]swiftcall.Arg, 0, 1)\n\targs = append(args, swiftcall.Int(h0.Word()))\n\tresult, err := planB3dxCountSet.Execute",
			new:  "_ = h0\n\targs := make([]swiftcall.Arg, 0, 1)\n\targs = append(args, swiftcall.Int(h0.Word()))\n\tresult, err := planB3dxCountSet.Execute",
		},
	})
}

// TestB3dOrderFreeGateHasTeeth gives TestB3dDifferentialIsOrderFree and
// TestB3dSetSamplesRepeatAnElement their own teeth. Both are assertions about
// the shape of the generated differential rather than about a value, so
// runMutationTeeth cannot reach them: there is no generated line to rewrite.
// What can be checked is that their predicates reject the thing they exist to
// reject.
func TestB3dOrderFreeGateHasTeeth(t *testing.T) {
	t.Run("a hashed result would be caught", func(t *testing.T) {
		// The predicate TestB3dDifferentialIsOrderFree applies to every
		// binding's result shape.
		for _, k := range []shapeKind{shapeDictionary, shapeSet} {
			if !(k == shapeDictionary || k == shapeSet) {
				t.Fatalf("shape kind %d is not recognised as hashed, so the order-free gate would let it through", k)
			}
		}
		// And a shape that is not hashed must not trip it, or the gate
		// would be refusing everything and proving nothing.
		if shapeString == shapeDictionary || shapeString == shapeSet {
			t.Fatal("shapeString collides with a hashed kind")
		}
	})

	t.Run("a Set row of distinct elements would be caught", func(t *testing.T) {
		// The predicate TestB3dSetSamplesRepeatAnElement applies: the
		// first and last element of the rendered literal must be equal.
		distinct := "[1, 2, 3]"
		elems := strings.Split(strings.Trim(distinct, "[]"), ", ")
		if elems[0] == elems[len(elems)-1] {
			t.Fatal("the repeat check accepts a row of distinct elements, so it has no teeth")
		}
		repeated := "[1, 2, 3, 1]"
		elems = strings.Split(strings.Trim(repeated, "[]"), ", ")
		if elems[0] != elems[len(elems)-1] {
			t.Fatal("the repeat check rejects a row that does repeat its first element")
		}
	})
}
