//go:build darwin && arm64

package swiftclosure

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
)

const (
	foundationPath = "/System/Library/Frameworks/Foundation.framework/Foundation"
	objcPath       = "/usr/lib/libobjc.A.dylib"
	nsUTF8Encoding = 4 // NSUTF8StringEncoding
)

var (
	errorBridgeOnce sync.Once
	errorBridgeErr  error

	objcMsgSendAddr     uintptr
	objcReleaseAddr     uintptr
	clsNSString         uintptr
	clsNSDictionary     uintptr
	clsNSError          uintptr
	selAlloc            uintptr
	selInitBytesLenEnc  uintptr
	selInitObjsKeysCnt  uintptr
	selInitDomainCodeUI uintptr
	keyLocalizedDesc    uintptr
	defaultErrorDomain  uintptr // immortal +1 NSString "swiftgo"
)

func initErrorBridge() error {
	errorBridgeOnce.Do(func() {
		core, err := dl.Dlopen(corePath, dl.RTLD_NOW|dl.RTLD_GLOBAL)
		if err != nil {
			errorBridgeErr = fmt.Errorf("swiftclosure: open libswiftCore: %w", err)
			return
		}
		if _, err := dl.Dlsym(core, "swift_errorRelease"); err != nil {
			errorBridgeErr = fmt.Errorf("swiftclosure: dlsym swift_errorRelease: %w", err)
			return
		}

		objc, err := dl.Dlopen(objcPath, dl.RTLD_NOW|dl.RTLD_GLOBAL)
		if err != nil {
			errorBridgeErr = fmt.Errorf("swiftclosure: open libobjc: %w", err)
			return
		}
		var getClassAddr, selRegAddr uintptr
		for _, s := range []struct {
			name string
			dst  *uintptr
		}{
			{"objc_msgSend", &objcMsgSendAddr},
			{"objc_release", &objcReleaseAddr},
			{"objc_getClass", &getClassAddr},
			{"sel_registerName", &selRegAddr},
		} {
			p, err := dl.Dlsym(objc, s.name)
			if err != nil {
				errorBridgeErr = fmt.Errorf("swiftclosure: dlsym %s: %w", s.name, err)
				return
			}
			*s.dst = p
		}

		found, err := dl.Dlopen(foundationPath, dl.RTLD_NOW|dl.RTLD_GLOBAL)
		if err != nil {
			errorBridgeErr = fmt.Errorf("swiftclosure: open Foundation: %w", err)
			return
		}
		keySym, err := dl.Dlsym(found, "NSLocalizedDescriptionKey")
		if err != nil {
			errorBridgeErr = fmt.Errorf("swiftclosure: dlsym NSLocalizedDescriptionKey: %w", err)
			return
		}
		keyLocalizedDesc = *(*uintptr)(unsafe.Add(nil, keySym))
		if keyLocalizedDesc == 0 {
			errorBridgeErr = fmt.Errorf("swiftclosure: NSLocalizedDescriptionKey is nil")
			return
		}

		for _, c := range []struct {
			name string
			dst  *uintptr
		}{
			{"NSString", &clsNSString},
			{"NSDictionary", &clsNSDictionary},
			{"NSError", &clsNSError},
		} {
			p, err := lookupObjCClass(getClassAddr, c.name)
			if err != nil {
				errorBridgeErr = err
				return
			}
			*c.dst = p
		}

		for _, s := range []struct {
			name string
			dst  *uintptr
		}{
			{"alloc", &selAlloc},
			{"initWithBytes:length:encoding:", &selInitBytesLenEnc},
			{"initWithObjects:forKeys:count:", &selInitObjsKeysCnt},
			{"initWithDomain:code:userInfo:", &selInitDomainCodeUI},
		} {
			p, err := registerObjCSelector(selRegAddr, s.name)
			if err != nil {
				errorBridgeErr = err
				return
			}
			*s.dst = p
		}

		defaultErrorDomain = newOwnedNSString("swiftgo")
		if defaultErrorDomain == 0 {
			errorBridgeErr = fmt.Errorf("swiftclosure: allocate default NSError domain")
			return
		}
	})
	return errorBridgeErr
}

func lookupObjCClass(getClassAddr uintptr, name string) (uintptr, error) {
	b := append([]byte(name), 0)
	var pin runtime.Pinner
	pin.Pin(&b[0])
	defer pin.Unpin()
	r, err := swiftcall.Invoke(getClassAddr, 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(unsafe.Pointer(&b[0]))),
	})
	runtime.KeepAlive(b)
	if err != nil {
		return 0, fmt.Errorf("swiftclosure: objc_getClass(%s): %w", name, err)
	}
	if r.R1 == 0 {
		return 0, fmt.Errorf("swiftclosure: ObjC class %s not found", name)
	}
	return r.R1, nil
}

func registerObjCSelector(selRegAddr uintptr, name string) (uintptr, error) {
	b := append([]byte(name), 0)
	var pin runtime.Pinner
	pin.Pin(&b[0])
	defer pin.Unpin()
	r, err := swiftcall.Invoke(selRegAddr, 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(unsafe.Pointer(&b[0]))),
	})
	runtime.KeepAlive(b)
	if err != nil {
		return 0, fmt.Errorf("swiftclosure: sel_registerName(%s): %w", name, err)
	}
	if r.R1 == 0 {
		return 0, fmt.Errorf("swiftclosure: selector %s is nil", name)
	}
	return r.R1, nil
}

