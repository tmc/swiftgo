//go:build darwin

package swiftgen

import (
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
)

// TestB3bStringPlan pins the placement B3b measured for String: two
// consecutive integer registers, the count-and-flags word first, and two
// result registers.
//
// The width is invisible in a one-argument signature, since a String starts at
// register 0 either way. It shows up only where a following argument has to
// move out of the way, which is what b3bxMixString pins: x0, x1+x2, x3.
func TestB3bStringPlan(t *testing.T) {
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
	twoWords := swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0, Count: 2}
	oneWord := swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0, Count: 1}

	tests := []struct {
		name   string
		symbol string
		args   []swiftcall.ArgSpec
		result swiftcall.ResultSpec
	}{
		{
			name:   "String argument, Int result",
			symbol: "$s12swiftfixture15b3bxScalarCountySiSSF",
			args:   []swiftcall.ArgSpec{pair(0)},
			result: oneWord,
		},
		{
			name:   "String in and String out",
			symbol: "$s12swiftfixture8b3bxEchoyS2SF",
			args:   []swiftcall.ArgSpec{pair(0)},
			result: twoWords,
		},
		{
			// The measurement that separates two words from one:
			// b travels in x3, past the object word in x2.
			name:   "String between two Ints",
			symbol: "$s12swiftfixture13b3bxMixStringyS2i_SSSitF",
			args:   []swiftcall.ArgSpec{word(0), pair(1), word(3)},
			result: oneWord,
		},
		{
			name:   "three Strings fill six registers",
			symbol: "$s12swiftfixture16g1mxThreeStringsySiSS_S2StF",
			args:   []swiftcall.ArgSpec{pair(0), pair(2), pair(4)},
			result: oneWord,
		},
		{
			name:   "String result with no String argument",
			symbol: "$s12swiftfixture20swiftstringxMakeLongySSSiF",
			args:   []swiftcall.ArgSpec{word(0)},
			result: twoWords,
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

// TestB3bStringRefusals pins the spellings that mention String and stay
// refused. What B3b measured is String itself; a Substring is a String plus a
// range and owns no storage, a StaticString is a pointer into constant data,
// an optional of a two-word value has a tag placement of its own, and a
// container has no construction at all. A refusal deleted to widen acceptance
// shows up here.
func TestB3bStringRefusals(t *testing.T) {
	res, _ := generate(t)
	reasons := make(map[string]string)
	for _, r := range res.Refused {
		reasons[r.Identity] = r.Reason
	}
	tests := []struct{ identity, want string }{
		{
			"swiftfixture..b3bxTakeSubstring:=Swift.Substring#false->Swift.Int",
			"unmeasured: unmeasured: String parameter",
		},
		{
			"swiftfixture..b3bxTakeStaticString:=Swift.StaticString#false->Swift.Int",
			"unmeasured: unmeasured: String parameter",
		},
		{
			"swiftfixture..b3bxTakeOptionalString:=Swift.String?#false->Swift.Int",
			"unmeasured: unmeasured: String parameter",
		},
		// g1mxCountPairs stood here as a Dictionary of Strings B3b did
		// not admit. B3d measured that collection and admits it, so the
		// refusal is gone by measurement rather than by weakening: what
		// B3b pins is that a String inside a container it has not
		// measured is refused, and the nested and optional cases below
		// its own name still carry that.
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
