//go:build darwin && arm64 && cgo

package swiftui

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>
#include <stdlib.h>
#include <string.h>
static void *swiftgo_host_window(void *raw) { NSView *v=raw; NSWindow *w=[[NSWindow alloc] initWithContentRect:NSMakeRect(0,0,320,160) styleMask:NSWindowStyleMaskTitled backing:NSBackingStoreBuffered defer:NO]; [w setContentView:v]; [v setFrame:[[w contentView] bounds]]; [v layoutSubtreeIfNeeded]; [v displayIfNeeded]; return w; }
static int swiftgo_host_png(void *raw, void **out, size_t *n) { NSView *v=raw; NSRect b=[v bounds]; NSInteger w=ceil(b.size.width),h=ceil(b.size.height); if(w<=0||h<=0)return 0; NSBitmapImageRep *r=[[NSBitmapImageRep alloc]initWithBitmapDataPlanes:NULL pixelsWide:w pixelsHigh:h bitsPerSample:8 samplesPerPixel:4 hasAlpha:YES isPlanar:NO colorSpaceName:NSDeviceRGBColorSpace bitmapFormat:0 bytesPerRow:0 bitsPerPixel:0]; [v cacheDisplayInRect:b toBitmapImageRep:r]; NSData *d=[r representationUsingType:NSBitmapImageFileTypePNG properties:@{}]; if(d==nil)return 0; void *p=malloc(d.length); if(p==NULL)return 0; memcpy(p,d.bytes,d.length); *out=p; *n=d.length; return 1; }
static void swiftgo_host_png_free(void *p) { free(p); }
static void swiftgo_host_close(void *raw) { NSWindow *w=raw; [w close]; [w release]; }
*/
import "C"
import (
	"errors"
	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
	"io"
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
	h.window = uintptr(C.swiftgo_host_window(unsafe.Pointer(h.host)))
	if h.window == 0 {
		return nil, errors.New("swiftui: host window is nil")
	}
	a.hosts[h] = true
	return h, nil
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
	if C.swiftgo_host_png(unsafe.Pointer(h.host), &p, &n) != 1 || p == nil {
		return errors.New("swiftui: snapshot failed")
	}
	defer C.swiftgo_host_png_free(p)
	b := unsafe.Slice((*byte)(p), int(n))
	got, err := w.Write(b)
	if err == nil && got != len(b) {
		err = io.ErrShortWrite
	}
	return err
}
func (h *Host) Close() error {
	if h == nil || h.closed {
		return nil
	}
	C.swiftgo_host_close(unsafe.Pointer(h.window))
	h.closed = true
	delete(h.app.hosts, h)
	return nil
}
