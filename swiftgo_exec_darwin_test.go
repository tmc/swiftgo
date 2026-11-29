//go:build darwin && arm64

package swiftgo_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"unsafe"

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

func TestCallRegressions(t *testing.T) {
	lib, err := swiftgo.Open(buildFacadeFixture(t))
	if err != nil {
		t.Fatalf("swiftgo.Open: %v", err)
	}
	defer lib.Close()

	// (a) Pre-entry error in Execute / ExecuteOn rolls back ValTakePtr clones.
	dir := t.TempDir()
	src := filepath.Join(dir, "callreg.swift")
	if err := os.WriteFile(src, []byte(`
public final class RefBox {
	public let value: Int
	public init(value: Int) { self.value = value }
	public func read() -> Int { return value }
}
public func makeRefBox(_ v: Int) -> RefBox { return RefBox(value: v) }
`), 0o600); err != nil {
		t.Fatal(err)
	}
	built, err := fixture.BuildAs("callreg", src)
	if err != nil {
		fixture.SkipOrFail(t, "build callreg fixture: %v", err)
	}
	rLib, err := swiftgo.Open(filepath.Join(built, "libcallreg.dylib"))
	if err != nil {
		t.Fatalf("Open callreg: %v", err)
	}
	defer rLib.Close()

	rLib2, err := swiftgo.Open(filepath.Join(built, "libcallreg.dylib"), swiftgo.WithIsolatedDomain())
	if err != nil {
		t.Fatalf("Open callreg #2: %v", err)
	}
	defer rLib2.Close()

	makeBoxPlan := swiftcall.Plan{
		Symbol: "callreg.makeRefBox(_:)",
		Args:   []swiftcall.ArgSpec{{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}},
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
	refObj, err := rLib.CallDirectValue(makeBoxPlan, "$s7callreg6RefBoxCMa", 8, swiftgo.RawArg(swiftcall.Int(5)))
	if err != nil {
		t.Fatalf("CallDirectValue(makeRefBox): %v", err)
	}
	defer refObj.Close()

	foreignObj, err := rLib2.CallDirectValue(makeBoxPlan, "$s7callreg6RefBoxCMa", 8, swiftgo.RawArg(swiftcall.Int(6)))
	if err != nil {
		t.Fatalf("CallDirectValue(foreign): %v", err)
	}
	defer foreignObj.Close()

	rt, err := rLib.Runtime()
	if err != nil {
		t.Fatalf("Runtime: %v", err)
	}
	var objWord uintptr
	if err := refObj.Borrow(func(p unsafe.Pointer) error {
		objWord = *(*uintptr)(p)
		return nil
	}); err != nil {
		t.Fatalf("Borrow refObj: %v", err)
	}
	beforeRC, err := rt.RetainCount(objWord)
	if err != nil {
		t.Fatalf("RetainCount before: %v", err)
	}

	// Pre-entry error: foreign self on ExecuteOn path must roll back ValTakePtr clone.
	readPlan := swiftcall.Plan{
		Symbol: "callreg.RefBox.read()",
		Self:   swiftcall.SelfPointer,
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
	if _, err := rLib.CallScalar(readPlan, foreignObj, false, swiftgo.ValTakePtr(refObj)); !errors.Is(err, swiftgo.ErrForeignLibrary) {
		t.Fatalf("CallScalar(foreign self + ValTakePtr) = %v, want ErrForeignLibrary", err)
	}
	// Pre-entry error: wrong arg count on Execute path must roll back ValTakePtr clone.
	if _, err := rLib.CallScalar(makeBoxPlan, nil, false, swiftgo.ValTakePtr(refObj), swiftgo.RawArg(swiftcall.Int(0))); err == nil {
		t.Fatal("CallScalar(wrong arg count) succeeded, want error")
	}
	afterRC, err := rt.RetainCount(objWord)
	if err != nil {
		t.Fatalf("RetainCount after: %v", err)
	}
	if afterRC != beforeRC {
		t.Fatalf("RetainCount leaked across pre-entry errors: before=%d after=%d", beforeRC, afterRC)
	}

	// (b) planCache keys structurally and validates distinct/invalid plans sharing a symbol.
	validAdd := swiftcall.Plan{
		Symbol: symAdd,
		Args: []swiftcall.ArgSpec{
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},
		},
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
	if res, err := lib.CallScalar(validAdd, nil, false, swiftgo.RawArg(swiftcall.Int(10)), swiftgo.RawArg(swiftcall.Int(32))); err != nil || int(res.R1) != 42 {
		t.Fatalf("CallScalar(validAdd) = (%d, %v), want (42, nil)", int(res.R1), err)
	}
	invalidSameSym := swiftcall.Plan{
		Symbol: symAdd,
		Args: []swiftcall.ArgSpec{
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 99, Stack: -1},
		},
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
	if _, err := lib.CallScalar(invalidSameSym, nil, false, swiftgo.RawArg(swiftcall.Int(1))); err == nil {
		t.Fatal("CallScalar(invalidSameSym) succeeded via stale cache hit, want validation error")
	}
	distinctSameSym := swiftcall.Plan{
		Symbol: symAdd,
		Args: []swiftcall.ArgSpec{
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		},
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
	if _, err := lib.CallScalar(distinctSameSym, nil, false, swiftgo.RawArg(swiftcall.Int(1)), swiftgo.RawArg(swiftcall.Int(2))); err == nil {
		t.Fatal("CallScalar(distinctSameSym with 2 args) succeeded via cache collision, want arg count mismatch")
	}

	// (c) Concurrent Value.Close() vs ValPtr borrow and aliased ValPtr arguments.
	boxInitPlan := swiftcall.Plan{
		Symbol:         symBoxInit,
		IndirectResult: true,
		Args:           []swiftcall.ArgSpec{{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}},
		Result:         swiftcall.ResultSpec{Kind: swiftcall.ResultNone},
	}
	combinePlan := swiftcall.Plan{
		Symbol: symCombine,
		Args: []swiftcall.ArgSpec{
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},
		},
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
	boxAlias, err := lib.CallIndirectValue(boxInitPlan, symBoxMeta, swiftgo.RawArg(swiftcall.Int(21)))
	if err != nil {
		t.Fatalf("CallIndirectValue(boxAlias): %v", err)
	}
	if res, err := lib.CallScalar(combinePlan, nil, false, swiftgo.ValPtr(boxAlias), swiftgo.ValPtr(boxAlias)); err != nil || int(res.R1) != 42 {
		t.Fatalf("CallScalar(combine aliased ValPtr) = (%d, %v), want (42, nil)", int(res.R1), err)
	}
	boxAlias.Close()

	for range 8 {
		v1, err := lib.CallIndirectValue(boxInitPlan, symBoxMeta, swiftgo.RawArg(swiftcall.Int(10)))
		if err != nil {
			t.Fatalf("CallIndirectValue(v1): %v", err)
		}
		v2, err := lib.CallIndirectValue(boxInitPlan, symBoxMeta, swiftgo.RawArg(swiftcall.Int(32)))
		if err != nil {
			v1.Close()
			t.Fatalf("CallIndirectValue(v2): %v", err)
		}
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			for range 20 {
				res, cerr := lib.CallScalar(combinePlan, nil, false, swiftgo.ValPtr(v1), swiftgo.ValPtr(v2))
				if cerr == nil && int(res.R1) != 42 {
					t.Errorf("concurrent combine = %d, want 42", int(res.R1))
					return
				}
				if cerr != nil && !errors.Is(cerr, swiftgo.ErrClosed) {
					t.Errorf("concurrent combine err = %v, want nil or ErrClosed", cerr)
					return
				}
			}
		}()
		go func() {
			defer wg.Done()
			_ = v1.Close()
		}()
		wg.Wait()
		_ = v2.Close()
	}

	// (d) Bounds validation on directBytes and CallDirectFloatValue width/count.
	if _, err := lib.CallDirectValue(validAdd, symBoxMeta, 33); err == nil || !strings.Contains(err.Error(), "32") {
		t.Fatalf("CallDirectValue(maxBytes=33) = %v, want >32 error", err)
	}
	if _, err := lib.CallValueOn(nil, false, validAdd, symBoxMeta, 64); err == nil || !strings.Contains(err.Error(), "32") {
		t.Fatalf("CallValueOn(directBytes=64) = %v, want >32 error", err)
	}
	for _, tc := range []struct {
		name  string
		width uintptr
		count uintptr
	}{
		{"width=0", 0, 1},
		{"width=2", 2, 1},
		{"width=16", 16, 1},
		{"count=0", 4, 0},
		{"count=5", 8, 5},
	} {
		t.Run("CallDirectFloatValue_"+tc.name, func(t *testing.T) {
			if _, err := lib.CallDirectFloatValue(validAdd, symBoxMeta, nil, false, tc.width, tc.count); err == nil {
				t.Fatalf("CallDirectFloatValue(width=%d, count=%d) succeeded, want error", tc.width, tc.count)
			}
		})
	}
}
