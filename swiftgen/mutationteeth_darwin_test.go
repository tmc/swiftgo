//go:build darwin && swiftgenmutation

package swiftgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSwiftgenMutationSuiteDecoy proves that the default mutation-suite
// launcher selected tests from the tagged build. The launcher requires this
// test to pass in the same child run as the mutation teeth.
func TestSwiftgenMutationSuiteDecoy(t *testing.T) {}

// TestDifferentialCatchesAWrongBinding is the mutation check, kept as a test
// rather than run by hand. It rewrites one generated lowering into a wrong one
// and requires the differential harness to notice. A harness that passed here
// would be one that cannot fail, which is what it replaced.
//
// Each mutation is anchored on the symbol variable of a specific binding.
// Anchoring matters: an earlier revision mutated the first two-argument call in
// the file, which was swiftfixture.add, and swapping the arguments of an
// addition changes nothing. The mutation survived because the declaration it
// landed on could not tell the difference, not because the harness was blind.
func TestDifferentialCatchesAWrongBinding(t *testing.T) {
	mutations := []mutation{
		{
			// Swift returns a Bool in the low byte of x0. Reading
			// the complement is the mistake this catches.
			name: "inverted Bool result",
			old:  "result, err := planSwiftgenxIsPositive.Execute(lib.symSwiftgenxIsPositive, 0, 0, args)",
			new:  "result, err := planSwiftgenxIsPositive.Execute(lib.symSwiftgenxIsPositive, 0, 0, args)\n\tresult.R1 = ^result.R1",
		},
		{
			// Delivering an argument to the wrong register is the
			// specification's section 3.2 hazard: it does not fault.
			// swiftgenxAdd weights its arguments, so a swap is a
			// wrong number rather than the same one.
			name: "swapped Int arguments",
			old:  "args = append(args, swiftcall.Int(uintptr(a)))\n\targs = append(args, swiftcall.Int(uintptr(b)))\n\tresult, err := planSwiftgenxAdd.Execute(lib.symSwiftgenxAdd",
			new:  "args = append(args, swiftcall.Int(uintptr(b)))\n\targs = append(args, swiftcall.Int(uintptr(a)))\n\tresult, err := planSwiftgenxAdd.Execute(lib.symSwiftgenxAdd",
		},
		{
			// A Bool argument that never reaches the callee leaves
			// whatever the register held.
			name: "dropped Bool argument",
			old:  "if b {\n\t\targs = append(args, swiftcall.Int(1))\n\t} else {\n\t\targs = append(args, swiftcall.Int(0))\n\t}\n\tresult, err := planSwiftgenxSelect.Execute(lib.symSwiftgenxSelect",
			new:  "if false {\n\t\targs = append(args, swiftcall.Int(1))\n\t} else {\n\t\targs = append(args, swiftcall.Int(0))\n\t}\n\tresult, err := planSwiftgenxSelect.Execute(lib.symSwiftgenxSelect",
		},
		{
			name: "Double argument in integer register",
			old:  "args = append(args, swiftcall.Float(math.Float64bits(a)))\n\targs = append(args, swiftcall.Float(math.Float64bits(b)))\n\tresult, err := planReturnDouble.Execute(lib.symReturnDouble",
			new:  "args = append(args, swiftcall.Int(uintptr(math.Float64bits(a))))\n\targs = append(args, swiftcall.Float(math.Float64bits(b)))\n\tresult, err := planReturnDouble.Execute(lib.symReturnDouble",
		},
		{
			name: "Double result read from integer register",
			old:  "return math.Float64frombits(uint64(result.F[0][0]))",
			new:  "return math.Float64frombits(uint64(result.R1))",
		},
		{
			name: "ninth Double stack slot",
			old:  "args = append(args, swiftcall.Float(math.Float64bits(i)))\n\targs = append(args, swiftcall.Float(math.Float64bits(j)))\n\tresult, err := planAbiSumTenDoubles.Execute(lib.symAbiSumTenDoubles",
			new:  "args = append(args, swiftcall.Float(math.Float64bits(a)))\n\targs = append(args, swiftcall.Float(math.Float64bits(j)))\n\tresult, err := planAbiSumTenDoubles.Execute(lib.symAbiSumTenDoubles",
		},
		{
			name: "tenth Double stack slot",
			old:  "args = append(args, swiftcall.Float(math.Float64bits(i)))\n\targs = append(args, swiftcall.Float(math.Float64bits(j)))\n\tresult, err := planAbiSumTenDoubles.Execute(lib.symAbiSumTenDoubles",
			new:  "args = append(args, swiftcall.Float(math.Float64bits(i)))\n\targs = append(args, swiftcall.Float(math.Float64bits(a)))\n\tresult, err := planAbiSumTenDoubles.Execute(lib.symAbiSumTenDoubles",
		},
		{
			name: "receiver self address",
			old:  "planAccS1Weighted.Execute(v.lib.symAccS1Weighted, uintptr(v.value.Pointer()), 0, args)",
			new:  "planAccS1Weighted.Execute(v.lib.symAccS1Weighted, uintptr(v.value.Pointer())+8, 0, args)",
		},
		{
			name: "receiver constructor result pointer",
			old:  "planAccS1Init.Execute(lib.symAccS1Init, meta.R1, uintptr(value.Pointer()), args)",
			new:  "planAccS1Init.Execute(lib.symAccS1Init, meta.R1, 0, args)",
		},
		{
			// The guard is now the handle rule — v.check — rather than a
			// nil test written at each method, so the anchor is the check
			// in AccS1.Weighted, held in place by the call that follows it.
			name: "receiver close guard",
			old:  "if err := v.check(nil); err != nil {\n\t\treturn 0, err\n\t}\n\targs := make([]swiftcall.Arg, 0, 1)\n\targs = append(args, swiftcall.Int(uintptr(a0)))\n\tresult, err := planAccS1Weighted.Execute(",
			new:  "if err := v.check(nil); err != nil && false {\n\t\treturn 0, err\n\t}\n\targs := make([]swiftcall.Arg, 0, 1)\n\targs = append(args, swiftcall.Int(uintptr(a0)))\n\tresult, err := planAccS1Weighted.Execute(",
		},
		{
			name: "property getter symbol",
			old:  "planAccComputedVGetter.Execute(v.lib.symAccComputedVGetter, uintptr(v.value.Pointer()), 0, nil)",
			new:  "planAccComputedVGetter.Execute(v.lib.symAccComputedBaseGetter, uintptr(v.value.Pointer()), 0, nil)",
		},
		{
			name: "property setter self value",
			old:  "planAccComputedVSetter.Execute(v.lib.symAccComputedVSetter, uintptr(v.value.Pointer()), 0, []swiftcall.Arg{swiftcall.Int(uintptr(x))})",
			new:  "planAccComputedVSetter.Execute(v.lib.symAccComputedVSetter, uintptr(x), 0, []swiftcall.Arg{swiftcall.Int(uintptr(v.value.Pointer()))})",
		},
		{
			name: "class release",
			old:  "v.lib.runtime.Release(v.object)",
			new:  "_ = v.object",
		},
		// A mutation of the argument count was tried here and survived.
		// It is not a hole in the harness: the trampoline loads x0
		// through x7 from the argument block unconditionally, so
		// swiftcall.Call's count is validated rather than used, and
		// lowering it changes nothing the callee can observe. Left
		// recorded so it is not tried again as though it were new.
	}

	runMutationTeeth(t, mutations)
}

