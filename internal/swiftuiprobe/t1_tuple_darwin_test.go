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
	t1TupleViewMangled = "7SwiftUI9TupleViewVyAA03AnyD0V_AEtG"
)

// TestT1TupleView constructs VStack<TupleView<(AnyView, AnyView)>> without a
// Swift shim. The mangled names are from swiftc's emitted twoChildren
// signature in ~/tmp/claude-tmp/swiftui-t1-type.swift.
func TestT1TupleView(t *testing.T) {
	onMain(t, func(t testT) {
		b, rt := openBridge(t), openSwiftUI(t)
		view, err := rt.ProtocolBySymbol("$s7SwiftUI4ViewMp")
		if err != nil {
			t.Fatal(err)
		}
		tupleView, err := rt.TypeByMangledName(t1TupleViewMangled)
		if err != nil {
			t.Fatalf("TupleView<(AnyView, AnyView)> metadata: %v", err)
		}
		if got, want := tupleView.Layout().Size, uintptr(16); got != want {
			t.Fatalf("TupleView layout size = %d, want %d", got, want)
		}
		tupleViewWitness, ok := tupleView.Conformance(view)
		if !ok {
			t.Fatal("TupleView<(AnyView, AnyView)> does not conform to View")
		}
		stackType, err := t1StackMetadata(t, rt, tupleView, tupleViewWitness, true)
		if err != nil {
			t.Fatalf("VStack<TupleView<(AnyView, AnyView)>> generic metadata: %v", err)
		}
		stackWitness, ok := stackType.Conformance(view)
		if !ok {
			t.Fatal("VStack<TupleView<(AnyView, AnyView)>> does not conform to View")
		}
		first := directTextAnyView(t, rt, "first")
		second := directTextAnyView(t, rt, "second")
		firstMoved, secondMoved := false, false
		defer func() {
			if !firstMoved {
				_ = first.Destroy()
			}
			if !secondMoved {
				_ = second.Destroy()
			}
		}()
		tupleViewValue, err := swiftruntime.NewManagedValue(tupleView)
		if err != nil {
			t.Fatal(err)
		}
		tupleViewMoved := false
		defer func() {
			if !tupleViewMoved {
				_ = tupleViewValue.Destroy()
			}
		}()
		// TupleView stores its generic argument directly. Its metadata says this
		// instantiation is two words, so transfer the two owned AnyViews into
		// its value buffer rather than guessing an initializer ABI.
		*(*[2]uintptr)(tupleViewValue.Pointer()) = [2]uintptr{*(*uintptr)(first.Pointer()), *(*uintptr)(second.Pointer())}
		tupleViewValue.SetInitialized()
		firstMoved, secondMoved = true, true
		first.Discard()
		second.Discard()

		callback := t1TupleViewCallbackAddress()
		if os.Getenv("SWIFTUI_T1_SWAP_CHILDREN") == "1" {
			callback = t1SwappedTupleViewCallbackAddress()
		}
		stack := makeT1Stack(t, rt, stackType, tupleView, tupleViewWitness, tupleViewValue, callback)
		tupleViewMoved = true
		tupleViewValue.Discard()
		defer stack.Destroy()
		any := eraseT1Stack(t, rt, stack, stackType, stackWitness)
		defer any.Destroy()
		direct := b.boxAnyView(t, any)
		defer b.releaseView(t, direct)

		bridgeFirst := b.textView(t, "first")
		defer b.releaseView(t, bridgeFirst)
		bridgeSecond := b.textView(t, "second")
		defer b.releaseView(t, bridgeSecond)
		bridgeStack := b.vstackView(t, []uintptr{bridgeFirst, bridgeSecond})
		defer b.releaseView(t, bridgeStack)
		oneChild := b.vstackView(t, []uintptr{bridgeFirst})
		defer b.releaseView(t, oneChild)
		plain := b.textView(t, "first")
		defer b.releaseView(t, plain)
		dir := t.TempDir()
		directPNG := renderBytes(t, b, direct, dir, "direct.png")
		bridgePNG := renderBytes(t, b, bridgeStack, dir, "bridge.png")
		oneChildPNG := renderBytes(t, b, oneChild, dir, "one.png")
		plainPNG := renderBytes(t, b, plain, dir, "plain.png")
		if !bytes.Equal(directPNG, bridgePNG) {
			t.Fatalf("direct and bridge two-child VStack differ: %d and %d bytes", len(directPNG), len(bridgePNG))
		}
		if bytes.Equal(directPNG, oneChildPNG) || bytes.Equal(directPNG, plainPNG) || len(directPNG) <= 178 {
			t.Fatalf("two-child oracle is not discriminating: direct=%d one=%d plain=%d", len(directPNG), len(oneChildPNG), len(plainPNG))
		}
	})
}

