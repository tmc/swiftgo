//go:build darwin && arm64

package swiftobjc

import (
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/swiftcall"
)

// This file realizes an Objective-C class from Go, so that compiled Swift can
// call a method whose implementation is a Go function.
//
// It is the reverse of a plan Send: there the class exists and Go finds it,
// here the class does not exist and Go builds it. Nothing about it is generated
// Swift, a bridge, or cgo -- objc_allocateClassPair, class_addMethod and
// objc_registerClassPair are ordinary C entry points, and the implementation
// pointer they are handed is one purego callback.
//
// What Swift does with such an object was measured before any of this was
// written, on the fixture's own `func t2axCallObjC(_ v: any T2axObjC) -> Int`:
// Swift reached the Go method and returned its value, and it did so with
// class_addProtocol omitted entirely. An `any P` existential of an @objc
// protocol is therefore a bare object reference and no conformance is consulted
// at the boundary. The protocol is still declared here -- see [DelegatePlan] --
// but the call does not rest on it.

var (
	classPairOnce      sync.Once
	classPairErr       error
	allocateClassPair  func(uintptr, string, uintptr) uintptr
	registerClassPair  func(uintptr)
	disposeClassPair   func(uintptr)
	addMethod          func(uintptr, uintptr, uintptr, string) bool
	addProtocol        func(uintptr, uintptr) bool
	getProtocolFn      func(string) uintptr
	getInstanceMethod  func(uintptr, uintptr) uintptr
	methodTypeEncoding func(uintptr) string
)

func loadClassPair() error {
	classPairOnce.Do(func() {
		lib, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			classPairErr = fmt.Errorf("dlopen libobjc: %w", err)
			return
		}
		purego.RegisterLibFunc(&allocateClassPair, lib, "objc_allocateClassPair")
		purego.RegisterLibFunc(&registerClassPair, lib, "objc_registerClassPair")
		purego.RegisterLibFunc(&disposeClassPair, lib, "objc_disposeClassPair")
		purego.RegisterLibFunc(&addMethod, lib, "class_addMethod")
		purego.RegisterLibFunc(&addProtocol, lib, "class_addProtocol")
		purego.RegisterLibFunc(&getProtocolFn, lib, "objc_getProtocol")
		purego.RegisterLibFunc(&getInstanceMethod, lib, "class_getInstanceMethod")
		purego.RegisterLibFunc(&methodTypeEncoding, lib, "method_getTypeEncoding")
	})
	return classPairErr
}

// Protocol returns the Objective-C protocol registered under name.
//
// The compiler-emitted Protocol object of a Swift @objc protocol is a LOCAL
// symbol, so dlsym cannot reach it. The runtime interns it by name when the
// image loads, which is why this is a name lookup and not a symbol lookup.
func Protocol(name string) (uintptr, error) {
	if err := loadClassPair(); err != nil {
		return 0, err
	}
	if name == "" {
		return 0, errors.New("empty protocol name")
	}
	if strings.ContainsRune(name, 0) {
		return 0, errors.New("protocol name contains NUL byte")
	}
	p := getProtocolFn(name)
	if p == 0 {
		return 0, fmt.Errorf("objc protocol %s not registered; its image is not loaded, or the name is not the one the runtime interned", name)
	}
	return p, nil
}

// MethodEncoding returns the Objective-C type encoding the runtime holds for
// sel on class, which is the string the class's builder registered.
//
// It reads the method list rather than sending a message, and that is the whole
// reason it exists: an ordinary objc_msgSend never consults the encoding, so a
// class built with a wrong one answers correctly and nothing observes the
// mistake. This observes it.
func MethodEncoding(class uintptr, sel uintptr) (string, error) {
	if err := loadClassPair(); err != nil {
		return "", err
	}
	if class == 0 || sel == 0 {
		return "", errors.New("method encoding: nil class or selector")
	}
	m := getInstanceMethod(class, sel)
	if m == 0 {
		return "", errors.New("class_getInstanceMethod returned nil: the class does not implement the selector")
	}
	return methodTypeEncoding(m), nil
}

// An Impl is the Go implementation of one requirement. args holds the explicit
// arguments only; the receiver and the selector are not passed, because a Go
// implementation has no use for either and taking them would invite code that
// depends on their placement.
type Impl func(args []uintptr) uintptr

// A Delegate is one instance of a Go-realized class, owning one reference.
type Delegate struct {
	mu     sync.Mutex
	class  uintptr
	object uintptr
	// impls is held so the callbacks it closes over outlive every message
	// the object can still receive.
	impls []Impl
}

type realizedClass struct {
	cls      uintptr
	protocol string
	methods  []Method
}

// realized caches the class registered for one plan, and instances holds the
// implementations of every live instance of one.
//
// A class name may be registered once per process, so realizing the same plan
// twice reuses the class. That is why the implementations cannot live in the
// callback: the callback is installed once, with the FIRST realization's
// functions, and a second delegate of the same protocol would silently answer
// with the first one's. The callback therefore looks its instance up by the
// receiver it was handed, which is the one thing that differs between them.
var (
	realizedMu sync.Mutex
	realized   = map[string]realizedClass{}
	instances  = map[uintptr][]Impl{}
)

