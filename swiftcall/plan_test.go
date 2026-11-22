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
			p.Args = []ArgSpec{stackArg(KindInt, numStackWords)}
			return p
		}(), "out of range"},
		{"stacked value narrower than a word", func() Plan {
			p := base
			p.Args = []ArgSpec{{Kind: KindFloat, Width: 4, Align: 4, Reg: -1, Stack: 0, StackByte: 1}}
			return p
		}(), "aligned"},
		{"packed stack value outside the slot", func() Plan {
			p := base
			p.Args = []ArgSpec{{Kind: KindInt, Width: 2, Align: 2, Reg: -1, Stack: numStackWords - 1, StackByte: 7}}
			return p
		}(), "out of range"},
		{"negative stack byte offset", func() Plan {
			p := base
			p.Args = []ArgSpec{{Kind: KindInt, Width: 1, Align: 1, Reg: -1, Stack: 1, StackByte: -1}}
			return p
		}(), "out of range"},
		{"stack byte offset >= 8", func() Plan {
			p := base
			p.Args = []ArgSpec{{Kind: KindInt, Width: 1, Align: 1, Reg: -1, Stack: 0, StackByte: 8}}
			return p
		}(), "out of range"},
		{"misaligned stacked vector", func() Plan {
			p := base
			p.Args = []ArgSpec{{Kind: KindVector, Width: 16, Align: 16, Reg: -1, Stack: 1, StackByte: 0}}
			return p
		}(), "16-aligned"},
		{"vector with wrong alignment", func() Plan {
			p := base
			p.Args = []ArgSpec{{Kind: KindVector, Width: 16, Align: 8, Reg: -1, Stack: 0}}
			return p
		}(), "alignment"},
		{"invalid integer width", func() Plan {
			p := base
			p.Args = []ArgSpec{{Kind: KindInt, Width: 3, Align: 3, Reg: -1, Stack: 0}}
			return p
		}(), "width"},
		{"invalid float width", func() Plan {
			p := base
			p.Args = []ArgSpec{{Kind: KindFloat, Width: 2, Align: 2, Reg: -1, Stack: 0}}
			return p
		}(), "width"},
		{"stacked multi-word overflows stack area", func() Plan {
			p := base
			p.Args = []ArgSpec{{Kind: KindInt, Width: 8, Align: 8, Reg: -1, Stack: numStackWords - 1, Count: 2}}
			return p
		}(), "out of range"},
		{"overlapping stacked arguments", func() Plan {
			p := base
			p.Args = []ArgSpec{
				{Kind: KindInt, Width: 4, Align: 4, Reg: -1, Stack: 0, StackByte: 0},
				{Kind: KindInt, Width: 2, Align: 2, Reg: -1, Stack: 0, StackByte: 2},
			}
			return p
		}(), "overlap"},
		{"overlapping stacked vector and word", func() Plan {
			p := base
			p.Args = []ArgSpec{
				{Kind: KindVector, Width: 16, Align: 16, Reg: -1, Stack: 0},
				{Kind: KindInt, Width: 8, Align: 8, Reg: -1, Stack: 1},
			}
			return p
		}(), "overlap"},
		{"colliding explicit integer registers", func() Plan {
			p := base
			p.Args = []ArgSpec{regArg(KindInt, 0), regArg(KindInt, 0)}
			return p
		}(), "already argument 0's"},
		{"colliding explicit float registers", func() Plan {
			p := base
			p.Args = []ArgSpec{regArg(KindFloat, 2), {Kind: KindVector, Width: 16, Align: 16, Reg: 2, Stack: -1}}
			return p
		}(), "already argument 0's"},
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
		{"invalid result ownership", func() Plan {
			p := base
			p.Result.Ownership = Ownership("bogus-ownership")
			return p
		}(), "invalid ownership"},
		{"invalid result cleanup", func() Plan {
			p := base
			p.Result.Cleanup = Cleanup("bogus-cleanup")
			return p
		}(), "invalid cleanup"},
		{"invalid result ownership on ResultNone", func() Plan {
			p := Plan{
				Symbol:         "$sX",
				IndirectResult: true,
				Result:         ResultSpec{Kind: ResultNone, Ownership: Ownership("bogus")},
			}
			return p
		}(), "invalid ownership"},
		{"invalid result cleanup on ResultNone", func() Plan {
			p := Plan{
				Symbol:         "$sX",
				IndirectResult: true,
				Result:         ResultSpec{Kind: ResultNone, Cleanup: Cleanup("bogus")},
			}
			return p
		}(), "invalid cleanup"},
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

