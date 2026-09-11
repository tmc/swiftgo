//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

var closureFixture struct {
	sync.Once
	lib string
	err error
}

func TestE5NonescapingClosure(t *testing.T) {
	lib := buildE5Fixture(t)
	h, err := dl.Dlopen(lib, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	fn, err := dl.Dlsym(h, "$s12swiftfixture17swiftclosurexCallyS2iyXEF")
	if err != nil {
		t.Fatal(err)
	}
	result, err := swiftcall.Invoke(fn, 0, 0, []swiftcall.Arg{swiftcall.Int(nullaryCallbackAddress()), swiftcall.Int(0)})
	if err != nil {
		t.Fatal(err)
	}
	if got := int(result.R1); got != 4242 {
		t.Fatalf("closure result = %d, want 4242", got)
	}
}

func TestE5EscapingContextClosure(t *testing.T) {
	lib := buildE5Fixture(t)
	h, err := dl.Dlopen(lib, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	fn, err := dl.Dlsym(h, "$s12swiftfixture28swiftclosurexEscapingContextySiSV_SiSVXCtF")
	if err != nil {
		t.Fatal(err)
	}
	context := uintptr(0x1234)
	if os.Getenv("SWIFTUI_E5_BAD_CONTEXT") == "1" {
		context = 0x5678
	}
	result, err := swiftcall.Invoke(fn, 0, 0, []swiftcall.Arg{
		swiftcall.Int(context),
		swiftcall.Int(contextCallbackAddress()),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := int(result.R1); got != 7331 {
		t.Fatalf("escaping closure result = %d, want 7331", got)
	}
}

func TestE5EscapingContextClosureMutation(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestE5EscapingContextClosure$")
	cmd.Env = append(os.Environ(), "SWIFTUI_E5_BAD_CONTEXT=1")
	if err := cmd.Run(); err == nil {
		t.Fatal("wrong captured context unexpectedly produced the expected value")
	}
}

// TestE5GenericClosure passes a Go-provided SwiftCC callback whose generic
// result is written through x8. The fixture's generic function leaves x8 live
// across its indirect closure invocation and supplies Int metadata in x2.
func TestE5GenericClosure(t *testing.T) {
	lib := buildE5Fixture(t)
	h, err := dl.Dlopen(lib, dl.RTLD_NOW|dl.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	fn, err := dl.Dlsym(h, "$s12swiftfixture24swiftclosurexGenericCallyxxyXElF")
	if err != nil {
		t.Fatal(err)
	}
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatal(err)
	}
	intType, err := rt.TypeByMangledName("Si")
	if err != nil {
		t.Fatal(err)
	}
	var output int
	var pinner runtime.Pinner
	pinner.Pin(&output)
	callback := genericCallbackAddress()
	if os.Getenv("SWIFTUI_E5_BAD_GENERIC_CALLBACK") == "1" {
		callback = badGenericCallbackAddress()
	}
	result, err := swiftcall.Invoke(fn, 0, uintptr(unsafe.Pointer(&output)), []swiftcall.Arg{
		swiftcall.Int(callback),
		swiftcall.Int(0),
		swiftcall.Int(intType.Pointer()),
	})
	pinner.Unpin()
	runtime.KeepAlive(&output)
	if err != nil {
		t.Fatal(err)
	}
	_ = result // Generic indirect returns leave integer result registers unspecified.
	if output != 4242 {
		t.Fatalf("generic closure output = %d, want 4242", output)
	}
}

func TestE5GenericClosureMutation(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestE5GenericClosure$")
	cmd.Env = append(os.Environ(), "SWIFTUI_E5_BAD_GENERIC_CALLBACK=1")
	if err := cmd.Run(); err == nil {
		t.Fatal("wrong generic closure result unexpectedly passed")
	}
}

func TestE5VStackBuilder(t *testing.T) {
	onMain(t, func(t testT) {
		b, rt := openBridge(t), openSwiftUI(t)
		content := directTextAnyView(t, rt, "stack")
		contentMoved := false
		defer func() {
			if !contentMoved {
				_ = content.Destroy()
			}
		}()
		view, err := rt.ProtocolBySymbol("$s7SwiftUI4ViewMp")
		if err != nil {
			t.Fatal(err)
		}
		anyType, err := rt.TypeByMangledName("7SwiftUI7AnyViewV")
		if err != nil {
			t.Fatal(err)
		}
		anyWitness, ok := anyType.Conformance(view)
		if !ok {
			t.Fatal("AnyView does not conform to View")
		}
		stackType, err := rt.TypeByMangledName("7SwiftUI6VStackVyAA7AnyViewVG")
		if err != nil {
			t.Fatalf("VStack<AnyView> metadata: %v", err)
		}
		stackWitness, ok := stackType.Conformance(view)
		if !ok {
			t.Fatal("VStack<AnyView> does not conform to View")
		}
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
		stackMoved := false
		defer func() {
			if !stackMoved {
				_ = stack.Destroy()
			}
		}()
		var pinner runtime.Pinner
		callback := anyViewCallbackAddress()
		if os.Getenv("SWIFTUI_E5_BAD_VSTACK_CALLBACK") == "1" {
			callback = badAnyViewCallbackAddress()
		}
		pinner.Pin(content.Pointer())
		_, err = swiftcall.Invoke(init, 0, uintptr(stack.Pointer()), []swiftcall.Arg{
			swiftcall.Int(centerResult.R1),
			swiftcall.Int(0),
			swiftcall.Int(1),
			swiftcall.Int(callback),
			swiftcall.Int(uintptr(content.Pointer())),
			swiftcall.Int(anyType.Pointer()),
			swiftcall.Int(anyWitness),
		})
		pinner.Unpin()
		runtime.KeepAlive(content)
		if err != nil {
			t.Fatalf("VStack.init: %v", err)
		}
		stack.SetInitialized()
		contentMoved = true
		content.Discard()
		anyInit, err := rt.Symbol("$s7SwiftUI7AnyViewVyACxcAA0D0RzlufC")
		if err != nil {
			t.Fatal(err)
		}
		result, err := swiftcall.Invoke(anyInit, 0, 0, []swiftcall.Arg{
			swiftcall.Int(uintptr(stack.Pointer())),
			swiftcall.Int(stackType.Pointer()),
			swiftcall.Int(stackWitness),
		})
		if err != nil || result.R1 == 0 {
			t.Fatalf("AnyView.init(VStack) = %#x, %v", result.R1, err)
		}
		stackMoved = true
		stack.Discard()
		resultValue, err := swiftruntime.NewManagedValue(anyType)
		if err != nil {
			t.Fatal(err)
		}
		*(*uintptr)(resultValue.Pointer()) = result.R1
		resultValue.SetInitialized()
		defer resultValue.Destroy()
		direct := b.boxAnyView(t, resultValue)
		defer b.releaseView(t, direct)
		bridgeChild := b.textView(t, "stack")
		defer b.releaseView(t, bridgeChild)
		bridgeStack := b.vstackView(t, []uintptr{bridgeChild})
		defer b.releaseView(t, bridgeStack)
		home, err := os.UserHomeDir()
		if err != nil {
			t.Fatal(err)
		}
		dir, err := os.MkdirTemp(filepath.Join(home, "tmp", "claude-tmp"), "swiftui-e5-vstack-")
		if err != nil {
			t.Fatal(err)
		}
		defer os.RemoveAll(dir)
		directPNG := renderBytes(t, b, direct, dir, "direct.png")
		bridgePNG := renderBytes(t, b, bridgeStack, dir, "bridge.png")
		if !bytes.Equal(directPNG, bridgePNG) {
			t.Fatalf("direct and bridge VStack renders differ: %d and %d bytes", len(directPNG), len(bridgePNG))
		}
		if len(directPNG) <= 178 {
			t.Fatalf("VStack rendered blank canvas: %d bytes", len(directPNG))
		}
		t.Logf("direct/bridge VStack render: %d bytes", len(directPNG))
	})
}

func TestE5VStackBuilderMutation(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestE5VStackBuilder$")
	cmd.Env = append(os.Environ(), "SWIFTUI_E5_BAD_VSTACK_CALLBACK=1")
	if err := cmd.Run(); err == nil {
		t.Fatal("zero AnyView builder result unexpectedly passed")
	}
}

func buildE5Fixture(t testT) string {
	t.Helper()
	closureFixture.Do(func() {
		closureFixture.lib, closureFixture.err = buildE5FixtureOnce()
	})
	if closureFixture.err != nil {
		t.Fatal(closureFixture.err)
	}
	return closureFixture.lib
}

func buildE5FixtureOnce() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp(filepath.Join(home, "tmp", "claude-tmp"), "swiftui-e5-")
	if err != nil {
		return "", err
	}
	lib := filepath.Join(dir, "libswiftfixture.dylib")
	cmd := exec.Command("swiftc", "-emit-library", "-enable-library-evolution", "-module-name", "swiftfixture", "-o", lib, filepath.Join("..", "fixture", "fixture.swift"))
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("build fixture: %w\n%s", err, out)
	}
	return lib, nil
}
