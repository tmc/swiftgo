//go:build darwin && arm64

package swiftui

import (
	"github.com/ebitengine/purego"
)

var (
	libAppServices    uintptr
	libCoreFoundation uintptr

	axUIElementCreateApplication  func(pid int32) uintptr
	axUIElementCopyAttributeValue func(element uintptr, attribute uintptr, value *uintptr) int32
	cfStringCreateWithCString     func(alloc uintptr, cstr *byte, encoding uint32) uintptr
	cfGetTypeID                   func(cf uintptr) uintptr
	cfStringGetTypeID             func() uintptr
	cfArrayGetTypeID              func() uintptr
	cfEqual                       func(cf1, cf2 uintptr) bool
	cfRelease                     func(cf uintptr)
	cfArrayGetCount               func(array uintptr) int
	cfArrayGetValueAtIndex        func(array uintptr, idx int) uintptr
	getpidFn                      func() int32

	attrTitle       uintptr
	attrValue       uintptr
	attrDescription uintptr
	attrChildren    uintptr
)

func initAccessibility() {
	if libAppServices != 0 {
		return
	}
	var err error
	libAppServices, err = purego.Dlopen("/System/Library/Frameworks/ApplicationServices.framework/Frameworks/HIServices.framework/HIServices", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return
	}
	libCoreFoundation, err = purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return
	}

	purego.RegisterLibFunc(&axUIElementCreateApplication, libAppServices, "AXUIElementCreateApplication")
	purego.RegisterLibFunc(&axUIElementCopyAttributeValue, libAppServices, "AXUIElementCopyAttributeValue")
	purego.RegisterLibFunc(&cfStringCreateWithCString, libCoreFoundation, "CFStringCreateWithCString")
	purego.RegisterLibFunc(&cfGetTypeID, libCoreFoundation, "CFGetTypeID")
	purego.RegisterLibFunc(&cfStringGetTypeID, libCoreFoundation, "CFStringGetTypeID")
	purego.RegisterLibFunc(&cfArrayGetTypeID, libCoreFoundation, "CFArrayGetTypeID")
	purego.RegisterLibFunc(&cfEqual, libCoreFoundation, "CFEqual")
	purego.RegisterLibFunc(&cfRelease, libCoreFoundation, "CFRelease")
	purego.RegisterLibFunc(&cfArrayGetCount, libCoreFoundation, "CFArrayGetCount")
	purego.RegisterLibFunc(&cfArrayGetValueAtIndex, libCoreFoundation, "CFArrayGetValueAtIndex")

	purego.RegisterLibFunc(&getpidFn, libSystem, "getpid")

	attrTitle = makeCFString("AXTitle")
	attrValue = makeCFString("AXValue")
	attrDescription = makeCFString("AXDescription")
	attrChildren = makeCFString("AXChildren")
}

func makeCFString(s string) uintptr {
	cText := append([]byte(s), 0)
	return cfStringCreateWithCString(0, &cText[0], 0x08000100)
}

func forEachWindowHasText(window uintptr, text string) bool {
	if window == 0 || text == "" {
		return false
	}
	initAccessibility()
	if axUIElementCreateApplication == nil {
		return false
	}
	app := axUIElementCreateApplication(getpidFn())
	if app == 0 {
		return false
	}
	defer cfRelease(app)

	cText := append([]byte(text), 0)
	want := cfStringCreateWithCString(0, &cText[0], 0x08000100) // kCFStringEncodingUTF8 = 0x08000100
	if want == 0 {
		return false
	}
	defer cfRelease(want)

	for attempt := 0; attempt < 5; attempt++ {
		if foreachHasText(app, want) {
			return true
		}
		mainRunLoop := msgSend(getClass("NSRunLoop"), sel("mainRunLoop"))
		date := msgSend(getClass("NSDate"), sel("dateWithTimeIntervalSinceNow:"), float64(0.02))
		msgSend(mainRunLoop, sel("runUntilDate:"), date)
	}
	return false
}

func foreachHasText(element, want uintptr) bool {
	attrs := []uintptr{attrTitle, attrValue, attrDescription}
	stringTypeID := cfStringGetTypeID()
	for _, attr := range attrs {
		if attr == 0 {
			continue
		}
		var val uintptr
		if axUIElementCopyAttributeValue(element, attr, &val) == 0 && val != 0 {
			found := cfGetTypeID(val) == stringTypeID && cfEqual(val, want)
			cfRelease(val)
			if found {
				return true
			}
		}
	}

	var children uintptr
	if axUIElementCopyAttributeValue(element, attrChildren, &children) != 0 || children == 0 {
		return false
	}
	defer cfRelease(children)

	if cfGetTypeID(children) != cfArrayGetTypeID() {
		return false
	}

	count := cfArrayGetCount(children)
	for i := 0; i < count; i++ {
		child := cfArrayGetValueAtIndex(children, i)
		if child != 0 && foreachHasText(child, want) {
			return true
		}
	}
	return false
}
