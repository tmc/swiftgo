//go:build darwin && arm64

package swiftgo_test

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo"
	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftcall"
)

const companionShim1Source = `
import Foundation

public func shimDouble(_ x: Int) -> Int {
	return x * 2
}

public func sharedTag() -> Int {
	return 101
}

public func ainuCodeIdentifier() -> String {
	return Locale.LanguageCode.ainu.identifier
}
`

const companionShim2Source = `
public func shimTriple(_ x: Int) -> Int {
	return x * 3
}

public func sharedTag() -> Int {
	return 202
}
`

func buildCompanionDylib(t *testing.T, module, src string) string {
	t.Helper()
	dir := t.TempDir()
	srcPath := filepath.Join(dir, module+".swift")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write %s: %v", module, err)
	}
	built, err := fixture.BuildAs(module, srcPath)
	if err != nil {
		fixture.SkipOrFail(t, "build %s: %v", module, err)
	}
	return filepath.Join(built, "lib"+module+".dylib")
}

func TestWithCompanionImage(t *testing.T) {
	primaryPath := buildFacadeFixture(t)
	shim1Path := buildCompanionDylib(t, "CompanionShim1", companionShim1Source)
	shim2Path := buildCompanionDylib(t, "CompanionShim2", companionShim2Source)

	lib, err := swiftgo.Open(
		primaryPath,
		swiftgo.WithCompanionImage(shim1Path),
		swiftgo.WithCompanionImage(shim2Path),
	)
	if err != nil {
		t.Fatalf("swiftgo.Open with companions: %v", err)
	}
	defer lib.Close()

	// 1. Resolve & execute across primary, shim1, and shim2 via one Library.
	addPlan := swiftcall.Plan{
		Symbol: symAdd,
		Args: []swiftcall.ArgSpec{
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},
		},
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
	doublePlan := swiftcall.Plan{
		Symbol: "CompanionShim1.shimDouble(_:)",
		Args: []swiftcall.ArgSpec{
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		},
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
	triplePlan := swiftcall.Plan{
		Symbol: "CompanionShim2.shimTriple(_:)",
		Args: []swiftcall.ArgSpec{
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		},
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}

	rAdd, err := lib.CallScalar(addPlan, nil, false, swiftgo.RawArg(swiftcall.Int(10)), swiftgo.RawArg(swiftcall.Int(11)))
	if err != nil || int(rAdd.R1) != 21 {
		t.Fatalf("primary add = (%d, %v), want (21, nil)", int(rAdd.R1), err)
	}
	rDouble, err := lib.CallScalar(doublePlan, nil, false, swiftgo.RawArg(swiftcall.Int(21)))
	if err != nil || int(rDouble.R1) != 42 {
		t.Fatalf("companion1 shimDouble = (%d, %v), want (42, nil)", int(rDouble.R1), err)
	}
	rTriple, err := lib.CallScalar(triplePlan, nil, false, swiftgo.RawArg(swiftcall.Int(14)))
	if err != nil || int(rTriple.R1) != 42 {
		t.Fatalf("companion2 shimTriple = (%d, %v), want (42, nil)", int(rTriple.R1), err)
	}

	// 2. Option order precedence: shim1 appears before shim2 for identical mangled symbol.
	tagPlan1 := swiftcall.Plan{
		Symbol: "CompanionShim1.sharedTag()",
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
	tagPlan2 := swiftcall.Plan{
		Symbol: "CompanionShim2.sharedTag()",
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
	rTag1, err := lib.CallScalar(tagPlan1, nil, false)
	if err != nil || int(rTag1.R1) != 101 {
		t.Fatalf("shim1 sharedTag = (%d, %v), want (101, nil)", int(rTag1.R1), err)
	}
	rTag2, err := lib.CallScalar(tagPlan2, nil, false)
	if err != nil || int(rTag2.R1) != 202 {
		t.Fatalf("shim2 sharedTag = (%d, %v), want (202, nil)", int(rTag2.R1), err)
	}

	// 3. Real Apple AEIC wrapper (Foundation Locale.LanguageCode.ainu) resolved via companion.
	ainuPlan := swiftcall.Plan{
		Symbol: "CompanionShim1.ainuCodeIdentifier()",
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0, Count: 2},
	}
	rAinu, err := lib.CallScalar(ainuPlan, nil, false)
	if err != nil {
		t.Fatalf("CallScalar(ainuCodeIdentifier): %v", err)
	}
	gotAinu, err := swiftgo.DecodeStringResult(rAinu.R1, rAinu.R2, true)
	if err != nil || gotAinu != "ain" {
		t.Fatalf("ainuCodeIdentifier = (%q, %v), want (%q, nil)", gotAinu, err, "ain")
	}

	// 4. Shared Library ownership domain: a Value created on lib works with companion BoundPlans.
	intType, err := lib.TypeByMangledName("Si")
	if err != nil {
		t.Fatalf("TypeByMangledName(Si): %v", err)
	}
	val, err := lib.NewValue(intType, func(dst unsafe.Pointer) error {
		*(*int64)(dst) = 21
		return nil
	})
	if err != nil {
		t.Fatalf("NewValue: %v", err)
	}
	defer val.Close()

	resDirect, err := lib.CallScalar(doublePlan, nil, false, swiftgo.ValDirect(val))
	if err != nil || int(resDirect.R1) != 42 {
		t.Fatalf("CallScalar(shimDouble, ValDirect) = (%d, %v), want (42, nil)", int(resDirect.R1), err)
	}

	// 5. Concurrent calls across primary + companions under -race.
	bpDouble, err := lib.Bind(doublePlan)
	if err != nil {
		t.Fatalf("Bind(shimDouble): %v", err)
	}
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			r, err := bpDouble.Execute(0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(n))})
			if err != nil || int(r.R1) != n*2 {
				t.Errorf("concurrent shimDouble(%d) = (%d, %v), want (%d, nil)", n, int(r.R1), err, n*2)
			}
		}(i + 1)
	}
	wg.Wait()

	// 6. Close invalidates companion BoundPlans with ErrClosed.
	if err := lib.Close(); err != nil {
		t.Fatalf("lib.Close: %v", err)
	}
	if _, err := bpDouble.Execute(0, 0, []swiftcall.Arg{swiftcall.Int(1)}); !errors.Is(err, swiftgo.ErrClosed) {
		t.Fatalf("closed companion BoundPlan.Execute err = %v, want ErrClosed", err)
	}
}

