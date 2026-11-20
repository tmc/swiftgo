//go:build darwin && arm64

package swiftruntime

import (
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
)

// errorValueResult mirrors swift::ErrorValueResult from
// swift/include/swift/Runtime/Error.h.
type errorValueResult struct {
	value          uintptr
	typ            uintptr
	errorConformer uintptr
}

const (
	// darwinPageZero is the 4 GiB __PAGEZERO reservation on 64-bit Darwin.
	darwinPageZero = 0x100000000
	maxErrorDepth  = 8
)

var errorSyms struct {
	once            sync.Once
	getErrorValue   uintptr
	getTypeName     uintptr
	errorRetain     uintptr
	errorRelease    uintptr
	bridgeNSError   uintptr
	objcMsgSend     uintptr
	objcLookUpClass uintptr
	selDomain       uintptr
	selCode         uintptr
	selLocDesc      uintptr
	selUTF8         uintptr
	selResponds     uintptr
	selUserInfo     uintptr
	selObjectForKey uintptr
}

var (
	nsErrorClassLoaded    atomic.Uintptr
	underlyingErrorKeySym atomic.Uintptr
)

func initErrorSyms() {
	errorSyms.once.Do(func() {
		if core, err := dl.Dlopen(corePath, dl.RTLD_NOW|dl.RTLD_GLOBAL); err == nil {
			errorSyms.getErrorValue, _ = dl.Dlsym(core, "swift_getErrorValue")
			errorSyms.getTypeName, _ = dl.Dlsym(core, "swift_getTypeName")
			errorSyms.errorRetain, _ = dl.Dlsym(core, "swift_errorRetain")
			errorSyms.errorRelease, _ = dl.Dlsym(core, "swift_errorRelease")
			errorSyms.bridgeNSError, _ = dl.Dlsym(core, "_swift_stdlib_bridgeErrorToNSError")
		}
		if objc, err := dl.Dlopen("/usr/lib/libobjc.A.dylib", dl.RTLD_NOW|dl.RTLD_GLOBAL); err == nil {
			errorSyms.objcMsgSend, _ = dl.Dlsym(objc, "objc_msgSend")
			errorSyms.objcLookUpClass, _ = dl.Dlsym(objc, "objc_lookUpClass")
			if selReg, err := dl.Dlsym(objc, "sel_registerName"); err == nil && selReg != 0 {
				errorSyms.selDomain = registerObjCSelector(selReg, "domain")
				errorSyms.selCode = registerObjCSelector(selReg, "code")
				errorSyms.selLocDesc = registerObjCSelector(selReg, "localizedDescription")
				errorSyms.selUTF8 = registerObjCSelector(selReg, "UTF8String")
				errorSyms.selResponds = registerObjCSelector(selReg, "respondsToSelector:")
				errorSyms.selUserInfo = registerObjCSelector(selReg, "userInfo")
				errorSyms.selObjectForKey = registerObjCSelector(selReg, "objectForKey:")
			}
		}
	})
}

// hasNSErrorClass reports whether Foundation's NSError class is loaded in this
// process. Calling _swift_stdlib_bridgeErrorToNSError without Foundation loaded
// traps inside libswiftCore (Swift/BridgeObjectiveC.swift), so NSError bridging
// is only attempted once NSError is present in the Objective-C runtime.
func hasNSErrorClass() bool {
	if nsErrorClassLoaded.Load() != 0 {
		return true
	}
	if errorSyms.objcLookUpClass == 0 {
		return false
	}
	name := []byte("NSError\x00")
	var pin runtime.Pinner
	pin.Pin(&name[0])
	defer pin.Unpin()
	args := [7]uintptr{uintptr(unsafe.Pointer(&name[0]))}
	cls, _, _, _, err := swiftcall.Call(errorSyms.objcLookUpClass, 0, &args, 1)
	runtime.KeepAlive(name)
	if err != nil || cls == 0 {
		return false
	}
	nsErrorClassLoaded.Store(cls)
	return true
}

