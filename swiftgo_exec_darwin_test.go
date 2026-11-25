//go:build darwin && arm64

package swiftgo_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/tmc/swiftgo"
	"github.com/tmc/swiftgo/internal/fixture"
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

	// directSelf=true passes the receiver's value word directly in x20 (not its pointer).
	// Use a Swift class whose method takes the 1-word object pointer in x20.
	dir := t.TempDir()
	src := filepath.Join(dir, "directself.swift")
	if err := os.WriteFile(src, []byte(`
public final class DirectBox {
	public let value: Int
	public init(value: Int) { self.value = value }
	public func read() -> Int { return value }
}
public func makeDirectBox(_ v: Int) -> DirectBox { return DirectBox(value: v) }
`), 0o600); err != nil {
		t.Fatal(err)
	}
	built, err := fixture.BuildAs("directself", src)
	if err != nil {
		fixture.SkipOrFail(t, "build directself fixture: %v", err)
	}
	dLib, err := swiftgo.Open(filepath.Join(built, "libdirectself.dylib"))
	if err != nil {
		t.Fatalf("Open directself: %v", err)
	}
	defer dLib.Close()

	makeBoxPlan := swiftcall.Plan{
		Symbol: "directself.makeDirectBox(_:)",
		Args:   []swiftcall.ArgSpec{{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}},
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
	boxObj, err := dLib.CallDirectValue(makeBoxPlan, "$s10directself9DirectBoxCMa", 8, swiftgo.RawArg(swiftcall.Int(77)))
	if err != nil {
		t.Fatalf("CallDirectValue(makeDirectBox): %v", err)
	}
	defer boxObj.Close()

	readPlan := swiftcall.Plan{
		Symbol: "directself.DirectBox.read()",
		Self:   swiftcall.SelfPointer,
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
	res, err = dLib.CallScalar(readPlan, boxObj, true)
	if err != nil || int(res.R1) != 77 {
		t.Fatalf("CallScalar(DirectBox.read, directSelf=true) = (%d, %v), want (77, nil)", int(res.R1), err)
	}
}
