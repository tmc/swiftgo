//go:build darwin && arm64

package swiftobjc

import (
	"testing"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
)

// BenchmarkWarmDispatch calls the same Swift method on the same receiver
// through its Swift dispatch thunk and through objc_msgSend. Symbol and
// selector resolution, receiver allocation, and argument setup are outside
// the timer.
func BenchmarkWarmDispatch(b *testing.B) {
	if libPath == "" {
		b.Fatalf("fixture unavailable: %v", fixtureErr)
	}
	h, err := dl.Dlopen(libPath, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		b.Fatal(err)
	}
	sym := func(handle uintptr, name string) uintptr {
		v, err := dl.Dlsym(handle, name)
		if err != nil {
			b.Fatal(err)
		}
		return v
	}
	cls, err := Class(pingPlan.Class)
	if err != nil {
		b.Fatal(err)
	}
	obj, _, _, _, err := swiftcall.Call(sym(h, "$s12swiftfixture7ObjCBoxCACycfC"), cls, nil, 0)
	if err != nil || obj == 0 {
		b.Fatalf("allocating init = (%#x, %v)", obj, err)
	}
	objc, err := dl.Dlopen("/usr/lib/libobjc.A.dylib", dl.RTLD_NOW)
	if err != nil {
		b.Fatal(err)
	}
	release := sym(objc, "objc_release")
	b.Cleanup(func() {
		purego.SyscallN(release, obj)
		dl.Dlclose(objc)
		dl.Dlclose(h)
	})
	send := sym(objc, "objc_msgSend")
	sel, err := Selector(pingPlan.Selector)
	if err != nil {
		b.Fatal(err)
	}
	target := sym(h, "$s12swiftfixture7ObjCBoxC8objcPingyS2iFTj")
	words := [7]uintptr{41}
	args := []swiftcall.Arg{swiftcall.Int(41)}
	plan := swiftcall.Plan{
		Symbol: "objcPing", Self: swiftcall.SelfPointer,
		Args:   []swiftcall.ArgSpec{{Kind: swiftcall.KindInt, Width: 8, Align: 8, Reg: 0, Stack: -1}},
		Result: swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0},
	}
	b.Run("SwiftCall", func(b *testing.B) {
		for b.Loop() {
			got, _, _, _, err := swiftcall.Call(target, obj, &words, 1)
			if err != nil || got != 42 {
				b.Fatalf("Swift call = (%d, %v), want 42", got, err)
			}
		}
	})
	b.Run("SwiftPlan", func(b *testing.B) {
		for b.Loop() {
			got, err := plan.Execute(target, obj, 0, args)
			if err != nil || got.R1 != 42 {
				b.Fatalf("Swift plan = (%d, %v), want 42", got.R1, err)
			}
		}
	})
	b.Run("ObjC", func(b *testing.B) {
		for b.Loop() {
			got, _, _ := purego.SyscallN(send, obj, sel, 41)
			if got != 42 {
				b.Fatalf("objc_msgSend = %d, want 42", got)
			}
		}
	})
}
