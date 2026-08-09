//go:build darwin && arm64 && cgo && swiftuioracle

package swiftuiprobe

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/tmc/swiftgo/swiftruntime"
)

// TestT18NestedIdentity asks Gate 1's question at the actual static v2
// topology: stateful AnyView leaves below an erased TupleView/VStack fold.
func TestT18NestedIdentity(t *testing.T) {
	if os.Getenv("SWIFTUI_T18_CHILD") != "1" {
		t.Skip("run by TestT18NestedIdentityOracle and TestT18NestedIdentityMutation")
	}
	onMain(t, func(t testT) {
		b, rt := openBridge(t), openSwiftUI(t)
		first := t18IdentityTree(t, rt, b, false)
		window := t10HostWindow(t, rt, first)
		host := t10WindowContentView(window)
		if host == 0 {
			t.Fatal("nested identity host content view is nil")
		}
		before := t14Render(t, host, "before")

		breakIdentity := os.Getenv("SWIFTUI_T18_BREAK_IDENTITY") == "1"
		t14SetRoot(t, rt, host, t18IdentityTree(t, rt, b, breakIdentity))
		after := t14Render(t, host, "after")
		fresh := t10HostWindow(t, rt, t18IdentityTree(t, rt, b, false))
		freshImage := t14Render(t, t10WindowContentView(fresh), "fresh")
		if bytes.Equal(before, freshImage) {
			t.Fatalf("nested identity discriminator is blind: persistent and fresh both %d bytes", len(before))
		}
		if breakIdentity {
			if bytes.Equal(before, after) {
				t.Fatal("nested identity-break mutation did not reset state")
			}
			fmt.Fprintln(os.Stderr, "swiftgo T18 nested identity-break mutation active")
			os.Exit(1)
		}
		if !bytes.Equal(before, after) {
			t.Fatalf("nested AnyView replacement reset state: %d and %d bytes", len(before), len(after))
		}
		fmt.Fprintln(os.Stderr, "swiftgo T18 nested identity oracle active")
		os.Exit(0)
	})
}

func t18IdentityTree(t testT, rt *swiftruntime.Runtime, b bridge, breakIdentity bool) *swiftruntime.ManagedValue {
	t.Helper()
	first := t14IdentityView(t, rt, b.identityNew, t14IdentityNew)
	secondInit, secondName := b.identityNew, t14IdentityNew
	if breakIdentity {
		secondInit, secondName = b.identityBreakNew, t14IdentityBreakNew
	}
	second := t14IdentityView(t, rt, secondInit, secondName)
	return t18Stack(t, rt, first, second)
}

func t18Stack(t testT, rt *swiftruntime.Runtime, first, second *swiftruntime.ManagedValue) *swiftruntime.ManagedValue {
	t.Helper()
	view, err := rt.ProtocolBySymbol("$s7SwiftUI4ViewMp")
	if err != nil {
		t.Fatal(err)
	}
	tuple, err := rt.TypeByMangledName(t1TupleViewMangled)
	if err != nil {
		t.Fatal(err)
	}
	tupleWitness, ok := tuple.Conformance(view)
	if !ok {
		t.Fatal("TupleView<(AnyView, AnyView)> does not conform to View")
	}
	stackType, err := t1StackMetadata(t, rt, tuple, tupleWitness, true)
	if err != nil {
		t.Fatalf("VStack<TupleView<(AnyView, AnyView)>> metadata: %v", err)
	}
	stackWitness, ok := stackType.Conformance(view)
	if !ok {
		t.Fatal("VStack<TupleView<(AnyView, AnyView)>> does not conform to View")
	}
	content, err := swiftruntime.NewManagedValue(tuple)
	if err != nil {
		t.Fatal(err)
	}
	*(*[2]uintptr)(content.Pointer()) = [2]uintptr{*(*uintptr)(first.Pointer()), *(*uintptr)(second.Pointer())}
	content.SetInitialized()
	first.Discard()
	second.Discard()
	stack := makeT1Stack(t, rt, stackType, tuple, tupleWitness, content, t1TupleViewCallbackAddress())
	content.Discard()
	return eraseT1Stack(t, rt, stack, stackType, stackWitness)
}

func TestT18NestedIdentityOracle(t *testing.T) {
	t18IdentityChild(t, nil, "swiftgo T18 nested identity oracle active", false)
}

func TestT18NestedIdentityMutation(t *testing.T) {
	t18IdentityChild(t, []string{"SWIFTUI_T18_BREAK_IDENTITY=1"}, "swiftgo T18 nested identity-break mutation active", true)
}

func t18IdentityChild(t testT, extra []string, marker string, wantFailure bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestT18NestedIdentity$", "-test.timeout=15s")
	cmd.Env = append(os.Environ(), "SWIFTUI_T18_CHILD=1")
	cmd.Env = append(cmd.Env, extra...)
	out, err := cmd.CombinedOutput()
	if (wantFailure && err == nil) || (!wantFailure && err != nil) || !bytes.Contains(out, []byte(marker)) || ctx.Err() != nil {
		t.Fatalf("nested identity child: %v: %s", err, out)
	}
}
