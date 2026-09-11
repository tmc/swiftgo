//go:build darwin && swiftgenmutation

package swiftgen

import "testing"

// TestT2bOpaqueMutationTeeth is T2b's gate over the descriptor read, the
// argument order and the ownership of an opaque result.
//
// None of these can be run against the generated package: the descriptor read,
// the hidden-word order and the destroy live in swiftopaque, which the
// generated code calls rather than contains. So each case mutates a copy of
// the whole tree — a tar copy, never a checkout — and runs the swiftopaque
// gates in that copy. The null control runs first: an unmutated copy must be
// green, or a red mutated one says nothing.
//
// Two of these are silent in every value the package returns and are caught
// only because each operand contributes its own decimal field to
// t2bxOrderCode's answer. The rest are caught by an assertion on the recovered
// type, which is the point: an err == nil check would pass three of them.
func TestT2bOpaqueMutationTeeth(t *testing.T) {
	runTreeMutationTeeth(t, "./swiftopaque/", []treeMutation{
		{
			// The whole slice in one line. Answering with the
			// protocol's canonical conformer is what a generator
			// that read the signature would do, and it is right
			// about t2bxOpaqueDirect and confidently wrong about
			// the other two. If this did not redden, the gate
			// would be planting its own evidence.
			name: "the underlying type answered from the protocol instead of the descriptor",
			file: "swiftopaque/swiftopaque.go",
			gate: "TestT2bUnderlyingComesFromTheDescriptor",
			old:  "\ttyp, err := f.rt.OpaqueType(f.descriptor, args.Words(), uintptr(index))",
			new:  "\ttyp, err := f.rt.TypeByMangledName(\"12swiftfixture19ConcreteCustomValueV\")",
		},
		{
			// The descriptor's argument list is the underlying
			// types and then the conformance entries, and the
			// runtime bounds-checks neither. Index 1 of a
			// single-result descriptor returns a witness table as
			// metadata with err == nil, so a gate that only
			// checked the error would credit this.
			name: "the descriptor index moved past the underlying types",
			file: "swiftopaque/swiftopaque.go",
			gate: "TestT2bUnderlyingComesFromTheDescriptor",
			old:  "uintptr(index))\n\tif err != nil {\n\t\treturn swiftruntime.Type{}, fmt.Errorf(\"swiftopaque: underlying type of %s: %w\", f.symbol, err)",
			new:  "uintptr(index+1))\n\tif err != nil {\n\t\treturn swiftruntime.Type{}, fmt.Errorf(\"swiftopaque: underlying type of %s: %w\", f.symbol, err)",
		},
		{
			// The bound is what makes the conformance entry
			// unreachable as an index. Loosening it by one lets the
			// call through to the runtime, which answers.
			name: "the opaque result count off by one",
			file: "swiftopaque/swiftopaque.go",
			gate: "TestT2bDescriptorIndexIsBounded",
			old:  "\tif index < 0 || index >= f.results {",
			new:  "\tif index < 0 || index > f.results {",
		},
		{
			// Without the suffix the function's own symbol is
			// resolved as its descriptor. It also collapses the two
			// mechanisms: an erasing box has a function symbol too,
			// so swiftopaque would open one as though it had an
			// opaque result.
			name: "the descriptor suffix dropped from the symbol",
			file: "swiftopaque/swiftopaque.go",
			gate: "TestT2bOpaqueAndErasureTakeDifferentPaths",
			old:  "func DescriptorSymbol(symbol string) string { return symbol + descriptorSuffix }",
			new:  "func DescriptorSymbol(symbol string) string { return symbol }",
		},
		{
			// md(A) and md(B) exchanged. Silent: the callee reads
			// MemoryLayout of the wrong type and returns a number
			// with two digit fields swapped.
			name: "the type metadata arguments in reverse order",
			file: "swiftopaque/swiftopaque.go",
			gate: "TestT2bArgumentOrder",
			old:  "\twords = append(words, a.metadata...)",
			new:  "\tfor i := len(a.metadata) - 1; i >= 0; i-- {\n\t\twords = append(words, a.metadata[i])\n\t}",
		},
		{
			// wt(A) and wt(B) exchanged. Silent, and worse than the
			// metadata swap: the callee dispatches a static
			// requirement against the other type's witness table
			// with no instance involved.
			name: "the witness table arguments in reverse order",
			file: "swiftopaque/swiftopaque.go",
			gate: "TestT2bArgumentOrder",
			old:  "\twords = append(words, a.witnesses...)",
			new:  "\tfor i := len(a.witnesses) - 1; i >= 0; i-- {\n\t\twords = append(words, a.witnesses[i])\n\t}",
		},
		{
			// The grouping itself: all metadata precede all witness
			// tables, rather than each type being followed by its
			// own table.
			name: "the witness tables placed before the type metadata",
			file: "swiftopaque/swiftopaque.go",
			gate: "TestT2bArgumentOrder",
			old:  "\twords = append(words, a.metadata...)\n\twords = append(words, a.witnesses...)",
			new:  "\twords = append(words, a.witnesses...)\n\twords = append(words, a.metadata...)",
		},
		{
			// Leading rather than trailing. Every formal shifts by
			// the number of hidden words.
			name: "the hidden words placed before the formal arguments",
			file: "swiftopaque/swiftopaque.go",
			gate: "TestT2bArgumentOrder",
			old:  "\targs = append(args, formals...)\n\tfor _, w := range hidden {\n\t\targs = append(args, swiftcall.Int(w))\n\t}",
			new:  "\tfor _, w := range hidden {\n\t\targs = append(args, swiftcall.Int(w))\n\t}\n\targs = append(args, formals...)",
		},
		{
			// The leak. Discard releases the buffer without running
			// the destroy witness, so every call still returns the
			// right number and only the fixture's deinit counter
			// is different.
			name: "the opaque value's destroy skipped",
			file: "swiftopaque/swiftopaque.go",
			gate: "TestT2bOwnershipLedger",
			old:  "\terr := v.mv.Destroy()\n\tv.mv = nil",
			new:  "\tv.mv.Discard() // the opaque destroy witness never runs\n\tvar err error\n\tv.mv = nil",
		},
	})
}

// TestT2bGeneratedOpaqueMutationTeeth is the gate over the generated bindings.
//
// Both cases are silent in the sense that matters: the package still compiles,
// every call still returns, and only the underlying type the differential
// compares is different. The first is the self-planting shape at the generated
// level — answering with a constant that happens to be right for one of the
// three bindings.
func TestT2bGeneratedOpaqueMutationTeeth(t *testing.T) {
	runMutationTeeth(t, []mutation{
		{
			name: "the underlying type answered by a constant",
			old:  "\treturn v.value.Type().Name(), nil",
			new:  "\treturn \"swiftfixture.ConcreteCustomValue\", nil",
		},
		{
			// An opaque result is written through x8. Passing zero
			// hands the callee a null indirect-result register.
			name: "the opaque result's indirect-result register dropped",
			old:  "\t_, err = planT2bxOpaqueIndirect.Execute(lib.symT2bxOpaqueIndirect, 0, uintptr(ov.Pointer()), args)",
			new:  "\t_, err = planT2bxOpaqueIndirect.Execute(lib.symT2bxOpaqueIndirect, 0, 0, args)",
		},
	})
}
