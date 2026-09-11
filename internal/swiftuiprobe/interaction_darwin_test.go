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
	hostingViewMangledName = "7SwiftUI13NSHostingViewCyAA03AnyD0VG"
	hostingViewInitSymbol  = "$s7SwiftUI13NSHostingViewC04rootD0ACyxGx_tcfc"
)

// reportUnimplementedRoute fails with a marker naming an unbuilt route.
//
// The failure is deliberate and the test stays red: the capability is still
// owed. The marker distinguishes it from a defect so that a red count can be
// read for what it is. Grep the suite for UNIMPLEMENTED to list them.
func reportUnimplementedRoute(t testT, route string) {
	t.Helper()
	t.Fatalf("UNIMPLEMENTED CAPABILITY: the %s press route is a stub in appkit_press_darwin.go; "+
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

func reportEnvironmentLimitedRoute(t testT, route, why string) {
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
		callback := buttonCallbackAddress()
		if os.Getenv("SWIFTUI_T10_BAD_SENTINEL") == "1" {
			callback = badButtonCallbackAddress()
		}
		root, _ := directT10ButtonAnyView(t, rt, callback)
		window := hostWindowForView(t, rt, root)
		if window == 0 {
			t.Fatal("NSHostingView window is nil")
		}
		runtime.GC()
		resetButtonSentinel()
		method := os.Getenv("SWIFTUI_T10_INTERACTION")
		var result int
		switch method {
		case "cgevent":
			result = cgEventPress(window)
		case "nsevent":
			result = nsEventPress(window)
		case "appaccessibility":
			result = applicationAccessibilityPress()
		default:
			result = accessibilityPress(window)
			method = "accessibility"
		}
		if result == pressUnimplemented {
			reportUnimplementedRoute(t, method)
		}
		if result == pressAXNoWindow {
			reportEnvironmentLimitedRoute(t, method,
				"the accessibility server publishes no AXWindow for this process -- AXWindows "+
					"holds one entry whose role is AXApplication and AXChildren is the application "+
					"element plus the menu bar. A property of an unbundled go test binary; "+
					"bundling was considered and declined, since it would change how all of the "+
					"suite runs to satisfy two tests. See TestT10AccessibilityWindowNotPublished")
		}
		if result == pressAXUntrusted {
			reportEnvironmentLimitedRoute(t, method,
				"this process is not trusted for accessibility (AXIsProcessTrusted is false); "+
					"grant the test binary Accessibility access to run it")
		}
		if result == 0 {
			t.Fatalf("Button %s path found no actionable accessibility element", method)
		}
		if result < 0 {
			t.Fatalf("Button %s path did not perform press", method)
		}
		if got := buttonSentinel(); got != 1 {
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

// axPressRoutes are the two accessibility press routes. Both are covered:
// "appaccessibility" searches from the application element, which is what an
// assistive client has when it knows only a process, and "accessibility"
// searches from the specific window's element. They can fail independently --
// the application walk has to seed itself from AXWindows because an
// application element's windows are not among its AXChildren -- so a pass on
// one is not evidence about the other.
var axPressRoutes = []string{"appaccessibility", "accessibility"}

func TestT10ButtonInteractionOracle(t *testing.T) {
	for _, route := range axPressRoutes {
		t.Run(route, func(t *testing.T) {
			out, err := runChild(t, "T10ButtonInteraction/oracle/"+route, []string{
				"SWIFTUI_T10_INTERACTION_CHILD=1",
				"SWIFTUI_T10_INTERACTION=" + route,
				"SWIFTUI_T10_INTERACTION_EXIT_AFTER_RESULT=1",
			}, "-test.run=^TestT10ButtonInteraction$")
			requireNotEnvironmentLimited(t, out)
			if err != nil {
				t.Fatalf("action oracle: %v: %s", err, out)
			}
			if !bytes.Contains(out, []byte("swiftgo T10 action oracle active")) {
				t.Fatalf("action oracle exited without its assertion: %s", out)
			}
		})
	}
}

func TestT10ButtonInteractionMutation(t *testing.T) {
	for _, route := range axPressRoutes {
		t.Run(route, func(t *testing.T) {
			out, err := runChild(t, "T10ButtonInteraction/mutation/"+route, []string{
				"SWIFTUI_T10_INTERACTION_CHILD=1",
				"SWIFTUI_T10_INTERACTION=" + route,
				"SWIFTUI_T10_BAD_SENTINEL=1",
			}, "-test.run=^TestT10ButtonInteraction$")
			// Before the mutation is judged: a child that never reached the
			// sentinel because the host published no window has not refuted
			// anything, and must not be reported as a mutation that failed
			// early.
			requireNotEnvironmentLimited(t, out)
			if err == nil {
				t.Fatalf("wrong-sentinel mutation unexpectedly passed: %s", out)
			}
			if !bytes.Contains(out, []byte("swiftgo T10 wrong-sentinel mutation active: got 2, want 1")) {
				t.Fatalf("wrong-sentinel mutation failed before its action assertion: %s", out)
			}
		})
	}
}

// TestT10BridgeButtonInteractionOracle runs the bridge input control over both
// accessibility routes.
//
// Until 2026-08-22 this control was dead: TestT10BridgeButtonInteraction
// skipped unless SWIFTUI_T10_BRIDGE_INTERACTION_CHILD was set, and nothing in
// the suite ever set it. It was written as the positive control for the whole
// interaction family -- a Button built by the known-good Swift bridge rather
// than by our direct construction -- and it had never once run. A skip is not
// evidence, and a control that never executes is the most expensive kind of
// skip, because its presence reads as coverage.
//
// It could not run before: the accessibility routes were blocked on the host
// publishing no AXWindow. That lifted, so the control is now live.
func TestT10BridgeButtonInteractionOracle(t *testing.T) {
	for _, route := range axPressRoutes {
		t.Run(route, func(t *testing.T) {
			out, err := runChild(t, "T10BridgeButtonInteraction/"+route, []string{
				"SWIFTUI_T10_BRIDGE_INTERACTION_CHILD=1",
				"SWIFTUI_T10_INTERACTION=" + route,
			}, "-test.run=^TestT10BridgeButtonInteraction$")
			requireNotEnvironmentLimited(t, out)
			if err != nil {
				t.Fatalf("bridge Button control on the %s route: %v: %s", route, err, out)
			}
		})
	}
}

// TestT10BridgeButtonCGEventNoDispatch corroborates T16 on a Button we did not
// build.
//
// T16 concludes that a WindowServer-posted click does not dispatch to a
// SwiftUI Button. That conclusion rested entirely on our own directly
// constructed Button, which leaves an obvious alternative: that our
// construction is what fails to receive, and a real Button would. The bridge
// Button is built by Swift source through the oracle bridge, and it does not
// receive the posted click either -- while the same Button DOES activate
// through both accessibility routes above, so it is demonstrably live.
//
// That separates the two explanations. The non-dispatch is a property of
// CGEvent posting into this process, not of how the Button was constructed.
func TestT10BridgeButtonCGEventNoDispatch(t *testing.T) {
	out, _ := runChild(t, "T10BridgeButtonInteraction/cgevent", []string{
		"SWIFTUI_T10_BRIDGE_INTERACTION_CHILD=1",
		"SWIFTUI_T10_INTERACTION=cgevent",
	}, "-test.run=^TestT10BridgeButtonInteraction$")
	requireNotEnvironmentLimited(t, out)
	// The specific sentinel value matters: 0 means the press was posted and
	// the action never ran. A failure to post at all, or a Button that could
	// not be found, reports differently and would not corroborate anything.
	if !bytes.Contains(out, []byte("bridge Button cgevent sentinel = 0, want 1")) {
		t.Fatalf("expected the bridge Button to receive no dispatched CGEvent action; "+
			"if this now passes, WindowServer delivery has changed and T16's finding needs "+
			"re-measuring rather than this test relaxing: %s", out)
	}
}

func TestT10BridgeButtonInteraction(t *testing.T) {
	if os.Getenv("SWIFTUI_T10_BRIDGE_INTERACTION_CHILD") != "1" {
		t.Skip("run by TestT10BridgeButtonInteractionOracle")
	}
	onMain(t, func(t testT) {
		b := openBridge(t)
		callback := buttonCallbackAddress()
		if os.Getenv("SWIFTUI_T10_BAD_SENTINEL") == "1" {
			callback = badButtonCallbackAddress()
		}
		b.setButtonCallback(t, callback)
		view := b.buttonView(t, "bridge control", 1)
		window := windowForHostingView(b.hostingView(t, view))
		if window == 0 {
			t.Fatal("bridge Button NSHostingView window is nil")
		}
		resetButtonSentinel()
		method := os.Getenv("SWIFTUI_T10_INTERACTION")
		var result int
		switch method {
		case "cgevent":
			result = cgEventPress(window)
		case "appaccessibility":
			result = applicationAccessibilityPress()
		default:
			result = accessibilityPress(window)
			method = "accessibility"
		}
		if result == 0 {
			t.Fatalf("bridge Button %s path found no actionable accessibility element", method)
		}
		if result < 0 {
			t.Fatalf("bridge Button %s path did not perform press", method)
		}
		if got := buttonSentinel(); got != 1 {
			t.Fatalf("bridge Button %s sentinel = %d, want 1", method, got)
		}
	})
}

func hostWindowForView(t testT, rt *swiftruntime.Runtime, root *swiftruntime.ManagedValue) uintptr {
	t.Helper()
	typeMetadata, err := rt.TypeByMangledName(hostingViewMangledName)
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
	init, err := rt.Symbol(hostingViewInitSymbol)
	if err != nil {
		t.Fatal(err)
	}
	result, err := swiftcall.Invoke(init, host, 0, []swiftcall.Arg{swiftcall.Int(uintptr(root.Pointer()))})
	if err != nil || result.R1 == 0 {
		t.Fatalf("NSHostingView.init(rootView:): %#x, %v", result.R1, err)
	}
	root.Discard()
	return windowForHostingView(result.R1)
}

// TestT10AccessibilityWindowPublished asserts the capability the accessibility
// press routes need: the accessibility server publishes a real AXWindow for
// this process, and an AXButton is reachable underneath it.
//
// This replaces TestT10AccessibilityWindowNotPublished, which asserted the
// opposite. That is deliberate and the history matters more than the current
// assertion, so it is recorded rather than deleted.
//
// THE PREDICTION THAT WAS REFUTED. On 2026-08-22 this process was trusted
// (AXIsProcessTrusted true) and yet the server published nothing of it below
// the menu bar: AXWindows held one entry whose role was AXApplication, and
// AXChildren was the application element plus the menu bar. I recorded that as
// a property of an unbundled go test binary and wrote, in the commit message
// and in the collab record, that "unblocking needs a bundled test binary or a
// different host". That was WRONG. It unblocked later the same day on this
// host, with an unbundled binary, at the same code.
//
// It was not the x27 trampoline fix either, which was the obvious suspect
// since x27 is Go's REGTMP and corrupting it could plausibly cause diffuse
// misbehaviour. Measured, not assumed: a worktree built at 4bd157a^, with all
// nine tail-jumping trampolines still present, publishes the window too --
// three rounds, interleaved with a build of the fixed code to control for
// time. Both are new binary paths, so it is not a per-path TCC grant either.
// The change is host-level and its specific trigger is NOT established.
//
// What that leaves is a capability which appeared for reasons outside this
// repo and could disappear the same way. So this test asserts the capability
// rather than the limitation: if the server stops publishing, this goes red
// with the reason, instead of the press routes failing further along with
// "found no actionable accessibility element" -- which reads as SwiftUI
// publishing no AXButton when the truth is that nothing is published at all.
// The pressAXNoWindow guard and its ENVIRONMENT-LIMITED reporting stay in place
// for exactly that regression.
func TestT10AccessibilityWindowPublished(t *testing.T) {
	onMain(t, func(t testT) {
		if !axTrusted() {
			t.Fatal("this process is not trusted for accessibility (AXIsProcessTrusted is false); " +
				"the accessibility press routes cannot be exercised at all")
		}
		rt := openSwiftUI(t)
		root, _ := directT10ButtonAnyView(t, rt, buttonCallbackAddress())
		window := hostWindowForView(t, rt, root)
		defer windowOrderOut(window)
		app := axApplicationElement()
		if app == 0 {
			t.Fatal("no application accessibility element")
		}
		if !axPublishesWindow(app) {
			reportEnvironmentLimitedRoute(t, "accessibility",
				"the accessibility server has stopped publishing an AXWindow for this process. "+
					"It did publish one on 2026-08-22 for an unbundled go test binary, so this is a "+
					"regression in host state rather than a known limitation")
		}
		// The window alone is not the capability. A published AXWindow with no
		// AXButton under it would satisfy the check above and still leave the
		// press routes with nothing to press, which is the failure this test
		// exists to tell apart from an unpublished window.
		if button := axFindRole(app, "AXButton"); button == 0 {
			t.Fatal("an AXWindow is published but no AXButton is reachable under it; " +
				"SwiftUI's Button is not exposed to the accessibility tree")
		}
	})
}
