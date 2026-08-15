//go:build darwin

package swiftgen

import (
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
)

// TestB3cArrayPlan pins the placement B3c measured for an Array: one integer
// register whatever the element type, and one result register.
//
// The width is what this gate exists for. An Array is a pointer plus a count
// in Go and a single word in Swift, so an implementation that reserved two
// registers would still work on a one-argument signature and push every later
// argument out of place. g1mxThreeArrays is the case that says which: x0, x1,
// x2 rather than x0, x2, x4.
func TestB3cArrayPlan(t *testing.T) {
	res, _ := generate(t)
	plans := make(map[string]swiftcall.Plan)
	for _, p := range res.Plans {
		plans[p.Symbol] = p
	}

	word := func(reg int) swiftcall.ArgSpec {
		return swiftcall.ArgSpec{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: reg, Stack: -1, Count: 1}
	}
	oneWord := swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0, Count: 1}
	twoWords := swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0, Count: 2}
	oneDouble := swiftcall.ResultSpec{Kind: swiftcall.ResultFloat, Reg: 0, Count: 1}

	tests := []struct {
		name   string
		symbol string
		args   []swiftcall.ArgSpec
		result swiftcall.ResultSpec
	}{
		{
			name:   "Array argument, Int result",
			symbol: "$s12swiftfixture11g1mxSumIntsySiSaySiGF",
			args:   []swiftcall.ArgSpec{word(0)},
			result: oneWord,
		},
		{
			name:   "Array in and Array out",
			symbol: "$s12swiftfixture12g1mxEchoIntsySaySiGACF",
			args:   []swiftcall.ArgSpec{word(0)},
			result: oneWord,
		},
		{
			// The measurement that separates one word from two:
			// three Arrays fill x0, x1 and x2.
			name:   "three Arrays fill three registers",
			symbol: "$s12swiftfixture15g1mxThreeArraysySiSaySiG_A2CtF",
			args:   []swiftcall.ArgSpec{word(0), word(1), word(2)},
			result: oneWord,
		},
		{
			// The Array word is an integer whatever the element
			// type: an Array of Double does not travel in a v
			// register, and its Double result does.
			name:   "Array of Double, Double result",
			symbol: "$s12swiftfixture14b3cxSumDoublesySdSaySdGF",
			args:   []swiftcall.ArgSpec{word(0)},
			result: oneDouble,
		},
		{
			name:   "Array of Float in and out",
			symbol: "$s12swiftfixture15b3cxScaleFloatsySaySfGACF",
			args:   []swiftcall.ArgSpec{word(0)},
			result: oneWord,
		},
		{
			name:   "Array result with no Array argument",
			symbol: "$s12swiftfixture12makeIntArrayySaySiGSiF",
			args:   []swiftcall.ArgSpec{word(0)},
			result: oneWord,
		},
		{
			// A tuple result next to an Array argument, so the
			// one-word argument and a two-word result are pinned
			// apart.
			name:   "Array argument, tuple result",
			symbol: "$s12swiftfixture24swiftarrayxCountAndFirstySi_SitSaySiGF",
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

// TestB3cArrayElementMetadata pins the element mangled name each Array binding
// resolves its Builder from. The name decides which destroy witness runs over
// the buffer, so a wrong one releases every element with the wrong witness and
// nothing in a value round trip says so.
func TestB3cArrayElementMetadata(t *testing.T) {
	res, _ := generate(t)
	want := map[string]string{
		"G1mxSumInts":     "Si",
		"B3cxSumDoubles":  "Sd",
		"B3cxScaleFloats": "Sf",
	}
	got := make(map[string]string)
	for _, bind := range res.Bound {
		for _, s := range bind.ParamShapes {
			if s.kind == shapeArray {
				got[bind.GoName] = s.elemMangled
			}
		}
	}
	for name, mangled := range want {
		if got[name] != mangled {
			t.Errorf("%s element metadata = %q, want %q", name, got[name], mangled)
		}
	}
}

// TestB3cArrayRefusals pins the element types that stay refused, each by a
// reason that names the element rather than the Array. An Array is one word
// whatever it holds; what these refuse is the element, whose ownership or
// whose stride is not measured. A refusal deleted to widen acceptance shows up
// here.
func TestB3cArrayRefusals(t *testing.T) {
	res, _ := generate(t)
	reasons := make(map[string]string)
	for _, r := range res.Refused {
		reasons[r.Identity] = r.Reason
	}
	tests := []struct{ identity, want string }{
		{
			"swiftfixture..b3cxJoinLengths:=[Swift.String]#false->Swift.Int",
			"unmeasured: unmeasured: Array of String parameter",
		},
		{
			"swiftfixture..b3cxSumNested:=[[Swift.Int]]#false->Swift.Int",
			"unmeasured: unmeasured: Array of Array parameter",
		},
		{
			"swiftfixture..b3cxSumResilient:=[swiftfixture.ResilientPoint]#false->Swift.Int",
			"unmeasured: unmeasured: array of the nominal swiftfixture.ResilientPoint: its element stride is not part of its ABI",
		},
		{
			"swiftfixture..swiftarrayxEchoTrackers:=[swiftfixture.SwiftarrayxTracker]#false->[swiftfixture.SwiftarrayxTracker]",
			"unmeasured: unmeasured: array of the nominal swiftfixture.SwiftarrayxTracker: its element stride is not part of its ABI",
		},
		{
			// A frozen struct element is refused for the same
			// reason a resilient one is: the interface line does
			// not say which it is, and this is the layer that
			// reads the interface line. AccF2 is frozen and its
			// buffer layout was measured; admitting it needs the
			// generator's metadata to reach the classifier, which
			// is a later slice.
			"swiftfixture..g1mxArrayOfPairs:=[swiftfixture.AccF2]#false->Swift.Int",
			"unmeasured: unmeasured: array of the nominal swiftfixture.AccF2: its element stride is not part of its ABI",
		},
	}
	// A Dictionary shares the bracket sugar and is not an Array. B3d
	// measured Dictionary and dictionaryLookup is now bound, so the refusal
	// this gate used to name is gone; what has to stay true is that the
	// Array classifier does not claim the spelling. TestB3dHashedPlan owns
	// the Dictionary lowering itself.
	for _, spelling := range []string{
		"[Swift.Int : Swift.Int]",
		"[Swift.String : [Swift.Int]]",
	} {
		if elem, ok := arrayElement(spelling); ok {
			t.Errorf("arrayElement(%q) = %q, true; a Dictionary is not an Array", spelling, elem)
		}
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

// TestB3cArrayOwnershipIsEmitted pins the two releases the generated code owes.
// Every Array binding returns the right value whether or not it releases the
// buffer it built and the buffer Swift handed back, so the differential is
// blind to both; the emitted source is not.
func TestB3cArrayOwnershipIsEmitted(t *testing.T) {
	res, _ := generate(t)
	src := string(res.Files["swiftfixture.go"])
	if src == "" {
		t.Fatal("no generated source to read")
	}
	for _, want := range []string{
		// The argument built here is +0 guaranteed, so this frame frees it.
		"defer func() { _ = a0arr.Release() }()",
		// The result arrives at +1, so this frame owes a second release.
		"if err := ret.Release(); err != nil {",
		// The count comes from the buffer, through swiftarray.
		"func arrayReadInt(v swiftarray.Value) ([]int, error) {",
		"n, err := v.Count()",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("generated source does not contain %q", want)
		}
	}
}
