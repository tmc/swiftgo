//go:build darwin && arm64

package capturestub_test

import (
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftcall/capturestub"
)

func TestInlineStackAreaZeroed(t *testing.T) {
	// Zero-stack Call must still expose 64 zeroed bytes at SP rather than
	// the trampoline's saved registers.
	capturestub.Reset()
	var args [7]uintptr
	args[0] = 0x1111
	if _, _, _, _, err := swiftcall.Call(capturestub.CaptureAddr(), 0x2222, &args, 1); err != nil {
		t.Fatalf("Call: %v", err)
	}
	im := capturestub.Read()
	for i, w := range im.Stack {
		if w != 0 {
			t.Errorf("Call: stack[%d] = %#x, want 0", i, w)
		}
	}

	// Zero-stack Plan.Execute must leave all 8 observed stack words zeroed.
	plan := swiftcall.Plan{
		Symbol: "testZeroStack",
		Args: []swiftcall.ArgSpec{
			{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1, Count: 1},
		},
	}
	capturestub.Reset()
	if _, err := plan.Execute(capturestub.CaptureAddr(), 0, 0, []swiftcall.Arg{swiftcall.Int(0x3333)}); err != nil {
		t.Fatalf("Plan.Execute zero-stack: %v", err)
	}
	im = capturestub.Read()
	for i, w := range im.Stack {
		if w != 0 {
			t.Errorf("Plan.Execute zero-stack: stack[%d] = %#x, want 0", i, w)
		}
	}

	// Partial-stack Invoke (<64 bytes) must carry the stacked slot and zero
	// the remaining words of the 64-byte inline stack area.
	invokeArgs := make([]swiftcall.Arg, 9)
	for i := range invokeArgs {
		invokeArgs[i] = swiftcall.Int(uintptr(0x100 + i))
	}
	capturestub.Reset()
	if _, err := swiftcall.Invoke(capturestub.CaptureAddr(), 0, 0, invokeArgs); err != nil {
		t.Fatalf("Invoke partial-stack: %v", err)
	}
	im = capturestub.Read()
	if im.Stack[0] != 0x108 {
		t.Errorf("Invoke partial-stack: stack[0] = %#x, want 0x108", im.Stack[0])
	}
	for i := 1; i < len(im.Stack); i++ {
		if im.Stack[i] != 0 {
			t.Errorf("Invoke partial-stack: stack[%d] = %#x, want 0", i, im.Stack[i])
		}
	}
}
