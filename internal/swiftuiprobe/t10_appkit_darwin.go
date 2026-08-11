//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"os"
	"unsafe"

	"github.com/ebitengine/purego"
)

var nsDeviceRGBColorSpace uintptr

func initT10RGBSpace() {
	if nsDeviceRGBColorSpace != 0 {
		return
	}
	sym, err := purego.Dlsym(libAppKitProbe, "NSDeviceRGBColorSpace")
	if err == nil && sym != 0 {
		nsDeviceRGBColorSpace = *(*uintptr)(unsafe.Pointer(sym))
	}
}

func t10WindowForHost(host uintptr) uintptr {
	app := probeMsgSend(probeGetClass("NSApplication"), probeSel("sharedApplication"))
	probeMsgSend(app, probeSel("setActivationPolicy:"), uintptr(0))
	probeMsgSend(app, probeSel("finishLaunching"))

	alloc := probeMsgSend(probeGetClass("NSWindow"), probeSel("alloc"))
	win := probeMsgSend(alloc, probeSel("initWithContentRect:styleMask:backing:defer:"),
		float64(100), float64(100), float64(320), float64(160),
		uintptr(1), uintptr(2), uintptr(0))
	probeMsgSend(win, probeSel("setContentView:"), host)
	contentView := probeMsgSend(win, probeSel("contentView"))
	if contentView != 0 {
		bounds := probeMsgSend(contentView, probeSel("bounds"))
		probeMsgSend(host, probeSel("setFrame:"), bounds)
	}
	probeMsgSend(win, probeSel("makeKeyAndOrderFront:"), uintptr(0))
	if os.Getenv("SWIFTUI_TEST_ACTIVATE") != "" {
		probeMsgSend(app, probeSel("activateIgnoringOtherApps:"), uintptr(1))
	}
	probeMsgSend(host, probeSel("layoutSubtreeIfNeeded"))
	probeMsgSend(host, probeSel("displayIfNeeded"))

	mainRunLoop := probeMsgSend(probeGetClass("NSRunLoop"), probeSel("mainRunLoop"))
	date := probeMsgSend(probeGetClass("NSDate"), probeSel("dateWithTimeIntervalSinceNow:"), float64(0.3))
	probeMsgSend(mainRunLoop, probeSel("runUntilDate:"), date)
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
	now := probeMsgSend(probeGetClass("NSDate"), probeSel("timeIntervalSinceReferenceDate"))
	nowF := *(*float64)(unsafe.Pointer(&now))

	down := probeMsgSend(probeGetClass("NSEvent"), probeSel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"),
		uintptr(1), float64(160), float64(80), uintptr(0), nowF, winNum, uintptr(0), uintptr(0), uintptr(1), float64(1.0))
	up := probeMsgSend(probeGetClass("NSEvent"), probeSel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"),
		uintptr(2), float64(160), float64(80), uintptr(0), nowF+0.01, winNum, uintptr(0), uintptr(0), uintptr(1), float64(1.0))

	if down == 0 || up == 0 {
		return -1
	}
	probeMsgSend(window, probeSel("sendEvent:"), down)
	probeMsgSend(window, probeSel("sendEvent:"), up)

	mainRunLoop := probeMsgSend(probeGetClass("NSRunLoop"), probeSel("mainRunLoop"))
	date := probeMsgSend(probeGetClass("NSDate"), probeSel("dateWithTimeIntervalSinceNow:"), float64(0.2))
	probeMsgSend(mainRunLoop, probeSel("runUntilDate:"), date)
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

func t10RenderView(view uintptr, path string) int {
	if view == 0 {
		return 0
	}
	initT10RGBSpace()
	rep := probeMsgSend(probeMsgSend(probeGetClass("NSBitmapImageRep"), probeSel("alloc")), probeSel("initWithBitmapDataPlanes:pixelsWide:pixelsHigh:bitsPerSample:samplesPerPixel:hasAlpha:isPlanar:colorSpaceName:bitmapFormat:bytesPerRow:bitsPerPixel:"),
		uintptr(0), uintptr(320), uintptr(160), uintptr(8), uintptr(4), uintptr(1), uintptr(0), nsDeviceRGBColorSpace, uintptr(0), uintptr(0), uintptr(0))
	if rep == 0 {
		return 0
	}
	probeMsgSend(view, probeSel("cacheDisplayInRect:toBitmapImageRep:"), float64(0), float64(0), float64(320), float64(160), rep)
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
