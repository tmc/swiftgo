//go:build darwin && arm64 && cgo

package swiftui

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
static void *swiftgo_host_window(uintptr_t raw) { NSView *v=(void *)raw; NSWindow *w=[[NSWindow alloc] initWithContentRect:NSMakeRect(0,0,320,160) styleMask:NSWindowStyleMaskTitled backing:NSBackingStoreBuffered defer:NO]; [w setContentView:v]; [v setFrame:[[w contentView] bounds]]; [v layoutSubtreeIfNeeded]; [v displayIfNeeded]; return w; }
static int swiftgo_host_png(uintptr_t raw, void **out, size_t *n) { NSView *v=(void *)raw; NSRect b=[v bounds]; NSInteger w=ceil(b.size.width),h=ceil(b.size.height); if(w<=0||h<=0)return 0; NSBitmapImageRep *r=[[NSBitmapImageRep alloc]initWithBitmapDataPlanes:NULL pixelsWide:w pixelsHigh:h bitsPerSample:8 samplesPerPixel:4 hasAlpha:YES isPlanar:NO colorSpaceName:NSDeviceRGBColorSpace bitmapFormat:0 bytesPerRow:0 bitsPerPixel:0]; [v cacheDisplayInRect:b toBitmapImageRep:r]; NSData *d=[r representationUsingType:NSBitmapImageFileTypePNG properties:@{}]; if(d==nil)return 0; void *p=malloc(d.length); if(p==NULL)return 0; memcpy(p,d.bytes,d.length); *out=p; *n=d.length; return 1; }
static void swiftgo_host_png_free(void *p) { free(p); }
static void swiftgo_host_close(uintptr_t raw) { NSWindow *w=(void *)raw; [w close]; [w release]; }
static int swiftgo_host_show(uintptr_t raw) { NSWindow *w=(void *)raw; if(w==nil)return 0; NSApplication *app=[NSApplication sharedApplication]; [app setActivationPolicy:NSApplicationActivationPolicyRegular]; [app finishLaunching]; [w orderFront:nil]; [[NSRunLoop mainRunLoop] runUntilDate:[NSDate dateWithTimeIntervalSinceNow:0.1]]; return [w isVisible]?1:0; }
static int swiftgo_host_is_key(uintptr_t raw) { NSWindow *w=(void *)raw; return w!=nil && [w isKeyWindow] ? 1 : 0; }
static int swiftgo_host_show_for_test(uintptr_t raw) { NSWindow *w=(void *)raw; if(w==nil)return 0; NSApplication *app=[NSApplication sharedApplication]; [app setActivationPolicy:NSApplicationActivationPolicyRegular]; [app finishLaunching]; [w makeKeyAndOrderFront:nil]; [[NSRunLoop mainRunLoop] runUntilDate:[NSDate dateWithTimeIntervalSinceNow:0.3]]; return [w isVisible]?1:0; }
static int swiftgo_host_press_at(uintptr_t raw, double x, double y) { NSWindow *w=(void *)raw; if(w==nil || ![w isVisible])return 0; NSView *v=[w contentView]; NSPoint p=[v convertPoint:NSMakePoint(x,y) toView:nil]; NSTimeInterval now=[NSDate timeIntervalSinceReferenceDate]; NSEvent *down=[NSEvent mouseEventWithType:NSEventTypeLeftMouseDown location:p modifierFlags:0 timestamp:now windowNumber:[w windowNumber] context:nil eventNumber:0 clickCount:1 pressure:1]; NSEvent *up=[NSEvent mouseEventWithType:NSEventTypeLeftMouseUp location:p modifierFlags:0 timestamp:now+0.01 windowNumber:[w windowNumber] context:nil eventNumber:0 clickCount:1 pressure:1]; if(down==nil || up==nil)return -1; [w sendEvent:down]; [w sendEvent:up]; [[NSRunLoop mainRunLoop] runUntilDate:[NSDate dateWithTimeIntervalSinceNow:0.08]]; return 1; }
static int swiftgo_host_content_size(uintptr_t raw, double *w, double *h, int *flipped) { NSWindow *window=(void *)raw; if(window==nil)return 0; NSView *v=[window contentView]; NSRect b=[v bounds]; *w=b.size.width; *h=b.size.height; *flipped=[v isFlipped]?1:0; return 1; }
*/
import "C"
import (
	"errors"
	"fmt"
	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
	"io"
	"runtime"
	"unsafe"
)

