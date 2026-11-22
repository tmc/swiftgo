//go:build darwin && arm64

package swiftcall

import (
	"runtime"
	"strings"
	"testing"
	"unsafe"
)

// TestExecuteRejectsIncompletePlans is the executor gate: an incomplete or
// inconsistent call is rejected before any call is made. The executor
// validates the plan first, then the target address, then the argument count,
// then each value's kind, so a hole in any of these five shapes must fail
// with the executor's own error and never reach the trampoline.
func TestExecuteRejectsIncompletePlans(t *testing.T) {
	shapes := []struct {
		name string
		plan Plan
		fn   uintptr
		args []Arg
		want string
	}{
		{
			// The plan is incomplete: an argument names no register and no
			// stack slot, so Validate rejects it.
			name: "argument with no placement",
			plan: Plan{Symbol: "$sX", Args: []ArgSpec{{Kind: KindInt, Width: 8, Align: 8, Reg: -1, Stack: -1}}},
			fn:   1,
			args: []Arg{Int(7)},
			want: "exactly one of a register or a stack slot",
		},
		{
			// The plan is incomplete: no target symbol, so Validate
			// rejects it.
			name: "empty target symbol",
			plan: Plan{},
			fn:   1,
			args: nil,
			want: "no symbol",
		},
		{
			// The resolved target address is zero.
			name: "nil Swift target",
			plan: Plan{Symbol: "$sX", Result: ResultSpec{Kind: ResultInt, Reg: 0}},
			fn:   0,
			args: nil,
			want: "nil Swift target",
		},
		{
			// One placement but two values: the argument count must
			// match the plan exactly.
			name: "wrong argument count",
			plan: Plan{Symbol: "$sX", Args: []ArgSpec{regArg(KindInt, 0)},
				Result: ResultSpec{Kind: ResultInt, Reg: 0}},
			fn:   1,
			args: []Arg{Int(7), Int(8)},
			want: "2 argument values for 1 placements",
		},
		{
			// The value kind does not match the plan's placement kind.
			name: "wrong value kind",
			plan: Plan{Symbol: "$sX", Args: []ArgSpec{regArg(KindInt, 0)},
				Result: ResultSpec{Kind: ResultInt, Reg: 0}},
			fn:   1,
			args: []Arg{Float(1 << 40)},
			want: "value kind 1, plan kind 0",
		},
		{
			// IndirectResult requires a non-zero resultPtr.
			name: "nil indirect result buffer",
			plan: Plan{Symbol: "$sX", IndirectResult: true, Result: ResultSpec{Kind: ResultNone}},
			fn:   1,
			want: "indirect result buffer is nil",
		},
		{
			// SelfPointer requires a non-zero self.
			name: "nil pointer receiver",
			plan: Plan{Symbol: "$sX", Self: SelfPointer, Result: ResultSpec{Kind: ResultInt, Reg: 0}},
			fn:   1,
			want: "pointer receiver is nil",
		},
		{
			// SelfMetatype requires a non-zero self.
			name: "nil metatype receiver",
			plan: Plan{Symbol: "$sX", Self: SelfMetatype, Result: ResultSpec{Kind: ResultInt, Reg: 0}},
			fn:   1,
			want: "metatype receiver is nil",
		},
	}
	for _, tt := range shapes {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tt.plan.Execute(tt.fn, 0, 0, tt.args)
			if err == nil {
				t.Fatalf("Execute accepted an incomplete or inconsistent call")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("rejection %q does not mention %q", err, tt.want)
			}
		})
	}

	// ExecuteTypedError and BeginCoroutine share populateCallArgs and must
	// reject nil indirect result and nil self before entering Swift.
	typedPlan := Plan{
		Symbol:         "$sX",
		IndirectResult: true,
		ThrowKind:      ThrowTypedIndirect,
		ErrorSlot:      &ArgSpec{Kind: KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		Result:         ResultSpec{Kind: ResultNone},
	}
	if _, err := typedPlan.ExecuteTypedError(1, 0, 0, 1, nil); err == nil || !strings.Contains(err.Error(), "indirect result buffer is nil") {
		t.Fatalf("ExecuteTypedError nil resultPtr = %v, want indirect result buffer is nil", err)
	}
	coroPlan := Plan{
		Symbol:    "$sX",
		Self:      SelfPointer,
		Coroutine: true,
		Result:    ResultSpec{Kind: ResultInt, Reg: 1},
	}
	if _, err := coroPlan.BeginCoroutine(1, 0, nil); err == nil || !strings.Contains(err.Error(), "pointer receiver is nil") {
		t.Fatalf("BeginCoroutine nil self = %v, want pointer receiver is nil", err)
	}
}

