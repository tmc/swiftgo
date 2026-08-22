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

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

const (
	t10HostingViewMangled = "7SwiftUI13NSHostingViewCyAA03AnyD0VG"
	t10HostingViewInit    = "$s7SwiftUI13NSHostingViewC04rootD0ACyxGx_tcfc"
)

// t10ReportUnimplemented fails with a marker naming an unbuilt route.
//
// The failure is deliberate and the test stays red: the capability is still
// owed. The marker distinguishes it from a defect so that a red count can be
// read for what it is. Grep the suite for UNIMPLEMENTED to list them.
func t10ReportUnimplemented(t testT, route string) {
	t.Helper()
	t.Fatalf("UNIMPLEMENTED CAPABILITY: the %s press route is a stub in t10_appkit_darwin.go; "+
		"this is unbuilt work, not a defect", route)
}

func TestT10ButtonInteraction(t *testing.T) {
	if os.Getenv("SWIFTUI_T10_INTERACTION_CHILD") != "1" {
		t.Skip("run by TestT10ButtonInteractionMutation")
	}
	onMain(t, func(t testT) {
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
		runtime.GC()
		t10ResetSentinel()
		method := os.Getenv("SWIFTUI_T10_INTERACTION")
		var result int
		switch method {
		case "cgevent":
			result = t10CGEventPress(window)
		case "nsevent":
			result = t10NSEventPress(window)
		case "appaccessibility":
			result = t10ApplicationAccessibilityPress()
		default:
			result = t10AccessibilityPress(window)
			method = "accessibility"
		}
		if result == t10Unimplemented {
			t10ReportUnimplemented(t, method)
		}
		if result == t10AXNoWindow {
			t.Fatalf("UNAVAILABLE ON THIS HOST: the %s press route is built and this process is "+
				"trusted for accessibility, but the accessibility server publishes no AXWindow for "+
				"it -- AXWindows and AXChildren both come back holding the application element. "+
				"See TestT10AccessibilityWindowNotPublished", method)
		}
		if result == t10AXUntrusted {
			t.Fatalf("UNAVAILABLE ON THIS HOST: the %s press route is built, but this process "+
				"is not trusted for accessibility (AXIsProcessTrusted is false); grant the test "+
				"binary Accessibility access to run it", method)
		}
		if result == 0 {
			t.Fatalf("Button %s path found no actionable accessibility element", method)
		}
		if result < 0 {
			t.Fatalf("Button %s path did not perform press", method)
		}
		if got := t10Sentinel(); got != 1 {
			if os.Getenv("SWIFTUI_T10_BAD_SENTINEL") == "1" {
				fmt.Fprintf(os.Stderr, "swiftgo T10 wrong-sentinel mutation active: got %d, want 1\n", got)
				os.Exit(1)
			}
			t.Fatalf("Button %s sentinel = %d, want 1", method, got)
		}
		if os.Getenv("SWIFTUI_T10_INTERACTION_EXIT_AFTER_RESULT") == "1" {
			fmt.Fprintln(os.Stderr, "swiftgo T10 action oracle active")
			os.Exit(0)
		}
	})
}

func TestT10ButtonInteractionOracle(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestT10ButtonInteraction$", "-test.timeout=10s")
	cmd.Env = append(os.Environ(),
		"SWIFTUI_T10_INTERACTION_CHILD=1",
		"SWIFTUI_T10_INTERACTION=appaccessibility",
		"SWIFTUI_T10_INTERACTION_EXIT_AFTER_RESULT=1",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("action oracle: %v: %s", err, out)
	}
	if !bytes.Contains(out, []byte("swiftgo T10 action oracle active")) {
		t.Fatalf("action oracle exited without its assertion: %s", out)
	}
	if ctx.Err() != nil {
		t.Fatalf("action oracle timed out: %s", out)
	}
}

func TestT10ButtonInteractionMutation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestT10ButtonInteraction$", "-test.timeout=10s")
	cmd.Env = append(os.Environ(),
		"SWIFTUI_T10_INTERACTION_CHILD=1",
		"SWIFTUI_T10_INTERACTION=appaccessibility",
		"SWIFTUI_T10_BAD_SENTINEL=1",
	)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("wrong-sentinel mutation unexpectedly passed: %s", out)
	}
	if !bytes.Contains(out, []byte("swiftgo T10 wrong-sentinel mutation active: got 2, want 1")) {
		t.Fatalf("wrong-sentinel mutation failed before its action assertion: %s", out)
	}
	if ctx.Err() != nil {
		t.Fatalf("wrong-sentinel mutation timed out: %s", out)
	}
}

// TestT10BridgeButtonInteraction proves that the hosted-window input path can
// activate a known-good bridge Button before T10's direct Button is judged.
func TestT10BridgeButtonInteraction(t *testing.T) {
	if os.Getenv("SWIFTUI_T10_BRIDGE_INTERACTION_CHILD") != "1" {
		t.Skip("set SWIFTUI_T10_BRIDGE_INTERACTION_CHILD=1 to exercise the input control")
	}
	onMain(t, func(t testT) {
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
		case "appaccessibility":
			result = t10ApplicationAccessibilityPress()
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

func t10HostWindow(t testT, rt *swiftruntime.Runtime, root *swiftruntime.ManagedValue) uintptr {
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

// TestT10AccessibilityWindowNotPublished records the limitation that stops the
// accessibility press routes from running here.
//
// The routes are built and this process is trusted -- AXIsProcessTrusted is
// true -- but the accessibility server publishes nothing of this process below
// the menu bar. The application element's AXWindows holds one entry whose role
// is AXApplication, not AXWindow, and AXChildren is the application element
// itself plus the menu bar. Activating the application does not change it.
//
// This test asserts the limitation, so it goes RED when the limitation lifts.
// That is deliberate: the day this host, or a bundled test binary, starts
// publishing a real AXWindow is the day the two accessibility routes can be
// finished, and this test failing is how we find out. Rewrite it then; do not
// re-verify it.
func TestT10AccessibilityWindowNotPublished(t *testing.T) {
	onMain(t, func(t testT) {
		if !t10AXTrusted() {
			t.Skip("process is not trusted for accessibility; the limitation under test is a different one")
		}
		rt := openSwiftUI(t)
		root, _ := directT10ButtonAnyView(t, rt, t10ButtonCallbackAddress())
		window := t10HostWindow(t, rt, root)
		defer t10WindowOrderOut(window)
		app := t10AXApplicationElement()
		if app == 0 {
			t.Fatal("no application accessibility element")
		}
		if t10AXPublishesWindow(app) {
			t.Fatal("the accessibility server now publishes an AXWindow for this process: " +
				"the accessibility press routes are unblocked, finish them and rewrite this test")
		}
	})
}
