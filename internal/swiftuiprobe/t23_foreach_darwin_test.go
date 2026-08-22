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

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

const (
	// Both the Range<Int> and generic collection-with-id initializers are
	// exported from SwiftUICore on this SDK. The latter still needs a measured
	// KeyPath<Int, Int> construction path and indirect content closure.
	t23ForEachInit    = "$s7SwiftUI7ForEachVAASnySiGRszSiRs_AA4ViewR0_rlE_7contentACyADSiq0_GAD_q0_SictcfC"
	t23ForEachMangled = "7SwiftUI7ForEachVySnySiGSiAA7AnyViewVG"
	t23KeyedInit      = "$s7SwiftUI7ForEachVA2A4ViewR0_rlE_2id7contentACyxq_q0_Gx_s7KeyPathCy7ElementQzq_Gq0_AKctcfC"
)

// TestT23ForEach constructs ForEach<Range<Int>, Int, AnyView> from a
// hand-built content closure, renders it, and drives child state identity
// through count changes. T8 refused this family on export and reabstraction
// grounds; both walls are attacked directly here.
//
// Kill criterion, fixed in advance: if the exported initializer cannot be
// invoked with a hand-built (Int) -> @out AnyView closure, or the rendered
// output fails the count differential (0..<2 versus 0..<1), or child zero's
// state does not survive the 1 -> 2 -> 1 count round trip, the refusal
// stands and the failing stage is named by the assertion that caught it.
func TestT23ForEach(t *testing.T) {
	if os.Getenv("SWIFTUI_T23_CHILD") != "1" {
		t.Skip("run by TestT23ForEachOracle and its mutations")
	}
	onMain(t, func(t testT) {
		b, rt := openBridge(t), openSwiftUI(t)
		retain, err := rt.Symbol("swift_retain")
		if err != nil {
			t.Fatal(err)
		}
		t23SetRetain(retain)
		dealloc, err := rt.Symbol("swift_deallocObject")
		if err != nil {
			t.Fatal(err)
		}
		t23SetDealloc(dealloc)

		// Phase A: construction and count/content differentials with
		// plain Text leaves.
		alpha := directTextAnyView(t, rt, "fe-alpha")
		defer t23Destroy(t, alpha)
		beta := directTextAnyView(t, rt, "fe-beta")
		defer t23Destroy(t, beta)
		t23SetTable(0, *(*uintptr)(alpha.Pointer()))
		t23SetTable(1, *(*uintptr)(beta.Pointer()))
		two := t23Render(t, rt, 2, "two")
		one := t23Render(t, rt, 1, "one")
		if bytes.Equal(two, one) {
			t.Fatalf("ForEach count differential is blind: 0..<2 and 0..<1 both %d bytes", len(two))
		}
		if os.Getenv("SWIFTUI_T23_SWAP") == "1" {
			t23SetTable(0, *(*uintptr)(beta.Pointer()))
			t23SetTable(1, *(*uintptr)(alpha.Pointer()))
		}
		again := t23Render(t, rt, 2, "again")
		if !bytes.Equal(two, again) {
			if os.Getenv("SWIFTUI_T23_SWAP") == "1" {
				fmt.Fprintf(os.Stderr, "swiftgo T23 swapped-content mutation active: %d and %d bytes\n", len(two), len(again))
				os.Exit(1)
			}
			t.Fatalf("identical ForEach renders differ: %d and %d bytes", len(two), len(again))
		}

		// Compiled-Swift control: this uses the same ForEach range and stateful
		// leaf as Phase B, but no hand-built content closure. It establishes
		// that the AppKit image path can see this exact stateful composition
		// before a blank direct construction is attributed to our ABI work.
		nativeOne := t23RenderNativeIdentity(t, rt, b.identityForEachNew, 1, "native-one")
		nativeTwo := t23RenderNativeIdentity(t, rt, b.identityForEachNew, 2, "native-two")
		if bytes.Equal(nativeOne, nativeTwo) {
			t.Fatalf("compiled Swift ForEach identity control is blind: 0..<1 and 0..<2 both %d bytes", len(nativeOne))
		}
		// Phase B: state identity through count changes. The stateful
		// bridge leaf renders its @State serial, so a preserved child
		// keeps its first render and a re-created child cannot.
		leafA := t14IdentityView(t, rt, b.identityNew, t14IdentityNew)
		defer t23Destroy(t, leafA)
		t23SetTable(0, *(*uintptr)(leafA.Pointer()))
		window := t10HostWindow(t, rt, t23ForEachAnyView(t, rt, 1))
		host := t10WindowContentView(window)
		if host == 0 {
			t.Fatal("ForEach identity host content view is nil")
		}
		// A stateful leaf beneath ForEach may attach its property graph on a
		// deferred layout pass. Give the initial host the same chance to settle
		// as each replacement below before deciding that it rendered blank.
		t23Pump(0.1)
		before := t14Render(t, host, "before")

		leafGrow := t14IdentityView(t, rt, b.identityNew, t14IdentityNew)
		defer t23Destroy(t, leafGrow)
		leafB := t14IdentityView(t, rt, b.identityNew, t14IdentityNew)
		defer t23Destroy(t, leafB)
		t23SetTable(0, *(*uintptr)(leafGrow.Pointer()))
		t23SetTable(1, *(*uintptr)(leafB.Pointer()))
		t14SetRoot(t, rt, host, t23ForEachAnyView(t, rt, 2))
		t23Pump(0.1)
		grown := t14Render(t, host, "grown")
		if bytes.Equal(grown, before) {
			t.Fatal("ForEach count growth did not change the render")
		}

		shrinkInit, shrinkName := b.identityNew, t14IdentityNew
		if os.Getenv("SWIFTUI_T23_BREAK") == "1" {
			shrinkInit, shrinkName = b.identityBreakNew, t14IdentityBreakNew
		}
		leafShrink := t14IdentityView(t, rt, shrinkInit, shrinkName)
		defer t23Destroy(t, leafShrink)
		t23SetTable(0, *(*uintptr)(leafShrink.Pointer()))
		t14SetRoot(t, rt, host, t23ForEachAnyView(t, rt, 1))
		t23Pump(0.1)
		after := t14Render(t, host, "after")

		fresh := t14IdentityView(t, rt, b.identityNew, t14IdentityNew)
		defer t23Destroy(t, fresh)
		t23SetTable(0, *(*uintptr)(fresh.Pointer()))
		freshWindow := t10HostWindow(t, rt, t23ForEachAnyView(t, rt, 1))
		freshImage := t14Render(t, t10WindowContentView(freshWindow), "fresh")
		if bytes.Equal(before, freshImage) {
			t.Fatalf("ForEach identity discriminator is blind: persistent and fresh both %d bytes", len(before))
		}
		if !bytes.Equal(before, after) {
			if os.Getenv("SWIFTUI_T23_BREAK") == "1" {
				fmt.Fprintf(os.Stderr, "swiftgo T23 identity-break mutation active: %d and %d bytes\n", len(before), len(after))
				os.Exit(1)
			}
			t.Fatalf("ForEach child state lost across 1->2->1 count change: %d and %d bytes", len(before), len(after))
		}

		// The generic collection-with-id initializer must remain reachable. An
		// earlier version of this test checked a chimera mangled name and treated
		// its absence as evidence that this initializer was unavailable.
		keyedInit := t23KeyedInit
		if os.Getenv("SWIFTUI_T23_KEYED_SYMBOL_MUTATION") == "1" {
			keyedInit += "NOPE"
		}
		if _, err := rt.Symbol(keyedInit); err != nil {
			if os.Getenv("SWIFTUI_T23_KEYED_SYMBOL_MUTATION") == "1" {
				fmt.Fprintf(os.Stderr, "swiftgo T23 keyed-init symbol mutation active: %v\n", err)
				os.Exit(1)
			}
			t.Fatalf("ForEach collection-id initializer: %v", err)
		}
		runtime.GC()
		fmt.Fprintln(os.Stderr, "swiftgo T23 ForEach oracle active")
		os.Exit(0)
	})
}

