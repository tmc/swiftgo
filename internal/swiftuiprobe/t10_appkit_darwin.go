//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"fmt"
	"os"
	"unsafe"
)

func t10WindowForHost(host uintptr) uintptr {
	app := probeMsgSend(probeGetClass("NSApplication"), probeSel("sharedApplication"))
	probeMsgSend(app, probeSel("setActivationPolicy:"), uintptr(0))
	probeMsgSend(app, probeSel("finishLaunching"))

	// The content rect is an NSRect in v0-v3; styleMask, backing and defer
	// are the integer arguments. Through probeMsgSend this produced a
	// 100x100 window instead of the requested 320x160.
	// [Measured: TestT39RectArgument]
	alloc := probeMsgSend(probeGetClass("NSWindow"), probeSel("alloc"))
	win := probeMsgSendABI(alloc, probeSel("initWithContentRect:styleMask:backing:defer:"),
		[]uintptr{1, 2, 0}, []float64{100, 100, t10ContentW, t10ContentH})
	// The hosting view goes in as an ordinary SUBVIEW of a plain NSView, not
	// as the window's content view.
	//
	// Installed as the content view it collapsed to its SwiftUI fitting size
	// -- 74x24 for a single Button -- the first time AppKit really laid out,
	// which is during the run loop pump below. Presses aimed at the 320x160
	// content area then landed outside it: hitTest returned nil and the
	// Button's action never ran, which surfaced three layers up as an
	// unexplained sentinel of 0. [Measured: TestT13HostFillsWindow]
	//
	// autoresizingMask on the content view does not help -- it governs what
	// happens when the SUPERVIEW resizes, and the collapse is the hosting
	// view setting its own frame; measured, the mask was 18 and the view
	// still went to 74x24. Constraining the content view to its superview
	// throws, because AppKit owns the content view's frame. -setSizingOptions:
	// is Swift-only and is an unrecognized selector here. As a subview none of
	// that applies: the mask has its ordinary meaning and nothing else claims
	// the frame.
	container := uintptr(0)
	if os.Getenv("SWIFTUI_T10_HOST_AS_CONTENT") == "1" {
		// Blindness simulator: restore the install this function was
		// repaired for, so a test can prove the geometry assertions
		// still bite. Under this knob the hosting view is the content
		// view again and collapses to its fitting size during the pump.
		probeMsgSend(win, probeSel("setContentView:"), host)
		container = host
	} else {
		c := probeMsgSend(probeGetClass("NSView"), probeSel("alloc"))
		container = probeMsgSendABI(c, probeSel("initWithFrame:"), nil, []float64{0, 0, t10ContentW, t10ContentH})
		probeMsgSend(win, probeSel("setContentView:"), container)
	}
	// -bounds RETURNS an NSRect in v0-v3 and -setFrame: PASSES one in v0-v3.
	// probeMsgSend got both halves wrong, so the hosting view was framed from
	// one integer register holding the low word of a double.
	x, y, w, h := probeMsgSendRect(container, probeSel("bounds"))
	probeMsgSendABI(host, probeSel("setFrame:"), nil, []float64{x, y, w, h})
	// NSViewWidthSizable|NSViewHeightSizable
	probeMsgSend(host, probeSel("setAutoresizingMask:"), uintptr(2|16))
	if container != host {
		probeMsgSend(container, probeSel("addSubview:"), host)
	}
	t10Hosts[win] = host
	probeMsgSend(win, probeSel("makeKeyAndOrderFront:"), uintptr(0))
	if os.Getenv("SWIFTUI_TEST_ACTIVATE") != "" {
		probeMsgSend(app, probeSel("activateIgnoringOtherApps:"), uintptr(1))
	}
	probeMsgSend(host, probeSel("layoutSubtreeIfNeeded"))
	probeMsgSend(host, probeSel("displayIfNeeded"))

	probeRunLoop(0.3)
	return win
}

