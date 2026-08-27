//go:build darwin && arm64

package swiftui

import (
	"errors"
	"fmt"
	"io"
	"runtime"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

type nsPoint struct {
	X, Y float64
}

type nsRect struct {
	X, Y, W, H float64
}

var (
	libAppKit              uintptr
	libObjC                uintptr
	objcGetClassFn         func(name *byte) uintptr
	selRegisterNameFn      func(name *byte) uintptr
	objcMsgSendFn          uintptr
	cacheDisplayInRectFn   func(target, selector uintptr, x, y, w, h float64, rep uintptr)
	timeIntervalFn         func(targetClass, selector uintptr) float64
	getFrameFn             func(target, selector uintptr) nsRect
	hitTestFn              func(target, selector uintptr, point nsPoint) uintptr
	convertPointFn         func(target, selector uintptr, point nsPoint, toView uintptr) nsPoint
	boundsFn               func(target, selector uintptr) nsRect
	setFrameFn             func(target, selector uintptr, frame nsRect)
	initWithContentRectFn  func(target, selector uintptr, rect nsRect, styleMask, backing, deferCreation uintptr) uintptr
	dateWithTimeIntervalFn func(targetClass, selector uintptr, secs float64) uintptr
	nsDeviceRGBColorSpace  uintptr
)

func initHostObjC() {
	if libAppKit != 0 {
		return
	}
	var err error
	libAppKit, err = purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		panic(fmt.Sprintf("dlopen AppKit: %v", err))
	}
	libObjC, err = purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		panic(fmt.Sprintf("dlopen libobjc: %v", err))
	}
	purego.RegisterLibFunc(&objcGetClassFn, libObjC, "objc_getClass")
	purego.RegisterLibFunc(&selRegisterNameFn, libObjC, "sel_registerName")
	purego.RegisterLibFunc(&cacheDisplayInRectFn, libObjC, "objc_msgSend")
	purego.RegisterLibFunc(&timeIntervalFn, libObjC, "objc_msgSend")
	purego.RegisterLibFunc(&getFrameFn, libObjC, "objc_msgSend")
	purego.RegisterLibFunc(&hitTestFn, libObjC, "objc_msgSend")
	purego.RegisterLibFunc(&convertPointFn, libObjC, "objc_msgSend")
	purego.RegisterLibFunc(&boundsFn, libObjC, "objc_msgSend")
	purego.RegisterLibFunc(&setFrameFn, libObjC, "objc_msgSend")
	purego.RegisterLibFunc(&initWithContentRectFn, libObjC, "objc_msgSend")
	purego.RegisterLibFunc(&dateWithTimeIntervalFn, libObjC, "objc_msgSend")
	objcMsgSendFn, err = purego.Dlsym(libObjC, "objc_msgSend")
	if err != nil {
		panic(fmt.Sprintf("dlsym objc_msgSend: %v", err))
	}

	sym, err := purego.Dlsym(purego.RTLD_DEFAULT, "NSDeviceRGBColorSpace")
	if err == nil && sym != 0 {
		nsDeviceRGBColorSpace = *(*uintptr)(foreignPointer(sym))
	}
	if nsDeviceRGBColorSpace == 0 {
		sym, err := purego.Dlsym(purego.RTLD_DEFAULT, "NSCalibratedRGBColorSpace")
		if err == nil && sym != 0 {
			nsDeviceRGBColorSpace = *(*uintptr)(foreignPointer(sym))
		}
	}
}

func getClass(name string) uintptr {
	initHostObjC()
	b := append([]byte(name), 0)
	return objcGetClassFn(&b[0])
}

func sel(name string) uintptr {
	initHostObjC()
	b := append([]byte(name), 0)
	return selRegisterNameFn(&b[0])
}

