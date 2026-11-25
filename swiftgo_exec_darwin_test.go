//go:build darwin && arm64

package swiftgo_test

import (
	"errors"
	"testing"

	"github.com/tmc/swiftgo"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftstring"
)

func TestCallArgExecutorsAndAvailability(t *testing.T) {
	// 1. MacOSAtLeast & ErrUnavailable.
	if !swiftgo.MacOSAtLeast(10, 0) {
		t.Fatal("MacOSAtLeast(10, 0) = false, want true")
	}
	if swiftgo.MacOSAtLeast(99, 0) {
		t.Fatal("MacOSAtLeast(99, 0) = true, want false")
	}
	if err := swiftcall.RequireMacOS("99.0"); !errors.Is(err, swiftgo.ErrUnavailable) {
		t.Fatalf("RequireMacOS(99.0) = %v, want ErrUnavailable", err)
	}

	// 2. DecodeStringResult.
	s, err := swiftstring.FromUTF8("hello-swiftgo-call")
	if err != nil {
		t.Fatalf("FromUTF8: %v", err)
	}
	gotStr, err := swiftgo.DecodeStringResult(uintptr(s.CountAndFlags), s.Object, true)
	if err != nil || gotStr != "hello-swiftgo-call" {
		t.Fatalf("DecodeStringResult = (%q, %v), want (%q, nil)", gotStr, err, "hello-swiftgo-call")
	}

	// 3. CallScalar, CallIndirectValue, CallValueOn, ValPtr, ValTakePtr rollback.
	lib, err := swiftgo.Open(buildFacadeFixture(t))
	if err != nil {
		t.Fatalf("swiftgo.Open: %v", err)
	}
	defer lib.Close()

	addPlan := swiftcall.Plan{
		Symbol: symAdd,
		Args: []swiftcall.ArgSpec{
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},
		},
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
	res, err := lib.CallScalar(addPlan, nil, false, swiftgo.RawArg(swiftcall.Int(19)), swiftgo.RawArg(swiftcall.Int(23)))
	if err != nil || int(res.R1) != 42 {
		t.Fatalf("CallScalar(add) = (%d, %v), want (42, nil)", int(res.R1), err)
	}

	boxInitPlan := swiftcall.Plan{
		Symbol:         symBoxInit,
		IndirectResult: true,
		Args: []swiftcall.ArgSpec{
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		},
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultNone},
	}
	boxA, err := lib.CallIndirectValue(boxInitPlan, symBoxMeta, swiftgo.RawArg(swiftcall.Int(15)))
	if err != nil {
		t.Fatalf("CallIndirectValue(boxA): %v", err)
	}
	defer boxA.Close()

	boxB, err := lib.CallIndirectValue(boxInitPlan, symBoxMeta, swiftgo.RawArg(swiftcall.Int(27)))
	if err != nil {
		t.Fatalf("CallIndirectValue(boxB): %v", err)
	}
	defer boxB.Close()

	combinePlan := swiftcall.Plan{
		Symbol: symCombine,
		Args: []swiftcall.ArgSpec{
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},
		},
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
	res, err = lib.CallScalar(combinePlan, nil, false, swiftgo.ValPtr(boxA), swiftgo.ValPtr(boxB))
	if err != nil || int(res.R1) != 42 {
		t.Fatalf("CallScalar(combine, ValPtr) = (%d, %v), want (42, nil)", int(res.R1), err)
	}

	// Pre-entry error with ValTakePtr rolls back cloned arg cleanly (no leak).
	if _, err := lib.CallScalar(combinePlan, nil, false, swiftgo.ValTakePtr(boxA), swiftgo.ValPtr(nil)); !errors.Is(err, swiftgo.ErrClosed) {
		t.Fatalf("CallScalar(ValTakePtr + nil) = %v, want ErrClosed", err)
	}

	// CallScalar on receiver self.
	boxAddPlan := swiftcall.Plan{
		Symbol: symBoxAdd,
		Self:   swiftcall.SelfPointer,
		Args: []swiftcall.ArgSpec{
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		},
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
	res, err = lib.CallScalar(boxAddPlan, boxA, false, swiftgo.RawArg(swiftcall.Int(7)))
	if err != nil || int(res.R1) != 22 {
		t.Fatalf("CallScalar(boxAdd on boxA) = (%d, %v), want (22, nil)", int(res.R1), err)
	}
}