// t10Unimplemented is returned by a press route that has not been built.
//
// It is distinct from 0, which means the route ran and found nothing to press,
// and from the negative codes, which mean the route ran and failed. A test that
// receives it reports an unbuilt capability rather than a defect: see
// t10ReportUnimplemented. These routes stay RED, because they are work still
// owed, but a red set of five reads as five bugs unless it says otherwise.
const t10Unimplemented = -2

// t10AXUntrusted is returned by the accessibility routes when this process has
// not been granted accessibility access. The route exists and is built; the
// host will not let it run. That is a different fact from an unbuilt route and
// from a route that ran and found nothing, and it gets its own code so a test
// can say which one happened.
const t10AXUntrusted = -5

// t10AXNoWindow is returned when the process is trusted and the accessibility
// tree exists, but the window is not in it. Measured on this host: the
// application element's AXWindows and AXChildren both come back containing the
// application element itself rather than any AXWindow. See
// TestT10AccessibilityWindowNotPublished.
const t10AXNoWindow = -6

func t10NSEventPress(window uintptr) int {
	if window == 0 || probeMsgSend(window, probeSel("isVisible")) == 0 {
		return 0
	}
	winNum := probeMsgSend(window, probeSel("windowNumber"))
	// Same three defects as t21PressAt, and repaired under the same three
	// controls: the timestamp is a Double return, the location an NSPoint
	// argument, the pump interval a Double argument.
	// [Measured: TestT39DoubleReturn, TestT39PointArgument, TestT39DoubleArgument]
	nowF := probeMsgSendDouble(probeGetClass("NSDate"), probeSel("timeIntervalSinceReferenceDate"), nil, nil)

	event := probeSel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:")
	down := probeMsgSendABI(probeGetClass("NSEvent"), event,
		[]uintptr{1, 0, winNum, 0, 0, 1}, []float64{160, 80, nowF, 1.0})
	up := probeMsgSendABI(probeGetClass("NSEvent"), event,
		[]uintptr{2, 0, winNum, 0, 0, 1}, []float64{160, 80, nowF + 0.01, 1.0})

	if down == 0 || up == 0 {
		return -1
	}
	if code := t10RequireHit(window, 160, 80); code != 1 {
		return code
	}
	probeMsgSend(window, probeSel("sendEvent:"), down)
	probeMsgSend(window, probeSel("sendEvent:"), up)

	probeRunLoop(0.2)
	return 1
}

// t10RequireHit refuses to judge a press aimed at nothing.
//
// A press outside every view is delivered, dispatched and dropped, so it
// reaches a caller as an unexplained sentinel of 0 -- indistinguishable from a
// Button whose action genuinely did not run. That is how the hosting view's
// collapse to its fitting size stayed hidden. Returning -3 with the geometry
// on stderr makes the next such regression fail at the press, naming the cause.
func t10RequireHit(window uintptr, x, y float64) int {
	if t10HitTest(window, x, y) != 0 {
		return 1
	}
	cx, cy, cw, ch := t10WindowContentRect(window)
	host := t10WindowHostView(window)
	hx, hy, hw, hh := probeMsgSendRect(host, probeSel("bounds"))
	fmt.Fprintf(os.Stderr,
		"swiftgo press point (%g,%g) hits no view: content=[%g %g %g %g] host=[%g %g %g %g]\n",
		x, y, cx, cy, cw, ch, hx, hy, hw, hh)
	return -3
}

func t10WindowOnScreen(window uintptr) int {
	if window == 0 {
		return -4
	}
	if probeMsgSend(window, probeSel("isVisible")) == 0 {
		return -1
	}
	return 1
}

func t10WindowOrderOut(window uintptr) {
	if window != 0 {
		probeMsgSend(window, probeSel("orderOut:"), uintptr(0))
	}
}

