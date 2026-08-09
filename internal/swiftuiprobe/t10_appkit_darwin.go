//go:build darwin && arm64 && cgo && swiftuioracle

package swiftuiprobe

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit -framework ApplicationServices
#import <AppKit/AppKit.h>
#import <ApplicationServices/ApplicationServices.h>
#include <stdio.h>
#include <stdlib.h>

@interface SwiftGoT16EventPoster : NSObject {
    NSWindow *_window;
}
- (instancetype)initWithWindow:(NSWindow *)window;
- (void)fire:(NSTimer *)timer;
- (void)stop:(NSTimer *)timer;
@end

@implementation SwiftGoT16EventPoster
- (instancetype)initWithWindow:(NSWindow *)window {
    self = [super init];
    if (self != nil) _window = [window retain];
    return self;
}
- (void)dealloc {
    [_window release];
    [super dealloc];
}
- (void)fire:(NSTimer *)timer {
    NSRect frame = [_window frame];
    CGPoint point = CGPointMake(NSMidX(frame), NSMidY(frame));
    CGEventRef down = CGEventCreateMouseEvent(NULL, kCGEventLeftMouseDown, point, kCGMouseButtonLeft);
    CGEventRef up = CGEventCreateMouseEvent(NULL, kCGEventLeftMouseUp, point, kCGMouseButtonLeft);
    if (down == NULL || up == NULL) {
        if (down) CFRelease(down);
        if (up) CFRelease(up);
        [NSApp stop:nil];
        return;
    }
    fprintf(stderr, "swiftgo T16 run-loop before down\n");
    CGEventPostToPid(getpid(), down);
    fprintf(stderr, "swiftgo T16 run-loop after down\n");
    CGEventPostToPid(getpid(), up);
    fprintf(stderr, "swiftgo T16 run-loop after up\n");
    CFRelease(down);
    CFRelease(up);
    [NSTimer scheduledTimerWithTimeInterval:0.5 target:self selector:@selector(stop:) userInfo:nil repeats:NO];
}

- (void)stop:(NSTimer *)timer {
    [NSApp stop:nil];
    NSEvent *event = [NSEvent otherEventWithType:NSEventTypeApplicationDefined
                                        location:NSZeroPoint
                                   modifierFlags:0
                                       timestamp:0
                                    windowNumber:0
                                         context:nil
                                         subtype:0
                                           data1:0
                                           data2:0];
    [NSApp postEvent:event atStart:NO];
}
@end

static id swiftgo_t10_button_element(id element) {
    if (element == nil) return nil;
    if ([element respondsToSelector:@selector(accessibilityRole)] &&
        [[element accessibilityRole] isEqual:NSAccessibilityButtonRole]) {
        return element;
    }
    if (![element respondsToSelector:@selector(accessibilityChildren)]) return nil;
    for (id child in [element accessibilityChildren]) {
        id found = swiftgo_t10_button_element(child);
        if (found != nil) return found;
    }
    return nil;
}

static void *swiftgo_t10_window_for_host(void *rawHost) {
    NSView *host = rawHost;
    NSApplication *app = [NSApplication sharedApplication];
    [app setActivationPolicy:NSApplicationActivationPolicyRegular];
    [app finishLaunching];
    NSWindow *window = [[NSWindow alloc]
        initWithContentRect:NSMakeRect(100, 100, 320, 160)
                  styleMask:NSWindowStyleMaskTitled
                    backing:NSBackingStoreBuffered
                      defer:NO];
    [window setContentView:host];
    [host setFrame:[[window contentView] bounds]];
    [window makeKeyAndOrderFront:nil];
    // Test windows must not take foreground focus from the developer. Direct
    // NSEvent delivery targets this NSWindow without application activation;
    // the rare diagnostic that needs a foreground app opts in explicitly.
    if (getenv("SWIFTUI_TEST_ACTIVATE") != NULL) {
        [app activateIgnoringOtherApps:YES];
    }
    [host layoutSubtreeIfNeeded];
    [host displayIfNeeded];
    [[NSRunLoop mainRunLoop] runUntilDate:[NSDate dateWithTimeIntervalSinceNow:0.3]];
    return window;
}

static int swiftgo_t10_accessibility_press(void *rawWindow) {
    NSWindow *window = rawWindow;
    id button = swiftgo_t10_button_element([window contentView]);
    if (button == nil || ![button respondsToSelector:@selector(accessibilityPerformPress)]) return 0;
    return [button accessibilityPerformPress] ? 1 : -1;
}

