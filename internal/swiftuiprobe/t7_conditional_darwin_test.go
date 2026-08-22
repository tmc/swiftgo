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

const t7ConditionalMangled = "7SwiftUI19_ConditionalContentVyAA7AnyViewVAGG"

// TestT7ConditionalContent constructs both cases of
// _ConditionalContent<AnyView, AnyView> without calling a Swift shim. The
// mangled name and representation come from swiftc output in
// ~/tmp/claude-tmp/swiftui-t7-conditional.swift.
func TestT7ConditionalContent(t *testing.T) {
	onMain(t, func(t testT) {
		b, rt := openBridge(t), openSwiftUI(t)
		view, err := rt.ProtocolBySymbol("$s7SwiftUI4ViewMp")
		if err != nil {
			t.Fatal(err)
		}
		conditional := t7ConditionalMetadata(t, rt, view)
		if got, want := conditional.Layout().Size, uintptr(9); got != want {
			t.Fatalf("_ConditionalContent layout size = %d, want %d", got, want)
		}
		if got, want := conditional.Layout().Stride, uintptr(16); got != want {
			t.Fatalf("_ConditionalContent layout stride = %d, want %d", got, want)
		}
		conditionalWitness, ok := conditional.Conformance(view)
		if !ok {
			t.Fatal("_ConditionalContent<AnyView, AnyView> does not conform to View")
		}
		stackType, err := t1StackMetadata(t, rt, conditional, conditionalWitness, false)
		if err != nil {
			t.Fatalf("VStack<_ConditionalContent<AnyView, AnyView>> metadata: %v", err)
		}
		stackWitness, ok := stackType.Conformance(view)
		if !ok {
			t.Fatal("VStack<_ConditionalContent<AnyView, AnyView>> does not conform to View")
		}

		images := make(map[bool][]byte)
		for _, branch := range []bool{true, false} {
			label := "second"
			if branch {
				label = "first"
			}
			directBranch := branch
			if os.Getenv("SWIFTUI_T7_WRONG_BRANCH") == "1" {
				directBranch = !directBranch
			}
			directLabel := "second"
			if directBranch {
				directLabel = "first"
			}
			direct := t7ConditionalAnyView(t, rt, conditional, conditionalWitness, stackType, stackWitness, directBranch, directLabel)
			directBox := b.boxAnyView(t, direct)
			direct.Destroy()
			defer b.releaseView(t, directBox)

			bridgeFirst := b.textView(t, "first")
			defer b.releaseView(t, bridgeFirst)
			bridgeSecond := b.textView(t, "second")
			defer b.releaseView(t, bridgeSecond)
			bridgeBox := b.conditionalVStackView(t, bridgeFirst, bridgeSecond, branch)
			defer b.releaseView(t, bridgeBox)
			dir := t.TempDir()
			directPNG := renderBytes(t, b, directBox, dir, "direct-"+label+".png")
			bridgePNG := renderBytes(t, b, bridgeBox, dir, "bridge-"+label+".png")
			if !bytes.Equal(directPNG, bridgePNG) {
				if os.Getenv("SWIFTUI_T7_WRONG_BRANCH") == "1" {
					fmt.Fprintf(os.Stderr, "direct and bridge %s branch differ: %d and %d bytes\n", label, len(directPNG), len(bridgePNG))
					os.Exit(1)
				}
				t.Fatalf("direct and bridge %s branch differ: %d and %d bytes", label, len(directPNG), len(bridgePNG))
			}
			if len(directPNG) <= 178 {
				t.Fatalf("%s branch is blank: %d bytes", label, len(directPNG))
			}
			t.Logf("%s branch: %d bytes", label, len(directPNG))
			images[branch] = directPNG
		}
		if bytes.Equal(images[true], images[false]) {
			t.Fatalf("conditional branches are not discriminating: first=%d second=%d", len(images[true]), len(images[false]))
		}
		wrongTag := t7ConditionalAnyView(t, rt, conditional, conditionalWitness, stackType, stackWitness, false, "first")
		wrongTagBox := b.boxAnyView(t, wrongTag)
		wrongTag.Destroy()
		defer b.releaseView(t, wrongTagBox)
		wrongTagPNG := renderBytes(t, b, wrongTagBox, t.TempDir(), "first-second-tag.png")
		if !bytes.Equal(images[true], wrongTagPNG) {
			t.Fatalf("discriminator changed an erased conditional render: first=%d second-tag=%d", len(images[true]), len(wrongTagPNG))
		}
		t.Logf("discriminator is inert for _ConditionalContent<AnyView, AnyView>: %d bytes", len(wrongTagPNG))
	})
}

