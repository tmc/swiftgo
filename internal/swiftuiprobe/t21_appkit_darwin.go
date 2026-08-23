//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"fmt"
	"math"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/swiftcall"
)

var (
	libAppKitProbe      uintptr
	libObjCProbe        uintptr
	objcGetClassProbeFn func(name *byte) uintptr
	selRegisterProbeFn  func(name *byte) uintptr
	objcMsgSendProbeFn  uintptr
)

func initProbeObjC() {
	if libAppKitProbe != 0 {
		return
	}
	var err error
	libAppKitProbe, err = purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		panic(err)
	}
	libObjCProbe, err = purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		panic(err)
	}
	purego.RegisterLibFunc(&objcGetClassProbeFn, libObjCProbe, "objc_getClass")
	purego.RegisterLibFunc(&selRegisterProbeFn, libObjCProbe, "sel_registerName")
	objcMsgSendProbeFn, _ = purego.Dlsym(libObjCProbe, "objc_msgSend")
}

func probeGetClass(name string) uintptr {
	initProbeObjC()
	b := append([]byte(name), 0)
	return objcGetClassProbeFn(&b[0])
}

func probeSel(name string) uintptr {
	initProbeObjC()
	b := append([]byte(name), 0)
	return selRegisterProbeFn(&b[0])
}

func probeMsgSend(target, selector uintptr, args ...any) uintptr {
	initProbeObjC()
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
		case float64:
			sysArgs = append(sysArgs, *(*uintptr)(unsafe.Pointer(&v)))
		case unsafe.Pointer:
			sysArgs = append(sysArgs, uintptr(v))
		default:
			panic(fmt.Sprintf("unsupported msgSend arg type: %T", arg))
		}
	}
	r1, _, _ := purego.SyscallN(objcMsgSendProbeFn, sysArgs...)
	return r1
}

// probeMsgSendABI sends a message whose signature contains floating-point
// arguments.
//
// probeMsgSend above appends every argument to one integer sequence, so a
// float64 travels as its bit pattern in an integer register. The arm64
// procedure call standard passes floating-point arguments in v0-v7 and
// integers in x0-x7 independently, so for a selector such as
// cacheDisplayInRect:toBitmapImageRep: that path delivers a garbage rect and
// puts the object argument four registers past where the callee reads it.
// Measured: through probeMsgSend a SwiftUI hosting view renders 0 ink pixels,
// through this function 398 — see TestT37RenderDiagnose.
//
// Integer arguments (including the receiver and selector) and floating-point
// arguments are given in separate slices because they occupy separate register
// files; interleaving them in source order would not change the placement.
func probeMsgSendABI(target, selector uintptr, ints []uintptr, floats []float64) uintptr {
	initProbeObjC()
	args := make([]swiftcall.Arg, 0, 2+len(ints)+len(floats))
	// swiftcall's own self argument lands in x20, the Swift convention.
	// objc_msgSend reads its receiver from x0, so it is an ordinary
	// leading integer argument here.
	args = append(args, swiftcall.Int(target), swiftcall.Int(selector))
	for _, v := range ints {
		args = append(args, swiftcall.Int(v))
	}
	for _, v := range floats {
		args = append(args, swiftcall.Float(math.Float64bits(v)))
	}
	r, err := swiftcall.Invoke(objcMsgSendProbeFn, 0, 0, args)
	if err != nil {
		return 0
	}
	return r.R1
}

func t21PressAt(window uintptr, x, y float64) int {
	if window == 0 || probeMsgSend(window, probeSel("isVisible")) == 0 {
		return 0
	}
	contentView := probeMsgSend(window, probeSel("contentView"))
	if contentView == 0 {
		return 0
	}
	winNum := probeMsgSend(window, probeSel("windowNumber"))
	// The timestamp is a Double return: it comes back in v0, and reading
	// probeMsgSend's x0 as a float64 yielded exactly 0.
	// [Measured: TestT39DoubleReturn]
	nowF := probeMsgSendDouble(probeGetClass("NSDate"), probeSel("timeIntervalSinceReferenceDate"), nil, nil)

	// location is an NSPoint in v0-v1 and timestamp/pressure are Doubles in
	// v2-v3; type, modifierFlags, windowNumber, context, eventNumber and
	// clickCount are the integer arguments. Sent through probeMsgSend the
	// coordinates arrived as denormal garbage near zero.
	// [Measured: TestT39PointArgument]
	event := probeSel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:")
	down := probeMsgSendABI(probeGetClass("NSEvent"), event,
		[]uintptr{1, 0, winNum, 0, 0, 1}, []float64{x, y, nowF, 1.0})
	up := probeMsgSendABI(probeGetClass("NSEvent"), event,
		[]uintptr{2, 0, winNum, 0, 0, 1}, []float64{x, y, nowF + 0.01, 1.0})

	if down == 0 || up == 0 {
		return -1
	}
	if code := t10RequireHit(window, x, y); code != 1 {
		return code
	}
	probeMsgSend(window, probeSel("sendEvent:"), down)
	probeMsgSend(window, probeSel("sendEvent:"), up)

	probeRunLoop(0.08)
	return 1
}