static AXUIElementRef swiftgo_t10_ax_button(AXUIElementRef element) {
    CFTypeRef role = NULL;
    if (AXUIElementCopyAttributeValue(element, kAXRoleAttribute, &role) == kAXErrorSuccess) {
        if (CFEqual(role, kAXButtonRole)) {
            CFRelease(role);
            CFRetain(element);
            return element;
        }
        CFRelease(role);
    }
    CFTypeRef children = NULL;
    if (AXUIElementCopyAttributeValue(element, kAXChildrenAttribute, &children) != kAXErrorSuccess) return NULL;
    if (CFGetTypeID(children) != CFArrayGetTypeID()) {
        CFRelease(children);
        return NULL;
    }
    CFArrayRef array = children;
    CFIndex count = CFArrayGetCount(array);
    for (CFIndex i = 0; i < count; i++) {
        AXUIElementRef child = (AXUIElementRef)CFArrayGetValueAtIndex(array, i);
        AXUIElementRef found = swiftgo_t10_ax_button(child);
        if (found != NULL) {
            CFRelease(children);
            return found;
        }
    }
    CFRelease(children);
    return NULL;
}

static int swiftgo_t10_application_accessibility_press(void) {
    AXUIElementRef app = AXUIElementCreateApplication(getpid());
    if (app == NULL) return -1;
    AXUIElementRef button = swiftgo_t10_ax_button(app);
    CFRelease(app);
    if (button == NULL) return 0;
    AXError err = AXUIElementPerformAction(button, kAXPressAction);
    CFRelease(button);
    return err == kAXErrorSuccess ? 1 : -1;
}

static int swiftgo_t10_cgevent_press(void *rawWindow) {
    NSWindow *window = rawWindow;
    if (window == nil) return 0;
    NSRect frame = [window frame];
    CGPoint point = CGPointMake(NSMidX(frame), NSMidY(frame));
    CGEventRef down = CGEventCreateMouseEvent(NULL, kCGEventLeftMouseDown, point, kCGMouseButtonLeft);
    CGEventRef up = CGEventCreateMouseEvent(NULL, kCGEventLeftMouseUp, point, kCGMouseButtonLeft);
    if (down == NULL || up == NULL) {
        if (down) CFRelease(down);
        if (up) CFRelease(up);
        return -1;
    }
    fprintf(stderr, "swiftgo T16 cgevent before down\n");
    CGEventPostToPid(getpid(), down);
    fprintf(stderr, "swiftgo T16 cgevent after down\n");
    CGEventPostToPid(getpid(), up);
    fprintf(stderr, "swiftgo T16 cgevent after up\n");
    CFRelease(down);
    CFRelease(up);
    [[NSRunLoop mainRunLoop] runUntilDate:[NSDate dateWithTimeIntervalSinceNow:0.2]];
    return 1;
}

static int swiftgo_t16_cgevent_access(void) {
    int access = 0;
    if (CGPreflightPostEventAccess()) access |= 1;
    if (CGPreflightListenEventAccess()) access |= 2;
    return access;
}

static int swiftgo_t16_cgevent_run_loop(void *rawWindow) {
    NSWindow *window = rawWindow;
    if (window == nil) return 0;
    SwiftGoT16EventPoster *poster = [[SwiftGoT16EventPoster alloc] initWithWindow:window];
    [NSTimer scheduledTimerWithTimeInterval:0.1 target:poster selector:@selector(fire:) userInfo:nil repeats:NO];
    [NSApp run];
    [poster release];
    return 1;
}

static int swiftgo_t10_nsevent_press(void *rawWindow) {
    NSWindow *window = rawWindow;
    if (window == nil || ![window isVisible]) return 0;
    NSView *content = [window contentView];
    NSRect bounds = [content bounds];
    NSPoint point = NSMakePoint(NSMidX(bounds), NSMidY(bounds));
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
    [[NSRunLoop mainRunLoop] runUntilDate:[NSDate dateWithTimeIntervalSinceNow:0.2]];
    return 1;
}

static int swiftgo_t10_window_onscreen(void *rawWindow) {
    NSWindow *window = rawWindow;
    if (window == nil) return -4;
    if (![window isVisible]) return -1;
    CFArrayRef windows = CGWindowListCopyWindowInfo(kCGWindowListOptionOnScreenOnly, kCGNullWindowID);
    if (windows == NULL) return -3;
    BOOL found = NO;
    for (NSDictionary *info in (__bridge NSArray *)windows) {
        NSNumber *owner = info[(id)kCGWindowOwnerPID];
        NSNumber *number = info[(id)kCGWindowNumber];
        NSNumber *onscreen = info[(id)kCGWindowIsOnscreen];
        if (owner.intValue == getpid() && number.integerValue == [window windowNumber] && onscreen.boolValue) {
            found = YES;
            break;
        }
    }
    CFRelease(windows);
    return found ? 1 : -5;
}