// TestPlanValidateRejectsHiddenPlacements pins the hidden-argument refusals.
//
// Each row is a plan that validated clean before T1b and then made its call
// with a register holding the wrong value or nothing at all. That is the
// specification's section 3.2 shape: no fault, a plausible integer. The first
// row is the one the parent commit accepted — Hidden[0] and Args[0] both naming
// x0 — and it is the mechanical form of the "getting the count wrong shifts
// every argument" defect.
func TestPlanValidateRejectsHiddenPlacements(t *testing.T) {
	tests := []struct {
		name string
		plan Plan
		want string
	}{
		{"hidden collides with an argument", Plan{Symbol: "$sX",
			Args:   []ArgSpec{regArg(KindInt, 0)},
			Hidden: []ArgSpec{regArg(KindInt, 0)},
			Result: ResultSpec{Kind: ResultInt, Reg: 0}},
			"register x0 is already argument 0's"},
		{"hidden collides with a multi-word argument", Plan{Symbol: "$sX",
			Args:   []ArgSpec{{Kind: KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1, Count: 3}},
			Hidden: []ArgSpec{regArg(KindInt, 2)},
			Result: ResultSpec{Kind: ResultInt, Reg: 0}},
			"register x2 is already argument 0's"},
		{"two hidden arguments collide", Plan{Symbol: "$sX",
			Args:   []ArgSpec{regArg(KindInt, 0)},
			Hidden: []ArgSpec{regArg(KindInt, 1), regArg(KindInt, 1)},
			Result: ResultSpec{Kind: ResultInt, Reg: 0}},
			"register x1 is already hidden argument 0's"},
		{"hidden stack overlaps packed argument", Plan{Symbol: "$sX",
			Args:   []ArgSpec{{Kind: KindInt, Width: 1, Align: 1, Reg: -1, Stack: 0, StackByte: 7}},
			Hidden: []ArgSpec{stackArg(KindInt, 0)}}, "overlap argument 0"},
		{"hidden stack overlaps hidden argument", Plan{Symbol: "$sX",
			Hidden: []ArgSpec{stackArg(KindInt, 0), stackArg(KindInt, 0)}}, "overlap hidden argument 0"},
		{"hidden stack overlaps typed error", Plan{Symbol: "$sX",
			Hidden: []ArgSpec{stackArg(KindInt, 0)}, ThrowKind: ThrowTypedIndirect,
			ErrorSlot: new(stackArg(KindInt, 0))}, "overlap hidden argument 0"},
		{"hidden stack is misaligned", Plan{Symbol: "$sX",
			Hidden: []ArgSpec{{Kind: KindInt, Width: 8, Align: 8, Reg: -1, Stack: 0, StackByte: 1}}}, "not 8-aligned"},
		{"hidden stack exceeds carrier", Plan{Symbol: "$sX",
			Hidden: []ArgSpec{stackArg(KindInt, MaxStackBytes/8)}}, "out of range"},
		{"coroutine hidden stack", Plan{Symbol: "$sX", Coroutine: true,
			Hidden: []ArgSpec{stackArg(KindInt, 0)}}, "coroutine stack placements are unsupported"},
		{"hidden in a float register", Plan{Symbol: "$sX",
			Args:   []ArgSpec{regArg(KindInt, 0)},
			Hidden: []ArgSpec{regArg(KindFloat, 1)},
			Result: ResultSpec{Kind: ResultInt, Reg: 0}},
			"travels in an integer register"},
		{"hidden spanning two words", Plan{Symbol: "$sX",
			Args:   []ArgSpec{regArg(KindInt, 0)},
			Hidden: []ArgSpec{{Kind: KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1, Count: 2}},
			Result: ResultSpec{Kind: ResultInt, Reg: 0}},
			"a metadata or witness word is one"},
		{"hidden narrower than a register", Plan{Symbol: "$sX",
			Args:   []ArgSpec{regArg(KindInt, 0)},
			Hidden: []ArgSpec{{Kind: KindInt, Width: 4, Align: 4, Reg: 1, Stack: -1}},
			Result: ResultSpec{Kind: ResultInt, Reg: 0}},
			"a metadata or witness word is a whole register"},
		{"arguments and hidden together exceed the carrier", func() Plan {
			p := Plan{Symbol: "$sX", Result: ResultSpec{Kind: ResultInt, Reg: 0}}
			for i := 0; i < numIntRegisters; i++ {
				p.Args = append(p.Args, regArg(KindInt, i))
			}
			for i := 0; i < numFloatRegisters; i++ {
				p.Args = append(p.Args, regArg(KindFloat, i))
			}
			for i := 0; i < numStackWords; i++ {
				p.Args = append(p.Args, stackArg(KindInt, i))
			}
			p.Hidden = []ArgSpec{regArg(KindInt, 0)}
			return p
		}(), "exceed the carrier's"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.plan.Validate()
			if err == nil {
				t.Fatalf("Validate accepted a plan whose hidden arguments are unplaceable")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("refusal %q does not mention %q", err, tt.want)
			}
		})
	}
}

