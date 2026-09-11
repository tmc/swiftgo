//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
	"github.com/tmc/swiftgo/swiftstring"
)

const (
	stringBindingInitSymbol       = "$s7SwiftUI7BindingV3get3setACyxGxyc_yxctcfC"
	stringBindingDescriptorSymbol = "$s7SwiftUI7BindingVMn"
	stringWrappedValueGetSymbol   = "$s7SwiftUI7BindingV12wrappedValuexvg"
	textEditorInitSymbol          = "$s7SwiftUI10TextEditorV4textAcA7BindingVySSG_tcfC"
	textEditorMangledName         = "7SwiftUI10TextEditorV"
)

// TestQ2ObservableState is the Q2 experiment
// (docs/specs/generic-interop-roadmap-2026-08-14.md:266): can Go-owned state
// cover SwiftUI's observable-state behavior WITHOUT compiler-emitted
// @Observable metadata?
//
// Design, preregistered in docs/specs/q2-observable-state-2026-08-21.md before
// any of this was built. A SwiftUI TextEditor is bound to a Binding<String>
// whose get/set closures read one Go-owned cell. The tree is hosted ONCE and
// never rebuilt. Then:
//
//	M1  render the hosted tree
//	M2  store a new value into Go memory, render again with no invalidation
//	M3  apply the public AppKit invalidation routes, render again
//	M4  positive control: rebuild the view over the SAME cell and replace the
//	    root, proving the new value is reachable through the Binding at all
//
// M4 is what makes M2 and M3 interpretable. Without it, "the render did not
// change" is equally explained by SwiftUI not observing and by the Binding
// never returning the new value, and those are opposite answers to Q2.
//
// Nothing here is a compiler-emitted observation artifact: no @Observable
// class, no ObservationRegistrar, no key path. That is the point.
func TestQ2ObservableState(t *testing.T) {
	onMain(t, func(t testT) {
		rt := openSwiftUI(t)
		// Binding and View moved to SwiftUICore, a separate framework the
		// corpus's openSwiftUI does not load. Their SwiftUI-mangled
		// aliases still resolve (T22 uses one), but TextEditor.init's
		// own symbol spells its parameter as SwiftUICore.Binding, so the
		// defining image has to be present.
		if err := rt.Load("/System/Library/Frameworks/SwiftUICore.framework/SwiftUICore"); err != nil {
			t.Fatalf("load SwiftUICore: %v", err)
		}

		if err := stringBindingStoreCell("q2-before"); err != nil {
			t.Fatal(err)
		}
		if got := stringBindingLoadCell(); got != "q2-before" {
			t.Fatalf("cell control: Go read back %q, want %q", got, "q2-before")
		}

		binding := newStringBinding(t, rt)
		defer binding.Destroy()
		editor := textEditorAnyView(t, rt, binding)
		window, host := stringBindingHostWindow(t, rt, editor)
		defer windowOrderOut(window)
		dir := t.TempDir()

		ink := func(name string) int {
			path := filepath.Join(dir, name+".png")
			if result := renderViewToFile(host, path); result != 1 {
				t.Fatalf("%s: render: %d", name, result)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			return t37InkFromPNG(t, data)
		}

		// M1. The hosted tree, as first rendered.
		m1 := ink("m1-initial")
		if m1 == 0 {
			t.Fatalf("the hosted TextEditor drew no ink; nothing below is interpretable")
		}

		// M2. Go writes a visibly different value. No invalidation of any
		// kind. A change here would mean SwiftUI re-read Go memory on its
		// own schedule.
		if err := stringBindingStoreCell("wwwwwwwwwwwww"); err != nil {
			t.Fatal(err)
		}
		m2 := ink("m2-stored")

		// M3. The public AppKit invalidation routes on the hosting view,
		// plus a run-loop turn. Still no root replacement.
		stringBindingInvalidate(host)
		m3 := ink("m3-invalidated")

		t.Logf("Q2 ink: M1 initial=%d, M2 stored-no-invalidation=%d, M3 invalidated=%d", m1, m2, m3)
		t.Logf("Q2 cell after the store: %q", stringBindingLoadCell())

		// M4. Positive control, and the load-bearing one: read the same
		// Binding's wrappedValue through SwiftUI's own exported accessor.
		// If Swift sees the new value there, then the Go store IS visible
		// to SwiftUI through this Binding, and M2/M3 not moving is a fact
		// about observation rather than about a broken binding. Those are
		// opposite answers to Q2, so this control decides which one the
		// numbers above mean.
		m4 := readStringWrappedValue(t, rt, binding)
		t.Logf("Q2 control: Binding.wrappedValue reads %q through SwiftUI's own accessor", m4)
		if m4 != "wwwwwwwwwwwww" {
			t.Fatalf("Q2 POSITIVE CONTROL FAILED: Go stored %q but SwiftUI's Binding.wrappedValue returns %q. "+
				"The store never reaches SwiftUI, so M1-M3 measure the binding, not observation",
				"wwwwwwwwwwwww", m4)
		}
		switch {
		case m2 != m1:
			t.Logf("Q2 = YES by the strongest route: a bare Go store changed the hosted render "+
				"with no invalidation call (%d -> %d)", m1, m2)
		case m3 != m1:
			t.Logf("Q2 = YES via a public invalidation route: the store alone did nothing (%d), "+
				"but AppKit invalidation re-evaluated the body (%d -> %d)", m2, m1, m3)
		default:
			t.Logf("Q2 = NO on the routes tested: SwiftUI's own accessor returns the Go-stored value "+
				"(%q), but neither the bare store nor public AppKit invalidation moved the "+
				"persistent render (M1=%d, M2=%d, M3=%d)", m4, m1, m2, m3)
		}
	})
}

// newStringBinding builds SwiftUICore.Binding<String> over the Go-owned
// cell through the public init(get:set:), with the two closures implemented as
// assembly trampolines.
func newStringBinding(t testT, rt *swiftruntime.Runtime) *swiftruntime.ManagedValue {
	t.Helper()
	initStringBinding()
	stringMeta, err := rt.Symbol("$sSSN")
	if err != nil {
		t.Fatalf("String metadata: %v", err)
	}
	bindingType := stringBindingMetadata(t, rt, stringMeta)
	init, err := rt.Symbol(stringBindingInitSymbol)
	if err != nil {
		t.Fatalf("resolve Binding.init(get:set:): %v", err)
	}
	binding, err := swiftruntime.NewManagedValue(bindingType)
	if err != nil {
		t.Fatal(err)
	}
	getCtx := stringBindingContext(t, rt)
	setCtx := stringBindingContext(t, rt)
	if _, err := swiftcall.Invoke(init, 0, uintptr(binding.Pointer()), []swiftcall.Arg{
		swiftcall.Int(stringBindingGetTrampolineAddr), swiftcall.Int(getCtx),
		swiftcall.Int(stringBindingSetTrampolineAddr), swiftcall.Int(setCtx),
		swiftcall.Int(stringMeta),
	}); err != nil {
		t.Fatalf("Binding.init(get:set:): %v", err)
	}
	binding.SetInitialized()
	return binding
}

func stringBindingMetadata(t testT, rt *swiftruntime.Runtime, arg uintptr) swiftruntime.Type {
	t.Helper()
	fn, err := rt.Symbol("swift_getGenericMetadata")
	if err != nil {
		t.Fatal(err)
	}
	desc, err := rt.Symbol(stringBindingDescriptorSymbol)
	if err != nil {
		t.Fatalf("Binding descriptor: %v", err)
	}
	args := [1]uintptr{arg}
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
		t.Fatalf("Binding<String> metadata: %#x, %v", r.R1, err)
	}
	typ, err := rt.TypeFromPointer(r.R1)
	if err != nil {
		t.Fatal(err)
	}
	return typ
}