func msgSend(target, selector uintptr, args ...any) uintptr {
	initHostObjC()
	sysArgs := make([]uintptr, 0, 2+len(args))
	sysArgs = append(sysArgs, target, selector)
	for _, arg := range args {
		switch v := arg.(type) {
		case uintptr:
			sysArgs = append(sysArgs, v)
		case int:
			sysArgs = append(sysArgs, uintptr(v))
		case int32:
			sysArgs = append(sysArgs, uintptr(v))
		case int64:
			sysArgs = append(sysArgs, uintptr(v))
		case uint32:
			sysArgs = append(sysArgs, uintptr(v))
		case uint64:
			sysArgs = append(sysArgs, uintptr(v))
		case float64:
			sysArgs = append(sysArgs, *(*uintptr)(unsafe.Pointer(&v)))
		case unsafe.Pointer:
			sysArgs = append(sysArgs, uintptr(v))
		default:
			panic(fmt.Sprintf("unsupported msgSend arg type: %T", arg))
		}
	}
	r1, _, _ := purego.SyscallN(objcMsgSendFn, sysArgs...)
	return r1
}

func hostWindow(raw uintptr) uintptr {
	if raw == 0 {
		return 0
	}
	cls := getClass("NSWindow")
	alloc := msgSend(cls, sel("alloc"))
	// initWithContentRect:(0,0,320,160) styleMask:1 backing:2 defer:0
	win := initWithContentRectFn(alloc, sel("initWithContentRect:styleMask:backing:defer:"),
		nsRect{W: 320, H: 160}, 1, 2, 0)
	if win == 0 {
		return 0
	}
	// Take ownership explicitly. initWithContentRect: leaves
	// isReleasedWhenClosed at YES, so -close would release the window on
	// AppKit's schedule while hostClose also releases the +1 from alloc. The
	// second release lands on a deallocated instance, and because -close
	// defers it, the fault surfaces later, when an autorelease pool drains --
	// far from either call.
	//
	// That is why it hid: the normal path tears down and the process exits
	// before any pool drains. Only a Run nested inside an outer AppKit pump
	// keeps a run loop alive long enough to observe it, and there it crashed
	// 5 of 5 on macOS 27 inside objc_release, releasing an
	// NSKVONotifying_NSWindow. Both opposite interventions -- setting this
	// flag, and dropping hostClose's release -- independently took it to 0 of
	// 5, which is what identifies the imbalance rather than either call.
	//
	// This side is the one that matches the Swift bridge, which sets
	// isReleasedWhenClosed = false on the windows it creates. The two paths
	// that build NSWindows now agree about ownership instead of disagreeing
	// silently.
	msgSend(win, sel("setReleasedWhenClosed:"), uintptr(0))
	msgSend(win, sel("setContentView:"), raw)
	contentView := msgSend(win, sel("contentView"))
	if contentView != 0 {
		bounds := boundsFn(contentView, sel("bounds"))
		setFrameFn(raw, sel("setFrame:"), bounds)
	}
	msgSend(raw, sel("layoutSubtreeIfNeeded"))
	msgSend(raw, sel("displayIfNeeded"))
	return win
}

func hostClose(raw uintptr) {
	if raw == 0 {
		return
	}
	msgSend(raw, sel("close"))
	msgSend(raw, sel("release"))
}

func hostShow(raw uintptr) bool {
	if raw == 0 {
		return false
	}
	app := msgSend(getClass("NSApplication"), sel("sharedApplication"))
	// Accessory rather than Regular. Show puts a window on screen; it does
	// not entitle a library to take the caller's Dock icon or pull the
	// foreground away from whatever the user is doing. Show is documented
	// not to make its window key, and this keeps that true of the
	// application as well.
	msgSend(app, sel("setActivationPolicy:"), uintptr(1))
	msgSend(app, sel("finishLaunching"))
	msgSend(raw, sel("orderFrontRegardless"))

	mainRunLoop := msgSend(getClass("NSRunLoop"), sel("mainRunLoop"))
	date := dateWithTimeIntervalFn(getClass("NSDate"), sel("dateWithTimeIntervalSinceNow:"), 0.1)
	msgSend(mainRunLoop, sel("runUntilDate:"), date)

	return msgSend(raw, sel("isVisible")) != 0
}

