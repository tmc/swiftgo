//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"bytes"
	"fmt"
	"os"
	"testing"

	"github.com/tmc/swiftgo/swiftarray"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

const keyedForEachMangledName = "7SwiftUI7ForEachVySaySiGSiAA7AnyViewVG"

func TestT29CompiledKeyedIdentityControl(t *testing.T) {
	onMain(t, func(t testT) {
		b, rt := openBridge(t), openSwiftUI(t)
		forward := foreachRenderNativeIdentity(t, rt, b.identityKeyedForEachNew, 0, "t29-control-forward")
		reverse := foreachRenderNativeIdentity(t, rt, b.identityKeyedForEachNew, 1, "t29-control-reverse")
		if bytes.Equal(forward, reverse) {
			t.Fatalf("compiled keyed identity control is blind: both %d bytes", len(forward))
		}
	})
}

func TestT29CompiledKeyPath(t *testing.T) {
	onMain(t, func(t testT) {
		b, rt := openBridge(t), openSwiftUI(t)
		view, err := rt.ProtocolBySymbol("$s7SwiftUI4ViewMp")
		if err != nil {
			t.Fatal(err)
		}
		collection, err := rt.ProtocolBySymbol("$sSkMp")
		if err != nil {
			t.Fatal(err)
		}
		hashable, err := rt.ProtocolBySymbol("$sSHMp")
		if err != nil {
			t.Fatal(err)
		}
		intType, err := rt.TypeByMangledName("Si")
		if err != nil {
			t.Fatal(err)
		}
		arrayType, err := rt.TypeByMangledName("SaySiG")
		if err != nil {
			t.Fatal(err)
		}
		anyType, err := rt.TypeByMangledName("7SwiftUI7AnyViewV")
		if err != nil {
			t.Fatal(err)
		}
		feType, err := rt.TypeByMangledName(keyedForEachMangledName)
		if err != nil {
			t.Fatal(err)
		}
		arrayWitness, ok := arrayType.Conformance(collection)
		if !ok {
			t.Fatal("Array<Int> lacks RandomAccessCollection")
		}
		intWitness, ok := intType.Conformance(hashable)
		if !ok {
			t.Fatal("Int lacks Hashable")
		}
		anyWitness, ok := anyType.Conformance(view)
		if !ok {
			t.Fatal("AnyView lacks View")
		}
		feWitness, ok := feType.Conformance(view)
		if !ok {
			t.Fatal("keyed ForEach lacks View")
		}

		alloc, err := swiftarray.NewAllocator()
		if err != nil {
			t.Fatal(err)
		}
		keyedResetIdentityCounter(t, b, 0)
		alpha := t14IdentityView(t, rt, b.identityNew, t14IdentityNew)
		defer foreachDestroy(t, alpha)
		beta := t14IdentityView(t, rt, b.identityNew, t14IdentityNew)
		defer foreachDestroy(t, beta)
		keyedSetTable(0, 0, *(*uintptr)(alpha.Pointer()))
		keyedSetTable(0, 1, *(*uintptr)(beta.Pointer()))
		retain, err := rt.Symbol("swift_retain")
		if err != nil {
			t.Fatal(err)
		}
		keyedSetRetain(retain)
		keyedResetContentCalls()
		release, err := rt.Symbol("swift_release")
		if err != nil {
			t.Fatal(err)
		}
		dealloc, err := rt.Symbol("swift_deallocObject")
		if err != nil {
			t.Fatal(err)
		}
		foreachSetDealloc(dealloc)
		keyPath := uintptr(0)
		if os.Getenv("SWIFTUI_T29_HAND_BUILT_KEYPATH") == "1" {
			get, err := rt.Symbol("swift_getKeyPath")
			if err != nil {
				t.Fatal(err)
			}
			result, err := swiftcall.Invoke(get, 0, 0, []swiftcall.Arg{swiftcall.Int(keyedSelfKeyPathPattern()), swiftcall.Int(0)})
			if err != nil || result.R1 == 0 {
				t.Fatalf("swift_getKeyPath(\\.self): %#x, %v", result.R1, err)
			}
			keyPath = result.R1
		} else {
			result, err := swiftcall.Invoke(b.intSelfKeyPath, 0, 0, nil)
			if err != nil || result.R1 == 0 {
				t.Fatalf("SUIIntSelfKeyPath: %#x, %v", result.R1, err)
			}
			keyPath = result.R1
		}
		defer func() { _, _ = swiftcall.Invoke(release, 0, 0, []swiftcall.Arg{swiftcall.Int(keyPath)}) }()
		init, err := rt.Symbol(foreachKeyedInitSymbol)
		if err != nil {
			t.Fatal(err)
		}
		out := keyedAnyView(t, rt, alloc, init, feType, feWitness, intType, arrayType, anyType, arrayWitness, intWitness, anyWitness, keyPath, 0, 0, 1)
		replacementInit, replacementName := b.identityNew, t14IdentityNew
		if os.Getenv("SWIFTUI_T29_BREAK_IDENTITY") == "1" {
			replacementInit, replacementName = b.identityBreakNew, t14IdentityBreakNew
		}
		alpha2 := t14IdentityView(t, rt, replacementInit, replacementName)
		defer foreachDestroy(t, alpha2)
		beta2 := t14IdentityView(t, rt, replacementInit, replacementName)
		defer foreachDestroy(t, beta2)
		keyedSetTable(1, 0, *(*uintptr)(alpha2.Pointer()))
		keyedSetTable(1, 1, *(*uintptr)(beta2.Pointer()))
		reordered := keyedAnyView(t, rt, alloc, init, feType, feWitness, intType, arrayType, anyType, arrayWitness, intWitness, anyWitness, keyPath, 1, 1, 0)

		window := hostWindowForView(t, rt, out)
		host := windowHostView(window)
		if host == 0 {
			t.Fatal("keyed ForEach host content view is nil")
		}
		image := t14Render(t, host, "t29-keyed")
		t14SetRoot(t, rt, host, reordered)
		foreachPump(0.1)
		reorderedImage := t14Render(t, host, "t29-reordered")
		windowOrderOut(window)

		// A new host with freshly constructed leaves must be different from the
		// persistent initial tree. Without this discriminator an image equality
		// below could be a blind oracle rather than preserved State.
		freshAlpha := t14IdentityView(t, rt, b.identityNew, t14IdentityNew)
		defer foreachDestroy(t, freshAlpha)
		freshBeta := t14IdentityView(t, rt, b.identityNew, t14IdentityNew)
		defer foreachDestroy(t, freshBeta)
		keyedSetTable(2, 0, *(*uintptr)(freshAlpha.Pointer()))
		keyedSetTable(2, 1, *(*uintptr)(freshBeta.Pointer()))
		freshWindow := hostWindowForView(t, rt, keyedAnyView(t, rt, alloc, init, feType, feWitness, intType, arrayType, anyType, arrayWitness, intWitness, anyWitness, keyPath, 2, 0, 1))
		freshImage := t14Render(t, windowHostView(freshWindow), "t29-fresh")
		windowOrderOut(freshWindow)
		if bytes.Equal(image, freshImage) {
			t.Fatalf("keyed ForEach identity discriminator is blind: persistent and fresh both %d bytes", len(image))
		}

		// The expected tree starts from the original serials but in the reversed
		// order. Matching it proves that State followed each Int key rather than
		// being reset from the newly constructed replacement leaves.
		keyedResetIdentityCounter(t, b, 0)
		expectedAlpha := t14IdentityView(t, rt, b.identityNew, t14IdentityNew)
		defer foreachDestroy(t, expectedAlpha)
		expectedBeta := t14IdentityView(t, rt, b.identityNew, t14IdentityNew)
		defer foreachDestroy(t, expectedBeta)
		keyedSetTable(3, 0, *(*uintptr)(expectedAlpha.Pointer()))
		keyedSetTable(3, 1, *(*uintptr)(expectedBeta.Pointer()))
		expectedWindow := hostWindowForView(t, rt, keyedAnyView(t, rt, alloc, init, feType, feWitness, intType, arrayType, anyType, arrayWitness, intWitness, anyWitness, keyPath, 3, 1, 0))
		expectedImage := t14Render(t, windowHostView(expectedWindow), "t29-expected")
		windowOrderOut(expectedWindow)
		if len(image) < 64 || !bytes.Equal(image[:8], []byte{'\x89', 'P', 'N', 'G', '\r', '\n', '\x1a', '\n'}) {
			t.Fatal("keyed ForEach render is not a PNG")
		}
		if len(image) <= 178 {
			t.Fatalf("keyed ForEach render is blank: %d bytes", len(image))
		}
		if bytes.Equal(image, reorderedImage) {
			t.Fatalf("keyed ForEach reorder did not change render")
		}
		if !bytes.Equal(reorderedImage, expectedImage) {
			if os.Getenv("SWIFTUI_T29_BREAK_IDENTITY") == "1" {
				fmt.Fprintln(os.Stderr, "swiftgo T29 identity-break mutation active: keyed state did not follow its key")
				os.Exit(1)
			}
			t.Fatalf("keyed ForEach child state did not follow its key: reordered %d bytes, expected %d bytes", len(reorderedImage), len(expectedImage))
		}
		wantCalls := int64(14)
		if os.Getenv("SWIFTUI_T29_BAD_CONTENT_COUNT") == "1" {
			wantCalls = 15
		}
		if got := keyedContentCalls(); got != wantCalls {
			if os.Getenv("SWIFTUI_T29_BAD_CONTENT_COUNT") == "1" {
				fmt.Fprintf(os.Stderr, "swiftgo T29 content-count mutation active: got %d, want %d\n", got, wantCalls)
				os.Exit(1)
			}
			t.Fatalf("keyed ForEach content calls = %d, want %d", got, wantCalls)
		}
	})
}