// Realize registers the plan's class if it is not registered yet and returns a
// new instance of it.
//
// impls supplies one implementation per method, keyed by selector. A plan whose
// methods and impls disagree is refused: a missing implementation would leave
// the runtime's forwarding trampoline in place, which answers every message
// with a plausible value rather than a fault.
func (p DelegatePlan) Realize(impls map[string]Impl) (*Delegate, error) {
	if err := loadClassPair(); err != nil {
		return nil, err
	}
	if p.Class == "" {
		return nil, errors.New("objc delegate: empty class name")
	}
	if strings.ContainsRune(p.Class, 0) {
		return nil, errors.New("objc delegate: class name contains NUL byte")
	}
	if p.Protocol != "" && strings.ContainsRune(p.Protocol, 0) {
		return nil, errors.New("objc delegate: protocol name contains NUL byte")
	}
	if len(p.Methods) == 0 {
		return nil, fmt.Errorf("objc delegate %s: no methods; a class that answers nothing is a forwarding trampoline with a name", p.Class)
	}
	if len(impls) != len(p.Methods) {
		return nil, fmt.Errorf("objc delegate %s: %d implementations for %d methods", p.Class, len(impls), len(p.Methods))
	}
	held := make([]Impl, 0, len(p.Methods))
	seen := make(map[string]struct{}, len(p.Methods))
	for _, m := range p.Methods {
		if _, dup := seen[m.Selector]; dup {
			return nil, fmt.Errorf("objc delegate %s: duplicate selector %s", p.Class, m.Selector)
		}
		seen[m.Selector] = struct{}{}
		if _, err := m.Encoding(); err != nil {
			return nil, err
		}
		if m.Args > 3 {
			return nil, fmt.Errorf("objc delegate %s: %d arguments; only zero to three are wrapped, and a wider one is refused rather than called with registers nothing here placed", m.Selector, m.Args)
		}
		impl, ok := impls[m.Selector]
		if !ok {
			return nil, fmt.Errorf("objc delegate %s: no implementation for %s", p.Class, m.Selector)
		}
		if impl == nil {
			return nil, fmt.Errorf("objc delegate %s: nil implementation for %s", p.Class, m.Selector)
		}
		held = append(held, impl)
	}

	cls, err := p.class()
	if err != nil {
		return nil, err
	}
	obj, err := instantiate(cls, p.Class)
	if err != nil {
		return nil, err
	}
	realizedMu.Lock()
	instances[obj] = held
	realizedMu.Unlock()
	return &Delegate{class: cls, object: obj, impls: held}, nil
}

// class returns the registered class for the plan, registering it on the first
// call.
func (p DelegatePlan) class() (uintptr, error) {
	realizedMu.Lock()
	defer realizedMu.Unlock()
	if rc, ok := realized[p.Class]; ok {
		if rc.protocol != p.Protocol || !slices.Equal(rc.methods, p.Methods) {
			return 0, fmt.Errorf("objc delegate %s: class already realized with a different plan", p.Class)
		}
		return rc.cls, nil
	}

	// Validate protocol, encodings, and selectors before allocating an ObjC
	// class pair so invalid plans never leak class pairs or burn class names.
	var proto uintptr
	if p.Protocol != "" {
		var err error
		proto, err = Protocol(p.Protocol)
		if err != nil {
			return 0, err
		}
	}
	type preparedMethod struct {
		sel uintptr
		enc string
		m   Method
	}
	prepared := make([]preparedMethod, len(p.Methods))
	for i, m := range p.Methods {
		enc, err := m.Encoding()
		if err != nil {
			return 0, err
		}
		if m.Args > 3 {
			return 0, fmt.Errorf("objc delegate %s: %d arguments; only zero to three are wrapped, and a wider one is refused rather than called with registers nothing here placed", m.Selector, m.Args)
		}
		sel, err := Selector(m.Selector)
		if err != nil {
			return 0, err
		}
		prepared[i] = preparedMethod{sel: sel, enc: enc, m: m}
	}

	root, err := Class("NSObject")
	if err != nil {
		return 0, err
	}
	cls := allocateClassPair(root, p.Class, 0)
	if cls == 0 {
		return 0, fmt.Errorf("objc_allocateClassPair(%s) returned nil; the name is already registered by something this package did not build", p.Class)
	}
	registered := false
	defer func() {
		if !registered {
			disposeClassPair(cls)
		}
	}()
	for i, pm := range prepared {
		imp, err := callbackFor(pm.m, i)
		if err != nil {
			return 0, err
		}
		if !addMethod(cls, pm.sel, imp, pm.enc) {
			return 0, fmt.Errorf("class_addMethod(%s, %s) failed", p.Class, pm.m.Selector)
		}
	}
	if proto != 0 {
		if !addProtocol(cls, proto) {
			return 0, fmt.Errorf("class_addProtocol(%s, %s) failed", p.Class, p.Protocol)
		}
	}
	registerClassPair(cls)
	registered = true
	realized[p.Class] = realizedClass{
		cls:      cls,
		protocol: p.Protocol,
		methods:  slices.Clone(p.Methods),
	}
	return cls, nil
}