func t1StackMetadata(t testT, rt *swiftruntime.Runtime, content swiftruntime.Type, contentWitness uintptr, checkTuple bool) (swiftruntime.Type, error) {
	t.Helper()
	if checkTuple {
		tupleMetadata, err := rt.Symbol("swift_getTupleTypeMetadata2")
		if err != nil {
			return swiftruntime.Type{}, err
		}
		anyView, err := rt.TypeByMangledName("7SwiftUI7AnyViewV")
		if err != nil {
			return swiftruntime.Type{}, err
		}
		tupleResult, err := swiftcall.Invoke(tupleMetadata, 0, 0, []swiftcall.Arg{
			swiftcall.Int(0), swiftcall.Int(anyView.Pointer()), swiftcall.Int(anyView.Pointer()), swiftcall.Int(0), swiftcall.Int(0),
		})
		if err != nil || tupleResult.R1 == 0 {
			return swiftruntime.Type{}, fmt.Errorf("swift_getTupleTypeMetadata2 = %#x, %w", tupleResult.R1, err)
		}
		if tupleResult.R1 == content.Pointer() {
			return swiftruntime.Type{}, fmt.Errorf("TupleView metadata was returned as tuple metadata %#x", tupleResult.R1)
		}
		tuple, err := rt.TypeFromPointer(tupleResult.R1)
		if err != nil {
			return swiftruntime.Type{}, err
		}
		if got, want := tuple.Layout(), content.Layout(); got != want {
			return swiftruntime.Type{}, fmt.Errorf("tuple layout = %+v, TupleView layout = %+v", got, want)
		}
	}
	fn, err := rt.Symbol("swift_getGenericMetadata")
	if err != nil {
		return swiftruntime.Type{}, err
	}
	descriptor, err := rt.Symbol("$s7SwiftUI6VStackVMn")
	if err != nil {
		return swiftruntime.Type{}, err
	}
	arguments := [2]uintptr{content.Pointer(), contentWitness}
	var pinner runtime.Pinner
	pinner.Pin(&arguments[0])
	defer pinner.Unpin()
	result, err := swiftcall.Invoke(fn, 0, 0, []swiftcall.Arg{
		swiftcall.Int(0),
		swiftcall.Int(uintptr(unsafe.Pointer(&arguments[0]))),
		swiftcall.Int(descriptor),
	})
	runtime.KeepAlive(arguments)
	if err != nil || result.R1 == 0 {
		return swiftruntime.Type{}, fmt.Errorf("swift_getGenericMetadata = %#x, %w", result.R1, err)
	}
	return rt.TypeFromPointer(result.R1)
}

func makeT1Stack(t testT, rt *swiftruntime.Runtime, stackType, tupleView swiftruntime.Type, tupleViewWitness uintptr, content *swiftruntime.ManagedValue, callback uintptr) *swiftruntime.ManagedValue {
	t.Helper()
	center, err := rt.Symbol("$s7SwiftUI19HorizontalAlignmentV6centerACvgZ")
	if err != nil {
		t.Fatal(err)
	}
	centerResult, err := swiftcall.Invoke(center, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	init, err := rt.Symbol("$s7SwiftUI6VStackV9alignment7spacing7contentACyxGAA19HorizontalAlignmentV_12CoreGraphics7CGFloatVSgxyXEtcfC")
	if err != nil {
		t.Fatal(err)
	}
	stack, err := swiftruntime.NewManagedValue(stackType)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := swiftcall.Invoke(init, 0, uintptr(stack.Pointer()), []swiftcall.Arg{
		swiftcall.Int(centerResult.R1),
		swiftcall.Int(0),
		swiftcall.Int(1),
		swiftcall.Int(callback),
		swiftcall.Int(uintptr(content.Pointer())),
		swiftcall.Int(tupleView.Pointer()),
		swiftcall.Int(tupleViewWitness),
	}); err != nil {
		_ = stack.Destroy()
		t.Fatalf("VStack.init: %v", err)
	}
	stack.SetInitialized()
	return stack
}

func eraseT1Stack(t testT, rt *swiftruntime.Runtime, stack *swiftruntime.ManagedValue, stackType swiftruntime.Type, stackWitness uintptr) *swiftruntime.ManagedValue {
	t.Helper()
	anyType, err := rt.TypeByMangledName("7SwiftUI7AnyViewV")
	if err != nil {
		t.Fatal(err)
	}
	init, err := rt.Symbol("$s7SwiftUI7AnyViewVyACxcAA0D0RzlufC")
	if err != nil {
		t.Fatal(err)
	}
	result, err := swiftcall.Invoke(init, 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(stack.Pointer())),
		swiftcall.Int(stackType.Pointer()),
		swiftcall.Int(stackWitness),
	})
	if err != nil || result.R1 == 0 {
		t.Fatalf("AnyView.init(VStack) = %#x, %v", result.R1, err)
	}
	stack.Discard()
	any, err := swiftruntime.NewManagedValue(anyType)
	if err != nil {
		t.Fatal(err)
	}
	*(*uintptr)(any.Pointer()) = result.R1
	any.SetInitialized()
	return any
}

