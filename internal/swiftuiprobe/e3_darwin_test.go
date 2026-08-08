//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
	"github.com/tmc/swiftgo/swiftstring"
)

const (
	viewPaddingSymbol = "$s7SwiftUI4ViewPAAE7paddingyQr12CoreGraphics7CGFloatVF"
	viewPaddingOpaque = "$s7SwiftUI4ViewPAAE7paddingyQr12CoreGraphics7CGFloatVFQOMQ"
)

func directTextValue(t *testing.T, rt *swiftruntime.Runtime, input string) (*swiftruntime.ManagedValue, swiftruntime.Type) {
	t.Helper()
	textType, err := rt.TypeByMangledName("7SwiftUI4TextV")
	if err != nil {
		t.Fatalf("Text metadata: %v", err)
	}
	textInit, err := rt.Symbol(textVerbatimSymbol)
	if err != nil {
		t.Fatalf("resolve Text.init(verbatim:): %v", err)
	}
	s, err := swiftstring.FromUTF8(input)
	if err != nil {
		t.Fatalf("make Swift String: %v", err)
	}
	result, err := swiftcall.Invoke(textInit, 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(s.CountAndFlags)),
		swiftcall.Int(s.Object),
	})
	if err != nil {
		t.Fatalf("Text.init(verbatim:): %v", err)
	}
	text, err := swiftruntime.NewManagedValue(textType)
	if err != nil {
		t.Fatalf("allocate Text: %v", err)
	}
	*(*[4]uintptr)(text.Pointer()) = [4]uintptr{result.R1, result.R2, result.R3, result.R4}
	text.SetInitialized()
	return text, textType
}

func renderBytes(t *testing.T, b bridge, view uintptr, dir, name string) []byte {
	return renderBytesSize(t, b, view, dir, name, 32, 32)
}