func t23Destroy(t testT, value *swiftruntime.ManagedValue) {
	t.Helper()
	if err := value.Destroy(); err != nil {
		t.Errorf("destroy ForEach value: %v", err)
	}
}

// t23NativeIdentityForEach builds the compiled-Swift control used to separate
// a host-rendering limitation from the direct content-closure path.
func t23NativeIdentityForEach(t testT, rt *swiftruntime.Runtime, init uintptr, count int64) *swiftruntime.ManagedValue {
	t.Helper()
	typ, err := rt.TypeByMangledName("7SwiftUI7AnyViewV")
	if err != nil {
		t.Fatal(err)
	}
	value, err := swiftruntime.NewManagedValue(typ)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := swiftcall.Invoke(init, 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(value.Pointer())), swiftcall.Int(uintptr(count)),
	}); err != nil {
		_ = value.Destroy()
		t.Fatalf("SUIIdentityForEachNew: %v", err)
	}
	value.SetInitialized()
	return value
}

func t23RenderNativeIdentity(t testT, rt *swiftruntime.Runtime, init uintptr, count int64, name string) []byte {
	t.Helper()
	window := t10HostWindow(t, rt, t23NativeIdentityForEach(t, rt, init, count))
	host := t10WindowContentView(window)
	if host == 0 {
		t.Fatalf("compiled Swift ForEach %s host content view is nil", name)
	}
	t23Pump(0.1)
	image := t14Render(t, host, name)
	t10WindowOrderOut(window)
	return image
}