// The child's own budget is 10s against a measured runtime of 0.91-1.25s over
// 30 idle runs and 1.26-1.63s over 20 runs with every core busy: 6.1x the
// slowest loaded run. It was 2s, which is 1.2x that, and the child overran it
// in 1 of 4 full-suite runs. A timeout is rejected below as a wrong-reason
// failure, so a tight budget converts a loaded host into a red suite that says
// nothing. The outer context stays well above the inner budget so the child
// times out with a Go trace rather than being killed.
func TestT1TupleViewMutation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestT1TupleView$", "-test.timeout=10s")
	cmd.Env = append(os.Environ(), "SWIFTUI_T1_SWAP_CHILDREN=1")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("swapped children unexpectedly passed:\n%s", out)
	}
	if !bytes.Contains(out, []byte("direct and bridge two-child VStack differ")) {
		t.Fatalf("swapped children failed for the wrong reason:\n%s", out)
	}
}

func TestT1TupleViewArity(t *testing.T) {
	for _, tt := range []struct {
		name, mangled string
		count         int
		callback      uintptr
	}{
		{"three", "7SwiftUI9TupleViewVyAA03AnyD0V_A2EtG", 3, t1ThreeTupleViewCallbackAddress()},
		{"ten", "7SwiftUI9TupleViewVyAA03AnyD0V_A9EtG", 10, t1TenTupleViewCallbackAddress()},
	} {
		t.Run(tt.name, func(t *testing.T) {
			onMain(t, func(t testT) {
				b, rt := openBridge(t), openSwiftUI(t)
				view, err := rt.ProtocolBySymbol("$s7SwiftUI4ViewMp")
				if err != nil {
					t.Fatal(err)
				}
				contentType, err := rt.TypeByMangledName(tt.mangled)
				if err != nil {
					t.Fatalf("TupleView metadata: %v", err)
				}
				if got, want := contentType.Layout().Size, uintptr(tt.count*8); got != want {
					t.Fatalf("TupleView layout = %d, want %d", got, want)
				}
				contentWitness, ok := contentType.Conformance(view)
				if !ok {
					t.Fatal("TupleView does not conform to View")
				}
				stackType, err := t1StackMetadata(t, rt, contentType, contentWitness, false)
				if err != nil {
					t.Fatal(err)
				}
				stackWitness, ok := stackType.Conformance(view)
				if !ok {
					t.Fatal("VStack does not conform to View")
				}
				children := make([]*swiftruntime.ManagedValue, tt.count)
				bridgeChildren := make([]uintptr, tt.count)
				for i := range children {
					text := fmt.Sprintf("T1-%d", i+1)
					children[i] = directTextAnyView(t, rt, text)
					bridgeChildren[i] = b.textView(t, text)
				}
				defer func() {
					for i, child := range children {
						if child != nil {
							_ = child.Destroy()
						}
						b.releaseView(t, bridgeChildren[i])
					}
				}()
				content, err := swiftruntime.NewManagedValue(contentType)
				if err != nil {
					t.Fatal(err)
				}
				contentMoved := false
				defer func() {
					if !contentMoved {
						_ = content.Destroy()
					}
				}()
				words := unsafe.Slice((*uintptr)(content.Pointer()), tt.count)
				for i, child := range children {
					words[i] = *(*uintptr)(child.Pointer())
					child.Discard()
					children[i] = nil
				}
				content.SetInitialized()
				stack := makeT1Stack(t, rt, stackType, contentType, contentWitness, content, tt.callback)
				contentMoved = true
				content.Discard()
				defer stack.Destroy()
				any := eraseT1Stack(t, rt, stack, stackType, stackWitness)
				defer any.Destroy()
				direct := b.boxAnyView(t, any)
				defer b.releaseView(t, direct)
				bridgeStack := b.vstackView(t, bridgeChildren)
				defer b.releaseView(t, bridgeStack)
				dir := t.TempDir()
				checkVStackOracle(t, b, bridgeChildren, dir)
				directPNG := renderBytesSize(t, b, direct, dir, "direct.png", 256, 256)
				bridgePNG := renderBytesSize(t, b, bridgeStack, dir, "bridge.png", 256, 256)
				if !bytes.Equal(directPNG, bridgePNG) || len(directPNG) <= 178 {
					t.Fatalf("direct and bridge %d-child VStack differ: %d and %d bytes", tt.count, len(directPNG), len(bridgePNG))
				}
				previous := b.vstackView(t, bridgeChildren[:tt.count-1])
				defer b.releaseView(t, previous)
				previousPNG := renderBytesSize(t, b, previous, dir, "previous.png", 256, 256)
				if bytes.Equal(directPNG, previousPNG) {
					t.Fatalf("%d-child direct VStack equals %d-child control", tt.count, tt.count-1)
				}
				t.Logf("%d-child direct/bridge VStack render: %d bytes", tt.count, len(directPNG))
			})
		})
	}
}