// newOwnedNSString constructs a +1 NSString via alloc + initWithBytes:length:encoding:
// without touching any Objective-C autorelease pool.
func newOwnedNSString(s string) uintptr {
	r, err := swiftcall.Invoke(objcMsgSendAddr, 0, 0, []swiftcall.Arg{
		swiftcall.Int(clsNSString),
		swiftcall.Int(selAlloc),
	})
	if err != nil || r.R1 == 0 {
		return 0
	}
	alloc := r.R1

	b := []byte(s)
	var ptr uintptr
	var pin runtime.Pinner
	if len(b) > 0 {
		pin.Pin(&b[0])
		ptr = uintptr(unsafe.Pointer(&b[0]))
	} else {
		var dummy byte
		pin.Pin(&dummy)
		ptr = uintptr(unsafe.Pointer(&dummy))
	}
	defer pin.Unpin()

	r, err = swiftcall.Invoke(objcMsgSendAddr, 0, 0, []swiftcall.Arg{
		swiftcall.Int(alloc),
		swiftcall.Int(selInitBytesLenEnc),
		swiftcall.Int(ptr),
		swiftcall.Int(uintptr(len(b))),
		swiftcall.Int(nsUTF8Encoding),
	})
	runtime.KeepAlive(b)
	if err != nil {
		return 0
	}
	return r.R1
}

// newSwiftError constructs a +1 Swift-owned Error (an Objective-C NSError on
// Darwin, which toll-free bridges directly as a SwiftError* with no wrapper
// allocation and is released once by Swift's swift_errorRelease).
//
// All intermediate Objective-C objects (NSString, NSDictionary) are created via
// +1 alloc/init and released immediately after NSError retains them, so this
// function never relies on an Objective-C autorelease pool and leaks zero
// blocks on foreign threads.
func newSwiftError(err error) uintptr {
	if err == nil {
		return 0
	}
	if initErrorBridge() != nil {
		return 0
	}

	msg := safeErrorString(err)
	nsMsg := newOwnedNSString(msg)
	if nsMsg == 0 && msg != "" {
		nsMsg = newOwnedNSString(strings.ToValidUTF8(msg, "\uFFFD"))
	}

	var userInfo uintptr
	if nsMsg != 0 {
		r, ierr := swiftcall.Invoke(objcMsgSendAddr, 0, 0, []swiftcall.Arg{
			swiftcall.Int(clsNSDictionary),
			swiftcall.Int(selAlloc),
		})
		if ierr == nil && r.R1 != 0 {
			objs := [1]uintptr{nsMsg}
			keys := [1]uintptr{keyLocalizedDesc}
			var pin runtime.Pinner
			pin.Pin(&objs[0])
			pin.Pin(&keys[0])
			dr, derr := swiftcall.Invoke(objcMsgSendAddr, 0, 0, []swiftcall.Arg{
				swiftcall.Int(r.R1),
				swiftcall.Int(selInitObjsKeysCnt),
				swiftcall.Int(uintptr(unsafe.Pointer(&objs[0]))),
				swiftcall.Int(uintptr(unsafe.Pointer(&keys[0]))),
				swiftcall.Int(1),
			})
			pin.Unpin()
			runtime.KeepAlive(&objs)
			runtime.KeepAlive(&keys)
			if derr == nil {
				userInfo = dr.R1
			}
		}
		objcRelease(nsMsg)
	}

	r, ierr := swiftcall.Invoke(objcMsgSendAddr, 0, 0, []swiftcall.Arg{
		swiftcall.Int(clsNSError),
		swiftcall.Int(selAlloc),
	})
	if ierr != nil || r.R1 == 0 {
		if userInfo != 0 {
			objcRelease(userInfo)
		}
		return 0
	}

	er, eerr := swiftcall.Invoke(objcMsgSendAddr, 0, 0, []swiftcall.Arg{
		swiftcall.Int(r.R1),
		swiftcall.Int(selInitDomainCodeUI),
		swiftcall.Int(defaultErrorDomain),
		swiftcall.Int(1),
		swiftcall.Int(userInfo),
	})
	if userInfo != 0 {
		objcRelease(userInfo)
	}
	if eerr != nil {
		return 0
	}
	return er.R1
}

// safeErrorString returns err.Error(), recovering if a typed-nil or faulty
// error implementation panics so newSwiftError never unwinds across Swift
// frames or crashes an async closure goroutine.
func safeErrorString(err error) (msg string) {
	defer func() {
		if recover() != nil {
			msg = fmt.Sprintf("invalid %T error", err)
		}
	}()
	return err.Error()
}

func objcRelease(obj uintptr) {
	if obj == 0 || objcReleaseAddr == 0 {
		return
	}
	swiftcall.Invoke(objcReleaseAddr, 0, 0, []swiftcall.Arg{swiftcall.Int(obj)})
}
