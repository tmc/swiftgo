//go:build darwin && arm64

package swiftobjc

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
)

var (
	runtimeOnce sync.Once
	runtimeErr  error
	getClassFn  uintptr
	selRegFn    uintptr
	msgSendFn   uintptr
	methodImpFn uintptr
	retainFn    uintptr
	releaseFn   uintptr
)

func loadRuntime() error {
	runtimeOnce.Do(func() {
		h, err := dl.Dlopen("/usr/lib/libobjc.A.dylib", dl.RTLD_NOW|dl.RTLD_GLOBAL)
		if err != nil {
			runtimeErr = fmt.Errorf("dlopen libobjc: %w", err)
			return
		}
		for _, e := range []struct {
			name string
			dst  *uintptr
		}{
			{"objc_getClass", &getClassFn},
			{"sel_registerName", &selRegFn},
			{"objc_msgSend", &msgSendFn},
			{"class_getMethodImplementation", &methodImpFn},
			{"objc_retain", &retainFn},
			{"objc_release", &releaseFn},
		} {
			sym, err := dl.Dlsym(h, e.name)
			if err != nil {
				runtimeErr = fmt.Errorf("dlsym %s: %w", e.name, err)
				return
			}
			*e.dst = sym
		}
	})
	return runtimeErr
}

// Retain adds an ownership reference to an Objective-C object and returns its
// address. A zero id returns zero without calling the runtime.
func Retain(id uintptr) (uintptr, error) {
	if id == 0 {
		return 0, nil
	}
	if err := loadRuntime(); err != nil {
		return 0, err
	}
	args := [7]uintptr{id}
	ref, _, _, _, err := swiftcall.Call(retainFn, 0, &args, 1)
	return ref, err
}

// Release gives up an ownership reference to an Objective-C object.
// A zero id is a no-op.
func Release(id uintptr) error {
	if id == 0 {
		return nil
	}
	if err := loadRuntime(); err != nil {
		return err
	}
	args := [7]uintptr{id}
	_, _, _, _, err := swiftcall.Call(releaseFn, 0, &args, 1)
	return err
}

// cstring returns a NUL-terminated copy of s and the address of its first
// byte. The slice is returned so the caller can keep it alive across the call.
func cstring(s string) ([]byte, uintptr) {
	b := make([]byte, len(s)+1)
	copy(b, s)
	return b, uintptr(unsafe.Pointer(&b[0]))
}

// Class looks up the Objective-C class registered under name via objc_getClass.
// It does not load any dynamic library; the class's image must already be
// loaded. Class returns an error if name is empty, contains NUL, or is not
// registered.
func Class(name string) (uintptr, error) {
	if err := loadRuntime(); err != nil {
		return 0, err
	}
	if name == "" {
		return 0, errors.New("empty class name")
	}
	if strings.ContainsRune(name, 0) {
		return 0, errors.New("class name contains NUL byte")
	}
	b, p := cstring(name)
	args := [7]uintptr{p}
	cls, _, _, _, err := swiftcall.Call(getClassFn, 0, &args, 0)
	runtime.KeepAlive(b)
	if err != nil {
		return 0, err
	}
	if cls == 0 {
		return 0, fmt.Errorf("objc class %s not registered", name)
	}
	return cls, nil
}

// MethodIMP returns the IMP function pointer that objc_msgSend dispatches to
// for sel on class (via class_getMethodImplementation).
//
// Note that the Objective-C runtime returns its message-forwarding trampoline
// (a non-zero address) rather than nil when class does not implement sel.
// MethodIMP returns an error if class or sel is zero.
func MethodIMP(class, sel uintptr) (uintptr, error) {
	if err := loadRuntime(); err != nil {
		return 0, err
	}
	if class == 0 || sel == 0 {
		return 0, errors.New("method implementation: nil class or selector")
	}
	args := [7]uintptr{class, sel}
	imp, _, _, _, err := swiftcall.Call(methodImpFn, 0, &args, 0)
	if err != nil {
		return 0, err
	}
	if imp == 0 {
		return 0, errors.New("class_getMethodImplementation returned nil")
	}
	return imp, nil
}

// Selector returns the Objective-C selector for name via sel_registerName,
// registering it if needed. A selector name contains one colon per argument.
func Selector(name string) (uintptr, error) {
	if err := loadRuntime(); err != nil {
		return 0, err
	}
	if name == "" {
		return 0, errors.New("empty selector name")
	}
	if strings.ContainsRune(name, 0) {
		return 0, errors.New("selector name contains NUL byte")
	}
	b, p := cstring(name)
	args := [7]uintptr{p}
	sel, _, _, _, err := swiftcall.Call(selRegFn, 0, &args, 0)
	runtime.KeepAlive(b)
	if err != nil {
		return 0, err
	}
	if sel == 0 {
		return 0, fmt.Errorf("sel_registerName(%s) returned nil", name)
	}
	return sel, nil
}

// Resolve validates p and looks up its Objective-C class and selector.
// It returns an error if p.Selector is invalid, if p.Args is outside [0, 6]
// or disagrees with the selector's colon count, or if p.Class is not registered.
func (p Plan) Resolve() (class, sel uintptr, err error) {
	if p.Selector == "" {
		return 0, 0, errors.New("objc plan: empty selector")
	}
	if strings.ContainsRune(p.Selector, 0) {
		return 0, 0, errors.New("objc plan: selector contains NUL byte")
	}
	if p.Args < 0 || p.Args > maxArgs {
		return 0, 0, fmt.Errorf("objc plan %s: %d arguments, want 0 to %d", p.Selector, p.Args, maxArgs)
	}
	if n := strings.Count(p.Selector, ":"); n != p.Args {
		return 0, 0, fmt.Errorf("objc plan %s: selector takes %d arguments, plan declares %d", p.Selector, n, p.Args)
	}
	class, err = Class(p.Class)
	if err != nil {
		return 0, 0, err
	}
	sel, err = Selector(p.Selector)
	if err != nil {
		return 0, 0, err
	}
	return class, sel, nil
}

// Send delivers the message described by p to recv via objc_msgSend, placing
// recv in x0, the resolved selector in x1, and args in x2..x7.
//
// Send rejects a zero receiver and any argument count not equal to p.Args.
// When p.Result is false, Send discards x0 and returns (0, nil).
func (p Plan) Send(recv uintptr, args ...uintptr) (uintptr, error) {
	if recv == 0 {
		return 0, fmt.Errorf("objc plan %s: nil receiver", p.Selector)
	}
	if len(args) != p.Args {
		return 0, fmt.Errorf("objc plan %s: %d arguments, want %d", p.Selector, len(args), p.Args)
	}
	_, sel, err := p.Resolve()
	if err != nil {
		return 0, err
	}
	var callArgs [2 + maxArgs]swiftcall.Arg
	callArgs[0] = swiftcall.Int(recv)
	callArgs[1] = swiftcall.Int(sel)
	for i, a := range args {
		callArgs[2+i] = swiftcall.Int(a)
	}
	r, err := swiftcall.Invoke(msgSendFn, 0, 0, callArgs[:2+len(args)])
	if err != nil {
		return 0, err
	}
	if !p.Result {
		return 0, nil
	}
	return r.R1, nil
}