func registerObjCSelector(selReg uintptr, name string) uintptr {
	b := append([]byte(name), 0)
	var pin runtime.Pinner
	pin.Pin(&b[0])
	defer pin.Unpin()
	args := [7]uintptr{uintptr(unsafe.Pointer(&b[0]))}
	s, _, _, _, err := swiftcall.Call(selReg, 0, &args, 1)
	runtime.KeepAlive(b)
	if err != nil {
		return 0
	}
	return s
}

func underlyingErrorKey() uintptr {
	if sym := underlyingErrorKeySym.Load(); sym != 0 {
		return *(*uintptr)(unsafe.Add(nil, sym))
	}
	sym, err := dl.Dlsym(dl.RTLD_DEFAULT, "NSUnderlyingErrorKey")
	if err != nil || sym == 0 {
		return 0
	}
	underlyingErrorKeySym.Store(sym)
	return *(*uintptr)(unsafe.Add(nil, sym))
}

func plausibleErrorPtr(p uintptr) bool {
	if p < darwinPageZero {
		return false
	}
	// Heap pointers are 8-byte aligned; ObjC tagged pointers set bit 63.
	if p&(1<<63) == 0 && p&7 != 0 {
		return false
	}
	return true
}

func readErrorCString(p uintptr) string {
	if p == 0 {
		return ""
	}
	base := unsafe.Add(nil, p)
	var n int
	for ; n < 1<<16; n++ {
		if *(*byte)(unsafe.Add(base, n)) == 0 {
			break
		}
	}
	return string(unsafe.Slice((*byte)(base), n))
}

func extractErrorTypeName(errBox uintptr) string {
	if errBox == 0 || errorSyms.getErrorValue == 0 || errorSyms.getTypeName == 0 {
		return ""
	}
	var scratch uintptr
	var out errorValueResult
	var pin runtime.Pinner
	pin.Pin(&scratch)
	pin.Pin(&out)
	defer pin.Unpin()

	args := [7]uintptr{errBox, uintptr(unsafe.Pointer(&scratch)), uintptr(unsafe.Pointer(&out))}
	if _, _, _, _, err := swiftcall.Call(errorSyms.getErrorValue, 0, &args, 3); err != nil {
		return ""
	}
	runtime.KeepAlive(&scratch)
	runtime.KeepAlive(&out)
	if out.typ == 0 {
		return ""
	}
	nameArgs := [7]uintptr{out.typ, 1} // qualified = true
	ptr, length, _, _, err := swiftcall.Call(errorSyms.getTypeName, 0, &nameArgs, 2)
	if err != nil || ptr == 0 || length == 0 || length > 1<<16 {
		return ""
	}
	return string(unsafe.Slice((*byte)(unsafe.Add(nil, ptr)), int(length)))
}

func objcRespondsTo(obj, sel uintptr) bool {
	if obj == 0 || sel == 0 || errorSyms.objcMsgSend == 0 || errorSyms.selResponds == 0 {
		return false
	}
	args := [7]uintptr{obj, errorSyms.selResponds, sel}
	ok, _, _, _, err := swiftcall.Call(errorSyms.objcMsgSend, 0, &args, 3)
	return err == nil && ok&0xff != 0
}

func objcMsgSend0(obj, sel uintptr) (uintptr, bool) {
	if obj == 0 || sel == 0 || errorSyms.objcMsgSend == 0 {
		return 0, false
	}
	args := [7]uintptr{obj, sel}
	r, _, _, _, err := swiftcall.Call(errorSyms.objcMsgSend, 0, &args, 2)
	if err != nil {
		return 0, false
	}
	return r, true
}