// probeRunLoop turns the main run loop for seconds.
//
// The interval is a Double argument. Through probeMsgSend the resulting date
// was +0.000s from now, so runUntilDate: returned immediately and every "pump
// the run loop" in this package was a no-op.
// [Measured: TestT39DoubleArgument]
//
// SWIFTUI_RUNLOOP_NOOP=1 used to restore the pre-repair no-op pump, to
// attribute a result that changed across that repair. Nothing ever set it, and
// measuring it on 2026-08-23 chose deletion over wiring it up. Of 139 tests,
// exactly three change result when the pump goes dead (2 clean runs, both
// identical):
//
//	TestT13HostAsContentViewMutation  host-as-content-view mutation unexpectedly passed
//	TestT13PressPointMutation         press-point mutation unexpectedly passed
//	TestT16CGEventPostReaches         posted mouse move did not reach the WindowServer
//
// The two T13 messages decide it, and they are worse than unhelpful: they are
// actively misleading. A dead pump makes those mutations undetectable, so each
// report accuses its own mutation of having stopped biting when the harness is
// what moved. Wiring a test to that fallout would assert a misattribution as
// though it were detection.
//
// T16 is the honest entry -- "did not reach the WindowServer" is pump-shaped --
// but it is a poor thing to build on by itself, because that witness has a
// known intermittency against the physical cursor (see t16PostReachesAttempts).
//
// Deleting costs no coverage either way. These same three tests are what a real
// regression of this pump would redden, so the protection is the suite's
// existing mutation and witness teeth; the knob only duplicated that signal and
// mislabelled two thirds of it.
func probeRunLoop(seconds float64) {
	loop := probeMsgSend(probeGetClass("NSRunLoop"), probeSel("mainRunLoop"))
	date := probeMsgSendABI(probeGetClass("NSDate"), probeSel("dateWithTimeIntervalSinceNow:"),
		nil, []float64{seconds})
	if loop == 0 || date == 0 {
		return
	}
	probeMsgSend(loop, probeSel("runUntilDate:"), date)
}

func t21ContentSize(window uintptr) (w, h float64, flipped, ok bool) {
	if window == 0 {
		return 0, 0, false, false
	}
	contentView := probeMsgSend(window, probeSel("contentView"))
	if contentView == 0 {
		return 0, 0, false, false
	}
	isFlipped := probeMsgSend(contentView, probeSel("isFlipped")) != 0
	return 320, 160, isFlipped, true
}

// probeMsgSendDouble sends a message whose return value is a Double. It reads
// v0, where the arm64 ABI returns it, rather than x0.
func probeMsgSendDouble(target, selector uintptr, ints []uintptr, floats []float64) float64 {
	initProbeObjC()
	args := make([]swiftcall.Arg, 0, 2+len(ints)+len(floats))
	args = append(args, swiftcall.Int(target), swiftcall.Int(selector))
	for _, v := range ints {
		args = append(args, swiftcall.Int(v))
	}
	for _, v := range floats {
		args = append(args, swiftcall.Float(math.Float64bits(v)))
	}
	r, err := swiftcall.Invoke(objcMsgSendProbeFn, 0, 0, args)
	if err != nil {
		return math.NaN()
	}
	return math.Float64frombits(uint64(r.F[0][0]))
}

// probeMsgSendRect sends a message returning an NSRect. Four doubles are a
// homogeneous floating-point aggregate, returned in v0-v3.
func probeMsgSendRect(target, selector uintptr) (x, y, w, h float64) {
	initProbeObjC()
	r, err := swiftcall.Invoke(objcMsgSendProbeFn, 0, 0, []swiftcall.Arg{
		swiftcall.Int(target), swiftcall.Int(selector),
	})
	if err != nil {
		return math.NaN(), math.NaN(), math.NaN(), math.NaN()
	}
	return math.Float64frombits(uint64(r.F[0][0])),
		math.Float64frombits(uint64(r.F[1][0])),
		math.Float64frombits(uint64(r.F[2][0])),
		math.Float64frombits(uint64(r.F[3][0]))
}
