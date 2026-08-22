//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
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
		[]uintptr{1, 2, 0}, []float64{100, 100, 320, 160})
	probeMsgSend(win, probeSel("setContentView:"), host)
	contentView := probeMsgSend(win, probeSel("contentView"))
	if contentView != 0 {
		// -bounds RETURNS an NSRect in v0-v3 and -setFrame: PASSES one in
		// v0-v3. probeMsgSend got both halves wrong, so the hosting view
		// was framed from one integer register holding the low word of a
		// double.
		x, y, w, h := probeMsgSendRect(contentView, probeSel("bounds"))
		probeMsgSendABI(host, probeSel("setFrame:"), nil, []float64{x, y, w, h})
	}
	probeMsgSend(win, probeSel("makeKeyAndOrderFront:"), uintptr(0))
	if os.Getenv("SWIFTUI_TEST_ACTIVATE") != "" {
		probeMsgSend(app, probeSel("activateIgnoringOtherApps:"), uintptr(1))
	}
	probeMsgSend(host, probeSel("layoutSubtreeIfNeeded"))
	probeMsgSend(host, probeSel("displayIfNeeded"))

	probeRunLoop(0.3)
	return win
}

func t10AccessibilityPress(window uintptr) int {
	return 0
}

func t10ApplicationAccessibilityPress() int {
	return 0
}

func t10CGEventPress(window uintptr) int {
	return 0
}

func t16CGEventAccess() int {
	return 0
}

func t16CGEventRunLoop(window uintptr) int {
	return 0
}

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
	probeMsgSend(window, probeSel("sendEvent:"), down)
	probeMsgSend(window, probeSel("sendEvent:"), up)

	probeRunLoop(0.2)
	return 1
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

func t10WindowContentView(window uintptr) uintptr {
	if window == 0 {
		return 0
	}
	return probeMsgSend(window, probeSel("contentView"))
}

func t10RenderLayer(view uintptr, path string) int {
	return t10RenderView(view, path)
}
