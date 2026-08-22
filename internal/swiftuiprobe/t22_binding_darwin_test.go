//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

const (
	t22BindingInit       = "$s7SwiftUI7BindingV3get3setACyxGxyc_yxctcfC"
	t22WrappedValueGet   = "$s7SwiftUI7BindingV12wrappedValuexvg"
	t22WrappedValueSet   = "$s7SwiftUI7BindingV12wrappedValuexvs"
	t22BindingDescriptor = "$s7SwiftUI7BindingVMn"
)

// TestT22BindingRoundTrip constructs Binding<Int> from hand-built
// @isolated(any) closures and drives it both ways through the exported
// wrappedValue accessors. T15 stopped at "exported, no reabstraction thunk";
// this is the remaining convention measurement: the substituted generic value
// travels indirectly (get out through x8, set in through x0) and the closure
// context carries a nil isolation in its first capture slot.
func TestT22BindingRoundTrip(t *testing.T) {
	if os.Getenv("SWIFTUI_T22_CHILD") != "1" {
		t.Skip("run by TestT22BindingRoundTripOracle and its mutations")
	}
	onMain(t, func(t testT) {
		rt := openSwiftUI(t)
		dealloc, err := rt.Symbol("swift_deallocObject")
		if err != nil {
			t.Fatal(err)
		}
		t22SetDealloc(dealloc)
		intMeta, err := rt.Symbol("$sSiN")
		if err != nil {
			t.Fatal(err)
		}
		intType, err := rt.TypeFromPointer(intMeta)
		if err != nil {
			t.Fatal(err)
		}
		bindingType := t22BindingMetadata(t, rt, intMeta)

		getFn := t22GetAddress()
		if os.Getenv("SWIFTUI_T22_DIRECT_GET") == "1" {
			getFn = t22DirectGetAddress()
		}
		setCell := t22CellAddress()
		if os.Getenv("SWIFTUI_T22_WRONG_CELL") == "1" {
			setCell = t22WrongCellAddress()
		}
		getCtx := t22Context(t, rt, t22CellAddress())
		setCtx := t22Context(t, rt, setCell)

		init, err := rt.Symbol(t22BindingInit)
		if err != nil {
			t.Fatal(err)
		}
		binding, err := swiftruntime.NewManagedValue(bindingType)
		if err != nil {
			t.Fatal(err)
		}
		defer binding.Destroy()
		if _, err := swiftcall.Invoke(init, 0, uintptr(binding.Pointer()), []swiftcall.Arg{
			swiftcall.Int(getFn), swiftcall.Int(getCtx),
			swiftcall.Int(t22SetAddress()), swiftcall.Int(setCtx),
			swiftcall.Int(intMeta),
		}); err != nil {
			t.Fatalf("Binding.init(get:set:): %v", err)
		}
		binding.SetInitialized()
		runtime.GC()

		// Positive control: the C cell reports a direct store before any
		// Binding traffic is trusted.
		t22StoreCell(4242)
		if got := t22Cell(); got != 4242 {
			t.Fatalf("cell control = %d, want 4242", got)
		}

		getter, err := rt.Symbol(t22WrappedValueGet)
		if err != nil {
			t.Fatal(err)
		}
		out, err := swiftruntime.NewManagedValue(intType)
		if err != nil {
			t.Fatal(err)
		}
		defer out.Destroy()
		if _, err := swiftcall.Invoke(getter, uintptr(binding.Pointer()), uintptr(out.Pointer()), []swiftcall.Arg{
			swiftcall.Int(bindingType.Pointer()),
		}); err != nil {
			t.Fatalf("Binding.wrappedValue get: %v", err)
		}
		out.SetInitialized()
		if got := *(*int64)(out.Pointer()); got != 4242 {
			t22Failure(t, "wrappedValue get", got, 4242)
		}

		setter, err := rt.Symbol(t22WrappedValueSet)
		if err != nil {
			t.Fatal(err)
		}
		in, err := swiftruntime.NewManagedValue(intType)
		if err != nil {
			t.Fatal(err)
		}
		defer in.Destroy()
		*(*int64)(in.Pointer()) = 777
		in.SetInitialized()
		if _, err := swiftcall.Invoke(setter, uintptr(binding.Pointer()), 0, []swiftcall.Arg{
			swiftcall.Int(uintptr(in.Pointer())), swiftcall.Int(bindingType.Pointer()),
		}); err != nil {
			t.Fatalf("Binding.wrappedValue set: %v", err)
		}
		if got := t22Cell(); got != 777 {
			t22Failure(t, "wrappedValue set cell", got, 777)
		}
		if _, err := swiftcall.Invoke(getter, uintptr(binding.Pointer()), uintptr(out.Pointer()), []swiftcall.Arg{
			swiftcall.Int(bindingType.Pointer()),
		}); err != nil {
			t.Fatalf("Binding.wrappedValue reread: %v", err)
		}
		if got := *(*int64)(out.Pointer()); got != 777 {
			t22Failure(t, "wrappedValue reread", got, 777)
		}
		if err := binding.Destroy(); err != nil {
			t.Fatalf("Binding destroy: %v", err)
		}
		runtime.GC()
		fmt.Fprintln(os.Stderr, "swiftgo T22 binding round-trip oracle active")
		os.Exit(0)
	})
}