// t23Context allocates the ordinary closure context measured from the
// compiled ForEach fixture: one capture at +16 and a 24-byte Swift heap
// object. Binding's @isolated(any) context is 48 bytes with its capture at
// +32; reusing it here made plain Text work but left stateful leaves blank.
func t23Context(t testT, rt *swiftruntime.Runtime, table uintptr) uintptr {
	t.Helper()
	alloc, err := rt.Symbol("swift_allocObject")
	if err != nil {
		t.Fatal(err)
	}
	r, err := swiftcall.Invoke(alloc, 0, 0, []swiftcall.Arg{
		swiftcall.Int(t23ContextIsa()), swiftcall.Int(24), swiftcall.Int(7),
	})
	if err != nil || r.R1 == 0 {
		t.Fatalf("swift_allocObject(ForEach context): %#x, %v", r.R1, err)
	}
	t23ContextFill(r.R1, table)
	return r.R1
}

// t23ForEachAnyView builds ForEach(0..<count) over the C view table with a
// hand-built content closure and erases it to AnyView.
func t23ForEachAnyView(t testT, rt *swiftruntime.Runtime, count int64) *swiftruntime.ManagedValue {
	t.Helper()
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
	feType, err := rt.TypeByMangledName(t23ForEachMangled)
	if err != nil {
		t.Fatalf("ForEach<Range<Int>, Int, AnyView> metadata: %v", err)
	}
	feWitness, ok := feType.Conformance(view)
	if !ok {
		t.Fatal("ForEach<Range<Int>, Int, AnyView> does not conform to View")
	}
	init, err := rt.Symbol(t23ForEachInit)
	if err != nil {
		t.Fatalf("ForEach(_:content:) symbol: %v", err)
	}
	ctx := t23Context(t, rt, t23TableAddress())
	fe, err := swiftruntime.NewManagedValue(feType)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := swiftcall.Invoke(init, 0, uintptr(fe.Pointer()), []swiftcall.Arg{
		swiftcall.Int(0), swiftcall.Int(uintptr(count)),
		swiftcall.Int(t23ContentAddress()), swiftcall.Int(ctx),
		swiftcall.Int(anyType.Pointer()), swiftcall.Int(anyWitness),
	}); err != nil {
		t.Fatalf("ForEach.init(_:content:): %v", err)
	}
	fe.SetInitialized()
	erased := eraseT1Stack(t, rt, fe, feType, feWitness)
	// The count marker makes root replacement observable to SwiftUI while the
	// ForEach remains at a stable position in the same binary-fold topology.
	// Without another changed value, NSHostingView retains the old erased root
	// and does not reconcile the Range stored beneath a stateful child.
	marker := directTextAnyView(t, rt, fmt.Sprintf("t23-count-%d", count))
	tupleType, err := rt.TypeByMangledName(t1TupleViewMangled)
	if err != nil {
		t.Fatalf("TupleView<(AnyView, AnyView)> metadata: %v", err)
	}
	tupleWitness, ok := tupleType.Conformance(view)
	if !ok {
		t.Fatal("TupleView<(AnyView, AnyView)> does not conform to View")
	}
	content := t9Pair(t, rt, anyType, tupleType, tupleWitness, erased, marker)
	// Host the ForEach inside a VStack, the same fold shape the package
	// ships. A bare ForEach root renders, but root replacement does not
	// propagate a child-count change through NSHostingView.
	anyView, ok := anyType.Conformance(view)
	if !ok {
		t.Fatal("AnyView does not conform to View")
	}
	stackType, err := t1StackMetadata(t, rt, anyType, anyView, false)
	if err != nil {
		t.Fatalf("VStack<AnyView> metadata: %v", err)
	}
	stackWitness, ok := stackType.Conformance(view)
	if !ok {
		t.Fatal("VStack<AnyView> does not conform to View")
	}
	stack := makeT1Stack(t, rt, stackType, anyType, anyView, content, e5AnyViewCallbackAddress())
	content.Discard()
	return eraseT1Stack(t, rt, stack, stackType, stackWitness)
}

