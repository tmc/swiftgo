//go:build darwin

package swiftgen

import (
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
)

// TestB3aEnumPlan pins the two layouts B3a measured for the enum family.
//
// A single-payload enum keeps its tag in the payload's spare bits when the
// payload has them and in a tag word of its own when it does not, so the two
// forms differ in how many registers the value consumes. That difference is
// invisible in a one-argument signature — both start at register 0 — and shows
// up only where a following argument has to move out of the way, which is what
// b3axMixOptional pins.
func TestB3aEnumPlan(t *testing.T) {
	res, _ := generate(t)
	plans := make(map[string]swiftcall.Plan)
	for _, p := range res.Plans {
		plans[p.Symbol] = p
	}

	word := func(reg int) swiftcall.ArgSpec {
		return swiftcall.ArgSpec{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: reg, Stack: -1, Count: 1}
	}
	pair := func(reg int) swiftcall.ArgSpec {
		return swiftcall.ArgSpec{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: reg, Stack: -1, Count: 2}
	}

	tests := []struct {
		name   string
		symbol string
		args   []swiftcall.ArgSpec
		result swiftcall.ResultSpec
	}{
		{
			// Measured: the enum's three cases occupy 0, 1 and 2 of
			// one byte, so the optional's .none is the spare value
			// 3 and the whole value is one word.
			name:   "spare-bit optional of a no-payload enum",
			symbol: "$s12swiftfixture12b3axSpareTagySiAA10SimpleEnumOSgF",
			args:   []swiftcall.ArgSpec{word(0)},
			result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0, Count: 1},
		},
		{
			name:   "spare-bit optional returned",
			symbol: "$s12swiftfixture13b3axMakeSpareyAA10SimpleEnumOSgSiF",
			args:   []swiftcall.ArgSpec{word(0)},
			result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0, Count: 1},
		},
		{
			// Measured: Int64 fills its word, so .none needs a tag
			// word and the value takes x1 and x2, which pushes the
			// third argument to x3.
			name:   "tag-word optional between two words",
			symbol: "$s12swiftfixture15b3axMixOptionalyS2i_s5Int64VSgSitF",
			args:   []swiftcall.ArgSpec{word(0), pair(1), word(3)},
			result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0, Count: 1},
		},
		{
			name:   "tag-word optional of a one-word frozen struct",
			symbol: "$s12swiftfixture15b3axBoxOptionalyAA5AccF1VSgAEF",
			args:   []swiftcall.ArgSpec{pair(0)},
			result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0, Count: 2},
		},
		{
			name:   "bare no-payload enum",
			symbol: "$s12swiftfixture17b3axEnumRoundTripyAA06SimpleC0OADF",
			args:   []swiftcall.ArgSpec{word(0)},
			result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0, Count: 1},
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

// TestB3aEnumRefusals pins the enum shapes that stay refused, each under a
// reason that names the missing measurement rather than a generic one. A
// refusal deleted to widen acceptance shows up here.
func TestB3aEnumRefusals(t *testing.T) {
	res, _ := generate(t)
	reasons := make(map[string]string)
	for _, r := range res.Refused {
		reasons[r.Identity] = r.Reason
	}
	tests := []struct{ identity, want string }{
		{
			"swiftfixture..b3axTakeResilient:=swiftfixture.B3aResilientChoice#false->Swift.Int",
			`parameter 0 has type "swiftfixture.B3aResilientChoice": enum B3aResilientChoice is not frozen; its cases are not part of its ABI`,
		},
		{
			"swiftfixture..b3axTakePayload:=swiftfixture.B3aPayload#false->Swift.Int",
			`parameter 0 has type "swiftfixture.B3aPayload": enum B3aPayload case value(Swift.Int) carries a payload, whose layout is unmeasured`,
		},
		{
			"swiftfixture..b3axTakeEmpty:=swiftfixture.B3aEmpty#false->Swift.Int",
			`parameter 0 has type "swiftfixture.B3aEmpty": enum B3aEmpty declares no case the interface printed`,
		},
		{
			"swiftfixture..g1mxOptionalPair:=swiftfixture.AccF2?#false->Swift.Int",
			`parameter 0 has type "swiftfixture.AccF2?": optional of swiftfixture.AccF2 has no measured tag placement; a spare-bit payload (Bool or a no-payload enum) and a one-word payload (Int, Int64, UInt64 or a one-word frozen struct) are what is measured`,
		},
		{
			"swiftfixture..wrapOptionalClass:=swiftfixture.DestroyTracker?#false->swiftfixture.DestroyTracker?",
			`parameter 0 has type "swiftfixture.DestroyTracker?": optional payload swiftfixture.DestroyTracker: type "swiftfixture.DestroyTracker" has no measured Go lowering`,
		},
	}
	for _, tt := range tests {
		got, ok := reasons[tt.identity]
		if !ok {
			t.Errorf("%s is not refused; a refusal this gate names was dropped", tt.identity)
			continue
		}
		if got != tt.want {
			t.Errorf("%s:\n got %s\nwant %s", tt.identity, got, tt.want)
		}
	}
}
