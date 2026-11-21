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
		// Reject after packing the first register and leave the next
		// caller's register and inline stack slots clear.
		capturestub.Reset()
		if _, err := spill.Execute(target, 0x1234, 0, []Arg{Int(71), Int(31), Int(41)}); err == nil {
			t.Fatal("accepted an integer in a floating-point slot")
		}
		if got := capturestub.Read(); got != (capturestub.Image{}) {
			t.Fatal("invalid argument reached the callee")
		}
		if _, _, _, _, err := Call(target, 0, nil, 0); err != nil {
			t.Fatal(err)
		}
		check(capturestub.Image{})
	}
}

func TestExecuteRevalidatesCallerPlan(t *testing.T) {
	p := Plan{
		Symbol: "caller plan",
		Args:   []ArgSpec{regArg(KindInt, 0), regArg(KindInt, 1)},
		Hidden: []ArgSpec{regArg(KindInt, 2), regArg(KindInt, 3)},
	}
	args := []Arg{Int(11), Int(22)}
	target := capturestub.CaptureAddr()
	if _, err := p.Execute(target, 0, 0, args, 33, 44); err != nil {
		t.Fatal(err)
	}
	if got, want := capturestub.Read().X, ([8]uint64{11, 22, 33, 44}); got != want {
		t.Fatalf("registers = %v, want %v", got, want)
	}
	p.Hidden[1].Reg = 2
	capturestub.Reset()
	_, err := p.Execute(target, 0, 0, args, 33, 44)
	const want = "plan caller plan hidden argument 1: register x2 is already hidden argument 0's"
	if err == nil || err.Error() != want {
		t.Fatalf("Execute after plan mutation = %v, want %q", err, want)
	}
	if got := capturestub.Read(); got != (capturestub.Image{}) {
		t.Fatal("invalid plan reached the callee")
	}
}
