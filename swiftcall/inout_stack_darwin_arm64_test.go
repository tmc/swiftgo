//go:build darwin && arm64

package swiftcall

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/internal/machoexport"
)

const stackInOutSource = `
public struct Pair {
	public var a: Int
	public var b: Int
	public init(a: Int, b: Int) {
		self.a = a
		self.b = b
	}
}

public func spillInOut(
	_ a0: Int, _ a1: Int, _ a2: Int, _ a3: Int,
	_ a4: Int, _ a5: Int, _ a6: Int, _ a7: Int,
	_ acc: inout Int,
	_ pair: inout Pair
) -> Int {
	let sum = a0 + a1 + a2 + a3 + a4 + a5 + a6 + a7
	acc += sum
	pair.a += a0
	pair.b += a7
	return acc + pair.a + pair.b
}
`

func TestStackSpilledInOut(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "StackInOut.swift")
	if err := os.WriteFile(srcPath, []byte(stackInOutSource), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	built, err := fixture.BuildAs("StackInOut", srcPath)
	if err != nil {
		fixture.SkipOrFail(t, "build StackInOut: %v", err)
	}
	dylibPath := filepath.Join(built, "libStackInOut.dylib")

	img, err := Open(dylibPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	exports, err := machoexport.ReadImage(dylibPath, "_$s10StackInOut")
	if err != nil {
		t.Fatalf("ReadImage: %v", err)
	}
	var symName string
	for _, exp := range exports {
		if strings.Contains(exp.Name, "spill") && strings.HasSuffix(exp.Name, "F") {
			symName = strings.TrimPrefix(exp.Name, "_")
			break
		}
	}
	if symName == "" {
		t.Fatalf("spillInOut export not found in %v", exports)
	}
	sym, err := img.Symbol(symName)
	if err != nil {
		t.Fatalf("Symbol(%s): %v", symName, err)
	}

	plan := Plan{
		Symbol: symName,
		Args: []ArgSpec{
			{Kind: KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
			{Kind: KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},
			{Kind: KindInt, Width: 8, Align: 8, Reg: 2, Stack: -1},
			{Kind: KindInt, Width: 8, Align: 8, Reg: 3, Stack: -1},
			{Kind: KindInt, Width: 8, Align: 8, Reg: 4, Stack: -1},
			{Kind: KindInt, Width: 8, Align: 8, Reg: 5, Stack: -1},
			{Kind: KindInt, Width: 8, Align: 8, Reg: 6, Stack: -1},
			{Kind: KindInt, Width: 8, Align: 8, Reg: 7, Stack: -1},
			{Kind: KindInt, Width: 8, Align: 8, Reg: -1, Stack: 0, InOut: true},
			{Kind: KindInt, Width: 8, Align: 8, Reg: -1, Stack: 1, InOut: true},
		},
		Result: ResultSpec{Kind: ResultInt, Reg: 0},
	}
	if err := plan.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}

	// Nil stack-spilled inout pointer must still fail closed before entering Swift.
	var acc int64 = 100
	pair := [2]int64{10, 20}
	var pinner runtime.Pinner
	pinner.Pin(&acc)
	pinner.Pin(&pair)
	defer pinner.Unpin()

	if _, err := plan.Execute(sym, 0, 0, []Arg{
		Int(1), Int(2), Int(3), Int(4), Int(5), Int(6), Int(7), Int(8),
		Int(0), Int(uintptr(unsafe.Pointer(&pair))),
	}); err == nil {
		t.Fatal("Execute accepted nil stack-spilled inout pointer")
	}

	res, err := plan.Execute(sym, 0, 0, []Arg{
		Int(1), Int(2), Int(3), Int(4), Int(5), Int(6), Int(7), Int(8),
		Int(uintptr(unsafe.Pointer(&acc))),
		Int(uintptr(unsafe.Pointer(&pair))),
	})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	// sum(1..8) = 36; acc = 100 + 36 = 136; pair = {10+1, 20+8} = {11, 28}; ret = 136+11+28 = 175
	if acc != 136 {
		t.Fatalf("acc = %d, want 136", acc)
	}
	if pair != [2]int64{11, 28} {
		t.Fatalf("pair = %v, want [11 28]", pair)
	}
	if int64(res.R1) != 175 {
		t.Fatalf("result = %d, want 175", int64(res.R1))
	}
}