static void swiftgo_t10_window_order_out(void *rawWindow) {
    [(NSWindow *)rawWindow orderOut:nil];
}

static int swiftgo_t10_render_view(void *rawView, const char *path) {
    NSView *view = rawView;
    NSRect bounds = [view bounds];
    NSInteger width = (NSInteger)ceil(bounds.size.width);
    NSInteger height = (NSInteger)ceil(bounds.size.height);
    if (width <= 0 || height <= 0) return 0;
    NSBitmapImageRep *bitmap = [[NSBitmapImageRep alloc]
        initWithBitmapDataPlanes:NULL pixelsWide:width pixelsHigh:height
        bitsPerSample:8 samplesPerPixel:4 hasAlpha:YES isPlanar:NO
        colorSpaceName:NSDeviceRGBColorSpace bitmapFormat:0 bytesPerRow:0 bitsPerPixel:0];
    if (bitmap == nil) return 0;
    [view cacheDisplayInRect:bounds toBitmapImageRep:bitmap];
    NSData *png = [bitmap representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
    return [png writeToFile:[NSString stringWithUTF8String:path] atomically:YES] ? 1 : -1;
}

static void *swiftgo_t10_window_content_view(void *rawWindow) {
    NSWindow *window = rawWindow;
    return [window contentView];
}

static int swiftgo_t10_render_layer(void *rawView, const char *path) {
    NSView *view = rawView;
    NSRect bounds = [view bounds];
    size_t width = (size_t)ceil(bounds.size.width);
    size_t height = (size_t)ceil(bounds.size.height);
    if (width == 0 || height == 0) return 0;
    [view setWantsLayer:YES];
    [view setNeedsDisplay:YES];
    [[view layer] displayIfNeeded];
    [view displayIfNeeded];
    [[NSRunLoop mainRunLoop] runUntilDate:[NSDate dateWithTimeIntervalSinceNow:0.05]];
    [[view layer] setNeedsDisplay];
    [[view layer] displayIfNeeded];
    CGColorSpaceRef space = CGColorSpaceCreateDeviceRGB();
    CGContextRef context = CGBitmapContextCreate(NULL, width, height, 8, width * 4, space, (CGBitmapInfo)kCGImageAlphaPremultipliedLast);
    CGColorSpaceRelease(space);
    if (context == NULL) return 0;
    [[view layer] renderInContext:context];
    CGImageRef image = CGBitmapContextCreateImage(context);
    CGContextRelease(context);
    if (image == NULL) return 0;
    NSBitmapImageRep *bitmap = [[NSBitmapImageRep alloc] initWithCGImage:image];
    CGImageRelease(image);
    NSData *png = [bitmap representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
    return [png writeToFile:[NSString stringWithUTF8String:path] atomically:YES] ? 1 : -1;
}
*/
import "C"

import "unsafe"

func t10WindowForHost(host uintptr) uintptr {
	return uintptr(C.swiftgo_t10_window_for_host(unsafe.Pointer(host)))
}

func t10AccessibilityPress(window uintptr) int {
	return int(C.swiftgo_t10_accessibility_press(unsafe.Pointer(window)))
}

func t10ApplicationAccessibilityPress() int {
	return int(C.swiftgo_t10_application_accessibility_press())
}

func t10CGEventPress(window uintptr) int {
	return int(C.swiftgo_t10_cgevent_press(unsafe.Pointer(window)))
}

func t16CGEventAccess() int {
	return int(C.swiftgo_t16_cgevent_access())
}

func t16CGEventRunLoop(window uintptr) int {
	return int(C.swiftgo_t16_cgevent_run_loop(unsafe.Pointer(window)))
}

func t10NSEventPress(window uintptr) int {
	return int(C.swiftgo_t10_nsevent_press(unsafe.Pointer(window)))
}

func t10WindowOnScreen(window uintptr) int {
	return int(C.swiftgo_t10_window_onscreen(unsafe.Pointer(window)))
}

func t10WindowOrderOut(window uintptr) {
	C.swiftgo_t10_window_order_out(unsafe.Pointer(window))
}

func t10RenderView(view uintptr, path string) int {
	path = path + "\x00"
	return int(C.swiftgo_t10_render_view(unsafe.Pointer(view), (*C.char)(unsafe.Pointer(unsafe.StringData(path)))))
}

func t10WindowContentView(window uintptr) uintptr {
	return uintptr(C.swiftgo_t10_window_content_view(unsafe.Pointer(window)))
}

func t10RenderLayer(view uintptr, path string) int {
	path = path + "\x00"
	return int(C.swiftgo_t10_render_layer(unsafe.Pointer(view), (*C.char)(unsafe.Pointer(unsafe.StringData(path)))))
}