type Host struct {
	app          *App
	host, window uintptr
	closed       bool
}

func (a *App) Host(v *View) (*Host, error) {
	if v == nil || v.app != a || v.value == nil {
		return nil, errors.New("swiftui: invalid root")
	}
	typ, err := a.rt.TypeByMangledName("7SwiftUI13NSHostingViewCyAA03AnyD0VG")
	if err != nil {
		return nil, err
	}
	alloc, err := dl.Dlsym(dl.RTLD_DEFAULT, "objc_allocWithZone")
	if err != nil {
		return nil, err
	}
	obj, _, _, _, err := swiftcall.Call(alloc, 0, &[7]uintptr{typ.Pointer()}, 1)
	if err != nil || obj == 0 {
		return nil, err
	}
	init, err := a.rt.Symbol("$s7SwiftUI13NSHostingViewC04rootD0ACyxGx_tcfc")
	if err != nil {
		return nil, err
	}
	r, err := swiftcall.Invoke(init, obj, 0, []swiftcall.Arg{swiftcall.Int(uintptr(v.pointer()))})
	if err != nil || r.R1 == 0 {
		return nil, err
	}
	a.consume(v)
	h := &Host{app: a, host: r.R1}
	h.window = uintptr(C.swiftgo_host_window(C.uintptr_t(h.host)))
	if h.window == 0 {
		return nil, errors.New("swiftui: host window is nil")
	}
	a.hosts[h] = true
	return h, nil
}

// hostConcreteForTest measures NSHostingView instantiated with an un-erased
// root. It is intentionally probe-only until replacement semantics pass.
func (a *App) hostConcreteForTest(root *forEachValue) (*Host, error) {
	if root == nil || root.value == nil {
		return nil, errors.New("swiftui: invalid concrete root")
	}
	typ, err := a.hostingType(root.typ, root.witness)
	if err != nil {
		return nil, err
	}
	init, err := a.rt.Symbol("$s7SwiftUI13NSHostingViewC04rootD0ACyxGx_tcfC")
	if err != nil {
		return nil, err
	}
	r, err := swiftcall.Invoke(init, typ.Pointer(), 0, []swiftcall.Arg{swiftcall.Int(uintptr(root.value.Pointer()))})
	if err != nil || r.R1 == 0 {
		return nil, fmt.Errorf("NSHostingView concrete init: %#x, %w", r.R1, err)
	}
	root.value.Discard()
	h := &Host{app: a, host: r.R1}
	h.window = uintptr(C.swiftgo_host_window(C.uintptr_t(h.host)))
	if h.window == 0 {
		a.rt.Release(h.host)
		return nil, errors.New("swiftui: concrete host window is nil")
	}
	a.hosts[h] = true
	return h, nil
}

func (h *Host) replaceConcreteForTest(root *forEachValue) error {
	if h == nil || h.closed || root == nil || root.value == nil {
		return errors.New("swiftui: invalid concrete replacement root")
	}
	set, err := h.app.rt.Symbol("$s7SwiftUI13NSHostingViewC04rootD0xvsTj")
	if err != nil {
		return err
	}
	_, err = swiftcall.Invoke(set, h.host, 0, []swiftcall.Arg{swiftcall.Int(uintptr(root.value.Pointer()))})
	if err == nil {
		root.value.Discard()
	}
	return err
}