func t7ConditionalMetadata(t testT, rt *swiftruntime.Runtime, view swiftruntime.Protocol) swiftruntime.Type {
	t.Helper()
	if conditional, err := rt.TypeByMangledName(t7ConditionalMangled); err == nil {
		return conditional
	}
	anyView, err := rt.TypeByMangledName("7SwiftUI7AnyViewV")
	if err != nil {
		t.Fatalf("AnyView metadata for generic fallback: %v", err)
	}
	anyViewWitness, ok := anyView.Conformance(view)
	if !ok {
		t.Fatal("AnyView does not conform to View")
	}
	fn, err := rt.Symbol("swift_getGenericMetadata")
	if err != nil {
		t.Fatalf("generic metadata fallback resolver: %v", err)
	}
	descriptor, err := rt.Symbol("$s7SwiftUI19_ConditionalContentVMn")
	if err != nil {
		t.Fatalf("_ConditionalContent descriptor for generic fallback: %v", err)
	}
	// Generic argument vectors contain all type metadata before their
	// requirement witnesses. VStack has one of each, so T1 could not expose
	// this ordering distinction.
	arguments := [4]uintptr{anyView.Pointer(), anyView.Pointer(), anyViewWitness, anyViewWitness}
	var pinner runtime.Pinner
	pinner.Pin(&arguments[0])
	result, err := swiftcall.Invoke(fn, 0, 0, []swiftcall.Arg{
		swiftcall.Int(0),
		swiftcall.Int(uintptr(unsafe.Pointer(&arguments[0]))),
		swiftcall.Int(descriptor),
	})
	pinner.Unpin()
	runtime.KeepAlive(arguments)
	if err != nil || result.R1 == 0 {
		t.Fatalf("swift_getGenericMetadata(_ConditionalContent) = %#x, %v", result.R1, err)
	}
	conditional, err := rt.TypeFromPointer(result.R1)
	if err != nil {
		t.Fatalf("_ConditionalContent type from generic metadata: %v", err)
	}
	return conditional
}

func t7ConditionalAnyView(t testT, rt *swiftruntime.Runtime, conditional swiftruntime.Type, conditionalWitness uintptr, stackType swiftruntime.Type, stackWitness uintptr, branch bool, text string) *swiftruntime.ManagedValue {
	t.Helper()
	child := directTextAnyView(t, rt, text)
	childMoved := false
	defer func() {
		if !childMoved {
			_ = child.Destroy()
		}
	}()
	value, err := swiftruntime.NewManagedValue(conditional)
	if err != nil {
		t.Fatal(err)
	}
	valueMoved := false
	defer func() {
		if !valueMoved {
			_ = value.Destroy()
		}
	}()
	// swiftc measures this instantiation as an AnyView payload followed by a
	// one-byte discriminator: first is 0 and second is 1. Its 16-byte stride
	// comes from metadata; no source-layout arithmetic is used here.
	*(*uintptr)(value.Pointer()) = *(*uintptr)(child.Pointer())
	if !branch {
		*(*byte)(unsafe.Add(value.Pointer(), 8)) = 1
	}
	value.SetInitialized()
	childMoved = true
	child.Discard()

	stack := makeT1Stack(t, rt, stackType, conditional, conditionalWitness, value, t7ConditionalCallbackAddress())
	valueMoved = true
	value.Discard()
	defer stack.Destroy()
	return eraseT1Stack(t, rt, stack, stackType, stackWitness)
}

// Same budget and the same reasoning as TestT1TupleViewMutation: 10s against a
// measured 0.74-1.23s over 20 idle runs and 1.12-1.20s over 20 loaded runs,
// 8.3x the slowest loaded run. This child had not yet been seen to overrun its
// 2s, but it carried the same margin as the one that did.
func TestT7ConditionalContentMutation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestT7ConditionalContent$", "-test.timeout=10s", "-test.v")
	cmd.Env = append(os.Environ(), "SWIFTUI_T7_WRONG_BRANCH=1")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("wrong conditional branch unexpectedly passed:\n%s", out)
	}
	if !bytes.Contains(out, []byte("direct and bridge")) {
		t.Fatalf("wrong conditional branch failed for the wrong reason:\n%s", out)
	}
	if ctx.Err() != nil {
		t.Fatalf("wrong conditional branch timed out: %s", out)
	}
}