func TestAttachCompanionImage(t *testing.T) {
	primaryPath := buildFacadeFixture(t)
	shim1Path := buildCompanionDylib(t, "CompanionShim1", companionShim1Source)
	shim2Path := buildCompanionDylib(t, "CompanionShim2", companionShim2Source)

	lib, err := swiftgo.Open(primaryPath)
	if err != nil {
		t.Fatalf("swiftgo.Open: %v", err)
	}
	defer lib.Close()

	// Empty path fails closed.
	if err := lib.AttachCompanionImage(""); err == nil {
		t.Fatal("AttachCompanionImage(\"\") succeeded, want error")
	}

	// Attaching primary path is a no-op.
	if err := lib.AttachCompanionImage(primaryPath); err != nil {
		t.Fatalf("AttachCompanionImage(primaryPath): %v", err)
	}

	// Warm unmangled lookup on primary before attaching companions.
	if _, err := lib.Resolve("facadetest.add(_:_:)"); err != nil {
		t.Fatalf("Resolve primary unmangled: %v", err)
	}

	// Attach shim1 dynamically, then verify idempotency and unmangled resolution.
	if err := lib.AttachCompanionImage(shim1Path); err != nil {
		t.Fatalf("AttachCompanionImage(shim1): %v", err)
	}
	if err := lib.AttachCompanionImage(shim1Path); err != nil {
		t.Fatalf("idempotent AttachCompanionImage(shim1): %v", err)
	}

	doublePlan := swiftcall.Plan{
		Symbol: "CompanionShim1.shimDouble(_:)",
		Args: []swiftcall.ArgSpec{
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		},
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
	rDouble, err := lib.CallScalar(doublePlan, nil, false, swiftgo.RawArg(swiftcall.Int(21)))
	if err != nil || int(rDouble.R1) != 42 {
		t.Fatalf("CallScalar(shimDouble) after attach = (%d, %v), want (42, nil)", int(rDouble.R1), err)
	}

	// Concurrent attach of shim2 + concurrent resolve/execute under -race.
	triplePlan := swiftcall.Plan{
		Symbol: "CompanionShim2.shimTriple(_:)",
		Args: []swiftcall.ArgSpec{
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		},
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			if err := lib.AttachCompanionImage(shim2Path); err != nil {
				t.Errorf("concurrent AttachCompanionImage(shim2): %v", err)
				return
			}
			r, err := lib.CallScalar(triplePlan, nil, false, swiftgo.RawArg(swiftcall.Int(uintptr(n))))
			if err != nil || int(r.R1) != n*3 {
				t.Errorf("concurrent shimTriple(%d) = (%d, %v), want (%d, nil)", n, int(r.R1), err, n*3)
			}
		}(i + 1)
	}
	wg.Wait()

	// Closed library rejects AttachCompanionImage with ErrClosed.
	if err := lib.Close(); err != nil {
		t.Fatalf("lib.Close: %v", err)
	}
	if err := lib.AttachCompanionImage(shim1Path); !errors.Is(err, swiftgo.ErrClosed) {
		t.Fatalf("closed AttachCompanionImage err = %v, want ErrClosed", err)
	}
}