func keyedResetIdentityCounter(t testT, b bridge, value int64) {
	t.Helper()
	if _, err := swiftcall.Invoke(b.identityResetCounter, 0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(value))}); err != nil {
		t.Fatalf("SUIIdentityResetCounter: %v", err)
	}
}

func keyedAnyView(t testT, rt *swiftruntime.Runtime, alloc *swiftarray.Allocator, init uintptr, feType swiftruntime.Type, feWitness uintptr, intType, arrayType, anyType swiftruntime.Type, arrayWitness, intWitness, anyWitness, keyPath uintptr, table int, values ...int64) *swiftruntime.ManagedValue {
	t.Helper()
	array, slots, err := alloc.Allocate(intType, len(values))
	if err != nil {
		t.Fatal(err)
	}
	for i, value := range values {
		*(*int64)(swiftarray.ElementPointer(slots, i, 8)) = value
	}
	arrayValue, err := swiftruntime.NewManagedValue(arrayType)
	if err != nil {
		t.Fatal(err)
	}
	*(*uintptr)(arrayValue.Pointer()) = array
	arrayValue.SetInitialized()
	ctx := foreachClosureContext(t, rt, keyedTableAddress(table))
	result, err := swiftruntime.NewManagedValue(feType)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := swiftcall.Invoke(init, 0, uintptr(result.Pointer()), []swiftcall.Arg{
		swiftcall.Int(uintptr(arrayValue.Pointer())), swiftcall.Int(keyPath),
		swiftcall.Int(keyedContentAddress()), swiftcall.Int(ctx),
		swiftcall.Int(arrayType.Pointer()), swiftcall.Int(anyType.Pointer()),
		swiftcall.Int(arrayWitness), swiftcall.Int(intWitness), swiftcall.Int(anyWitness),
	}); err != nil {
		_ = arrayValue.Destroy()
		t.Fatalf("keyed ForEach init: %v", err)
	}
	// The initializer consumes its @in Array argument. Destroying this buffer
	// would release storage now owned by the ForEach result.
	arrayValue.Discard()
	result.SetInitialized()
	view, err := rt.ProtocolBySymbol("$s7SwiftUI4ViewMp")
	if err != nil {
		t.Fatal(err)
	}
	anyView, ok := anyType.Conformance(view)
	if !ok {
		t.Fatal("AnyView does not conform to View")
	}
	erased := eraseT1Stack(t, rt, result, feType, feWitness)
	result.Discard()
	_ = anyView
	return erased
}

