//go:build darwin

package swiftgen

import (
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
)

// TestB2vVectorPlan pins the placement B2v measured for a vector: 16 bytes at
// 16-byte alignment, one index of the floating-point register file shared with
// the scalars, and a whole vector register for the result.
//
// The executor reads every result register back whatever the plan says, so a
// result convention of ResultVector is not observable through a value round
// trip. The plan is nonetheless the record of the call's ABI, which other
// consumers read, so it is pinned here rather than left to be inferred.
func TestB2vVectorPlan(t *testing.T) {
	res, _ := generate(t)
	plans := make(map[string]swiftcall.Plan)
	for _, p := range res.Plans {
		plans[p.Symbol] = p
	}

	tests := []struct {
		name   string
		symbol string
		args   []swiftcall.ArgSpec
		result swiftcall.ResultSpec
	}{
		{
			// Measured from the compiled fixture: a in d0, v whole in
			// q1, b in d2. A vector takes one index of the file, not
			// two.
			name:   "vector between two scalars",
			symbol: "$s12swiftfixture13b2vxMixVectoryS2d_s5SIMD4VySfGSdtF",
			args: []swiftcall.ArgSpec{
				{Kind: swiftcall.KindFloat, Width: 8, Align: 8, Reg: 0, Stack: -1, Count: 1},
				{Kind: swiftcall.KindVector, Width: 16, Align: 16, Reg: 1, Stack: -1, Count: 1},
				{Kind: swiftcall.KindFloat, Width: 8, Align: 8, Reg: 2, Stack: -1, Count: 1},
			},
			result: swiftcall.ResultSpec{Kind: swiftcall.ResultFloat, Reg: 0, Count: 1},
		},
		{
			name:   "vector result after a scalar argument",
			symbol: "$s12swiftfixture17b2vxScaleWithBiasys5SIMD4VySfGSd_AEtF",
			args: []swiftcall.ArgSpec{
				{Kind: swiftcall.KindFloat, Width: 8, Align: 8, Reg: 0, Stack: -1, Count: 1},
				{Kind: swiftcall.KindVector, Width: 16, Align: 16, Reg: 1, Stack: -1, Count: 1},
			},
			result: swiftcall.ResultSpec{Kind: swiftcall.ResultVector, Reg: 0, Count: 1},
		},
		{
			name:   "vector alone",
			symbol: "$s12swiftfixture15g1mxScaleVectorys5SIMD4VySfGAEF",
			args: []swiftcall.ArgSpec{
				{Kind: swiftcall.KindVector, Width: 16, Align: 16, Reg: 0, Stack: -1, Count: 1},
			},
			result: swiftcall.ResultSpec{Kind: swiftcall.ResultVector, Reg: 0, Count: 1},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, ok := plans[tt.symbol]
			if !ok {
				t.Fatalf("no plan for %s; the fixture and this gate disagree about what is bound", tt.symbol)
			}
			if len(p.Args) != len(tt.args) {
				t.Fatalf("plan has %d arguments, want %d", len(p.Args), len(tt.args))
			}
			for i, want := range tt.args {
				if p.Args[i] != want {
					t.Errorf("argument %d = %+v, want %+v", i, p.Args[i], want)
				}
			}
			if p.Result != tt.result {
				t.Errorf("result = %+v, want %+v", p.Result, tt.result)
			}
		})
	}
}