// A mutation rewrites one anchored span of the generated package into a wrong
// one. The differential must fail for every one of them.
type mutation struct {
	name, old, new string
	// then is a second anchored rewrite applied after this one. A mistake
	// that spans the plan and the code that fills it is not expressible by
	// either half alone: rewriting one and leaving the other makes the
	// executor refuse the call, which proves the validation rather than the
	// lowering.
	then *mutation
}

// runMutationTeeth regenerates the fixture package for each mutation, applies
// it to the generated source, reads the file back from disk, and requires the
// generated differential to fail. A mutation whose anchor is absent is a
// failure in itself: it proves nothing about a binding it never reached.
func runMutationTeeth(t *testing.T, mutations []mutation) {
	t.Helper()
	// Null control. Every case below reads a failing differential as
	// evidence, and that reading is valid only if a passing one was
	// reachable from the same generated package.
	if _, outDir := generate(t); true {
		if ok, out := runDifferential(t, outDir); !ok {
			t.Fatalf("null control RED: the unmutated generated package does not pass "+
				"its differential, so no mutation below proves anything:\n%s", out)
		}
	}
	for _, m := range mutations {
		t.Run(m.name, func(t *testing.T) {
			_, outDir := generate(t)
			path := filepath.Join(outDir, "swiftfixture.gen.go")
			src, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			mutated := string(src)
			for step := &m; step != nil; step = step.then {
				if !strings.Contains(mutated, step.old) {
					t.Fatalf("the generated package does not contain %q, so this "+
						"mutation never applied and proves nothing", step.old)
				}
				mutated = strings.Replace(mutated, step.old, step.new, 1)
			}
			if err := os.WriteFile(path, []byte(mutated), 0o644); err != nil {
				t.Fatal(err)
			}
			// Read the file back before believing a survivor: a
			// rewrite that never landed makes an untested binding
			// look tested.
			check, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			for step := &m; step != nil; step = step.then {
				if !strings.Contains(string(check), step.new) {
					t.Fatalf("mutation %q is not in the file on disk", step.new)
				}
			}
			ok, out := runDifferential(t, outDir)
			if ok {
				t.Fatalf("the differential test passed against a mutated binding, "+
					"so it has no teeth:\n%s", out)
			}
			// A non-zero exit is only evidence if it is a disagreement.
			// A mutation that stops the generated package compiling
			// scores exactly like a caught one otherwise, which is how
			// a tooth comes to prove nothing.
			if differentialNeverRan(out) {
				t.Fatalf("the mutated package failed before the differential ran, "+
					"so this is a build error rather than a caught mutation:\n%s", out)
			}
			if differentialDisagreed(out) {
				t.Log("caught by disagreement")
			} else {
				t.Log("caught by a fault during the differential, not by a disagreement")
			}
		})
	}
}

