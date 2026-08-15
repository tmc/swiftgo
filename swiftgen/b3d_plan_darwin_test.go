//go:build darwin

package swiftgen

import (
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
)

// TestB3dHashedPlan pins the placement B3d measured for Swift's two hashed
// collections: one integer register each, whatever the key, element and value
// types are.
//
// One register is invisible in a one-argument signature, since the collection
// starts at register 0 either way. It shows up only where a following argument
// has to stay put, which is what b3dxMixPairs and b3dxMixSet pin: x0, x1, x2.
// The same measurement is what says a Dictionary is not a String — a String in
// that middle position pushes the trailing Int to x3.
func TestB3dHashedPlan(t *testing.T) {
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
	oneWord := swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0, Count: 1}
	twoWords := swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0, Count: 2}

	tests := []struct {
		name   string
		symbol string
		args   []swiftcall.ArgSpec
		result swiftcall.ResultSpec
	}{
		{
			name:   "Dictionary argument, Int result",
			symbol: "$s12swiftfixture14b3dxCountPairsySiSDySSSiGF",
			args:   []swiftcall.ArgSpec{word(0)},
			result: oneWord,
		},
		{
			name:   "Set argument, Int result",
			symbol: "$s12swiftfixture12b3dxCountSetySiShySiGF",
			args:   []swiftcall.ArgSpec{word(0)},
			result: oneWord,
		},
		{
			// The measurement that separates one word from two: b
			// travels in x2, not x3, because the Dictionary spent
			// exactly one register.
			name:   "Dictionary between two Ints",
			symbol: "$s12swiftfixture12b3dxMixPairsyS2i_SDySSSiGSitF",
			args:   []swiftcall.ArgSpec{word(0), word(1), word(2)},
			result: oneWord,
		},
		{
			name:   "Set between two Ints",
			symbol: "$s12swiftfixture10b3dxMixSetyS2i_ShySiGSitF",
			args:   []swiftcall.ArgSpec{word(0), word(1), word(2)},
			result: oneWord,
		},
		{
			// A Dictionary and a String in one signature: one word
			// then two, so the trailing Int lands in x3.
			name:   "Dictionary, String and Int",
			symbol: "$s12swiftfixture15b3dxUpsertCountySiSDySSSiG_SSSitF",
			args:   []swiftcall.ArgSpec{word(0), pair(1), word(3)},
			result: oneWord,
		},
		{
			name:   "Dictionary and String in, String out",
			symbol: "$s12swiftfixture14b3dxTextForKeyySSSDyS2SG_SStF",
			args:   []swiftcall.ArgSpec{word(0), pair(1)},
			result: twoWords,
		},
		{
			name:   "Int keys and Double values are still one word",
			symbol: "$s12swiftfixture17b3dxCountIntPairsySiSDySiSdGF",
			args:   []swiftcall.ArgSpec{word(0)},
			result: oneWord,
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

// TestB3dHashedRefusals pins the hashed spellings that stay refused. What B3d
// measured is a Dictionary or a Set of the key, element and value types
// swifthashed can build, in argument position. A Double key is Hashable and
// unmeasured, a nested collection cannot be built, an optional of a
// bridge-object word has a tag placement of its own, and a returned collection
// would have to be read out of native storage. A refusal deleted to widen
// acceptance shows up here.
func TestB3dHashedRefusals(t *testing.T) {
	res, _ := generate(t)
	reasons := make(map[string]string)
	for _, r := range res.Refused {
		reasons[r.Identity] = r.Reason
	}
	tests := []struct {
		identity string
		want     string
	}{
		{
			"swiftfixture..b3dxTakeDoubleKeys:=[Swift.Double : Swift.Int]#false->Swift.Int",
			`parameter 0 has type "[Swift.Double : Swift.Int]": dictionary key Swift.Double is not a measured key; Int and String are`,
		},
		{
			"swiftfixture..b3dxTakeNestedPairs:=[Swift.String : [Swift.String : Swift.Int]]#false->Swift.Int",
			"unmeasured: unmeasured: String parameter",
		},
		{
			"swiftfixture..b3dxTakeOptionalPairs:=[Swift.String : Swift.Int]?#false->Swift.Int",
			"unmeasured: unmeasured: String parameter",
		},
		{
			"swiftfixture..b3dxEchoPairs:=[Swift.String : Swift.Int]#false->[Swift.String : Swift.Int]",
			"result type [Swift.String : Swift.Int] is a hashed collection; reading one back means decoding native storage whose bucket order comes from the per-process hash seed",
		},
		{
			"swiftfixture..b3dxEchoSet:=Swift.Set<Swift.Int>#false->Swift.Set<Swift.Int>",
			"result type Swift.Set<Swift.Int> is a hashed collection; reading one back means decoding native storage whose bucket order comes from the per-process hash seed",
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

// TestB3dDifferentialIsOrderFree is the gate against the hazard this slice is
// most exposed to. Swift's Hasher is seeded per process, so a differential
// case whose expected value is a rendering of a Dictionary or a Set passes on
// the run that produced it and fails on the next one for no reason anybody can
// see. Nothing here sets SWIFT_DETERMINISTIC_HASHING to make that go away:
// that would stabilise the comparison by changing the thing measured.
//
// Two facts keep the differential order-free, and both are asserted rather
// than intended. No bound declaration returns a hashed collection, so no
// generated case ever renders one; and no generated case names a hashed value
// on the Go side outside the map and slice literals it builds an argument
// from.
func TestB3dDifferentialIsOrderFree(t *testing.T) {
	res, _ := generate(t)

	hashed := 0
	for _, bind := range res.Bound {
		if bind.ResultShape.kind == shapeDictionary || bind.ResultShape.kind == shapeSet {
			t.Errorf("%s returns a hashed collection, whose rendering depends on the per-process hash seed", bind.GoName)
		}
		for _, s := range bind.ParamShapes {
			if s.kind == shapeDictionary || s.kind == shapeSet {
				hashed++
			}
		}
	}
	// A gate that passes because nothing reached it is not a gate.
	if hashed == 0 {
		t.Fatal("no binding takes a hashed collection, so this gate checked nothing")
	}

	for _, bind := range res.Bound {
		if !bindingUsesHashed(bind) {
			continue
		}
		for row := 0; row < sampleRows; row++ {
			swiftArgs, _ := sampleArgs(bind, row)
			if strings.Contains(swiftArgs, "Dictionary(") || strings.Contains(swiftArgs, "Set(") {
				t.Errorf("%s row %d builds a collection through an initializer rather than a literal: %s", bind.SwiftName, row, swiftArgs)
			}
		}
	}
}

// TestB3dSetSamplesRepeatAnElement requires the generated differential to ask
// Swift what an equal element does to a Set. A row of distinct elements alone
// passes against a lowering that appends rather than inserts, which is the
// wrong implementation this slice is named for.
func TestB3dSetSamplesRepeatAnElement(t *testing.T) {
	res, _ := generate(t)
	rows := 0
	for _, bind := range res.Bound {
		for i, s := range bind.ParamShapes {
			if s.kind != shapeSet {
				continue
			}
			for row := 0; row < sampleRows; row++ {
				swift, _ := sampleShape(s, row, i)
				elems := strings.Split(strings.Trim(swift, "[]"), ", ")
				if len(elems) < 2 {
					continue // the empty row
				}
				if elems[0] != elems[len(elems)-1] {
					t.Errorf("%s parameter %d row %d is %s, which repeats no element", bind.SwiftName, i, row, swift)
					continue
				}
				rows++
			}
		}
	}
	if rows == 0 {
		t.Fatal("no Set sample row repeats an element, so this gate checked nothing")
	}
}