func renderBytesSize(t *testing.T, b bridge, view uintptr, dir, name string, width, height float64) []byte {
	t.Helper()
	path := filepath.Join(dir, name)
	b.renderPNGSize(t, view, path, width, height)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestE3PaddingEraseFirst constructs AnyView(Text(verbatim: "x").padding(2))
// without naming the opaque result. It compares with the bridge and also
// proves padding changes the rendering, so a blank view cannot hide a no-op.
func TestE3PaddingEraseFirst(t *testing.T) {
	onMain(t, func(t *testing.T) {
		b := openBridge(t)
		rt := openSwiftUI(t)
		const amount = 2.0
		text, textType := directTextValue(t, rt, "x")
		defer func() {
			if err := text.Destroy(); err != nil {
				t.Errorf("destroy Text: %v", err)
			}
		}()
		view, err := rt.ProtocolBySymbol("$s7SwiftUI4ViewMp")
		if err != nil {
			t.Fatalf("View protocol: %v", err)
		}
		textWitness, ok := textType.Conformance(view)
		if !ok {
			t.Fatal("Text does not conform to View")
		}
		descriptor, err := rt.Symbol(viewPaddingOpaque)
		if err != nil {
			t.Fatalf("resolve padding opaque descriptor: %v", err)
		}
		paddedType, err := rt.OpaqueType(descriptor, []uintptr{textType.Pointer(), textWitness}, 0)
		if err != nil {
			t.Fatalf("padding opaque metadata: %v", err)
		}
		paddedWitness, ok := paddedType.Conformance(view)
		if !ok {
			t.Fatalf("padding opaque type %s does not conform to View", paddedType)
		}
		padded, err := swiftruntime.NewManagedValue(paddedType)
		if err != nil {
			t.Fatalf("allocate padding result: %v", err)
		}
		moved := false
		defer func() {
			if !moved {
				if err := padded.Destroy(); err != nil {
					t.Errorf("destroy padding result: %v", err)
				}
			}
		}()
		padding, err := rt.Symbol(viewPaddingSymbol)
		if err != nil {
			t.Fatalf("resolve View.padding: %v", err)
		}
		result, err := swiftcall.Invoke(padding, uintptr(text.Pointer()), uintptr(padded.Pointer()), []swiftcall.Arg{
			swiftcall.Int(textType.Pointer()),
			swiftcall.Int(textWitness),
			swiftcall.Float(math.Float64bits(amount)),
		})
		if err != nil {
			t.Fatalf("View.padding: %v", err)
		}
		if result.Err != 0 {
			t.Fatalf("View.padding threw %#x", result.Err)
		}
		padded.SetInitialized()

		anyType, err := rt.TypeByMangledName("7SwiftUI7AnyViewV")
		if err != nil {
			t.Fatalf("AnyView metadata: %v", err)
		}
		anyInit, err := rt.Symbol("$s7SwiftUI7AnyViewVyACxcAA0D0RzlufC")
		if err != nil {
			t.Fatalf("resolve AnyView.init: %v", err)
		}
		result, err = swiftcall.Invoke(anyInit, 0, 0, []swiftcall.Arg{
			swiftcall.Int(uintptr(padded.Pointer())),
			swiftcall.Int(paddedType.Pointer()),
			swiftcall.Int(paddedWitness),
		})
		if err != nil {
			t.Fatalf("AnyView.init(padding result): %v", err)
		}
		if result.R1 == 0 {
			t.Fatal("AnyView.init(padding result) returned nil")
		}
		moved = true // AnyView.init consumes its @in value.
		padded.Discard()
		any, err := swiftruntime.NewManagedValue(anyType)
		if err != nil {
			t.Fatalf("allocate AnyView: %v", err)
		}
		*(*uintptr)(any.Pointer()) = result.R1
		any.SetInitialized()
		defer func() {
			if err := any.Destroy(); err != nil {
				t.Errorf("destroy AnyView: %v", err)
			}
		}()
		directBox := b.boxAnyView(t, any)
		defer b.releaseView(t, directBox)

		bridgeText := b.textView(t, "x")
		defer b.releaseView(t, bridgeText)
		bridgePadded := b.paddedView(t, bridgeText, amount)
		defer b.releaseView(t, bridgePadded)
		unmodified := directTextAnyView(t, rt, "x")
		defer func() {
			if err := unmodified.Destroy(); err != nil {
				t.Errorf("destroy unmodified AnyView: %v", err)
			}
		}()
		unmodifiedBox := b.boxAnyView(t, unmodified)
		defer b.releaseView(t, unmodifiedBox)
		blankBox := b.emptyView(t)
		defer b.releaseView(t, blankBox)

		home, err := os.UserHomeDir()
		if err != nil {
			t.Fatal(err)
		}
		dir, err := os.MkdirTemp(filepath.Join(home, "tmp", "claude-tmp"), "swiftui-e3-")
		if err != nil {
			t.Fatal(err)
		}
		defer os.RemoveAll(dir)
		directBytes := renderBytes(t, b, directBox, dir, "direct.png")
		bridgeBytes := renderBytes(t, b, bridgePadded, dir, "bridge.png")
		unmodifiedBytes := renderBytes(t, b, unmodifiedBox, dir, "unmodified.png")
		blankBytes := renderBytes(t, b, blankBox, dir, "blank.png")
		if !bytes.Equal(directBytes, bridgeBytes) {
			t.Fatalf("direct and bridge padding render differ: %d and %d bytes", len(directBytes), len(bridgeBytes))
		}
		if bytes.Equal(directBytes, unmodifiedBytes) {
			t.Fatalf("padding control did not change render: both are %d bytes", len(directBytes))
		}
		if bytes.Equal(directBytes, blankBytes) {
			t.Fatalf("padding rendered the blank canvas: both are %d bytes", len(directBytes))
		}
		t.Logf("direct and bridge padding renders match: %d bytes; unpadded control: %d bytes; blank control: %d bytes", len(directBytes), len(unmodifiedBytes), len(blankBytes))
	})
}