// stringBindingContext allocates one closure context: a 48-byte Swift heap object whose
// single capture, at +32, is the cell address.
func stringBindingContext(t testT, rt *swiftruntime.Runtime) uintptr {
	t.Helper()
	alloc, err := rt.Symbol("swift_allocObject")
	if err != nil {
		t.Fatal(err)
	}
	r, err := swiftcall.Invoke(alloc, 0, 0, []swiftcall.Arg{
		swiftcall.Int(stringBindingContextISA()), swiftcall.Int(48), swiftcall.Int(7),
	})
	if err != nil || r.R1 == 0 {
		t.Fatalf("swift_allocObject(context): %#x, %v", r.R1, err)
	}
	stringBindingContextFill(r.R1, stringBindingCellAddress())
	return r.R1
}

// textEditorAnyView builds SwiftUI.TextEditor(text:) around binding and
// erases it to AnyView. TextEditor is the cheapest public view that re-reads a
// Binding<String> on every body evaluation, and is the selection-bearing text
// editor family Q2 names.
func textEditorAnyView(t testT, rt *swiftruntime.Runtime, binding *swiftruntime.ManagedValue) *swiftruntime.ManagedValue {
	t.Helper()
	editorType, err := rt.TypeByMangledName(textEditorMangledName)
	if err != nil {
		t.Fatalf("TextEditor metadata: %v", err)
	}
	init, err := rt.Symbol(textEditorInitSymbol)
	if err != nil {
		t.Fatalf("resolve TextEditor.init(text:): %v", err)
	}
	editor, err := swiftruntime.NewManagedValue(editorType)
	if err != nil {
		t.Fatal(err)
	}
	// Binding<String> is 32 bytes — four words, so it is loadable and
	// travels DIRECTLY in x0-x3, not as a pointer. TextEditor is 176 bytes
	// and comes back indirectly through x8. Passing the binding's address
	// here instead of its words puts a pointer in x0 and leaves x1-x3
	// holding whatever was there, which builds a TextEditor over garbage
	// that survives construction and faults later inside AppKit.
	// [Measured: TestT38BindingLayout]
	words := (*[4]uintptr)(binding.Pointer())
	if _, err := swiftcall.Invoke(init, 0, uintptr(editor.Pointer()), []swiftcall.Arg{
		swiftcall.Int(words[0]), swiftcall.Int(words[1]),
		swiftcall.Int(words[2]), swiftcall.Int(words[3]),
	}); err != nil {
		t.Fatalf("TextEditor.init(text:): %v", err)
	}
	runtime.KeepAlive(binding)
	editor.SetInitialized()

	view, err := rt.ProtocolBySymbol("$s11SwiftUICore4ViewMp")
	if err != nil {
		view, err = rt.ProtocolBySymbol("$s7SwiftUI4ViewMp")
	}
	if err != nil {
		t.Fatalf("View protocol: %v", err)
	}
	witness, ok := editorType.Conformance(view)
	if !ok {
		t.Fatal("TextEditor does not conform to View")
	}
	anyType, err := rt.TypeByMangledName("7SwiftUI7AnyViewV")
	if err != nil {
		t.Fatalf("AnyView metadata: %v", err)
	}
	anyInit, err := rt.Symbol("$s7SwiftUI7AnyViewVyACxcAA0D0RzlufC")
	if err != nil {
		t.Fatalf("resolve AnyView.init: %v", err)
	}
	r, err := swiftcall.Invoke(anyInit, 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(editor.Pointer())),
		swiftcall.Int(editorType.Pointer()),
		swiftcall.Int(witness),
	})
	if err != nil || r.R1 == 0 {
		t.Fatalf("AnyView.init(TextEditor): %#x, %v", r.R1, err)
	}
	editor.Discard()
	any, err := swiftruntime.NewManagedValue(anyType)
	if err != nil {
		t.Fatal(err)
	}
	*(*uintptr)(any.Pointer()) = r.R1
	any.SetInitialized()
	return any
}