func TestWithCompanionBytes(t *testing.T) {
	primaryPath := buildFacadeFixture(t)
	shim1Path := buildCompanionDylib(t, "CompanionShim1", companionShim1Source)
	shim1Bytes, err := os.ReadFile(shim1Path)
	if err != nil {
		t.Fatalf("ReadFile(%s): %v", shim1Path, err)
	}

	lib, err := swiftgo.Open(
		primaryPath,
		swiftgo.WithCompanionBytes("shim1.dylib", shim1Bytes),
		swiftgo.WithCompanionBytes("shim1.dylib", shim1Bytes), // idempotent duplicate
	)
	if err != nil {
		t.Fatalf("swiftgo.Open with companion bytes: %v", err)
	}
	defer lib.Close()

	doublePlan := swiftcall.Plan{
		Symbol: "CompanionShim1.shimDouble(_:)",
		Args: []swiftcall.ArgSpec{
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		},
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}

	rDouble, err := lib.CallScalar(doublePlan, nil, false, swiftgo.RawArg(swiftcall.Int(21)))
	if err != nil || int(rDouble.R1) != 42 {
		t.Fatalf("CallScalar(shimDouble) = (%d, %v), want (42, nil)", int(rDouble.R1), err)
	}

	// Shared Library ownership domain: a Value created on lib works with companion bytes BoundPlans.
	intType, err := lib.TypeByMangledName("Si")
	if err != nil {
		t.Fatalf("TypeByMangledName(Si): %v", err)
	}
	val, err := lib.NewValue(intType, func(dst unsafe.Pointer) error {
		*(*int64)(dst) = 21
		return nil
	})
	if err != nil {
		t.Fatalf("NewValue: %v", err)
	}
	defer val.Close()

	resDirect, err := lib.CallScalar(doublePlan, nil, false, swiftgo.ValDirect(val))
	if err != nil || int(resDirect.R1) != 42 {
		t.Fatalf("CallScalar(shimDouble, ValDirect) = (%d, %v), want (42, nil)", int(resDirect.R1), err)
	}

	// Idempotent re-attach via AttachCompanionBytes.
	if err := lib.AttachCompanionBytes("shim1.dylib", shim1Bytes); err != nil {
		t.Fatalf("idempotent AttachCompanionBytes: %v", err)
	}
}