func (a *App) hostingType(content swiftruntime.Type, witness uintptr) (swiftruntime.Type, error) {
	fn, err := a.rt.Symbol("swift_getGenericMetadata")
	if err != nil {
		return swiftruntime.Type{}, err
	}
	desc, err := a.rt.Symbol("$s7SwiftUI13NSHostingViewCMn")
	if err != nil {
		return swiftruntime.Type{}, err
	}
	args := [2]uintptr{content.Pointer(), witness}
	var p runtime.Pinner
	p.Pin(&args[0])
	r, err := swiftcall.Invoke(fn, 0, 0, []swiftcall.Arg{swiftcall.Int(0), swiftcall.Int(uintptr(unsafe.Pointer(&args[0]))), swiftcall.Int(desc)})
	p.Unpin()
	runtime.KeepAlive(args)
	if err != nil || r.R1 == 0 {
		return swiftruntime.Type{}, fmt.Errorf("NSHostingView metadata: %#x, %w", r.R1, err)
	}
	return a.rt.TypeFromPointer(r.R1)
}
func (h *Host) Replace(v *View) error {
	if h == nil || h.closed || v == nil || v.app != h.app || v.value == nil {
		return errors.New("swiftui: invalid replacement root")
	}
	set, err := h.app.rt.Symbol("$s7SwiftUI13NSHostingViewC04rootD0xvsTj")
	if err != nil {
		return err
	}
	_, err = swiftcall.Invoke(set, h.host, 0, []swiftcall.Arg{swiftcall.Int(uintptr(v.pointer()))})
	if err == nil {
		h.app.consume(v)
	}
	return err
}
func (h *Host) Snapshot(w io.Writer) error {
	if h == nil || h.closed {
		return errors.New("swiftui: closed host")
	}
	if w == nil {
		return errors.New("swiftui: nil snapshot writer")
	}
	var p unsafe.Pointer
	var n C.size_t
	if C.swiftgo_host_png(C.uintptr_t(h.host), &p, &n) != 1 || p == nil {
		return errors.New("swiftui: snapshot failed")
	}
	defer C.swiftgo_host_png_free(p)
	if uint64(n) > 1<<31-1 {
		return errors.New("swiftui: snapshot is too large")
	}
	b := C.GoBytes(p, C.int(n))
	got, err := w.Write(b)
	if err == nil && got != len(b) {
		err = io.ErrShortWrite
	}
	return err
}

// Show orders h's window in front without making it key. It remains visible
// until Close or until the Run callback that owns h returns.
func (h *Host) Show() error {
	if h == nil || h.closed {
		return errors.New("swiftui: closed host")
	}
	if C.swiftgo_host_show(C.uintptr_t(h.window)) != 1 {
		return errors.New("swiftui: show host")
	}
	return nil
}

func (h *Host) isKeyForTest() bool {
	return h != nil && !h.closed && C.swiftgo_host_is_key(C.uintptr_t(h.window)) == 1
}

func (h *Host) Close() error {
	if h == nil || h.closed {
		return nil
	}
	C.swiftgo_host_close(C.uintptr_t(h.window))
	h.closed = true
	delete(h.app.hosts, h)
	return nil
}

// pressAt is the probe-only in-process NSEvent route. It is deliberately not
// public: it validates Button delivery without promising an input API.
func (h *Host) pressAt(x, y float64) int {
	if h == nil || h.closed {
		return 0
	}
	return int(C.swiftgo_host_press_at(C.uintptr_t(h.window), C.double(x), C.double(y)))
}

func (h *Host) contentSize() (w, height float64, flipped, ok bool) {
	if h == nil || h.closed {
		return 0, 0, false, false
	}
	var cw, ch C.double
	var cf C.int
	if C.swiftgo_host_content_size(C.uintptr_t(h.window), &cw, &ch, &cf) != 1 {
		return 0, 0, false, false
	}
	return float64(cw), float64(ch), cf != 0, true
}

func (h *Host) showForTest() bool {
	return h != nil && !h.closed && C.swiftgo_host_show_for_test(C.uintptr_t(h.window)) == 1
}