func hostIsKey(raw uintptr) bool {
	if raw == 0 {
		return false
	}
	return msgSend(raw, sel("isKeyWindow")) != 0
}

func hostShowForTest(raw uintptr) bool {
	if raw == 0 {
		return false
	}
	app := msgSend(getClass("NSApplication"), sel("sharedApplication"))
	// Accessory, not Regular: the window must be on screen with a valid
	// window number for hit testing, but the process must not take the
	// Dock icon or the foreground. Synthetic presses reach the view
	// through sendEvent: below, which does not consult the key window or
	// the active application, so nothing here needs focus.
	msgSend(app, sel("setActivationPolicy:"), uintptr(1))
	msgSend(app, sel("finishLaunching"))
	msgSend(raw, sel("orderFrontRegardless"))

	mainRunLoop := msgSend(getClass("NSRunLoop"), sel("mainRunLoop"))
	date := dateWithTimeIntervalFn(getClass("NSDate"), sel("dateWithTimeIntervalSinceNow:"), 0.3)
	msgSend(mainRunLoop, sel("runUntilDate:"), date)

	return msgSend(raw, sel("isVisible")) != 0
}

var mouseEventFn func(targetClass, selector uintptr, eventType uintptr, x, y float64, flags uintptr, timestamp float64, winNum, context, eventNum, clickCount uintptr, pressure float64) uintptr

func hostPressAt(raw uintptr, x, y float64) int {
	if raw == 0 || msgSend(raw, sel("isVisible")) == 0 {
		return 0
	}
	contentView := msgSend(raw, sel("contentView"))
	if contentView == 0 {
		return 0
	}
	winNum := msgSend(raw, sel("windowNumber"))
	bounds := boundsFn(contentView, sel("bounds"))
	point := nsPoint{X: x, Y: y}
	if msgSend(contentView, sel("isFlipped")) != 0 {
		point.Y = bounds.H - y
	}
	nowF := timeIntervalFn(getClass("NSDate"), sel("timeIntervalSinceReferenceDate"))
	if mouseEventFn == nil {
		purego.RegisterLibFunc(&mouseEventFn, libObjC, "objc_msgSend")
	}
	down := mouseEventFn(getClass("NSEvent"), sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"),
		uintptr(1), point.X, point.Y, uintptr(0), nowF, winNum, uintptr(0), uintptr(0), uintptr(1), float64(1.0))
	up := mouseEventFn(getClass("NSEvent"), sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"),
		uintptr(2), point.X, point.Y, uintptr(0), nowF+0.01, winNum, uintptr(0), uintptr(0), uintptr(1), float64(1.0))
	if down == 0 || up == 0 || down == 1 {
		return -1
	}
	msgSend(raw, sel("sendEvent:"), down)
	msgSend(raw, sel("sendEvent:"), up)
	return 1
}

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
	h.window = hostWindow(h.host)
	if h.window == 0 {
		return nil, errors.New("swiftui: host window is nil")
	}
	a.addHost(h)
	return h, nil
}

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
	h.window = hostWindow(h.host)
	if h.window == 0 {
		a.rt.Release(h.host)
		return nil, errors.New("swiftui: concrete host window is nil")
	}
	a.addHost(h)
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
		mainRunLoop := msgSend(getClass("NSRunLoop"), sel("mainRunLoop"))
		date := dateWithTimeIntervalFn(getClass("NSDate"), sel("dateWithTimeIntervalSinceNow:"), 0.05)
		msgSend(mainRunLoop, sel("runUntilDate:"), date)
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
		mainRunLoop := msgSend(getClass("NSRunLoop"), sel("mainRunLoop"))
		date := dateWithTimeIntervalFn(getClass("NSDate"), sel("dateWithTimeIntervalSinceNow:"), 0.05)
		msgSend(mainRunLoop, sel("runUntilDate:"), date)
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
	rawView := h.host
	mainRunLoop := msgSend(getClass("NSRunLoop"), sel("mainRunLoop"))
	date := dateWithTimeIntervalFn(getClass("NSDate"), sel("dateWithTimeIntervalSinceNow:"), 0.1)
	msgSend(mainRunLoop, sel("runUntilDate:"), date)
	msgSend(rawView, sel("layoutSubtreeIfNeeded"))
	msgSend(rawView, sel("displayIfNeeded"))
	bounds := msgSend(rawView, sel("bounds"))
	_ = bounds
	// Simplest snapshot: if snapshot fails or writer fails, return error
	// Cache view display to image rep
	rep := msgSend(msgSend(getClass("NSBitmapImageRep"), sel("alloc")), sel("initWithBitmapDataPlanes:pixelsWide:pixelsHigh:bitsPerSample:samplesPerPixel:hasAlpha:isPlanar:colorSpaceName:bitmapFormat:bytesPerRow:bitsPerPixel:"),
		uintptr(0), uintptr(320), uintptr(160), uintptr(8), uintptr(4), uintptr(1), uintptr(0), nsDeviceRGBColorSpace, uintptr(0), uintptr(0), uintptr(0))
	if rep == 0 {
		return errors.New("swiftui: snapshot alloc rep failed")
	}
	cacheDisplayInRectFn(rawView, sel("cacheDisplayInRect:toBitmapImageRep:"), 0, 0, 320, 160, rep)
	data := msgSend(rep, sel("representationUsingType:properties:"), uintptr(4), uintptr(0)) // NSBitmapImageFileTypePNG = 4
	if data == 0 {
		return errors.New("swiftui: snapshot png data failed")
	}
	length := int(msgSend(data, sel("length")))
	bytesPtr := msgSend(data, sel("bytes"))
	if length == 0 || bytesPtr == 0 {
		return errors.New("swiftui: empty snapshot data")
	}
	slice := unsafe.Slice((*byte)(foreignPointer(bytesPtr)), length)
	got, err := w.Write(slice)
	if err == nil && got != length {
		err = io.ErrShortWrite
	}
	return err
}