// TestB2AggregateMutationTeeth is roadmap B2's mutation gate. Each mutation
// moves one of the cutovers B2 measured, misplaces one packed stack value, or
// classifies a resilient value by its size rather than by the fact that its
// layout is not part of its ABI. Every one of them must make the differential
// fail; a cutover that can be moved without being noticed was never measured.
func TestB2AggregateMutationTeeth(t *testing.T) {
	runMutationTeeth(t, []mutation{
		{
			// The argument cutover is eight integer registers, then
			// the packed stack area. abiNinthInt returns its ninth
			// argument, which is the first stacked one, so moving
			// the cutover to seven registers returns the eighth.
			name: "argument register/stack cutover moved one word",
			old: `	Symbol: "$s12swiftfixture11abiNinthIntyS2i_S8itF",
	Args: []swiftcall.ArgSpec{
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 2, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 3, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 4, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 5, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 6, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 7, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: -1, Stack: 0},
	},`,
			new: `	Symbol: "$s12swiftfixture11abiNinthIntyS2i_S8itF",
	Args: []swiftcall.ArgSpec{
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 2, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 3, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 4, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 5, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 6, Stack: -1},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: -1, Stack: 0},
		{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: -1, Stack: 1},
	},`,
		},
		{
			// A frozen struct of four words or fewer travels in
			// registers; a wider one travels as an address. Moving
			// that cutover down by one word sends AccF2's address
			// where the callee reads its two fields.
			name: "frozen struct argument cutover moved one word",
			old:  "\targs = append(args, swiftcall.Arg{Lo: uintptr(a.A), Hi: uintptr(a.B), Kind: swiftcall.KindInt})",
			new: "\tvar mbuf [2]uintptr\n" +
				"\tmbuf[0] = uintptr(a.A)\n" +
				"\tmbuf[1] = uintptr(a.B)\n" +
				"\targs = append(args, swiftcall.Int(uintptr(unsafe.Pointer(&mbuf))))",
		},
		{
			// The result cutover is four words in x0 through x3,
			// then an indirect buffer through x8. Moving it up by
			// one word reads a five-word value out of the four
			// result registers and loses the fifth.
			name: "result register/indirect cutover moved one word",
			old: "\t_, err := planB2xMakeQuint.Execute(lib.symB2xMakeQuint, 0, uintptr(unsafe.Pointer(&buf)), args)\n" +
				"\tif err != nil {\n" +
				"\t\tpanic(fmt.Sprintf(\"swiftfixture: B2xMakeQuint: %v\", err))\n" +
				"\t}\n" +
				"\treturn AccF5{A: int(buf[0]), B: int(buf[1]), C: int(buf[2]), D: int(buf[3]), E: int(buf[4])}, nil",
			new: "\tresult, err := planB2xMakeQuint.Execute(lib.symB2xMakeQuint, 0, uintptr(unsafe.Pointer(&buf)), args)\n" +
				"\tif err != nil {\n" +
				"\t\tpanic(fmt.Sprintf(\"swiftfixture: B2xMakeQuint: %v\", err))\n" +
				"\t}\n" +
				"\treturn AccF5{A: int(result.R1), B: int(result.R2), C: int(result.R3), D: int(result.R4), E: 0}, nil",
		},
		{
			// The Int16 is packed at byte 10 of the stack area, two
			// bytes past the Int8 at byte 8, because two-byte
			// alignment puts it there. Byte 11 is the same value at
			// an odd offset, which the plan must refuse.
			name: "misaligned packed stack value",
			old:  "{Kind: swiftcall.KindInt, Width: 2, Align: 2, Reg: -1, Stack: 1, StackByte: 2},",
			new:  "{Kind: swiftcall.KindInt, Width: 2, Align: 2, Reg: -1, Stack: 1, StackByte: 3},",
		},
		{
			// Byte 12 is aligned and wrong: the callee still reads
			// bytes 10 and 11, so the packed value it sees is
			// whatever the area held.
			name: "displaced packed stack value",
			old:  "{Kind: swiftcall.KindInt, Width: 2, Align: 2, Reg: -1, Stack: 1, StackByte: 2},",
			new:  "{Kind: swiftcall.KindInt, Width: 2, Align: 2, Reg: -1, Stack: 1, StackByte: 4},",
		},
		{
			// AccS1 is one word wide and travels as an address
			// anyway, because it is not @frozen: its layout is not
			// part of its ABI. Classifying it by size instead sends
			// the word the address points at.
			name: "resilient value classified by size",
			old:  "\targs = append(args, swiftcall.Int(uintptr(a.value.Pointer())))\n\tresult, err := planSwiftaccxReadS1a.Execute(lib.symSwiftaccxReadS1a",
			new:  "\targs = append(args, swiftcall.Int(*(*uintptr)(a.value.Pointer())))\n\tresult, err := planSwiftaccxReadS1a.Execute(lib.symSwiftaccxReadS1a",
		},
	})
}

