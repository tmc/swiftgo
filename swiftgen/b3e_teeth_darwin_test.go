//go:build darwin && swiftgenmutation

package swiftgen

import "testing"

// TestB3eVariadicMutationTeeth is roadmap B3e's mutation gate. Each mutation
// is one way of getting a variadic wrong that still compiles: the elements in
// the wrong order, the buffer's interior passed instead of the buffer, the one
// Array counted as two registers, and the release the +0 convention owes left
// out.
//
// runMutationTeeth applies each to a scratch copy of the generated package,
// reads it back off disk, runs a null control first, and refuses to credit a
// failure that happened before the differential started.
func TestB3eVariadicMutationTeeth(t *testing.T) {
	runMutationTeeth(t, []mutation{
		{
			// Swift builds the Array in argument order. The fold
			// in the fixture is order-sensitive on purpose: a sum
			// would agree with itself reversed and this would be a
			// tooth that cannot bite.
			name: "the variadic's elements built in reverse order",
			old: `	a0arr, err := lib.arrayBuilderInt.Build(len(a), func(p unsafe.Pointer) {
		for i, e := range a {
			ep := swiftarray.ElementPointer(p, i, lib.arrayBuilderInt.Stride())
			*(*int)(ep) = e
		}
	})
	if err != nil {
		var zero int
		return zero, fmt.Errorf("swiftfixture: B3exFoldVariadic: parameter 0: %w", err)`,
			new: `	a0arr, err := lib.arrayBuilderInt.Build(len(a), func(p unsafe.Pointer) {
		for i, e := range a {
			ep := swiftarray.ElementPointer(p, len(a)-1-i, lib.arrayBuilderInt.Stride())
			*(*int)(ep) = e
		}
	})
	if err != nil {
		var zero int
		return zero, fmt.Errorf("swiftfixture: B3exFoldVariadic: parameter 0: %w", err)`,
		},
		{
			// The value is the buffer word, exactly as it is for an
			// Array parameter. The address of the first element is
			// off by the header and is the plausible-looking wrong
			// pointer a C-variadic reading of this declaration
			// would produce.
			name: "the variadic's elements passed instead of its buffer",
			old: `	args = append(args, swiftcall.Int(a0arr.Word()))
	result, err := planB3exFoldVariadic.Execute`,
			new: `	args = append(args, swiftcall.Int(a0arr.Word()+32))
	result, err := planB3exFoldVariadic.Execute`,
		},
		{
			// The whole claim of this slice in one register file:
			// a variadic occupies one integer register, so the
			// argument after it is the next one. b3exMixVariadic
			// returns a value that depends on its tail argument,
			// which moves to x4 here.
			name: "the variadic counted as two registers",
			old: `	Symbol: "$s12swiftfixture15b3exMixVariadic__4tailS2i_SidSitF",
	Args: []swiftcall.ArgSpec{
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 2, Stack: -1},`,
			new: `	Symbol: "$s12swiftfixture15b3exMixVariadic__4tailS2i_SidSitF",
	Args: []swiftcall.ArgSpec{
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1, Count: 2},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 3, Stack: -1},`,
		},
		{
			// A variadic parameter is +0 guaranteed like any other
			// Array: the callee borrows the buffer the caller
			// built. Dropping the release returns every right
			// answer and leaks one buffer per call, so only the
			// generated ownership balance can see it.
			name: "release of the variadic's buffer dropped",
			old: `	defer func() { _ = a0arr.Release() }()
	args := make([]swiftcall.Arg, 0, 1)
	args = append(args, swiftcall.Int(a0arr.Word()))
	result, err := planB3exFoldVariadic.Execute`,
			new: `	args := make([]swiftcall.Arg, 0, 1)
	args = append(args, swiftcall.Int(a0arr.Word()))
	result, err := planB3exFoldVariadic.Execute`,
		},
	})
}
