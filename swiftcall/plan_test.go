package swiftcall

import (
	"strings"
	"testing"
)

// regArg is an ArgSpec placed in register r.
func regArg(k Kind, r int) ArgSpec { return ArgSpec{Kind: k, Width: 8, Align: 8, Reg: r, Stack: -1} }

// stackArg is an ArgSpec placed in stack slot s.
func stackArg(k Kind, s int) ArgSpec { return ArgSpec{Kind: k, Width: 8, Align: 8, Reg: -1, Stack: s} }

// TestPlanValidateRejectsIncomplete pins the refusal rule: a plan with a
// missing required field, an unplaced argument, an out-of-range register or
// stack slot, a non-word stacked value, or an inconsistent result convention
// must be refused. Every row below is a plan the executor must reject before
// any call; a plan that reached the trampoline with one of these holes would
// be guessing an ABI fact it did not carry.
func TestPlanValidateRejectsIncomplete(t *testing.T) {
	base := Plan{
		Symbol: "$sX",
		Self:   SelfNone,
		Args:   []ArgSpec{regArg(KindInt, 0)},
		Result: ResultSpec{Kind: ResultInt, Reg: 0},
	}
	tests := []struct {
		name string
		plan Plan
		want string // substring of the refusal
	}{
		{"no symbol", Plan{}, "no symbol"},
		{"invalid self", func() Plan {
			p := base
			p.Self = SelfKind(99)
			return p
		}(), "self kind"},
		{"no width", func() Plan {
			p := base
			p.Args = []ArgSpec{{Kind: KindInt, Reg: 0, Stack: -1}}
			return p
		}(), "byte width"},
		{"no alignment", func() Plan {
			p := base
			p.Args = []ArgSpec{{Kind: KindInt, Width: 8, Reg: 0, Stack: -1}}
			return p
		}(), "byte alignment"},
		{"neither register nor stack", func() Plan {
			p := base
			p.Args = []ArgSpec{{Kind: KindInt, Width: 8, Align: 8, Reg: -1, Stack: -1}}
			return p
		}(), "exactly one"},
		{"both register and stack", func() Plan {
			p := base
			p.Args = []ArgSpec{{Kind: KindInt, Width: 8, Align: 8, Reg: 0, Stack: 0}}
			return p
		}(), "exactly one"},
		{"register out of range", func() Plan {
			p := base
			p.Args = []ArgSpec{regArg(KindInt, 8)}
			return p
		}(), "out of range"},
		{"stack out of range", func() Plan {
			p := base
			p.Args = []ArgSpec{stackArg(KindInt, 8)}
			return p
		}(), "out of range"},
		{"stacked value narrower than a word", func() Plan {
			p := base
			p.Args = []ArgSpec{{Kind: KindFloat, Width: 4, Align: 4, Reg: -1, Stack: 0, StackByte: 1}}
			return p
		}(), "aligned"},
		{"packed stack value outside the slot", func() Plan {
			p := base
			p.Args = []ArgSpec{{Kind: KindInt, Width: 2, Align: 2, Reg: -1, Stack: 7, StackByte: 7}}
			return p
		}(), "out of range"},
		{"multi-word count out of range", func() Plan {
			p := base
			p.Args = []ArgSpec{{Kind: KindInt, Width: 8, Align: 8, Reg: 6, Stack: -1, Count: 3}}
			return p
		}(), "out of range"},
		{"vector with a count", func() Plan {
			p := base
			p.Args = []ArgSpec{{Kind: KindVector, Width: 16, Align: 16, Reg: 0, Stack: -1, Count: 2}}
			return p
		}(), "one register"},
		{"stack byte offset on a register placement", func() Plan {
			p := base
			p.Args = []ArgSpec{{Kind: KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1, StackByte: 4}}
			return p
		}(), "stack byte offset"},
		{"invalid result kind", func() Plan {
			p := base
			p.Result = ResultSpec{Kind: ResultKind(99), Reg: 0}
			return p
		}(), "result kind"},
		{"indirect result with a register kind", func() Plan {
			p := base
			p.Result = ResultSpec{Kind: ResultInt, Reg: 0}
			p.IndirectResult = true
			return p
		}(), "indirect result"},
		{"result register out of range", func() Plan {
			p := base
			p.Result = ResultSpec{Kind: ResultInt, Reg: 4}
			return p
		}(), "out of range"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.plan.Validate()
			if err == nil {
				t.Fatalf("Validate accepted an incomplete plan")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("refusal %q does not mention %q", err, tt.want)
			}
		})
	}
}

// TestPlanValidateAcceptsComplete pins the other direction: the plans the
// generator builds for the accepted fixtures are all complete and must pass.
func TestPlanValidateAcceptsComplete(t *testing.T) {
	plans := []Plan{
		{Symbol: "scalar", Self: SelfNone,
			Args:   []ArgSpec{regArg(KindInt, 0), regArg(KindInt, 1)},
			Result: ResultSpec{Kind: ResultInt, Reg: 0}},
		{Symbol: "float", Self: SelfNone,
			Args:   []ArgSpec{regArg(KindFloat, 0), regArg(KindFloat, 1)},
			Result: ResultSpec{Kind: ResultFloat, Reg: 0}},
		{Symbol: "stack-double", Self: SelfNone,
			Args: []ArgSpec{
				regArg(KindFloat, 0), regArg(KindFloat, 1),
				regArg(KindFloat, 2), regArg(KindFloat, 3),
				regArg(KindFloat, 4), regArg(KindFloat, 5),
				regArg(KindFloat, 6), regArg(KindFloat, 7),
				stackArg(KindFloat, 0), stackArg(KindFloat, 1),
			},
			Result: ResultSpec{Kind: ResultFloat, Reg: 0}},
		{Symbol: "receiver-init", Self: SelfMetatype, IndirectResult: true,
			Args:   []ArgSpec{regArg(KindInt, 0)},
			Result: ResultSpec{Kind: ResultNone}},
		{Symbol: "receiver-method", Self: SelfPointer,
			Args:   []ArgSpec{regArg(KindInt, 0)},
			Result: ResultSpec{Kind: ResultInt, Reg: 0}},
		{Symbol: "class-init", Self: SelfMetatype,
			Result: ResultSpec{Kind: ResultInt, Reg: 0}},
	}
	for _, p := range plans {
		if err := p.Validate(); err != nil {
			t.Errorf("Validate(%s): %v", p.Symbol, err)
		}
	}
}

// TestPlanMarshalDeterministic is the serialization gate's unit half: the
// same plan marshals to the same bytes, and a plan rebuilt field for field
// marshals identically. The generator's determinism test (two fresh
// generations) covers the other half.
func TestPlanMarshalDeterministic(t *testing.T) {
	p := Plan{
		Symbol: "$sX",
		Self:   SelfPointer,
		Args: []ArgSpec{
			regArg(KindInt, 0),
			stackArg(KindFloat, 1),
		},
		Result: ResultSpec{Kind: ResultInt, Reg: 0},
	}
	first, err := p.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	second, err := p.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Fatalf("same plan marshaled to different bytes:\n%s\n%s", first, second)
	}
	rebuilt := p
	rebuilt.Args = append([]ArgSpec(nil), p.Args...)
	rebuiltBytes, err := rebuilt.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(rebuiltBytes) {
		t.Fatal("a field-for-field equal plan marshaled differently")
	}
}
