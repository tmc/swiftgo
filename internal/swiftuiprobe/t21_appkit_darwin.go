//go:build darwin && arm64 && cgo && swiftuioracle

package swiftuiprobe

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>

// swiftgo_t21_nsevent_press_at presses at (x, y) in content-view coordinates.
// It is the same in-process NSEvent route as swiftgo_t10_nsevent_press, with
// the press point chosen by the caller instead of fixed at the center.
static int swiftgo_t21_nsevent_press_at(void *rawWindow, double x, double y) {
	NSWindow *window = rawWindow;
	if (window == nil || ![window isVisible]) return 0;
	NSView *content = [window contentView];
	NSPoint point = [content convertPoint:NSMakePoint(x, y) toView:nil];
	NSTimeInterval now = [NSDate timeIntervalSinceReferenceDate];
	NSEvent *down = [NSEvent mouseEventWithType:NSEventTypeLeftMouseDown
	                                   location:point
	                              modifierFlags:0
	                                  timestamp:now
	                               windowNumber:[window windowNumber]
	                                    context:nil
	                                eventNumber:0
	                                 clickCount:1
	                                   pressure:1];
	NSEvent *up = [NSEvent mouseEventWithType:NSEventTypeLeftMouseUp
	                                 location:point
	                            modifierFlags:0
	                                timestamp:now + 0.01
	                             windowNumber:[window windowNumber]
	                                  context:nil
	                              eventNumber:0
	                               clickCount:1
	                                 pressure:1];
	if (down == nil || up == nil) return -1;
	[window sendEvent:down];
	[window sendEvent:up];
	[[NSRunLoop mainRunLoop] runUntilDate:[NSDate dateWithTimeIntervalSinceNow:0.08]];
	return 1;
}

static int swiftgo_t21_content_size(void *rawWindow, double *w, double *h, int *flipped) {
	NSWindow *window = rawWindow;
	if (window == nil) return 0;
	NSView *content = [window contentView];
	NSRect bounds = [content bounds];
	*w = bounds.size.width;
	*h = bounds.size.height;
	*flipped = [content isFlipped] ? 1 : 0;
	return 1;
}
*/
import "C"
import "unsafe"

func t21PressAt(window uintptr, x, y float64) int {
	return int(C.swiftgo_t21_nsevent_press_at(unsafe.Pointer(window), C.double(x), C.double(y)))
}

func t21ContentSize(window uintptr) (w, h float64, flipped, ok bool) {
	var cw, ch C.double
	var cf C.int
	if C.swiftgo_t21_content_size(unsafe.Pointer(window), &cw, &ch, &cf) != 1 {
		return 0, 0, false, false
	}
	return float64(cw), float64(ch), cf == 1, true
}
