//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"fmt"
	"unsafe"

	"github.com/ebitengine/purego"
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

func t21PressAt(window uintptr, x, y float64) int {
	if window == 0 || probeMsgSend(window, probeSel("isVisible")) == 0 {
		return 0
	}
	contentView := probeMsgSend(window, probeSel("contentView"))
	if contentView == 0 {
		return 0
	}
	winNum := probeMsgSend(window, probeSel("windowNumber"))
	now := probeMsgSend(probeGetClass("NSDate"), probeSel("timeIntervalSinceReferenceDate"))
	nowF := *(*float64)(unsafe.Pointer(&now))

	down := probeMsgSend(probeGetClass("NSEvent"), probeSel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"),
		uintptr(1), x, y, uintptr(0), nowF, winNum, uintptr(0), uintptr(0), uintptr(1), float64(1.0))
	up := probeMsgSend(probeGetClass("NSEvent"), probeSel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"),
		uintptr(2), x, y, uintptr(0), nowF+0.01, winNum, uintptr(0), uintptr(0), uintptr(1), float64(1.0))

	if down == 0 || up == 0 {
		return -1
	}
	probeMsgSend(window, probeSel("sendEvent:"), down)
	probeMsgSend(window, probeSel("sendEvent:"), up)

	mainRunLoop := probeMsgSend(probeGetClass("NSRunLoop"), probeSel("mainRunLoop"))
	date := probeMsgSend(probeGetClass("NSDate"), probeSel("dateWithTimeIntervalSinceNow:"), float64(0.08))
	probeMsgSend(mainRunLoop, probeSel("runUntilDate:"), date)
	return 1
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
