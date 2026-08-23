//go:build darwin && arm64 && swiftuioracle

package swiftui

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unsafe"
)

func TestSymbolRenderingModeOracle(t *testing.T) {
	oracle := optionalModifierSwiftOracle(t)
	want := oracle["symbol"]
	onMain(t, func(t testT) {
		if err := Run(func(a *App) error {
			payload, err := a.staticIndirectValue("SymbolRenderingMode", s1TypeSymbolRenderingMode, s1SymbolRenderingModeMonochrome)
			if err != nil {
				return err
			}
			defer payload.Destroy()
			optional, err := a.rt.NewOptionalSome(payload)
			if err != nil {
				return err
			}
			defer optional.Destroy()
			got := append([]byte(nil), unsafe.Slice((*byte)(optional.Pointer()), optional.Type().Layout().Size)...)
			if !bytes.Equal(got, want) {
				t.Fatalf("Optional.some(.monochrome) = %x, Swift oracle %x", got, want)
			}
			none, err := a.rt.NewOptionalNone(payload.Type())
			if err != nil {
				return err
			}
			defer none.Destroy()
			gotNone := unsafe.Slice((*byte)(none.Pointer()), none.Type().Layout().Size)
			if wantNone := oracle["symbol-none"]; !bytes.Equal(gotNone, wantNone) {
				t.Fatalf("Optional<SymbolRenderingMode>.none = %x, Swift oracle %x", gotNone, wantNone)
			}
			view, err := a.Image("circle")
			if err != nil {
				return err
			}
			out, err := view.SymbolRenderingModeMonochrome()
			if err != nil {
				return err
			}
			return out.Close()
		}); err != nil {
			t.Fatal(err)
		}
	})
}

func TestFontWeightOracle(t *testing.T) {
	oracle := optionalModifierSwiftOracle(t)
	want := oracle["weight"]
	onMain(t, func(t testT) {
		if err := Run(func(a *App) error {
			payload, err := a.fontWeightValue(s1FontWeightBold)
			if err != nil {
				return err
			}
			defer payload.Destroy()
			optional, err := a.rt.NewOptionalSome(payload)
			if err != nil {
				return err
			}
			defer optional.Destroy()
			got := append([]byte(nil), unsafe.Slice((*byte)(optional.Pointer()), optional.Type().Layout().Size)...)
			if !bytes.Equal(got, want) {
				t.Fatalf("Optional.some(.bold) = %x, Swift oracle %x", got, want)
			}
			none, err := a.rt.NewOptionalNone(payload.Type())
			if err != nil {
				return err
			}
			defer none.Destroy()
			gotNone := unsafe.Slice((*byte)(none.Pointer()), none.Type().Layout().Size)
			if wantNone := oracle["weight-none"]; !bytes.Equal(gotNone, wantNone) {
				t.Fatalf("Optional<Font.Weight>.none = %x, Swift oracle %x", gotNone, wantNone)
			}
			view, err := a.Text("bold")
			if err != nil {
				return err
			}
			out, err := view.FontWeightBold()
			if err != nil {
				return err
			}
			return out.Close()
		}); err != nil {
			t.Fatal(err)
		}
	})
}

func TestPointerStyleOracle(t *testing.T) {
	oracle := optionalModifierSwiftOracle(t)
	want := oracle["pointer"]
	onMain(t, func(t testT) {
		if err := Run(func(a *App) error {
			payload, err := a.staticIndirectValue("PointerStyle", s1TypePointerStyle, s1PointerStyleLink)
			if err != nil {
				return err
			}
			defer payload.Destroy()
			optional, err := a.rt.NewOptionalSome(payload)
			if err != nil {
				return err
			}
			defer optional.Destroy()
			got := append([]byte(nil), unsafe.Slice((*byte)(optional.Pointer()), optional.Type().Layout().Size)...)
			if !bytes.Equal(got, want) {
				t.Fatalf("Optional.some(.link) = %x, Swift oracle %x", got, want)
			}
			none, err := a.rt.NewOptionalNone(payload.Type())
			if err != nil {
				return err
			}
			defer none.Destroy()
			gotNone := unsafe.Slice((*byte)(none.Pointer()), none.Type().Layout().Size)
			if wantNone := oracle["pointer-none"]; !bytes.Equal(gotNone, wantNone) {
				t.Fatalf("Optional<PointerStyle>.none = %x, Swift oracle %x", gotNone, wantNone)
			}
			view, err := a.Text("link")
			if err != nil {
				return err
			}
			out, err := view.PointerStyleLink()
			if err != nil {
				return err
			}
			return out.Close()
		}); err != nil {
			t.Fatal(err)
		}
	})
}

func TestSymbolRenderingModeMutation(t *testing.T) {
	optionalModifierMutation(t, "symbol getter", &s1SymbolRenderingModeMonochrome, "$s7SwiftUI31FabricatedSymbolRenderingGetterACvgZ", func(a *App) (*View, error) {
		v, err := a.Image("circle")
		if err != nil {
			return nil, err
		}
		return v.SymbolRenderingModeMonochrome()
	})
	optionalModifierMutation(t, "symbol consumer", &s1ModifierSymbolRenderingMode, "$s7SwiftUI33FabricatedSymbolRenderingConsumeryQrF", func(a *App) (*View, error) {
		v, err := a.Image("circle")
		if err != nil {
			return nil, err
		}
		return v.SymbolRenderingModeMonochrome()
	})
}