// t23Render hosts ForEach(0..<count) in a window and renders it.
func t23Render(t testT, rt *swiftruntime.Runtime, count int64, name string) []byte {
	t.Helper()
	window := t10HostWindow(t, rt, t23ForEachAnyView(t, rt, count))
	host := t10WindowContentView(window)
	if host == 0 {
		t.Fatalf("ForEach %s host content view is nil", name)
	}
	image := t14Render(t, host, name)
	t10WindowOrderOut(window)
	return image
}

func TestT23ForEachOracle(t *testing.T) {
	t23Child(t, nil, "swiftgo T23 ForEach oracle active", false)
}

// TestT23SwappedContentMutation swaps the two table entries behind the same
// closure. The rebuilt render must differ, going RED at the equality
// assertion that certifies the content mapping.
func TestT23SwappedContentMutation(t *testing.T) {
	t23Child(t, []string{"SWIFTUI_T23_SWAP=1"}, "swiftgo T23 swapped-content mutation active", true)
}

// TestT23IdentityBreakMutation swaps the shrink leaf for a different leaf
// type, breaking structural identity at child zero. The 1->2->1 round trip
// must then fail its own equality assertion.
func TestT23IdentityBreakMutation(t *testing.T) {
	t23Child(t, []string{"SWIFTUI_T23_BREAK=1"}, "swiftgo T23 identity-break mutation active", true)
}

// TestT23KeyedInitializerMutation corrupts the exported generic initializer
// name. It must fail at the symbol assertion that replaced T23's vacuous
// negative witness.
func TestT23KeyedInitializerMutation(t *testing.T) {
	t23Child(t, []string{"SWIFTUI_T23_KEYED_SYMBOL_MUTATION=1"}, "swiftgo T23 keyed-init symbol mutation active", true)
}

func t23Child(t *testing.T, extra []string, marker string, wantFailure bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestT23ForEach$", "-test.timeout=35s")
	cmd.Env = append(os.Environ(), "SWIFTUI_T23_CHILD=1")
	cmd.Env = append(cmd.Env, extra...)
	out, err := cmd.CombinedOutput()
	if (wantFailure && err == nil) || (!wantFailure && err != nil) || !bytes.Contains(out, []byte(marker)) || ctx.Err() != nil {
		t.Fatalf("ForEach child: %v: %s", err, out)
	}
}

// TestT23RawContentMutation removes the content trampoline. The Int element
// arrives correctly in x0, but the AnyView result is indirect through x8 and
// the context is in x20; the raw purego registration read x1 and x2. The
// content closure faulted 10 of 10 child runs before the trampoline and 0 of 10
// after.
func TestT23RawContentMutation(t *testing.T) {
	t.Setenv("SWIFTUI_T23_CHILD", "1")
	rawCallbackMutation(t, "^TestT23ForEach$", "SWIFTUI_T23_RAW_CONTENT", "t23_foreach_darwin.go")
}
