//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import "testing"

// TestT38SymbolProbe reports which spellings of the Q2 symbols resolve on this
// host. Binding and View moved from SwiftUI to SwiftUICore, and
// @_originallyDefinedIn means the exported mangling need not match the
// interface's module. This is a diagnostic, not an assertion.
func TestT38SymbolProbe(t *testing.T) {
	onMain(t, func(t testT) {
		rt := openSwiftUI(t)
		if err := rt.Load("/System/Library/Frameworks/SwiftUICore.framework/SwiftUICore"); err != nil {
			t.Logf("load SwiftUICore: %v", err)
		}
		for _, s := range []string{
			"$s11SwiftUICore7BindingVMn",
			"$s7SwiftUI7BindingVMn",
			"$s11SwiftUICore7BindingV3get3setACyxGxyc_yxctcfC",
			"$s7SwiftUI7BindingV3get3setACyxGxyc_yxctcfC",
			"$s7SwiftUI10TextEditorV4textAC11SwiftUICore7BindingVySSG_tcfC",
			"$s7SwiftUI10TextEditorV4textACAA7BindingVySSG_tcfC",
			"$s11SwiftUICore4ViewMp",
			"$s7SwiftUI4ViewMp",
			"$sSSN",
		} {
			if _, err := rt.Symbol(s); err != nil {
				t.Logf("MISS %s", s)
				continue
			}
			t.Logf("OK   %s", s)
		}
		for _, m := range []string{"7SwiftUI10TextEditorV", "11SwiftUICore7BindingV"} {
			if _, err := rt.TypeByMangledName(m); err != nil {
				t.Logf("MISS type %s: %v", m, err)
				continue
			}
			t.Logf("OK   type %s", m)
		}
	})
}

// TestT38HostDiscriminator separates "stringBindingHostWindow is wrong" from "hosting a
// TextEditor is what crashes": the same window construction is given a Text
// root, which the corpus hosts routinely.
func TestT38HostDiscriminator(t *testing.T) {
	onMain(t, func(t testT) {
		rt := openSwiftUI(t)
		window, host := stringBindingHostWindow(t, rt, directTextAnyView(t, rt, "t38-host"))
		defer windowOrderOut(window)
		t.Logf("stringBindingHostWindow with a Text root: host=%#x, window=%#x", host, window)
	})
}

// TestT38BindingLayout reports Binding<String>'s value-witness layout. A
// loadable value of at most four words is passed in registers, not indirectly,
// and TextEditor.init(text:) would then be receiving a pointer where it
// expects the value's words.
func TestT38BindingLayout(t *testing.T) {
	onMain(t, func(t testT) {
		rt := openSwiftUI(t)
		stringMeta, err := rt.Symbol("$sSSN")
		if err != nil {
			t.Fatal(err)
		}
		bt := stringBindingMetadata(t, rt, stringMeta)
		l := bt.Layout()
		t.Logf("Binding<String>: size=%d stride=%d align=%d (=%d words)", l.Size, l.Stride, l.Alignment, l.Size/8)
		et, err := rt.TypeByMangledName(textEditorMangledName)
		if err != nil {
			t.Fatal(err)
		}
		el := et.Layout()
		t.Logf("TextEditor: size=%d stride=%d align=%d (=%d words)", el.Size, el.Stride, el.Alignment, el.Size/8)
	})
}