func TestFontWeightMutation(t *testing.T) {
	optionalModifierMutation(t, "weight getter", &s1FontWeightBold, "$s7SwiftUI26FabricatedFontWeightGetterSdyFZ", func(a *App) (*View, error) {
		v, err := a.Text("bold")
		if err != nil {
			return nil, err
		}
		return v.FontWeightBold()
	})
	optionalModifierMutation(t, "weight consumer", &s1ModifierFontWeight, "$s7SwiftUI28FabricatedFontWeightConsumeryQrF", func(a *App) (*View, error) {
		v, err := a.Text("bold")
		if err != nil {
			return nil, err
		}
		return v.FontWeightBold()
	})
}

func TestPointerStyleMutation(t *testing.T) {
	optionalModifierMutation(t, "pointer getter", &s1PointerStyleLink, "$s7SwiftUI29FabricatedPointerStyleGetterACvgZ", func(a *App) (*View, error) {
		v, err := a.Text("link")
		if err != nil {
			return nil, err
		}
		return v.PointerStyleLink()
	})
	optionalModifierMutation(t, "pointer consumer", &s1ModifierPointerStyle, "$s7SwiftUI31FabricatedPointerStyleConsumeryQrF", func(a *App) (*View, error) {
		v, err := a.Text("link")
		if err != nil {
			return nil, err
		}
		return v.PointerStyleLink()
	})
}

func optionalModifierMutation(t *testing.T, name string, spec *s1CallSpec, symbol string, call func(*App) (*View, error)) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		onMain(t, func(t testT) {
			if err := Run(func(a *App) error {
				control, err := call(a)
				if err != nil {
					t.Fatalf("null control: %v", err)
				}
				if err := control.Close(); err != nil {
					return err
				}
				saved := *spec
				spec.Plan.Symbol = symbol
				defer func() { *spec = saved }()
				if _, err := call(a); err == nil {
					t.Fatal("fabricated symbol mutation unexpectedly passed")
				} else if !strings.Contains(err.Error(), "Fabricated") {
					t.Fatalf("mutation failed before its assertion: %v", err)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	})
}

func optionalModifierSwiftOracle(t *testing.T) map[string][]byte {
	t.Helper()
	if _, err := exec.LookPath("swiftc"); err != nil {
		t.Fatalf("swiftc is not installed: %v", err)
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "main.swift")
	program := `import SwiftUI
func hex<T>(_ value: T) -> String {
  withUnsafeBytes(of: value) { $0.map { String(format: "%02x", $0) }.joined() }
}
let symbol: SymbolRenderingMode? = .monochrome
let symbolOther: SymbolRenderingMode? = .hierarchical
let symbolNone: SymbolRenderingMode? = nil
let weight: Font.Weight? = .bold
let weightOther: Font.Weight? = .regular
let weightNone: Font.Weight? = nil
let pointer: PointerStyle? = .link
let pointerOther: PointerStyle? = .default
let pointerNone: PointerStyle? = nil
print("symbol \(hex(symbol))")
print("symbol-other \(hex(symbolOther))")
print("symbol-none \(hex(symbolNone))")
print("weight \(hex(weight))")
print("weight-other \(hex(weightOther))")
print("weight-none \(hex(weightNone))")
print("pointer \(hex(pointer))")
print("pointer-other \(hex(pointerOther))")
print("pointer-none \(hex(pointerNone))")
`
	if err := os.WriteFile(source, []byte(program), 0o644); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "oracle")
	cmd := exec.Command("swiftc", "-Onone", "-target", "arm64-apple-macos26.0", source, "-o", exe)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile Swift oracle: %v: %s", err, out)
	}
	out, err := exec.Command(exe).CombinedOutput()
	if err != nil {
		t.Fatalf("run Swift oracle: %v: %s", err, out)
	}
	fields := strings.Fields(string(out))
	if len(fields) != 18 {
		t.Fatalf("parse Swift oracle: %q", out)
	}
	values := make(map[string][]byte)
	for i := 0; i < len(fields); i += 2 {
		values[fields[i]] = decodeHex(t, fields[i+1])
	}
	for _, pair := range [][2]string{{"symbol", "symbol-other"}, {"symbol", "symbol-none"}, {"weight", "weight-other"}, {"weight", "weight-none"}, {"pointer", "pointer-other"}, {"pointer", "pointer-none"}} {
		if bytes.Equal(values[pair[0]], values[pair[1]]) {
			t.Fatalf("Swift oracle cannot distinguish %s from %s: %x", pair[0], pair[1], values[pair[0]])
		}
	}
	return values
}

func decodeHex(t *testing.T, text string) []byte {
	t.Helper()
	if len(text)%2 != 0 {
		t.Fatalf("odd hex string %q", text)
	}
	out := make([]byte, len(text)/2)
	for i := range out {
		var x byte
		if _, err := fmt.Sscanf(text[2*i:2*i+2], "%02x", &x); err != nil {
			t.Fatalf("parse hex %q: %v", text, err)
		}
		out[i] = x
	}
	return out
}
