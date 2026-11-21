//go:build darwin && arm64

package swiftcall

import (
	"testing"

	"github.com/tmc/swiftgo/swiftcall/capturestub"
)

func TestCallFrameReuseABI(t *testing.T) {
	target := capturestub.CaptureAddr()
	spill := Plan{
		Symbol: "mixed",
		Self:   SelfPointer,
		Args:   []ArgSpec{regArg(KindInt, 7), regArg(KindFloat, 3), stackArg(KindInt, 0)},
	}
	wantSpill := capturestub.Image{
		X: [8]uint64{7: 71}, X20: 0x1234,
		V: [8][2]uint64{3: {31}}, Stack: [8]uint64{41},
	}
	wantScalar := capturestub.Image{
		X: [8]uint64{1, 2, 3, 4, 5, 6, 7}, X8: 0x5678, X20: 0x2345,
	}
	words := [maxArguments]uintptr{1, 2, 3, 4, 5, 6, 7}
	check := func(want capturestub.Image) {
		t.Helper()
		got := capturestub.Read()
		if got.SP == 0 || got.SP%16 != 0 {
			t.Errorf("callee stack pointer = %#x", got.SP)
		}
		got.SP = 0
		if got != want {
			t.Fatalf("call image:\n%s\nwant:\n%s", got, want)
		}
	}
	for range 32 {
		if _, err := spill.Execute(target, 0x1234, 0, []Arg{Int(71), Float(31), Int(41)}); err != nil {
			t.Fatal(err)
		}
		check(wantSpill)
		// The count is a bound. Every supplied word is observable even
		// when the count advertises a smaller prefix.
		if _, _, _, _, err := CallIndirect(target, 0x2345, 0x5678, &words, 1); err != nil {
			t.Fatal(err)
		}
		check(wantScalar)
		if _, _, _, _, err := Call(target, 0, nil, 0); err != nil {
			t.Fatal(err)
		}
		check(capturestub.Image{})
	}
}
