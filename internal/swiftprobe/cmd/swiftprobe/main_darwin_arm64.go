//go:build darwin && arm64 && cgo

// Command swiftprobe opens a visible SwiftUI Button built directly from Go.
package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>
#include <inttypes.h>
#include <pthread.h>
#include <stdint.h>
#include <stdio.h>

@interface SwiftProbeDelegate : NSObject <NSWindowDelegate>
@end
@implementation SwiftProbeDelegate
- (void)windowWillClose:(NSNotification *)notification {
	[NSApp stop:nil];
}
@end

static NSWindow *swiftprobe_window;
static uintptr_t swiftprobe_clicks;
static SwiftProbeDelegate *swiftprobe_delegate;

static void swiftprobe_action(void) {
	swiftprobe_clicks++;
	[swiftprobe_window setTitle:[NSString stringWithFormat:@"SwiftProbe — clicked %lu", (unsigned long)swiftprobe_clicks]];
	fprintf(stderr, "swiftprobe: button clicked %" PRIuPTR "\n", swiftprobe_clicks);
}
static uintptr_t swiftprobe_action_address(void) { return (uintptr_t)swiftprobe_action; }
static int swiftprobe_is_main_thread(void) { return pthread_main_np(); }

static int swiftprobe_run_window(uintptr_t rawHost) {
	NSView *host = (void *)rawHost;
	NSApplication *app = [NSApplication sharedApplication];
	[app setActivationPolicy:NSApplicationActivationPolicyRegular];
	[app finishLaunching];
	swiftprobe_window = [[NSWindow alloc]
		initWithContentRect:NSMakeRect(160, 160, 420, 220)
		styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable
		backing:NSBackingStoreBuffered
		defer:NO];
	NSView *content = [[NSView alloc] initWithFrame:NSMakeRect(0, 0, 420, 220)];
	NSSize fitting = [host fittingSize];
	[host setFrame:NSMakeRect((420 - fitting.width) / 2, (220 - fitting.height) / 2, fitting.width, fitting.height)];
	[content addSubview:host];
	swiftprobe_delegate = [[SwiftProbeDelegate alloc] init];
	[swiftprobe_window setDelegate:swiftprobe_delegate];
	[swiftprobe_window setTitle:@"SwiftProbe — click the SwiftUI button"];
	[swiftprobe_window setContentView:content];
	[content release];
	[swiftprobe_window setContentSize:NSMakeSize(420, 220)];
	[swiftprobe_window setMinSize:NSMakeSize(420, 220)];
	[host layoutSubtreeIfNeeded];
	[host displayIfNeeded];
	[swiftprobe_window makeKeyAndOrderFront:nil];
	[app activateIgnoringOtherApps:YES];
	[app run];
	[swiftprobe_window setDelegate:nil];
	[swiftprobe_delegate release];
	[swiftprobe_window release];
	swiftprobe_delegate = nil;
	swiftprobe_window = nil;
	return 1;
}
*/
import "C"

import (
	"errors"
	"fmt"
	"os"
	"runtime"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
	"github.com/tmc/swiftgo/swiftstring"
)

const (
	swiftUIPath       = "/System/Library/Frameworks/SwiftUI.framework/SwiftUI"
	swiftFoundation   = "/System/Library/Frameworks/Foundation.framework/Foundation"
	buttonTextMangled = "7SwiftUI6ButtonVyAA4TextVG"
	hostMangled       = "7SwiftUI13NSHostingViewCyAA03AnyD0VG"
)

