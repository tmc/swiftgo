//go:build darwin && swiftgenmutation

package swiftgen

import "testing"

// TestC1aClosureMutationTeeth is the outbound thick closure's mutation gate.
// Each case breaks one of the three facts C1a measured — the order of the two
// words, that the context is carried at all, and that a loan does not outlive
// the handle that owns it — and names the gate that must go red for it.
func TestC1aClosureMutationTeeth(t *testing.T) {
	mutations := []gateMutation{
		{
			// The layout claim's negative. With the words swapped the
			// callee branches to the context token, which is a small
			// integer and not code.
			name:  "function and context words swapped",
			gate:  "TestDifferential",
			fault: true,
			steps: []rewrite{{
				old: "args = append(args, swiftcall.Arg{Lo: c0fn.Function(), Hi: c0fn.Context(), Kind: swiftcall.KindInt})",
				new: "args = append(args, swiftcall.Arg{Lo: c0fn.Context(), Hi: c0fn.Function(), Kind: swiftcall.KindInt})",
				all: true,
			}},
		},
		{
			// The context is not decoration: without it the invocation
			// function finds no loan and answers zero.
			name: "context dropped",
			gate: "TestDifferential",
			steps: []rewrite{{
				old: "args = append(args, swiftcall.Arg{Lo: c0fn.Function(), Hi: c0fn.Context(), Kind: swiftcall.KindInt})",
				new: "args = append(args, swiftcall.Arg{Lo: c0fn.Function(), Hi: 0, Kind: swiftcall.KindInt})",
				all: true,
			}},
		},
		{
			// A closure whose handle closed mid-call must not run the
			// caller's func again.
			name: "closure runs after its owning handle is closed",
			gate: "TestClosureAfterHandleClosed",
			steps: []rewrite{{
				old: "\t\tif lib.gen == 0 || lib.gen != c0gen {\n\t\t\tc0closed = true\n\t\t\treturn 0\n\t\t}\n",
				new: "\t\tif false && (lib.gen == 0 || lib.gen != c0gen) {\n\t\t\tc0closed = true\n\t\t\treturn 0\n\t\t}\n",
				all: true,
			}},
		},
		{
			// The loan is returned when the binding returns. Without
			// that, a token stays live after its call, and the
			// generated package's ownership balance is wrong.
			name: "loan never returned",
			gate: "TestClosureLoansAreReturned",
			steps: []rewrite{{
				old: "\tdefer c0fn.Return()\n",
				new: "\tdefer func() { _ = c0fn }()\n",
				all: true,
			}},
		},
	}

	runGateTeeth(t, mutations)
}