// callbackFor wraps requirement number idx in a callback of the arity the
// runtime will call it with. The selector word is dropped; the RECEIVER is not,
// because it is what selects the instance's implementation out of a class the
// next delegate of the same plan will share.
//
// An unknown receiver answers zero rather than calling nothing: a closed
// delegate whose object a callee still holds is reachable, and the alternative
// is dereferencing a nil func. Panics in the Go implementation are contained
// and answer zero so a Go panic never unwinds across an Objective-C/Swift frame.
func callbackFor(m Method, idx int) (uintptr, error) {
	dispatch := func(self uintptr, args []uintptr) (res uintptr) {
		realizedMu.Lock()
		impls := instances[self]
		realizedMu.Unlock()
		if idx >= len(impls) || impls[idx] == nil {
			return 0
		}
		defer func() {
			if recover() != nil {
				res = 0
			}
		}()
		return impls[idx](args)
	}
	switch m.Args {
	case 0:
		return purego.NewCallback(func(self, cmd uintptr) uintptr {
			return dispatch(self, nil)
		}), nil
	case 1:
		return purego.NewCallback(func(self, cmd, a0 uintptr) uintptr {
			return dispatch(self, []uintptr{a0})
		}), nil
	case 2:
		return purego.NewCallback(func(self, cmd, a0, a1 uintptr) uintptr {
			return dispatch(self, []uintptr{a0, a1})
		}), nil
	case 3:
		return purego.NewCallback(func(self, cmd, a0, a1, a2 uintptr) uintptr {
			return dispatch(self, []uintptr{a0, a1, a2})
		}), nil
	}
	return 0, fmt.Errorf("objc delegate %s: %d arguments; only zero to three are wrapped, and a wider one is refused rather than called with registers nothing here placed", m.Selector, m.Args)
}

// instantiate sends alloc and init, and reports which of the two answered nil
// rather than returning a zero the caller has to guess about.
func instantiate(cls uintptr, name string) (uintptr, error) {
	for _, step := range []string{"alloc", "init"} {
		sel, err := Selector(step)
		if err != nil {
			return 0, err
		}
		regs := [7]uintptr{cls, sel}
		r, _, _, _, err := swiftcall.Call(msgSendFn, 0, &regs, 0)
		if err != nil {
			return 0, fmt.Errorf("[%s %s]: %w", name, step, err)
		}
		if r == 0 {
			return 0, fmt.Errorf("[%s %s] returned nil", name, step)
		}
		cls = r
	}
	return cls, nil
}

// DelegatesLive is the number of realized instances that still hold their one
// reference: the delegates Realize returned and Close has not been called on.
//
// It exists because the ownership contract is otherwise unobservable. A Close
// that never releases returns every correct answer, and the object it leaked is
// not pinned Go memory, so nothing panics and nothing else reports it. This is a
// number that moves.
func DelegatesLive() int {
	realizedMu.Lock()
	defer realizedMu.Unlock()
	return len(instances)
}

// Pointer is the instance address, which is what an argument of @objc protocol
// type travels as.
func (d *Delegate) Pointer() (uintptr, error) {
	if d == nil {
		return 0, fmt.Errorf("objc delegate: %w", swiftcall.ErrClosed)
	}
	d.mu.Lock()
	obj := d.object
	d.mu.Unlock()
	if obj == 0 {
		return 0, fmt.Errorf("objc delegate: %w", swiftcall.ErrClosed)
	}
	return obj, nil
}

// Class is the address of the realized class. It is here so that a caller can
// read the method list back, which is the only way the registered encodings are
// observable.
func (d *Delegate) Class() (uintptr, error) {
	if d == nil {
		return 0, fmt.Errorf("objc delegate: %w", swiftcall.ErrClosed)
	}
	d.mu.Lock()
	obj, cls := d.object, d.class
	d.mu.Unlock()
	if obj == 0 {
		return 0, fmt.Errorf("objc delegate: %w", swiftcall.ErrClosed)
	}
	return cls, nil
}

// Close releases the one reference this value owns, exactly once. The class
// itself is not disposed: it stays registered for the life of the process, and
// another instance of the same plan reuses it.
func (d *Delegate) Close() error {
	if d == nil {
		return nil
	}
	sel, err := Selector("release")
	if err != nil {
		return err
	}
	d.mu.Lock()
	obj := d.object
	if obj == 0 {
		d.mu.Unlock()
		return nil
	}
	d.object = 0
	impls := d.impls
	d.mu.Unlock()

	// Remove from the dispatch table BEFORE releasing the Objective-C object so
	// concurrent invocations after Close answer 0 and an address immediately
	// reused by a new allocation cannot have its live entry deleted.
	realizedMu.Lock()
	delete(instances, obj)
	realizedMu.Unlock()

	regs := [7]uintptr{obj, sel}
	if _, _, _, _, err := swiftcall.Call(msgSendFn, 0, &regs, 0); err != nil {
		return err
	}
	runtime.KeepAlive(impls)
	return nil
}
