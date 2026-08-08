//go:build darwin && arm64 && cgo && swiftuioracle

package swiftuiprobe

import (
	"os"
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

const (
	t10HostingViewMangled = "7SwiftUI13NSHostingViewCyAA03AnyD0VG"
	t10HostingViewInit    = "$s7SwiftUI13NSHostingViewC04rootD0ACyxGx_tcfc"
)

func TestT10ButtonInteraction(t *testing.T) {
	if os.Getenv("SWIFTUI_T10_INTERACTION_CHILD") != "1" {
		t.Skip("run by TestT10ButtonInteractionMutation")
	}
	onMain(t, func(t *testing.T) {
		rt := openSwiftUI(t)
		callback := t10ButtonCallbackAddress()
		if os.Getenv("SWIFTUI_T10_BAD_SENTINEL") == "1" {
			callback = t10BadButtonCallbackAddress()
		}
		root, _ := directT10ButtonAnyView(t, rt, callback)
		window := t10HostWindow(t, rt, root)
		if window == 0 {
			t.Fatal("NSHostingView window is nil")
		}
		t10ResetSentinel()
		method := os.Getenv("SWIFTUI_T10_INTERACTION")
		var result int
		switch method {
		case "cgevent":
			result = t10CGEventPress(window)
		default:
			result = t10AccessibilityPress(window)
			method = "accessibility"
		}
		if result == 0 {
			t.Fatalf("Button %s path found no actionable accessibility element", method)
		}
		if result < 0 {
			t.Fatalf("Button %s path did not perform press", method)
		}
		if got := t10Sentinel(); got != 1 {
			t.Fatalf("Button %s sentinel = %d, want 1", method, got)
		}
	})
}

// TestT10BridgeButtonInteraction proves that the hosted-window input path can
// activate a known-good bridge Button before T10's direct Button is judged.
func TestT10BridgeButtonInteraction(t *testing.T) {
	if os.Getenv("SWIFTUI_T10_BRIDGE_INTERACTION_CHILD") != "1" {
		t.Skip("set SWIFTUI_T10_BRIDGE_INTERACTION_CHILD=1 to exercise the input control")
	}
	onMain(t, func(t *testing.T) {
		b := openBridge(t)
		callback := t10ButtonCallbackAddress()
		if os.Getenv("SWIFTUI_T10_BAD_SENTINEL") == "1" {
			callback = t10BadButtonCallbackAddress()
		}
		b.setButtonCallback(t, callback)
		view := b.buttonView(t, "bridge control", 1)
		window := t10WindowForHost(b.hostingView(t, view))
		if window == 0 {
			t.Fatal("bridge Button NSHostingView window is nil")
		}
		t10ResetSentinel()
		method := os.Getenv("SWIFTUI_T10_INTERACTION")
		var result int
		switch method {
		case "cgevent":
			result = t10CGEventPress(window)
		default:
			result = t10AccessibilityPress(window)
			method = "accessibility"
		}
		if result == 0 {
			t.Fatalf("bridge Button %s path found no actionable accessibility element", method)
		}
		if result < 0 {
			t.Fatalf("bridge Button %s path did not perform press", method)
		}
		if got := t10Sentinel(); got != 1 {
			t.Fatalf("bridge Button %s sentinel = %d, want 1", method, got)
		}
	})
}

func t10HostWindow(t *testing.T, rt *swiftruntime.Runtime, root *swiftruntime.ManagedValue) uintptr {
	t.Helper()
	typeMetadata, err := rt.TypeByMangledName(t10HostingViewMangled)
	if err != nil {
		t.Fatalf("NSHostingView<AnyView> metadata: %v", err)
	}
	alloc, err := dl.Dlsym(dl.RTLD_DEFAULT, "objc_allocWithZone")
	if err != nil {
		t.Fatal(err)
	}
	host, _, _, _, err := swiftcall.Call(alloc, 0, &[7]uintptr{typeMetadata.Pointer()}, 1)
	if err != nil || host == 0 {
		t.Fatalf("objc_allocWithZone(NSHostingView): %#x, %v", host, err)
	}
	init, err := rt.Symbol(t10HostingViewInit)
	if err != nil {
		t.Fatal(err)
	}
	result, err := swiftcall.Invoke(init, host, 0, []swiftcall.Arg{swiftcall.Int(uintptr(root.Pointer()))})
	if err != nil || result.R1 == 0 {
		t.Fatalf("NSHostingView.init(rootView:): %#x, %v", result.R1, err)
	}
	root.Discard()
	return t10WindowForHost(result.R1)
}