// TestT29HandBuiltKeyPath repeats the generic initializer call with the
// relative key-path pattern that Go constructs before swift_getKeyPath.
//
// It runs in a child process. A fault in swift_getKeyPath arrives during cgo
// execution, which is not a Go panic onMain can carry back: it kills the test
// binary where it stands and every test after this one goes unreported. That
// is what made the tagged suite unmeasurable even once T29 itself landed —
// measured 10 of 10 standalone runs when keyedSelfKeyPathPattern still built its
// pattern in a heap buffer with no live Go reference. Out of process the same
// fault would be an ordinary RED result carrying the child's trace. The
// expectation is unchanged: this test requires the hand-built pattern to work.
func TestT29HandBuiltKeyPath(t *testing.T) {
	out, err := runChild(t, "TestT29CompiledKeyPath/hand-built",
		[]string{"SWIFTUI_T29_HAND_BUILT_KEYPATH=1"}, "-test.run=^TestT29CompiledKeyPath$")
	if err != nil {
		t.Fatalf("T29 hand-built key path: %v: %s", err, out)
	}
}

// TestT29ContentMutation makes the checked-in callback-count assertion go
// red in a child process. The marker comes from the assertion itself.
func TestT29ContentMutation(t *testing.T) {
	out, err := runChild(t, "TestT29CompiledKeyPath", []string{"SWIFTUI_T29_BAD_CONTENT_COUNT=1"},
		"-test.run=^TestT29CompiledKeyPath$")
	if err == nil || !bytes.Contains(out, []byte("swiftgo T29 content-count mutation active: got 14, want 15")) {
		t.Fatalf("T29 content-count mutation: %v: %s", err, out)
	}
}