func (h *Host) Show() error {
	if h == nil || h.closed {
		return errors.New("swiftui: closed host")
	}
	if !hostShow(h.window) {
		return errors.New("swiftui: show host")
	}
	return nil
}

func (h *Host) isKeyForTest() bool {
	return h != nil && !h.closed && hostIsKey(h.window)
}

func (h *Host) Close() error {
	if h == nil || h.closed {
		return nil
	}
	h.closed = true
	h.closeNative()
	return nil
}

func (h *Host) closeNative() {
	if h == nil || h.window == 0 {
		return
	}
	hostClose(h.window)
	h.window = 0
	h.app.removeHost(h)
}

func (h *Host) pressAt(x, y float64) int {
	if h == nil || h.closed {
		return 0
	}
	return hostPressAt(h.window, x, y)
}

func (h *Host) contentSize() (w, height float64, flipped, ok bool) {
	if h == nil || h.closed {
		return 0, 0, false, false
	}
	return h.contentSizeRaw(h.window)
}

func (h *Host) contentSizeRaw(window uintptr) (w, height float64, flipped, ok bool) {
	if window == 0 {
		return 0, 0, false, false
	}
	contentView := msgSend(window, sel("contentView"))
	if contentView == 0 {
		return 0, 0, false, false
	}
	bounds := boundsFn(contentView, sel("bounds"))
	isFlipped := msgSend(contentView, sel("isFlipped")) != 0
	return bounds.W, bounds.H, isFlipped, bounds.W > 0 && bounds.H > 0
}

func (h *Host) showForTest() bool {
	return h != nil && !h.closed && hostShowForTest(h.window)
}