// TestExecuteRoutesPlanAgainstFixture proves the executor is the plan's
// faithful interpreter against a real fixture image: a receiver method that
// reads self from x20, and a struct initializer that writes its result
// through x8. Each call goes through a plan, and the result must match the
// direct carrier call on the same arguments. This is the behavioral half of
// "the executor rejects incomplete plans": the other half (validation) is
// TestExecuteRejectsIncompletePlans, and the mutation half is the swiftgen
// teeth that corrupt the plan and require the differential to fail.
func TestExecuteRoutesPlanAgainstFixture(t *testing.T) {
	// AccS1 is a resilient struct with init(a:) and weighted(delta:)
	// returning a*10 + delta, so the weighted method must read its receiver
	// from x20 and the initializer must write the struct through x8.
	metaSym := getSymbol(t, libPath, "$s12swiftfixture5AccS1VMa")
	initSym := getSymbol(t, libPath, "$s12swiftfixture5AccS1V1aACSi_tcfC")
	methodSym := getSymbol(t, libPath, "$s12swiftfixture5AccS1V8weightedyS2iF")

	// The metadata accessor is a nullary call returning the metatype in x0.
	metaPlan := Plan{
		Symbol: "$s12swiftfixture5AccS1VMa",
		Result: ResultSpec{Kind: ResultInt, Reg: 0},
	}
	meta, err := metaPlan.Execute(metaSym, 0, 0, nil)
	if err != nil {
		t.Fatalf("metadata plan: %v", err)
	}
	metatype := meta.R1

	// The initializer plan carries the metatype in x20 (self) and the
	// result buffer in x8 (indirect).
	initPlan := Plan{
		Symbol:         "$s12swiftfixture5AccS1V1aACSi_tcfC",
		Self:           SelfMetatype,
		IndirectResult: true,
		Args:           []ArgSpec{regArg(KindInt, 0)},
		Result:         ResultSpec{Kind: ResultNone},
	}
	var buf [16]byte
	// The initializer writes through the address in x8, and the method reads
	// the same buffer through x20. The buffer is pinned so the two calls
	// address the same memory; a uintptr(unsafe.Pointer(&buf)) conversion
	// alone does not keep it anchored after its statement.
	var pinner runtime.Pinner
	pinner.Pin(&buf)
	defer pinner.Unpin()
	_, err = initPlan.Execute(initSym, metatype, uintptr(unsafe.Pointer(&buf)), []Arg{Int(10)})
	if err != nil {
		t.Fatalf("init plan: %v", err)
	}

	// The method plan reads self (the receiver) from x20 and returns a+b
	// in x0. The receiver address is the buffer the initializer wrote.
	methodPlan := Plan{
		Symbol: "$s12swiftfixture5AccS1V8weightedyS2iF",
		Self:   SelfPointer,
		Args:   []ArgSpec{regArg(KindInt, 0)},
		Result: ResultSpec{Kind: ResultInt, Reg: 0},
	}
	res, err := methodPlan.Execute(methodSym, uintptr(unsafe.Pointer(&buf)), 0, []Arg{Int(5)})
	if err != nil {
		t.Fatalf("method plan: %v", err)
	}
	if got := int(res.R1); got != 105 {
		t.Fatalf("weighted(5) through the plan = %d, want 105", got)
	}
	// The initializer wrote through an address a uintptr carried. A
	// uintptr(unsafe.Pointer(&buf)) conversion does not keep buf alive
	// after its statement, and the method call must read the same buffer
	// the initializer wrote, so buf stays live to the end of the test.
	runtime.KeepAlive(buf)

	// Sanity: the same receiver constructed by the direct carrier call
	// agrees, so the plan and the carrier are the same ABI.
	directMeta, _, _, _, err := Call(metaSym, 0, &[7]uintptr{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	var directBuf [16]byte
	_, _, _, _, err = CallIndirect(initSym, directMeta, uintptr(unsafe.Pointer(&directBuf)), &[7]uintptr{10}, 1)
	if err != nil {
		t.Fatal(err)
	}
	r1, _, _, _, err := Call(methodSym, uintptr(unsafe.Pointer(&directBuf)), &[7]uintptr{5}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got := int(r1); got != 105 {
		t.Fatalf("weighted(5) direct = %d, want 105", got)
	}
}