func objcMsgSend1(obj, sel, arg uintptr) (uintptr, bool) {
	if obj == 0 || sel == 0 || errorSyms.objcMsgSend == 0 {
		return 0, false
	}
	args := [7]uintptr{obj, sel, arg}
	r, _, _, _, err := swiftcall.Call(errorSyms.objcMsgSend, 0, &args, 3)
	if err != nil {
		return 0, false
	}
	return r, true
}

func readNSString(nsStr uintptr) string {
	if nsStr == 0 || !objcRespondsTo(nsStr, errorSyms.selUTF8) {
		return ""
	}
	cp, ok := objcMsgSend0(nsStr, errorSyms.selUTF8)
	if !ok || cp == 0 {
		return ""
	}
	return readErrorCString(cp)
}

func inspectNSError(ns uintptr, se *SwiftError, depth int) {
	if ns == 0 {
		return
	}
	if objcRespondsTo(ns, errorSyms.selDomain) {
		if dom, ok := objcMsgSend0(ns, errorSyms.selDomain); ok && dom != 0 {
			se.Domain = readNSString(dom)
		}
	}
	if objcRespondsTo(ns, errorSyms.selCode) {
		if code, ok := objcMsgSend0(ns, errorSyms.selCode); ok {
			se.Code = int(int64(code))
		}
	}
	if objcRespondsTo(ns, errorSyms.selLocDesc) {
		if desc, ok := objcMsgSend0(ns, errorSyms.selLocDesc); ok && desc != 0 {
			se.Description = readNSString(desc)
		}
	}
	if depth >= maxErrorDepth {
		return
	}
	key := underlyingErrorKey()
	if key == 0 || !objcRespondsTo(ns, errorSyms.selUserInfo) {
		return
	}
	dict, ok := objcMsgSend0(ns, errorSyms.selUserInfo)
	if !ok || dict == 0 || !objcRespondsTo(dict, errorSyms.selObjectForKey) {
		return
	}
	inner, ok := objcMsgSend1(dict, errorSyms.selObjectForKey, key)
	if !ok || inner == 0 || inner == ns {
		return
	}
	if !objcRespondsTo(inner, errorSyms.selDomain) || !objcRespondsTo(inner, errorSyms.selCode) {
		return
	}
	child := &SwiftError{
		Ptr:      inner,
		TypeName: extractErrorTypeName(inner),
	}
	inspectNSError(inner, child, depth+1)
	se.underlying = child
}

func populateSwiftError(se *SwiftError) {
	if se == nil || !plausibleErrorPtr(se.Ptr) {
		return
	}
	initErrorSyms()

	se.TypeName = extractErrorTypeName(se.Ptr)

	if errorSyms.bridgeNSError == 0 || errorSyms.errorRetain == 0 || errorSyms.errorRelease == 0 || errorSyms.objcMsgSend == 0 || !hasNSErrorClass() {
		return
	}
	_ = WithAutoreleasePool(func() error {
		// _swift_stdlib_bridgeErrorToNSError consumes a +1 reference and
		// returns a +1 NSError. Retain once so the caller's +1 ownership stays
		// balanced after we release the bridged reference.
		retainArgs := [7]uintptr{se.Ptr}
		if _, _, _, _, err := swiftcall.Call(errorSyms.errorRetain, 0, &retainArgs, 1); err != nil {
			return nil
		}
		bridgeArgs := [7]uintptr{se.Ptr}
		ns, _, _, _, err := swiftcall.Call(errorSyms.bridgeNSError, 0, &bridgeArgs, 1)
		if err != nil || ns == 0 {
			relArgs := [7]uintptr{se.Ptr}
			_, _, _, _, _ = swiftcall.Call(errorSyms.errorRelease, 0, &relArgs, 1)
			return nil
		}
		defer func() {
			relArgs := [7]uintptr{ns}
			_, _, _, _, _ = swiftcall.Call(errorSyms.errorRelease, 0, &relArgs, 1)
		}()
		inspectNSError(ns, se, 0)
		return nil
	})
}
