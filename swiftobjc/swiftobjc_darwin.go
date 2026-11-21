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

// cstring returns a NUL-terminated copy of s and the address of its first
// byte. The slice is returned so the caller can keep it alive across the call.
func cstring(s string) ([]byte, uintptr) {
	b := make([]byte, len(s)+1)
	copy(b, s)
	return b, uintptr(unsafe.Pointer(&b[0]))
}

// Class returns the Objective-C class registered under name, or an error if
// no class is registered. It does not load an image: the class must already
// be present, which for a Swift class means its library is loaded.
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

// MethodIMP returns the implementation the runtime dispatches to for sel on
// class.
//
// It is the address a message send WOULD reach, obtained without sending one.
// That is what makes it a control rather than a second observation of the same
// thing: the value a message returns cannot say which entry point produced it,
// and this can be compared against the address the linker recorded for the
// compiler-emitted Objective-C entry thunk.
//
// A class that does not respond does NOT answer nil: the runtime hands back
// its message-forwarding trampoline, which is a real address. So a non-zero
// answer here is not evidence that the method exists, and a caller that wants
// that must compare the address against something the runtime did not produce.
// The nil check below is only for a nil class or selector reaching the call.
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

// Selector returns the selector named name, registering it if the runtime has
// not seen it before. A selector name carries one colon per argument.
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

// Resolve looks up the plan's class and selector and reports the class, so a
// caller that constructs a receiver has one. It validates the plan: an
// arity that disagrees with the selector's colon count is refused here,
// before any message can be sent.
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

// Send delivers the plan's message to recv. The receiver goes in x0, the
// selector in x1, and the explicit arguments from x2 upward. A zero receiver
// is refused rather than sent: objc_msgSend answers nil for a nil receiver,
// which is indistinguishable from a method that returned zero.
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
	var regs [7]uintptr
	regs[0] = recv
	regs[1] = sel
	copy(regs[2:], args)
	r, _, _, _, err := swiftcall.Call(msgSendFn, 0, &regs, 0)
	if err != nil {
		return 0, err
	}
	if !p.Result {
		return 0, nil
	}
	return r, nil
}
