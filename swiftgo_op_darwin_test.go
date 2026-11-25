//go:build darwin && arm64

package swiftgo_test

import (
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo"
	"github.com/tmc/swiftgo/swiftcall"
)

func TestOpTableDrivenExecutors(t *testing.T) {
	lib, err := swiftgo.Open(buildFacadeFixture(t))
	if err != nil {
		t.Fatalf("swiftgo.Open: %v", err)
	}
	defer lib.Close()

	// 1. Direct-word Value result (ResultDirectWords(1) for Int).
	opAdd := &swiftgo.Op{
		Plan: swiftcall.Plan{
			Symbol: "facadetest.add(_:_:)",
			Args: []swiftcall.ArgSpec{
				{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
				{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},
			},
			Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
		},
		RetType: "Si",
		Args:    []swiftgo.ArgCodec{swiftgo.CodecInt(), swiftgo.CodecInt()},
		Result:  swiftgo.ResultDirectWords(1),
	}
	sumVal, err := lib.ExecValue(opAdd, 20, 22)
	if err != nil {
		t.Fatalf("ExecValue(opAdd): %v", err)
	}
	defer sumVal.Close()
	gotSum, err := sumVal.As(func(p unsafe.Pointer) (int64, error) {
		return *(*int64)(p), nil
	})
	if err != nil || gotSum != 42 {
		t.Fatalf("ExecValue(opAdd) = (%d, %v), want (42, nil)", gotSum, err)
	}

	// 2. Indirect-result Value (Box.init(tag:)) + CodecIndirect / ExecValueOn.
	opBoxInit := &swiftgo.Op{
		Plan: swiftcall.Plan{
			Symbol:         symBoxInit,
			IndirectResult: true,
			Args: []swiftcall.ArgSpec{
				{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
			},
			Result: swiftcall.ResultSpec{Kind: swiftcall.ResultNone},
		},
		RetType: symBoxMeta,
		Args:    []swiftgo.ArgCodec{swiftgo.CodecInt()},
		Result:  swiftgo.ResultIndirect(),
	}
	boxA, err := lib.ExecValue(opBoxInit, 17)
	if err != nil {
		t.Fatalf("ExecValue(opBoxInit, 17): %v", err)
	}
	defer boxA.Close()

	boxB, err := lib.ExecValue(opBoxInit, 25)
	if err != nil {
		t.Fatalf("ExecValue(opBoxInit, 25): %v", err)
	}
	defer boxB.Close()

	// ExecValueOn with Box.add(_:) (SelfPointer + Int -> Int).
	opBoxAdd := &swiftgo.Op{
		Plan: swiftcall.Plan{
			Symbol: symBoxAdd,
			Self:   swiftcall.SelfPointer,
			Args: []swiftcall.ArgSpec{
				{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
			},
			Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
		},
		RetType: "Si",
		Args:    []swiftgo.ArgCodec{swiftgo.CodecInt()},
		Result:  swiftgo.ResultDirectWords(1),
	}
	addedVal, err := lib.ExecValueOn(opBoxAdd, boxA, 5)
	if err != nil {
		t.Fatalf("ExecValueOn(opBoxAdd): %v", err)
	}
	defer addedVal.Close()
	gotAdded, err := addedVal.As(func(p unsafe.Pointer) (int64, error) {
		return *(*int64)(p), nil
	})
	if err != nil || gotAdded != 22 {
		t.Fatalf("boxA.add(5) = (%d, %v), want (22, nil)", gotAdded, err)
	}

	// Combine two indirect Box values via CodecIndirect.
	opCombine := &swiftgo.Op{
		Plan: swiftcall.Plan{
			Symbol: symCombine,
			Args: []swiftcall.ArgSpec{
				{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1},
				{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 1, Stack: -1},
			},
			Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
		},
		RetType: "Si",
		Args:    []swiftgo.ArgCodec{swiftgo.CodecIndirect(), swiftgo.CodecIndirect()},
		Result:  swiftgo.ResultDirectWords(1),
	}
	combVal, err := lib.ExecValue(opCombine, boxA, boxB)
	if err != nil {
		t.Fatalf("ExecValue(opCombine): %v", err)
	}
	defer combVal.Close()
	gotComb, err := combVal.As(func(p unsafe.Pointer) (int64, error) {
		return *(*int64)(p), nil
	})
	if err != nil || gotComb != 42 {
		t.Fatalf("combine(17, 25) = (%d, %v), want (42, nil)", gotComb, err)
	}
}
