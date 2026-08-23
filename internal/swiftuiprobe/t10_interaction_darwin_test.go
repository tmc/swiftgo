//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"bytes"
	"fmt"
	"os"
	"runtime"
	"testing"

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

// envLimitedMarker prefixes a failure caused by the host rather than by the
// code under test.
//
// It is a distinct marker from UNIMPLEMENTED CAPABILITY because the two owe
// different things: unimplemented work is owed by us, an environment limit is
// not owed by anyone until the environment changes. Both stay RED. A skip
// would be the third option and is the wrong one -- a skip is not evidence,
// and a route that silently does not run is indistinguishable from one that
// runs and finds nothing.
//
// Grep the suite for ENVIRONMENT-LIMITED to list them. The reason a permanently
// red test is tolerable here is that it is *named*: a reader counting reds can
// subtract these without reading the code, which is the thing an unlabelled
// permanent red destroys.
const envLimitedMarker = "ENVIRONMENT-LIMITED"

func t10ReportEnvironmentLimited(t testT, route, why string) {
	t.Helper()
	t.Fatalf("%s: the %s press route is built and correct as far as it can be exercised here, "+
		"but %s", envLimitedMarker, route, why)
}

// requireNotEnvironmentLimited turns a child's environment limit into the
// parent's own labelled failure, so the marker is on the top-level FAIL rather
// than buried in a quoted child log.
func requireNotEnvironmentLimited(t testT, out []byte) {
	t.Helper()
	if line, ok := envLimitedLine(out); ok {
		t.Fatalf("%s", line)
	}
}

// envLimitedLine is split out from requireNotEnvironmentLimited so it can be
// tested: the failure path above ends in Fatalf and cannot be exercised
// directly.
func envLimitedLine(out []byte) (string, bool) {
	i := bytes.Index(out, []byte(envLimitedMarker))
	if i < 0 {
		return "", false
	}
	line := out[i:]
	if j := bytes.IndexByte(line, '\n'); j >= 0 {
		line = line[:j]
	}
	return string(line), true
}

// TestEnvironmentLimitedDetection is the tooth for the marker.
//
// Without it the two environment-limited tests could go on failing with a
// perfectly ordinary message -- a renamed marker, a Fatalf that wraps the line
// so the parent no longer matches it -- and nothing would say so, because they
// were already red. A red test cannot report that its own reason stopped being
// reported.
func TestEnvironmentLimitedDetection(t *testing.T) {
	for _, tt := range []struct {
		name string
		out  string
		want string
	}{
		{"absent", "--- FAIL: something\n    ordinary failure\n", ""},
		{"present", "prefix\n    " + envLimitedMarker + ": the appaccessibility route\nmore\n",
			envLimitedMarker + ": the appaccessibility route"},
		{"unterminated", "x " + envLimitedMarker + ": trailing", envLimitedMarker + ": trailing"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			line, ok := envLimitedLine([]byte(tt.out))
			if ok != (tt.want != "") {
				t.Fatalf("ok = %v, want %v", ok, tt.want != "")
			}
			if line != tt.want {
				t.Fatalf("line = %q, want %q", line, tt.want)
			}
		})
	}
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
			t10ReportEnvironmentLimited(t, method,
				"the accessibility server publishes no AXWindow for this process -- AXWindows "+
					"holds one entry whose role is AXApplication and AXChildren is the application "+
					"element plus the menu bar. A property of an unbundled go test binary; "+
					"bundling was considered and declined, since it would change how all of the "+
					"suite runs to satisfy two tests. See TestT10AccessibilityWindowNotPublished")
		}
		if result == t10AXUntrusted {
			t10ReportEnvironmentLimited(t, method,
				"this process is not trusted for accessibility (AXIsProcessTrusted is false); "+
					"grant the test binary Accessibility access to run it")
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
	out, err := runChild(t, "T10ButtonInteraction/oracle", []string{
		"SWIFTUI_T10_INTERACTION_CHILD=1",
		"SWIFTUI_T10_INTERACTION=appaccessibility",
		"SWIFTUI_T10_INTERACTION_EXIT_AFTER_RESULT=1",
	}, "-test.run=^TestT10ButtonInteraction$")
	requireNotEnvironmentLimited(t, out)
	if err != nil {
		t.Fatalf("action oracle: %v: %s", err, out)
	}
	if !bytes.Contains(out, []byte("swiftgo T10 action oracle active")) {
		t.Fatalf("action oracle exited without its assertion: %s", out)
	}
}

func TestT10ButtonInteractionMutation(t *testing.T) {
	out, err := runChild(t, "T10ButtonInteraction/mutation", []string{
		"SWIFTUI_T10_INTERACTION_CHILD=1",
		"SWIFTUI_T10_INTERACTION=appaccessibility",
		"SWIFTUI_T10_BAD_SENTINEL=1",
	}, "-test.run=^TestT10ButtonInteraction$")
	// Before the mutation is judged: a child that never reached the sentinel
	// because the host published no window has not refuted anything, and must
	// not be reported as a mutation that failed early.
	requireNotEnvironmentLimited(t, out)
	if err == nil {
		t.Fatalf("wrong-sentinel mutation unexpectedly passed: %s", out)
	}
	if !bytes.Contains(out, []byte("swiftgo T10 wrong-sentinel mutation active: got 2, want 1")) {
		t.Fatalf("wrong-sentinel mutation failed before its action assertion: %s", out)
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
