//go:build darwin && swiftgenmutation

package swiftgen

import "testing"

// TestB3cArrayMutationTeeth is roadmap B3c's mutation gate. An Array is the
// first value a binding hands Swift that owns heap storage with a reference
// count, so two of these mutations produce entirely correct results and are
// caught only by the generated ownership balance; the rest move the buffer,
// the count or the stride, and are caught by the differential.
//
// Each mutation is applied to a scratch copy of the generated package, read
// back from disk, and required to make `go test` in that package fail.
func TestB3cArrayMutationTeeth(t *testing.T) {
	runMutationTeeth(t, []mutation{
		{
			// The parameter is +0 guaranteed: Swift borrows the
			// buffer and releases nothing, so the frame that built
			// it owes the release. Dropping it returns the right
			// elements and leaks one buffer per call.
			name: "release of the Array parameter's buffer dropped",
			old: `	defer func() { _ = a0arr.Release() }()
	args := make([]swiftcall.Arg, 0, 1)
	args = append(args, swiftcall.Int(a0arr.Word()))
	result, err := planG1mxSumInts.Execute`,
			new: `	args := make([]swiftcall.Arg, 0, 1)
	args = append(args, swiftcall.Int(a0arr.Word()))
	result, err := planG1mxSumInts.Execute`,
		},
		{
			// The result is +1: the callee retains the buffer
			// before returning it, so the caller owes one release.
			// Dropping it is the same silence in the other
			// direction.
			name: "release of the +1 Array result dropped",
			old: `	if err := ret.Release(); err != nil {
		return nil, fmt.Errorf("swiftfixture: G1mxEchoInts: release result: %w", err)
	}
`,
			new: "",
		},
		{
			// The count lives in the buffer, not alongside the
			// word. Reading one element fewer is what a header
			// field read from the wrong offset looks like from
			// here.
			name: "element count of a returned Array off by one",
			old: `func arrayReadInt(v swiftarray.Value) ([]int, error) {
	n, err := v.Count()`,
			new: `func arrayReadInt(v swiftarray.Value) ([]int, error) {
	n, err := v.Count()
	n--`,
		},
		{
			// An Array is one word. Two would still work on a
			// one-argument signature and push every later Array
			// out of place, which g1mxThreeArrays is the case for.
			name: "the Array counted as two registers",
			old: `	Symbol: "$s12swiftfixture15g1mxThreeArraysySiSaySiG_A2CtF",
	Args: []swiftcall.ArgSpec{
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 2, Stack: -1},`,
			new: `	Symbol: "$s12swiftfixture15g1mxThreeArraysySiSaySiG_A2CtF",
	Args: []swiftcall.ArgSpec{
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1, Count: 2},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 2, Stack: -1, Count: 2},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 4, Stack: -1, Count: 2},`,
		},
		{
			// The stride comes from the element's value witness
			// table. A Float is four bytes, so writing at a word
			// leaves every other element uninitialized — and an
			// Array of Int, whose stride is a word, would never
			// notice.
			name: "Float elements written at a word stride",
			old: `			ep := swiftarray.ElementPointer(p, i, lib.arrayBuilderFloat32.Stride())
			*(*float32)(ep) = e`,
			new: `			ep := swiftarray.ElementPointer(p, i, 8)
			*(*float32)(ep) = e`,
		},
		{
			// The buffer word is the Array. Handing Swift the
			// address of the elements instead is off by exactly the
			// header, which is the kind of pointer that looks
			// plausible.
			name: "the elements passed instead of the buffer",
			old: `	args = append(args, swiftcall.Int(a0arr.Word()))
	result, err := planB3cxSumDoubles.Execute`,
			new: `	args = append(args, swiftcall.Int(a0arr.Word()+32))
	result, err := planB3cxSumDoubles.Execute`,
		},
	})
}