// stringBindingHostWindow hosts root in a window and returns the window and the hosting
// view.
//
// It does not reuse hostWindowForView. That helper sizes the hosting view by
// reading -[NSView bounds] through probeMsgSend and passing the result to
// -setFrame:, and both halves are wrong: an NSRect is RETURNED in v0-v3 (so
// probeMsgSend's x0 is garbage) and PASSED in v0-v3 (so a single integer
// register cannot carry it). With a Text root that garbage frame is survivable;
// with a TextEditor it segfaults inside AppKit. Measured on this host before
// this helper was written. The frame here is a literal passed through
// probeMsgSendABI, so no NSRect ever crosses in the wrong register file.
func stringBindingHostWindow(t testT, rt *swiftruntime.Runtime, root *swiftruntime.ManagedValue) (window, host uintptr) {
	t.Helper()
	typeMetadata, err := rt.TypeByMangledName(hostingViewMangledName)
	if err != nil {
		t.Fatalf("NSHostingView<AnyView> metadata: %v", err)
	}
	allocFn, err := dl.Dlsym(dl.RTLD_DEFAULT, "objc_allocWithZone")
	if err != nil {
		t.Fatal(err)
	}
	obj, _, _, _, err := swiftcall.Call(allocFn, 0, &[7]uintptr{typeMetadata.Pointer()}, 1)
	if err != nil || obj == 0 {
		t.Fatalf("objc_allocWithZone(NSHostingView): %#x, %v", obj, err)
	}
	init, err := rt.Symbol(hostingViewInitSymbol)
	if err != nil {
		t.Fatal(err)
	}
	r, err := swiftcall.Invoke(init, obj, 0, []swiftcall.Arg{swiftcall.Int(uintptr(root.Pointer()))})
	if err != nil || r.R1 == 0 {
		t.Fatalf("NSHostingView.init(rootView:): %#x, %v", r.R1, err)
	}
	root.Discard()
	host = r.R1

	app := probeMsgSend(probeGetClass("NSApplication"), probeSel("sharedApplication"))
	probeMsgSend(app, probeSel("setActivationPolicy:"), uintptr(0))
	probeMsgSend(app, probeSel("finishLaunching"))

	win := probeMsgSendABI(probeMsgSend(probeGetClass("NSWindow"), probeSel("alloc")),
		probeSel("initWithContentRect:styleMask:backing:defer:"),
		[]uintptr{1, 2, 0}, []float64{100, 100, 320, 160})
	if win == 0 {
		t.Fatal("NSWindow.initWithContentRect: returned nil")
	}
	probeMsgSendABI(host, probeSel("setFrame:"), nil, []float64{0, 0, 320, 160})
	probeMsgSend(win, probeSel("setContentView:"), host)
	probeMsgSend(win, probeSel("makeKeyAndOrderFront:"), uintptr(0))
	stringBindingInvalidate(host)
	return win, host
}