// TestT29RawCallbackMutation removes the register-shuffling trampoline from
// the content closure's entry point and requires the fault back.
//
// Registering the purego callback directly is the defect this probe shipped
// with: Swift passes the indirect AnyView result in x8 and the closure context
// in x20, purego hands a Go function only x0-x7, so the callback read x1 and
// x2 instead. It faulted 12 of 12 standalone runs before the trampoline and
// 0 of 20 after. A green T29 that stays green under this knob is not measuring
// the trampoline.
func TestT29RawCallbackMutation(t *testing.T) {
	out, err := runChild(t, "TestT29CompiledKeyPath/raw-callback",
		[]string{"SWIFTUI_T29_RAW_CALLBACK=1"}, "-test.run=^TestT29CompiledKeyPath$")
	if err == nil {
		t.Fatalf("T29 raw-callback mutation unexpectedly passed: %s", out)
	}
	if !bytes.Contains(out, []byte("foreach_keyed_trampoline_darwin.go")) {
		t.Fatalf("T29 raw-callback mutation failed away from the content closure: %s", out)
	}
}

// TestT29IdentityBreakMutation replaces the second root's leaf type. The
// expected snapshot still carries the original leaf type and serials, so the
// equality assertion must fail if it is actually measuring keyed State.
func TestT29IdentityBreakMutation(t *testing.T) {
	out, err := runChild(t, "TestT29CompiledKeyPath", []string{"SWIFTUI_T29_BREAK_IDENTITY=1"},
		"-test.run=^TestT29CompiledKeyPath$")
	if err == nil || !bytes.Contains(out, []byte("swiftgo T29 identity-break mutation active: keyed state did not follow its key")) {
		t.Fatalf("T29 identity-break mutation: %v: %s", err, out)
	}
}