func main() {
	if C.swiftprobe_is_main_thread() == 0 {
		fatal(errors.New("must start on the process main thread"))
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := run(); err != nil {
		fatal(err)
	}
}

func run() error {
	rt, err := swiftruntime.Open()
	if err != nil {
		return err
	}
	defer rt.Close()
	if err := rt.Load(swiftUIPath); err != nil {
		return err
	}
	if err := rt.Load(swiftFoundation); err != nil {
		return err
	}
	root, context, err := button(rt)
	if err != nil {
		return err
	}
	defer rt.Release(context)
	host, err := hostingView(rt, root)
	if err != nil {
		_ = root.Destroy()
		return err
	}
	defer rt.Release(host)
	fmt.Fprintln(os.Stderr, "swiftprobe: visible window opened; click the button, then close the window")
	if C.swiftprobe_run_window(C.uintptr_t(host)) != 1 {
		return errors.New("AppKit window loop failed")
	}
	return nil
}

func button(rt *swiftruntime.Runtime) (*swiftruntime.ManagedValue, uintptr, error) {
	decoderType, err := rt.TypeByMangledName("10Foundation11JSONDecoderC")
	if err != nil {
		return nil, 0, err
	}
	decoderInit, err := rt.Symbol("$s10Foundation11JSONDecoderCACycfC")
	if err != nil {
		return nil, 0, err
	}
	context, err := swiftcall.Invoke(decoderInit, decoderType.Pointer(), 0, nil)
	if err != nil || context.R1 == 0 {
		return nil, 0, fmt.Errorf("JSONDecoder.init: %#x, %w", context.R1, err)
	}
	if _, err := rt.Retain(context.R1); err != nil {
		rt.Release(context.R1)
		return nil, 0, err
	}
	key, err := localizedKey(rt, "Click me")
	if err != nil {
		rt.Release(context.R1)
		rt.Release(context.R1)
		return nil, 0, err
	}
	buttonType, err := rt.TypeByMangledName(buttonTextMangled)
	if err != nil {
		rt.Release(context.R1)
		rt.Release(context.R1)
		return nil, 0, err
	}
	button, err := swiftruntime.NewManagedValue(buttonType)
	if err != nil {
		rt.Release(context.R1)
		rt.Release(context.R1)
		return nil, 0, err
	}
	init, err := rt.Symbol("$s7SwiftUI6ButtonVA2A4TextVRszrlE_6actionACyAEGAA18LocalizedStringKeyV_yyctcfC")
	if err != nil {
		button.Destroy()
		rt.Release(context.R1)
		rt.Release(context.R1)
		return nil, 0, err
	}
	if _, err := swiftcall.Invoke(init, 0, uintptr(button.Pointer()), []swiftcall.Arg{
		swiftcall.Int(key[0]), swiftcall.Int(key[1]), swiftcall.Int(key[2]), swiftcall.Int(key[3]),
		swiftcall.Int(uintptr(C.swiftprobe_action_address())), swiftcall.Int(context.R1),
	}); err != nil {
		button.Destroy()
		rt.Release(context.R1)
		rt.Release(context.R1)
		return nil, 0, fmt.Errorf("Button.init: %w", err)
	}
	button.SetInitialized()
	view, err := rt.ProtocolBySymbol("$s7SwiftUI4ViewMp")
	if err != nil {
		button.Destroy()
		rt.Release(context.R1)
		rt.Release(context.R1)
		return nil, 0, err
	}
	witness, ok := buttonType.Conformance(view)
	if !ok {
		button.Destroy()
		rt.Release(context.R1)
		rt.Release(context.R1)
		return nil, 0, errors.New("Button<Text> does not conform to View")
	}
	anyType, err := rt.TypeByMangledName("7SwiftUI7AnyViewV")
	if err != nil {
		button.Destroy()
		rt.Release(context.R1)
		rt.Release(context.R1)
		return nil, 0, err
	}
	erase, err := rt.Symbol("$s7SwiftUI7AnyViewVyACxcAA0D0RzlufC")
	if err != nil {
		button.Destroy()
		rt.Release(context.R1)
		rt.Release(context.R1)
		return nil, 0, err
	}
	erased, err := swiftcall.Invoke(erase, 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(button.Pointer())), swiftcall.Int(buttonType.Pointer()), swiftcall.Int(witness),
	})
	if err != nil || erased.R1 == 0 {
		button.Destroy()
		rt.Release(context.R1)
		rt.Release(context.R1)
		return nil, 0, fmt.Errorf("AnyView.init(Button): %#x, %w", erased.R1, err)
	}
	button.Discard()
	root, err := swiftruntime.NewManagedValue(anyType)
	if err != nil {
		rt.Release(context.R1)
		rt.Release(context.R1)
		return nil, 0, err
	}
	*(*uintptr)(root.Pointer()) = erased.R1
	root.SetInitialized()
	return root, context.R1, nil
}

func localizedKey(rt *swiftruntime.Runtime, text string) ([4]uintptr, error) {
	value, err := swiftstring.FromUTF8(text)
	if err != nil {
		return [4]uintptr{}, err
	}
	init, err := rt.Symbol("$s7SwiftUI18LocalizedStringKeyV13stringLiteralACSS_tcfC")
	if err != nil {
		return [4]uintptr{}, err
	}
	r, err := swiftcall.Invoke(init, 0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(value.CountAndFlags)), swiftcall.Int(value.Object)})
	if err != nil {
		return [4]uintptr{}, err
	}
	return [4]uintptr{r.R1, r.R2, r.R3, r.R4}, nil
}

func hostingView(rt *swiftruntime.Runtime, root *swiftruntime.ManagedValue) (uintptr, error) {
	typ, err := rt.TypeByMangledName(hostMangled)
	if err != nil {
		return 0, err
	}
	alloc, err := dl.Dlsym(dl.RTLD_DEFAULT, "objc_allocWithZone")
	if err != nil {
		return 0, err
	}
	object, _, _, _, err := swiftcall.Call(alloc, 0, &[7]uintptr{typ.Pointer()}, 1)
	if err != nil || object == 0 {
		return 0, fmt.Errorf("NSHostingView.alloc: %#x, %w", object, err)
	}
	init, err := rt.Symbol("$s7SwiftUI13NSHostingViewC04rootD0ACyxGx_tcfc")
	if err != nil {
		return 0, err
	}
	r, err := swiftcall.Invoke(init, object, 0, []swiftcall.Arg{swiftcall.Int(uintptr(root.Pointer()))})
	if err != nil || r.R1 == 0 {
		return 0, fmt.Errorf("NSHostingView.init: %#x, %w", r.R1, err)
	}
	root.Discard()
	return r.R1, nil
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "swiftprobe:", err)
	os.Exit(1)
}
