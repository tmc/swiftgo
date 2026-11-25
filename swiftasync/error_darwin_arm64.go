//go:build darwin && arm64

package swiftasync

import (
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

type errorValueResult struct {
	value          uintptr
	typ            uintptr
	errorConformer uintptr
}

var errorSyms struct {
	once            sync.Once
	getErrorValue   uintptr
	getTypeName     uintptr
	bridgeNSError   uintptr
	objcMsgSend     uintptr
	objcLookUpClass uintptr
	selLocDesc      uintptr
	selUTF8         uintptr
	selResponds     uintptr
}

var nsErrorClassLoaded atomic.Uintptr

func initErrorSyms() {
	errorSyms.once.Do(func() {
		if core, err := dl.Dlopen("/usr/lib/swift/libswiftCore.dylib", dl.RTLD_NOW|dl.RTLD_GLOBAL); err == nil {
			errorSyms.getErrorValue, _ = dl.Dlsym(core, "swift_getErrorValue")
			errorSyms.getTypeName, _ = dl.Dlsym(core, "swift_getTypeName")
			errorSyms.bridgeNSError, _ = dl.Dlsym(core, "_swift_stdlib_bridgeErrorToNSError")
		}
		if objc, err := dl.Dlopen("/usr/lib/libobjc.A.dylib", dl.RTLD_NOW|dl.RTLD_GLOBAL); err == nil {
			errorSyms.objcMsgSend, _ = dl.Dlsym(objc, "objc_msgSend")
			errorSyms.objcLookUpClass, _ = dl.Dlsym(objc, "objc_lookUpClass")
			if selReg, err := dl.Dlsym(objc, "sel_registerName"); err == nil && selReg != 0 {
				errorSyms.selLocDesc = registerSelector(selReg, "localizedDescription")
				errorSyms.selUTF8 = registerSelector(selReg, "UTF8String")
				errorSyms.selResponds = registerSelector(selReg, "respondsToSelector:")
			}
		}
	})
}

// hasNSErrorClass reports whether Foundation's NSError class is loaded in this
// process. Calling _swift_stdlib_bridgeErrorToNSError without Foundation loaded
// traps inside libswiftCore (Swift/BridgeObjectiveC.swift).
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

func registerSelector(selReg uintptr, name string) uintptr {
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

// rawPointer converts an ABI pointer word to an unsafe.Pointer without pointer
// arithmetic from nil, which -race's checkptr rejects for Go heap addresses.
func rawPointer(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

func readCString(p uintptr) string {
	if p == 0 {
		return ""
	}
	base := rawPointer(p)
	var n int
	for ; n < 1<<16; n++ {
		if *(*byte)(unsafe.Add(base, n)) == 0 {
			break
		}
	}
	return string(unsafe.Slice((*byte)(base), n))
}

func extractErrorTypeName(errBox uintptr) string {
	if errorSyms.getErrorValue == 0 || errorSyms.getTypeName == 0 {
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
	return string(unsafe.Slice((*byte)(rawPointer(ptr)), int(length)))
}

// extractAndReleaseError inspects a +1 Swift error box returned in x20,
// extracts its qualified Swift type name and localized description, and
// releases the box exactly once with swift_errorRelease.
func extractAndReleaseError(rt *swiftruntime.Runtime, symbol string, errBox uintptr) error {
	initErrorSyms()

	swiftErr := swiftruntime.ExtractError(errBox)
	typeName := extractErrorTypeName(errBox)
	var desc string

	// _swift_stdlib_bridgeErrorToNSError consumes our +1 errBox and returns a
	// +1 NSError (the same pointer on Darwin's Swift/ObjC bridge). Running inside
	// an autorelease pool guarantees any autoreleased NSString or bridged helper
	// is drained before returning, and rt.ErrorRelease(ns) executes the single
	// swift_errorRelease for the transferred +1 ownership.
	if errorSyms.bridgeNSError != 0 && errorSyms.objcMsgSend != 0 && errorSyms.selLocDesc != 0 && errorSyms.selUTF8 != 0 && hasNSErrorClass() {
		released := false
		_ = swiftruntime.WithAutoreleasePool(func() error {
			args := [7]uintptr{errBox}
			ns, _, _, _, err := swiftcall.Call(errorSyms.bridgeNSError, 0, &args, 1)
			if err != nil || ns == 0 {
				return nil
			}
			released = true
			defer rt.ErrorRelease(ns)

			if errorSyms.selResponds != 0 {
				respArgs := [7]uintptr{ns, errorSyms.selResponds, errorSyms.selLocDesc}
				ok, _, _, _, err := swiftcall.Call(errorSyms.objcMsgSend, 0, &respArgs, 3)
				if err != nil || ok&0xff == 0 {
					return nil
				}
			}
			descArgs := [7]uintptr{ns, errorSyms.selLocDesc}
			nsStr, _, _, _, err := swiftcall.Call(errorSyms.objcMsgSend, 0, &descArgs, 2)
			if err != nil || nsStr == 0 {
				return nil
			}
			utf8Args := [7]uintptr{nsStr, errorSyms.selUTF8}
			cp, _, _, _, err := swiftcall.Call(errorSyms.objcMsgSend, 0, &utf8Args, 2)
			if err != nil || cp == 0 {
				return nil
			}
			desc = readCString(cp)
			return nil
		})
		if !released {
			rt.ErrorRelease(errBox)
		}
	} else {
		rt.ErrorRelease(errBox)
	}

	return &Error{
		Symbol:      symbol,
		TypeName:    typeName,
		Description: desc,
		Ptr:         errBox,
		wrapped:     swiftErr,
	}
}
