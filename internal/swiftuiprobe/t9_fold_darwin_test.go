//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"bytes"
	"fmt"
	"os"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

// TestT9TupleFold asks whether erasing an interior TupleView preserves its
// children in VStack's view list. The bridge is a test-only PNG oracle.
func TestT9TupleFold(t *testing.T) {
	for _, n := range []int{1, 4, 5, 11} {
		t.Run(fmt.Sprintf("n=%d", n), func(t *testing.T) { t9Fold(t, n) })
	}
}

func t9Fold(t *testing.T, n int) {
	onMain(t, func(t testT) {
		b, rt := openBridge(t), openSwiftUI(t)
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
		tupleType, err := rt.TypeByMangledName(t1TupleViewMangled)
		if err != nil {
			t.Fatal(err)
		}
		tupleWitness, ok := tupleType.Conformance(view)
		if !ok {
			t.Fatal("TupleView does not conform to View")
		}
		count := n
		if os.Getenv("SWIFTUI_T9_DROP_LAST") == "1" {
			count--
		}
		children := make([]*swiftruntime.ManagedValue, count)
		bridgeChildren := make([]uintptr, n)
		for i := 0; i < n; i++ {
			text := fmt.Sprintf("T9-%02d", i+1)
			bridgeChildren[i] = b.textView(t, text)
			if i < count {
				children[i] = directTextAnyView(t, rt, text)
			}
		}
		defer func() {
			for _, x := range bridgeChildren {
				b.releaseView(t, x)
			}
		}()
		dir := t.TempDir()
		checkVStackOracle(t, b, bridgeChildren, dir)
		var root *swiftruntime.ManagedValue
		if os.Getenv("SWIFTUI_T9_RIGHT_SPINE") == "1" {
			root = t9RightSpine(t, rt, anyType, tupleType, tupleWitness, children)
		} else {
			root = t9Balanced(t, rt, anyType, tupleType, tupleWitness, children)
		}
		defer root.Destroy()
		stackType, err := t1StackMetadata(t, rt, anyType, anyWitness, false)
		if err != nil {
			t.Fatal(err)
		}
		stackWitness, ok := stackType.Conformance(view)
		if !ok {
			t.Fatal("VStack<AnyView> does not conform to View")
		}
		stack := makeT1Stack(t, rt, stackType, anyType, anyWitness, root, e5AnyViewCallbackAddress())
		root.Discard()
		defer stack.Destroy()
		any := eraseT1Stack(t, rt, stack, stackType, stackWitness)
		defer any.Destroy()
		direct := b.boxAnyView(t, any)
		defer b.releaseView(t, direct)
		bridge := b.vstackView(t, bridgeChildren)
		defer b.releaseView(t, bridge)
		directPNG := renderBytesSize(t, b, direct, dir, "direct.png", 256, 256)
		bridgePNG := renderBytesSize(t, b, bridge, dir, "bridge.png", 256, 256)
		if !bytes.Equal(directPNG, bridgePNG) {
			if os.Getenv("SWIFTUI_T9_DROP_LAST") == "1" {
				fmt.Fprintln(os.Stderr, "direct and bridge folded VStack differ")
				os.Exit(1)
			}
			t.Fatalf("direct and bridge folded %d-child VStack differ: %d and %d bytes", n, len(directPNG), len(bridgePNG))
		}
		if len(directPNG) <= 178 {
			t.Fatalf("folded %d-child VStack is blank: %d bytes", n, len(directPNG))
		}
		if n > 1 {
			prev := b.vstackView(t, bridgeChildren[:n-1])
			defer b.releaseView(t, prev)
			if bytes.Equal(directPNG, renderBytesSize(t, b, prev, dir, "previous.png", 256, 256)) {
				t.Fatalf("%d-child fold equals %d-child control", n, n-1)
			}
		}
		t.Logf("folded %d-child VStack: %d bytes", n, len(directPNG))
	})
}

// checkVStackOracle establishes that the fixture render can distinguish
// visible child counts before it is used to judge the direct fold.
func checkVStackOracle(t testT, b bridge, children []uintptr, dir string) {
	t.Helper()
	max := len(children)
	if max > 4 {
		max = 4
	}
	seen := make([][]byte, max)
	for n := 1; n <= max; n++ {
		view := b.vstackView(t, children[:n])
		png := renderBytesSize(t, b, view, dir, fmt.Sprintf("oracle-%d.png", n), 256, 256)
		b.releaseView(t, view)
		if len(png) <= 178 {
			t.Fatalf("bridge %d-child oracle is blank: %d bytes", n, len(png))
		}
		for previous := 0; previous < n-1; previous++ {
			if bytes.Equal(png, seen[previous]) {
				t.Fatalf("bridge oracle cannot distinguish %d and %d children at 256x256", previous+1, n)
			}
		}
		seen[n-1] = png
	}
}