// t10RenderView draws view into an off-screen bitmap and writes it to path as
// a PNG. It returns 1 on success.
//
// Both AppKit calls below take an NSRect and so must go through
// probeMsgSendABI: the plain probeMsgSend path passes the rect's doubles in
// integer registers, which draws nothing at all. The rep comes from the view's
// own bitmapImageRepForCachingDisplayInRect: so that its size, scale factor
// and colour space are the ones AppKit chose for this view, rather than ones
// this package guessed.
func t10RenderView(view uintptr, path string) int {
	if view == 0 {
		return 0
	}
	rep := probeMsgSendABI(view, probeSel("bitmapImageRepForCachingDisplayInRect:"), nil,
		[]float64{0, 0, 320, 160})
	if rep == 0 {
		return 0
	}
	if os.Getenv("SWIFTUI_RENDER_INTEGER_ABI") == "1" {
		// Blindness simulator: restore the defect this function was
		// repaired for, so a test can prove its own assertions still
		// hold when the harness stops seeing. A render assertion that
		// passes under this knob is not measuring the view.
		probeMsgSend(view, probeSel("cacheDisplayInRect:toBitmapImageRep:"),
			float64(0), float64(0), float64(320), float64(160), rep)
	} else {
		probeMsgSendABI(view, probeSel("cacheDisplayInRect:toBitmapImageRep:"),
			[]uintptr{rep}, []float64{0, 0, 320, 160})
	}
	data := probeMsgSend(rep, probeSel("representationUsingType:properties:"), uintptr(4), uintptr(0))
	if data == 0 {
		return 0
	}
	length := int(probeMsgSend(data, probeSel("length")))
	bytesPtr := probeMsgSend(data, probeSel("bytes"))
	if length == 0 || bytesPtr == 0 {
		return 0
	}
	slice := unsafe.Slice((*byte)(unsafe.Pointer(bytesPtr)), length)
	if err := os.WriteFile(path, slice, 0644); err != nil {
		return -1
	}
	return 1
}

// t10Hosts records the hosting view installed in each window by
// t10WindowForHost. The window's content view is a plain container, so the
// hosting view can no longer be recovered by asking the window for it.
var t10Hosts = map[uintptr]uintptr{}

// t10WindowHostView returns the hosting view t10WindowForHost installed in
// window, which is what every caller wants to render or re-root.
func t10WindowHostView(window uintptr) uintptr {
	if window == 0 {
		return 0
	}
	if host, ok := t10Hosts[window]; ok {
		return host
	}
	return probeMsgSend(window, probeSel("contentView"))
}

// t10ContentW and t10ContentH are the content area every window in this
// package is built with, and the area its presses are aimed at.
const (
	t10ContentW = 320.0
	t10ContentH = 160.0
)

// t10WindowContentRect returns the content area a press may be aimed at.
//
// It returns the REQUESTED size rather than anything read back from the window
// or its content view, and that is the whole point. Both readbacks are checks
// that cannot fail: while the hosting view was itself the content view, asking
// the content view compared the collapsed host against itself, and asking the
// window via -contentLayoutRect was no better, because a hosting view installed
// as the content view resizes the WINDOW to its fitting size too -- measured,
// window frame went to 74x56 and contentLayoutRect to 74x24. The requested size
// is the one thing in this comparison the defect cannot move.
// [Measured: TestT13HostAsContentViewMutation, which caught both readbacks]
func t10WindowContentRect(window uintptr) (x, y, w, h float64) {
	if window == 0 {
		return 0, 0, 0, 0
	}
	return 0, 0, t10ContentW, t10ContentH
}

// t10HitTest returns the view under a point in window coordinates, or 0.
//
// A press is judged only after this returns non-zero. The geometry defect this
// guards against presented as a sentinel of 0, indistinguishable from a real
// action-delivery failure, and stayed hidden for that reason.
func t10HitTest(window uintptr, x, y float64) uintptr {
	if window == 0 {
		return 0
	}
	content := probeMsgSend(window, probeSel("contentView"))
	if content == 0 {
		return 0
	}
	return probeMsgSendABI(content, probeSel("hitTest:"), nil, []float64{x, y})
}

func t10RenderLayer(view uintptr, path string) int {
	return t10RenderView(view, path)
}