// TestB2vVectorMutationTeeth is roadmap B2v's mutation gate. A vector is the
// one value that occupies a whole register rather than a word of one, so the
// mistakes worth catching are placing it in the wrong register of the shared
// floating-point file, exchanging its halves, and treating it as two words of
// its size instead of as one vector.
func TestB2vVectorMutationTeeth(t *testing.T) {
	runMutationTeeth(t, []mutation{
		{
			// b2vxMixVector was measured as d0, q1, d2: the vector
			// takes one index of the file the scalars fill. Moving
			// it to v3 leaves the callee reading a register the
			// caller never wrote.
			name: "vector argument in the wrong vector register",
			old: `	Symbol: "$s12swiftfixture13b2vxMixVectoryS2d_s5SIMD4VySfGSdtF",
	Args: []swiftcall.ArgSpec{
		{Kind: swiftcall.KindFloat, Width: 8, Align: 8, Reg: 0, Stack: -1},
		{Kind: swiftcall.KindVector, Width: 16, Align: 16, Reg: 1, Stack: -1},`,
			new: `	Symbol: "$s12swiftfixture13b2vxMixVectoryS2d_s5SIMD4VySfGSdtF",
	Args: []swiftcall.ArgSpec{
		{Kind: swiftcall.KindFloat, Width: 8, Align: 8, Reg: 0, Stack: -1},
		{Kind: swiftcall.KindVector, Width: 16, Align: 16, Reg: 3, Stack: -1},`,
		},
		{
			// Lanes 0 and 1 live in the low half of the register and
			// lanes 2 and 3 in the high half. Exchanging the halves
			// delivers a permutation of the same four numbers, which
			// is the mistake a sum would hide and a returned vector
			// does not.
			name: "vector halves exchanged",
			old: "\targs = append(args, swiftcall.Vector(uint64(math.Float32bits(b[0]))|uint64(math.Float32bits(b[1]))<<32, uint64(math.Float32bits(b[2]))|uint64(math.Float32bits(b[3]))<<32))\n" +
				"\tresult, err := planB2vxScaleWithBias.Execute(lib.symB2vxScaleWithBias",
			new: "\targs = append(args, swiftcall.Vector(uint64(math.Float32bits(b[2]))|uint64(math.Float32bits(b[3]))<<32, uint64(math.Float32bits(b[0]))|uint64(math.Float32bits(b[1]))<<32))\n" +
				"\tresult, err := planB2vxScaleWithBias.Execute(lib.symB2vxScaleWithBias",
		},
		{
			// Classifying the value by its size makes it two 8-byte
			// words of the floating-point file, so lanes 2 and 3
			// arrive in v1 rather than in the high half of v0. The
			// plan and the argument have to move together: changing
			// one alone is refused by the executor before the call.
			name: "vector classified by size as two float words",
			old: `		{Kind: swiftcall.KindVector, Width: 16, Align: 16, Reg: 0, Stack: -1},
	},
	Result: swiftcall.ResultSpec{Kind: swiftcall.ResultVector, Reg: 0},
}

var planG1mxPairSumPair`,
			new: `		{Kind: swiftcall.KindFloat, Width: 8, Align: 8, Reg: 0, Stack: -1, Count: 2},
	},
	Result: swiftcall.ResultSpec{Kind: swiftcall.ResultVector, Reg: 0},
}

var planG1mxPairSumPair`,
			then: &mutation{
				old: "\targs = append(args, swiftcall.Vector(uint64(math.Float32bits(a[0]))|uint64(math.Float32bits(a[1]))<<32, uint64(math.Float32bits(a[2]))|uint64(math.Float32bits(a[3]))<<32))\n" +
					"\tresult, err := planG1mxScaleVector.Execute(lib.symG1mxScaleVector",
				new: "\targs = append(args, swiftcall.Arg{Lo: uintptr(uint64(math.Float32bits(a[0]))|uint64(math.Float32bits(a[1]))<<32), Hi: uintptr(uint64(math.Float32bits(a[2]))|uint64(math.Float32bits(a[3]))<<32), Kind: swiftcall.KindFloat})\n" +
					"\tresult, err := planG1mxScaleVector.Execute(lib.symG1mxScaleVector",
			},
		},
		{
			// The whole register is the result. Reading only its low
			// half leaves lanes 2 and 3 as a copy of lanes 0 and 1.
			name: "vector result read from the low half only",
			old: "\tresult, err := planG1mxScaleVector.Execute(lib.symG1mxScaleVector, 0, 0, args)\n" +
				"\tif err != nil {\n" +
				"\t\tpanic(fmt.Sprintf(\"swiftfixture: G1mxScaleVector: %v\", err))\n" +
				"\t}\n" +
				"\treturn [4]float32{math.Float32frombits(uint32(result.F[0][0])), math.Float32frombits(uint32(uint64(result.F[0][0]) >> 32)), math.Float32frombits(uint32(result.F[0][1])), math.Float32frombits(uint32(uint64(result.F[0][1]) >> 32))}, nil",
			new: "\tresult, err := planG1mxScaleVector.Execute(lib.symG1mxScaleVector, 0, 0, args)\n" +
				"\tif err != nil {\n" +
				"\t\tpanic(fmt.Sprintf(\"swiftfixture: G1mxScaleVector: %v\", err))\n" +
				"\t}\n" +
				"\treturn [4]float32{math.Float32frombits(uint32(result.F[0][0])), math.Float32frombits(uint32(uint64(result.F[0][0]) >> 32)), math.Float32frombits(uint32(result.F[0][0])), math.Float32frombits(uint32(uint64(result.F[0][0]) >> 32))}, nil",
		},
	})
}