// TestPlanValidateAcceptsTrailingHidden is the other direction: the shape T1b
// builds — every explicit argument first, then one metadata word per type
// parameter continuing the same register counter — must validate.
func TestPlanValidateAcceptsTrailingHidden(t *testing.T) {
	p := Plan{Symbol: "$s12swiftfixture14t1bxLayoutCodeySix_q_tr0_lF",
		Args:   []ArgSpec{regArg(KindInt, 0), regArg(KindInt, 1)},
		Hidden: []ArgSpec{regArg(KindInt, 2), regArg(KindInt, 3)},
		Result: ResultSpec{Kind: ResultInt, Reg: 0}}
	if err := p.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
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
		{Symbol: "packed-subword-and-vector-spill", Self: SelfNone,
			Args: []ArgSpec{
				{Kind: KindInt, Width: 1, Align: 1, Reg: -1, Stack: 0, StackByte: 0},
				{Kind: KindInt, Width: 1, Align: 1, Reg: -1, Stack: 0, StackByte: 1},
				{Kind: KindInt, Width: 2, Align: 2, Reg: -1, Stack: 0, StackByte: 2},
				{Kind: KindFloat, Width: 4, Align: 4, Reg: -1, Stack: 0, StackByte: 4},
				{Kind: KindVector, Width: 16, Align: 16, Reg: -1, Stack: 2, StackByte: 0},
				stackArg(KindInt, 12),
			},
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

func TestPlanValidateCoroutinesAndTypedThrows(t *testing.T) {
	slot := func(a ArgSpec) *ArgSpec { return &a }

	valid := []Plan{
		{
			Symbol:    "$sCoroModify",
			Self:      SelfPointer,
			Coroutine: true,
			Result:    ResultSpec{Kind: ResultInt, Reg: 1},
		},
		{
			Symbol:    "$sCoroSubscript",
			Self:      SelfPointer,
			Coroutine: true,
			Args:      []ArgSpec{regArg(KindInt, 1)},
			Result:    ResultSpec{Kind: ResultInt, Reg: 1},
		},
		{
			Symbol:    "$sCoroReadFloat",
			Self:      SelfPointer,
			Coroutine: true,
			Result:    ResultSpec{Kind: ResultFloat, Reg: 0},
		},
		{
			Symbol:    "$sTypedDirect",
			Args:      []ArgSpec{regArg(KindInt, 0)},
			Result:    ResultSpec{Kind: ResultInt, Reg: 0},
			ThrowKind: ThrowTypedDirect,
		},
		{
			Symbol:    "$sTypedIndirectReg",
			Args:      []ArgSpec{regArg(KindInt, 0)},
			Result:    ResultSpec{Kind: ResultInt, Reg: 0},
			ThrowKind: ThrowTypedIndirect,
			ErrorSlot: slot(regArg(KindInt, 1)),
		},
		{
			Symbol:    "$sTypedIndirectStack",
			Self:      SelfPointer,
			Args:      []ArgSpec{regArg(KindInt, 0), regArg(KindInt, 1), regArg(KindInt, 2), regArg(KindInt, 3), regArg(KindInt, 4), regArg(KindInt, 5), regArg(KindInt, 6), regArg(KindInt, 7)},
			Result:    ResultSpec{Kind: ResultInt, Reg: 0},
			ThrowKind: ThrowTypedIndirect,
			ErrorSlot: slot(stackArg(KindInt, 0)),
		},
	}
	for _, p := range valid {
		if err := p.Validate(); err != nil {
			t.Errorf("Validate(%s): unexpected error: %v", p.Symbol, err)
		}
		if _, err := p.MarshalJSON(); err != nil {
			t.Errorf("MarshalJSON(%s): %v", p.Symbol, err)
		}
	}

	invalid := []struct {
		name string
		plan Plan
		want string
	}{
		{
			name: "coroutine arg in x0",
			plan: Plan{Symbol: "$sC", Coroutine: true, Args: []ArgSpec{regArg(KindInt, 0)}, Result: ResultSpec{Kind: ResultInt, Reg: 1}},
			want: "coroutine buffer",
		},
		{
			name: "coroutine hidden in x0",
			plan: Plan{Symbol: "$sC", Coroutine: true, Hidden: []ArgSpec{regArg(KindInt, 0)}, Result: ResultSpec{Kind: ResultInt, Reg: 1}},
			want: "coroutine buffer",
		},
		{
			name: "coroutine integer result in x0",
			plan: Plan{Symbol: "$sC", Coroutine: true, Result: ResultSpec{Kind: ResultInt, Reg: 0}},
			want: "resume function",
		},
		{
			name: "coroutine with indirect result",
			plan: Plan{Symbol: "$sC", Coroutine: true, IndirectResult: true},
			want: "indirect result",
		},
		{
			name: "coroutine with throws",
			plan: Plan{Symbol: "$sC", Coroutine: true, Throws: true},
			want: "cannot throw",
		},
		{
			name: "invalid throw kind",
			plan: Plan{Symbol: "$sT", ThrowKind: ThrowKind(99)},
			want: "throw kind",
		},
		{
			name: "indirect typed throw missing ErrorSlot",
			plan: Plan{Symbol: "$sT", ThrowKind: ThrowTypedIndirect},
			want: "ErrorSlot",
		},
		{
			name: "direct typed throw with ErrorSlot",
			plan: Plan{Symbol: "$sT", ThrowKind: ThrowTypedDirect, ErrorSlot: slot(regArg(KindInt, 1))},
			want: "ThrowTypedIndirect",
		},
		{
			name: "error slot in float register",
			plan: Plan{Symbol: "$sT", ThrowKind: ThrowTypedIndirect, ErrorSlot: slot(regArg(KindFloat, 0))},
			want: "integer pointer",
		},
		{
			name: "error slot sub-word width",
			plan: Plan{Symbol: "$sT", ThrowKind: ThrowTypedIndirect, ErrorSlot: slot(ArgSpec{Kind: KindInt, Width: 4, Align: 4, Reg: 1, Stack: -1})},
			want: "whole word",
		},
		{
			name: "error slot collides with explicit arg reg",
			plan: Plan{Symbol: "$sT", Args: []ArgSpec{regArg(KindInt, 0)}, ThrowKind: ThrowTypedIndirect, ErrorSlot: slot(regArg(KindInt, 0))},
			want: "already argument 0's",
		},
		{
			name: "error slot collides with hidden arg reg",
			plan: Plan{Symbol: "$sT", Hidden: []ArgSpec{regArg(KindInt, 1)}, ThrowKind: ThrowTypedIndirect, ErrorSlot: slot(regArg(KindInt, 1))},
			want: "already hidden argument 0's",
		},
		{
			name: "error slot overlaps stack arg",
			plan: Plan{Symbol: "$sT", Args: []ArgSpec{stackArg(KindInt, 0)}, ThrowKind: ThrowTypedIndirect, ErrorSlot: slot(stackArg(KindInt, 0))},
			want: "overlap",
		},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.plan.Validate()
			if err == nil {
				t.Fatalf("Validate accepted invalid plan")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %q does not mention %q", err, tc.want)
			}
		})
	}
}