func TestAttachCompanionBytes(t *testing.T) {
	primaryPath := buildFacadeFixture(t)
	shim1Path := buildCompanionDylib(t, "CompanionShim1", companionShim1Source)
	shim2Path := buildCompanionDylib(t, "CompanionShim2", companionShim2Source)

	shim1Bytes, err := os.ReadFile(shim1Path)
	if err != nil {
		t.Fatalf("ReadFile(%s): %v", shim1Path, err)
	}
	shim2Bytes, err := os.ReadFile(shim2Path)
	if err != nil {
		t.Fatalf("ReadFile(%s): %v", shim2Path, err)
	}

	lib, err := swiftgo.Open(primaryPath)
	if err != nil {
		t.Fatalf("swiftgo.Open: %v", err)
	}
	defer lib.Close()

	// Empty bytes fail closed on an open library.
	if err := lib.AttachCompanionBytes("shim1.dylib", nil); err == nil {
		t.Fatal("AttachCompanionBytes(nil) succeeded, want error")
	}

	// Attach shim1 bytes dynamically, then verify idempotent re-attach and execution.
	if err := lib.AttachCompanionBytes("shim1.dylib", shim1Bytes); err != nil {
		t.Fatalf("AttachCompanionBytes(shim1): %v", err)
	}
	if err := lib.AttachCompanionBytes("shim1.dylib", shim1Bytes); err != nil {
		t.Fatalf("idempotent AttachCompanionBytes(shim1): %v", err)
	}

	doublePlan := swiftcall.Plan{
		Symbol: "CompanionShim1.shimDouble(_:)",
		Args: []swiftcall.ArgSpec{
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		},
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
	rDouble, err := lib.CallScalar(doublePlan, nil, false, swiftgo.RawArg(swiftcall.Int(21)))
	if err != nil || int(rDouble.R1) != 42 {
		t.Fatalf("CallScalar(shimDouble) after AttachCompanionBytes = (%d, %v), want (42, nil)", int(rDouble.R1), err)
	}

	// Shared Library ownership domain with dynamically attached companion bytes.
	intType, err := lib.TypeByMangledName("Si")
	if err != nil {
		t.Fatalf("TypeByMangledName(Si): %v", err)
	}
	val, err := lib.NewValue(intType, func(dst unsafe.Pointer) error {
		*(*int64)(dst) = 15
		return nil
	})
	if err != nil {
		t.Fatalf("NewValue: %v", err)
	}
	defer val.Close()

	resDirect, err := lib.CallScalar(doublePlan, nil, false, swiftgo.ValDirect(val))
	if err != nil || int(resDirect.R1) != 30 {
		t.Fatalf("CallScalar(shimDouble, ValDirect) = (%d, %v), want (30, nil)", int(resDirect.R1), err)
	}

	// 8-goroutine concurrent AttachCompanionBytes + resolve/execute under -race.
	triplePlan := swiftcall.Plan{
		Symbol: "CompanionShim2.shimTriple(_:)",
		Args: []swiftcall.ArgSpec{
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
		},
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			if err := lib.AttachCompanionBytes("shim2.dylib", shim2Bytes); err != nil {
				t.Errorf("concurrent AttachCompanionBytes(shim2): %v", err)
				return
			}
			r, err := lib.CallScalar(triplePlan, nil, false, swiftgo.RawArg(swiftcall.Int(uintptr(n))))
			if err != nil || int(r.R1) != n*3 {
				t.Errorf("concurrent shimTriple(%d) = (%d, %v), want (%d, nil)", n, int(r.R1), err, n*3)
			}
		}(i + 1)
	}
	wg.Wait()

	// Closed library rejects AttachCompanionBytes with ErrClosed.
	if err := lib.Close(); err != nil {
		t.Fatalf("lib.Close: %v", err)
	}
	if err := lib.AttachCompanionBytes("shim1.dylib", shim1Bytes); !errors.Is(err, swiftgo.ErrClosed) {
		t.Fatalf("closed AttachCompanionBytes err = %v, want ErrClosed", err)
	}
}