func t9Balanced(t testT, rt *swiftruntime.Runtime, anyType, tupleType swiftruntime.Type, tupleWitness uintptr, xs []*swiftruntime.ManagedValue) *swiftruntime.ManagedValue {
	t.Helper()
	if len(xs) == 1 {
		return xs[0]
	}
	mid := len(xs) / 2
	return t9Pair(t, rt, anyType, tupleType, tupleWitness, t9Balanced(t, rt, anyType, tupleType, tupleWitness, xs[:mid]), t9Balanced(t, rt, anyType, tupleType, tupleWitness, xs[mid:]))
}

func t9RightSpine(t testT, rt *swiftruntime.Runtime, anyType, tupleType swiftruntime.Type, tupleWitness uintptr, xs []*swiftruntime.ManagedValue) *swiftruntime.ManagedValue {
	t.Helper()
	if len(xs) == 1 {
		return xs[0]
	}
	return t9Pair(t, rt, anyType, tupleType, tupleWitness, xs[0], t9RightSpine(t, rt, anyType, tupleType, tupleWitness, xs[1:]))
}

func t9Pair(t testT, rt *swiftruntime.Runtime, anyType, tupleType swiftruntime.Type, tupleWitness uintptr, left, right *swiftruntime.ManagedValue) *swiftruntime.ManagedValue {
	t.Helper()
	tuple, err := swiftruntime.NewManagedValue(tupleType)
	if err != nil {
		t.Fatal(err)
	}
	*(*[2]uintptr)(tuple.Pointer()) = [2]uintptr{*(*uintptr)(left.Pointer()), *(*uintptr)(right.Pointer())}
	tuple.SetInitialized()
	left.Discard()
	right.Discard()
	init, err := rt.Symbol("$s7SwiftUI7AnyViewVyACxcAA0D0RzlufC")
	if err != nil {
		t.Fatal(err)
	}
	result, err := swiftcall.Invoke(init, 0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(tuple.Pointer())), swiftcall.Int(tupleType.Pointer()), swiftcall.Int(tupleWitness)})
	if err != nil || result.R1 == 0 {
		t.Fatalf("AnyView.init(TupleView): %#x, %v", result.R1, err)
	}
	tuple.Discard()
	any, err := swiftruntime.NewManagedValue(anyType)
	if err != nil {
		t.Fatal(err)
	}
	*(*uintptr)(any.Pointer()) = result.R1
	any.SetInitialized()
	return any
}

// TestT9TupleFoldRightSpine runs the fold's other associativity arm.
//
// t9Balanced and t9RightSpine build different trees for n > 2 -- balanced
// splits at the midpoint, the spine pairs each child with the fold of the
// rest -- and both must erase to the same view list. SWIFTUI_T9_RIGHT_SPINE
// selected that arm and nothing set it, so the property was asserted nowhere
// and the arm had no caller: a knob that no longer mutated would have been
// indistinguishable from one that worked.
func TestT9TupleFoldRightSpine(t *testing.T) {
	out, err := runChild(t, "TestT9TupleFold/n=5/right-spine",
		[]string{"SWIFTUI_T9_RIGHT_SPINE=1"}, "-test.run=^TestT9TupleFold$/n=5$")
	if err != nil {
		t.Fatalf("right-spine fold does not match the bridge: %s", out)
	}
}

// TestT9TupleFoldRightSpineMutation shows the arm above can fail.
//
// Passing proves the two arms agree; it does not prove the spine was rendered
// and compared at all, and a short-circuited arm would agree just as well.
// Composing it with the drop-last mutation separates those: the spine path
// must still catch a missing child.
func TestT9TupleFoldRightSpineMutation(t *testing.T) {
	out, err := runChild(t, "TestT9TupleFold/n=5/right-spine-dropped",
		[]string{"SWIFTUI_T9_RIGHT_SPINE=1", "SWIFTUI_T9_DROP_LAST=1"},
		"-test.run=^TestT9TupleFold$/n=5$")
	if err == nil {
		t.Fatalf("right-spine fold missed a dropped child: %s", out)
	}
	if !bytes.Contains(out, []byte("direct and bridge folded VStack differ")) {
		t.Fatalf("right-spine dropped child failed for wrong reason: %s", out)
	}
}

func TestT9TupleFoldMutation(t *testing.T) {
	out, err := runChild(t, "TestT9TupleFold/n=5", []string{"SWIFTUI_T9_DROP_LAST=1"},
		"-test.run=^TestT9TupleFold$/n=5$")
	if err == nil {
		t.Fatalf("dropped child unexpectedly passed: %s", out)
	}
	if !bytes.Contains(out, []byte("direct and bridge folded VStack differ")) {
		t.Fatalf("dropped child failed for wrong reason: %s", out)
	}
}
