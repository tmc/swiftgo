//go:build darwin && arm64 && cgo

package swiftui

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit -framework ApplicationServices
#import <AppKit/AppKit.h>
#import <ApplicationServices/ApplicationServices.h>
#include <stdint.h>
#include <stdlib.h>
#include <unistd.h>

static int swiftgo_foreach_has_text(AXUIElementRef element, CFStringRef want) {
	CFStringRef attributes[] = { kAXTitleAttribute, kAXValueAttribute, kAXDescriptionAttribute };
	for (size_t i = 0; i < sizeof(attributes) / sizeof(attributes[0]); i++) {
		CFTypeRef value = NULL;
		if (AXUIElementCopyAttributeValue(element, attributes[i], &value) != kAXErrorSuccess) continue;
		int found = CFGetTypeID(value) == CFStringGetTypeID() && CFEqual(value, want);
		CFRelease(value);
		if (found) return 1;
	}
	CFTypeRef value = NULL;
	if (AXUIElementCopyAttributeValue(element, kAXChildrenAttribute, &value) != kAXErrorSuccess) return 0;
	if (CFGetTypeID(value) != CFArrayGetTypeID()) {
		CFRelease(value);
		return 0;
	}
	CFArrayRef children = value;
	for (CFIndex i = 0; i < CFArrayGetCount(children); i++) {
		if (swiftgo_foreach_has_text((AXUIElementRef)CFArrayGetValueAtIndex(children, i), want)) {
			CFRelease(children);
			return 1;
		}
	}
	CFRelease(children);
	return 0;
}

static int swiftgo_foreach_window_has_text(uintptr_t raw, const char *text) {
	if (raw == 0 || text == NULL) return 0;
	AXUIElementRef app = AXUIElementCreateApplication(getpid());
	if (app == NULL) return 0;
	CFStringRef want = CFStringCreateWithCString(NULL, text, kCFStringEncodingUTF8);
	int found = want != NULL && swiftgo_foreach_has_text(app, want);
	if (want != NULL) CFRelease(want);
	CFRelease(app);
	return found;
}

*/
import "C"

import (
	"unsafe"
)

func forEachWindowHasText(window uintptr, text string) bool {
	c := C.CString(text)
	defer C.free(unsafe.Pointer(c))
	return C.swiftgo_foreach_window_has_text(C.uintptr_t(window), c) == 1
}