// t22BindingMetadata instantiates Binding<Int> metadata from the exported
// descriptor, following the T1 VStack pattern.
func t22BindingMetadata(t testT, rt *swiftruntime.Runtime, intMeta uintptr) swiftruntime.Type {
	t.Helper()
	fn, err := rt.Symbol("swift_getGenericMetadata")
	if err != nil {
		t.Fatal(err)
	}
	desc, err := rt.Symbol(t22BindingDescriptor)
	if err != nil {
		t.Fatal(err)
	}
	args := [1]uintptr{intMeta}
	var pinner runtime.Pinner
	pinner.Pin(&args[0])
	r, err := swiftcall.Invoke(fn, 0, 0, []swiftcall.Arg{
		swiftcall.Int(0),
		swiftcall.Int(uintptr(unsafe.Pointer(&args[0]))),
		swiftcall.Int(desc),
	})
	pinner.Unpin()
	runtime.KeepAlive(args)
	if err != nil || r.R1 == 0 {
		t.Fatalf("Binding<Int> metadata: %#x, %v", r.R1, err)
	}
	typ, err := rt.TypeFromPointer(r.R1)
	if err != nil {
		t.Fatal(err)
	}
	return typ
}

// t22Context allocates one @isolated(any) closure context: a 48-byte Swift
// heap object with a nil isolation at +16 and the cell address as its only
// capture at +32.
func t22Context(t testT, rt *swiftruntime.Runtime, payload uintptr) uintptr {
	t.Helper()
	alloc, err := rt.Symbol("swift_allocObject")
	if err != nil {
		t.Fatal(err)
	}
	r, err := swiftcall.Invoke(alloc, 0, 0, []swiftcall.Arg{
		swiftcall.Int(t22ContextIsa()), swiftcall.Int(48), swiftcall.Int(7),
	})
	if err != nil || r.R1 == 0 {
		t.Fatalf("swift_allocObject(context): %#x, %v", r.R1, err)
	}
	t22ContextFill(r.R1, payload)
	return r.R1
}

func t22Failure(t testT, step string, got, want int64) {
	if os.Getenv("SWIFTUI_T22_DIRECT_GET") == "1" {
		fmt.Fprintf(os.Stderr, "swiftgo T22 direct-convention mutation active: %s got %d, want %d\n", step, got, want)
		os.Exit(1)
	}
	if os.Getenv("SWIFTUI_T22_WRONG_CELL") == "1" {
		fmt.Fprintf(os.Stderr, "swiftgo T22 wrong-cell mutation active: %s got %d, want %d\n", step, got, want)
		os.Exit(1)
	}
	t.Fatalf("%s = %d, want %d", step, got, want)
}

func TestT22BindingRoundTripOracle(t *testing.T) {
	t22Child(t, nil, "swiftgo T22 binding round-trip oracle active", false)
}

// TestT22DirectConventionMutation is the test that would have caught the T8
// era reading of this shape. A get callback that returns its value directly
// in x0 — the non-substituted convention — must fail the first wrappedValue
// assertion, proving the oracle actually measures the indirect convention.
func TestT22DirectConventionMutation(t *testing.T) {
	t22Child(t, []string{"SWIFTUI_T22_DIRECT_GET=1"}, "swiftgo T22 direct-convention mutation active: wrappedValue get", true)
}

// TestT22WrongCellMutation reroutes the set closure to a different cell. The
// set assertion must go RED at its own check, proving the setter path is
// measured and not inferred from the getter.
func TestT22WrongCellMutation(t *testing.T) {
	t22Child(t, []string{"SWIFTUI_T22_WRONG_CELL=1"}, "swiftgo T22 wrong-cell mutation active: wrappedValue set cell", true)
}

func t22Child(t *testing.T, extra []string, marker string, wantFailure bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestT22BindingRoundTrip$", "-test.timeout=15s")
	cmd.Env = append(os.Environ(), "SWIFTUI_T22_CHILD=1")
	cmd.Env = append(cmd.Env, extra...)
	out, err := cmd.CombinedOutput()
	if (wantFailure && err == nil) || (!wantFailure && err != nil) || !bytes.Contains(out, []byte(marker)) || ctx.Err() != nil {
		t.Fatalf("binding round-trip child: %v: %s", err, out)
	}
}

// rawCallbackMutation runs the binding round trip in a child with one of the
// register-shuffling trampolines removed, and requires the fault back at the
// named file. Each fixed callback gets its own knob: a shared one could be
// green while the other callback was unprotected.
func rawCallbackMutation(t *testing.T, run, knob, wantFile string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run="+run, "-test.timeout=45s")
	cmd.Env = append(os.Environ(), knob+"=1")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("%s mutation unexpectedly passed: %s", knob, out)
	}
	if ctx.Err() != nil {
		t.Fatalf("%s mutation timed out: %s", knob, out)
	}
	if !bytes.Contains(out, []byte(wantFile)) {
		t.Fatalf("%s mutation failed away from the callback: %s", knob, out)
	}
}

// TestT22RawGetMutation removes the get trampoline. Swift returns the Int
// indirectly through x8 and passes the context in x20; the raw purego
// registration reads x0 and x1, and x1 held 3, so it faulted at 0x23. The get
// closure faulted 10 of 10 child runs before the trampoline and 0 of 10 after.
func TestT22RawGetMutation(t *testing.T) {
	t.Setenv("SWIFTUI_T22_CHILD", "1")
	rawCallbackMutation(t, "^TestT22BindingRoundTrip$", "SWIFTUI_T22_RAW_GET", "t22_binding_darwin.go")
}

// TestT22RawSetMutation removes the set trampoline. Only the context moves for
// the setter -- x20, not x1, which held 0 and faulted at 0x20. This is a
// separate knob from the getter's on purpose: the two callbacks do not have the
// same shape, and one tooth covering both could pass while one was unprotected.
func TestT22RawSetMutation(t *testing.T) {
	t.Setenv("SWIFTUI_T22_CHILD", "1")
	rawCallbackMutation(t, "^TestT22BindingRoundTrip$", "SWIFTUI_T22_RAW_SET", "t22_binding_darwin.go")
}
