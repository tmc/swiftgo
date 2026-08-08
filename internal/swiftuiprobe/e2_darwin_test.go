//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
	"github.com/tmc/swiftgo/swiftstring"
)

const textVerbatimSymbol = "$s7SwiftUI4TextV8verbatimACSS_tcfC"

func directTextAnyView(t *testing.T, rt *swiftruntime.Runtime, input string) *swiftruntime.ManagedValue {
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
	layout := textType.Layout()
	buf := make([]byte, layout.Stride+layout.Alignment-1)
	off := (layout.Alignment - uintptr(unsafe.Pointer(&buf[0]))%layout.Alignment) % layout.Alignment
	text := unsafe.Pointer(&buf[off])
	var textPinner runtime.Pinner
	textPinner.Pin(text)
	result, err := swiftcall.Invoke(textInit, 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(s.CountAndFlags)),
		swiftcall.Int(s.Object),
	})
	if err != nil {
		t.Fatalf("Text.init(verbatim:): %v", err)
	}
	// The compiled caller passes an owned String and does not release its copy
	// after Text.init, so the initializer consumes this +1 value.
	*(*[4]uintptr)(text) = [4]uintptr{result.R1, result.R2, result.R3, result.R4}

	view, err := rt.ProtocolBySymbol("$s7SwiftUI4ViewMp")
	if err != nil {
		t.Fatalf("View protocol: %v", err)
	}
	witness, ok := textType.Conformance(view)
	if !ok {
		t.Fatal("Text does not conform to View")
	}
	anyType, err := rt.TypeByMangledName("7SwiftUI7AnyViewV")
	if err != nil {
		t.Fatalf("AnyView metadata: %v", err)
	}
	init, err := rt.Symbol("$s7SwiftUI7AnyViewVyACxcAA0D0RzlufC")
	if err != nil {
		t.Fatalf("resolve AnyView.init: %v", err)
	}
	result, err = swiftcall.Invoke(init, 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(text)),
		swiftcall.Int(textType.Pointer()),
		swiftcall.Int(witness),
	})
	if err != nil {
		t.Fatalf("AnyView.init(Text): %v", err)
	}
	if result.R1 == 0 {
		t.Fatal("AnyView.init(Text) returned nil")
	}
	// AnyView.init's @in parameter consumes Text; it is not destroyed here.
	textPinner.Unpin()
	runtime.KeepAlive(buf)
	any, err := swiftruntime.NewManagedValue(anyType)
	if err != nil {
		t.Fatalf("allocate AnyView: %v", err)
	}
	*(*uintptr)(any.Pointer()) = result.R1
	any.SetInitialized()
	return any
}

func TestE2TextVerbatim(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{name: "ascii", input: "hello"},
		{name: "empty", input: ""},
		{name: "multibyte", input: "héllo 世界"},
		{name: "heap", input: "a string long enough to force Swift heap storage"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			onMain(t, func(t *testing.T) {
				b := openBridge(t)
				rt := openSwiftUI(t)
				direct := directTextAnyView(t, rt, tt.input)
				directBox := b.boxAnyView(t, direct)
				defer b.releaseView(t, directBox)
				defer func() {
					if err := direct.Destroy(); err != nil {
						t.Errorf("destroy direct AnyView: %v", err)
					}
				}()

				bridgeText, err := rt.Symbol("SUIText")
				if err != nil {
					t.Fatalf("resolve bridge SUIText: %v", err)
				}
				input := append([]byte(tt.input), 0)
				var pinner runtime.Pinner
				pinner.Pin(unsafe.SliceData(input))
				result, err := swiftcall.Invoke(bridgeText, 0, 0, []swiftcall.Arg{
					swiftcall.Int(uintptr(unsafe.Pointer(unsafe.SliceData(input)))),
				})
				pinner.Unpin()
				runtime.KeepAlive(input)
				if err != nil {
					t.Fatalf("SUIText: %v", err)
				}
				if result.R1 == 0 {
					t.Fatal("SUIText returned nil")
				}
				bridgeBox := result.R1
				defer b.releaseView(t, bridgeBox)

				home, err := os.UserHomeDir()
				if err != nil {
					t.Fatal(err)
				}
				dir, err := os.MkdirTemp(filepath.Join(home, "tmp", "claude-tmp"), "swiftui-e2-")
				if err != nil {
					t.Fatal(err)
				}
				defer os.RemoveAll(dir)
				directPNG := filepath.Join(dir, "direct.png")
				bridgePNG := filepath.Join(dir, "bridge.png")
				b.renderPNG(t, directBox, directPNG)
				b.renderPNG(t, bridgeBox, bridgePNG)
				directBytes, err := os.ReadFile(directPNG)
				if err != nil {
					t.Fatal(err)
				}
				bridgeBytes, err := os.ReadFile(bridgePNG)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(directBytes, bridgeBytes) {
					t.Fatalf("direct and bridge Text renders differ: %d and %d bytes", len(directBytes), len(bridgeBytes))
				}
			})
		})
	}
}