// stringBindingInvalidate applies the public AppKit routes that ask a view to redraw,
// and turns the run loop so anything scheduled can run. None of these replaces
// the root view.
func stringBindingInvalidate(host uintptr) {
	probeMsgSend(host, probeSel("setNeedsDisplay:"), uintptr(1))
	probeMsgSend(host, probeSel("setNeedsLayout:"), uintptr(1))
	probeMsgSend(host, probeSel("layoutSubtreeIfNeeded"))
	probeMsgSend(host, probeSel("displayIfNeeded"))
	loop := probeMsgSend(probeGetClass("NSRunLoop"), probeSel("mainRunLoop"))
	date := probeMsgSendABI(probeGetClass("NSDate"), probeSel("dateWithTimeIntervalSinceNow:"),
		nil, []float64{0.3})
	probeMsgSend(loop, probeSel("runUntilDate:"), date)
}

func stringBindingSetRoot(t testT, rt *swiftruntime.Runtime, host uintptr, root *swiftruntime.ManagedValue) {
	t.Helper()
	setRoot, err := rt.Symbol(hostingViewSetRootSymbol)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := swiftcall.Invoke(setRoot, host, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(root.Pointer())),
	}); err != nil {
		t.Fatalf("NSHostingView.rootView: %v", err)
	}
	root.Discard()
	stringBindingInvalidate(host)
}

// readStringWrappedValue reads binding.wrappedValue through SwiftUI's exported
// accessor and returns it as a Go string. This crosses into Swift and back, so
// it reports what SwiftUI sees rather than what Go wrote.
func readStringWrappedValue(t testT, rt *swiftruntime.Runtime, binding *swiftruntime.ManagedValue) string {
	t.Helper()
	stringMeta, err := rt.Symbol("$sSSN")
	if err != nil {
		t.Fatal(err)
	}
	stringType, err := rt.TypeFromPointer(stringMeta)
	if err != nil {
		t.Fatal(err)
	}
	getter, err := rt.Symbol(stringWrappedValueGetSymbol)
	if err != nil {
		t.Fatalf("resolve Binding.wrappedValue getter: %v", err)
	}
	bindingType := stringBindingMetadata(t, rt, stringMeta)
	out, err := swiftruntime.NewManagedValue(stringType)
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
	words := (*[2]uintptr)(out.Pointer())
	s := swiftstring.String{CountAndFlags: uint64(words[0]), Object: words[1]}
	got, err := s.GoString()
	if err != nil {
		t.Fatalf("decode wrappedValue: %v", err)
	}
	return got
}

// TestQ2TextEditorRendersItsBinding is the control WITHOUT which
// TestQ2ObservableState's negative result is worthless.
//
// That test concludes "the render did not change" from three equal ink counts.
// That conclusion is only about observation if a TextEditor's rendered pixels
// actually depend on the string its Binding returns. If TextEditor draws only
// chrome at this size, or draws no text at all, then equal ink is what a
// working observation edge would produce too, and the experiment measures
// nothing.
//
// So: two independently hosted TextEditors over the SAME Go cell holding
// DIFFERENT values must render differently.
func TestQ2TextEditorRendersItsBinding(t *testing.T) {
	onMain(t, func(t testT) {
		rt := openSwiftUI(t)
		if err := rt.Load("/System/Library/Frameworks/SwiftUICore.framework/SwiftUICore"); err != nil {
			t.Fatalf("load SwiftUICore: %v", err)
		}
		dir := t.TempDir()

		render := func(value, name string) int {
			if err := stringBindingStoreCell(value); err != nil {
				t.Fatal(err)
			}
			b := newStringBinding(t, rt)
			defer b.Destroy()
			view := textEditorAnyView(t, rt, b)
			window, host := stringBindingHostWindow(t, rt, view)
			defer windowOrderOut(window)
			path := filepath.Join(dir, name+".png")
			if result := renderViewToFile(host, path); result != 1 {
				t.Fatalf("%s: render: %d", name, result)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			return t37InkFromPNG(t, data)
		}

		empty := render("", "editor-empty")
		full := render("wwwwwwwwwwwww", "editor-full")
		t.Logf("Q2 view control: TextEditor over \"\" ink=%d, over %q ink=%d", empty, "wwwwwwwwwwwww", full)
		if full <= empty {
			t.Fatalf("a TextEditor's render does not track its Binding on this host: empty=%d, thirteen-w=%d. "+
				"TestQ2ObservableState's equal ink counts therefore prove nothing about observation",
				empty, full)
		}
	})
}
