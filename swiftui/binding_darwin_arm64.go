//go:build darwin && arm64

package swiftui

import (
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

type swiftgoBindingMetadata struct {
	destroy      uintptr
	pad          uintptr
	kind         uint64
	firstCapture uint32
	pad2         uint32
	reflection   uintptr
}

var (
	bindingDeallocFn       uintptr
	bindingContextMetadata swiftgoBindingMetadata

	bindingGetTrampolineAddr            uintptr
	bindingSetTrampolineAddr            uintptr
	boolBindingGetTrampolineAddr        uintptr
	boolBindingSetTrampolineAddr        uintptr
	bindingContextDestroyTrampolineAddr uintptr

	callocFn  func(count, size uintptr) uintptr
	freeFn    func(ptr uintptr)
	bindingMu sync.Mutex
)

// Library paths used by initBinding. They are variables so that tests can
// exercise the refusal path by pointing them at a library that cannot load.
var (
	libSystemPath    = "/usr/lib/libSystem.B.dylib"
	libSwiftCorePath = "/usr/lib/swift/libswiftCore.dylib"
)

func bindingGetTrampoline()
func bindingSetTrampoline()
func boolBindingGetTrampoline()
func boolBindingSetTrampoline()
func bindingContextDestroyTrampoline()

func codeAddr(fn interface{}) uintptr {
	return reflect.ValueOf(fn).Pointer()
}

// initBinding establishes the binding capability: the libSystem allocator, the
// Swift deallocator, the trampoline addresses, and the context metadata record.
// It fails closed. Until it returns nil, bindingContextMetadata.kind is 0 and
// no value derived from it may cross into Swift.
func initBinding() error {
	bindingMu.Lock()
	defer bindingMu.Unlock()
	if bindingContextMetadata.kind != 0 {
		return nil
	}
	var err error
	if libSystem == 0 {
		libSystem, err = purego.Dlopen(libSystemPath, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return fmt.Errorf("swiftui: binding init: libSystem: %w", err)
		}
	}
	purego.RegisterLibFunc(&callocFn, libSystem, "calloc")
	purego.RegisterLibFunc(&freeFn, libSystem, "free")

	libSwiftCore, err := purego.Dlopen(libSwiftCorePath, purego.RTLD_GLOBAL)
	if err != nil {
		return fmt.Errorf("swiftui: binding init: libswiftCore: %w", err)
	}
	bindingDeallocFn, err = purego.Dlsym(libSwiftCore, "swift_deallocObject")
	if err != nil {
		return fmt.Errorf("swiftui: binding init: swift_deallocObject: %w", err)
	}

	bindingGetTrampolineAddr = codeAddr(bindingGetTrampoline)
	bindingSetTrampolineAddr = codeAddr(bindingSetTrampoline)
	boolBindingGetTrampolineAddr = codeAddr(boolBindingGetTrampoline)
	boolBindingSetTrampolineAddr = codeAddr(boolBindingSetTrampoline)
	bindingContextDestroyTrampolineAddr = codeAddr(bindingContextDestroyTrampoline)

	bindingContextMetadata = swiftgoBindingMetadata{
		destroy:      bindingContextDestroyTrampolineAddr,
		pad:          0,
		kind:         0x400,
		firstCapture: 32,
		pad2:         0,
		reflection:   0,
	}
	return nil
}

// bindingContextISA returns the isa pointer for a binding context object. It
// refuses rather than publish a metadata record whose kind is still 0.
func bindingContextISA() (uintptr, error) {
	if err := initBinding(); err != nil {
		return 0, err
	}
	return uintptr(unsafe.Pointer(&bindingContextMetadata.kind)), nil
}

func bindingContextFill(object, payload uintptr) {
	words := (*[5]uintptr)(foreignPointer(object))
	words[2] = 0
	words[3] = 0
	words[4] = payload
}

func bindingCellNew(initial int64) (uintptr, error) {
	if err := initBinding(); err != nil {
		return 0, err
	}
	ptr := callocFn(1, 8)
	if ptr == 0 {
		return 0, errors.New("swiftui: binding cell allocation failed")
	}
	*(*int64)(foreignPointer(ptr)) = initial
	return ptr, nil
}

func bindingCellFree(cell uintptr) {
	if cell != 0 && freeFn != nil {
		freeFn(cell)
	}
}

// A Binding is an owned Swift Binding<Int> whose current value lives in
// C-managed storage. Reads and writes both cross the exported wrappedValue
// accessors, so Swift and Go observe the same state.
type Binding struct {
	app   *App
	value *swiftruntime.ManagedValue
	typ   swiftruntime.Type
	cell  uintptr
}

// BoolBinding is an owned two-way Binding<Bool> whose current value lives in
// C-managed storage.
type BoolBinding struct {
	app        *App
	value      *swiftruntime.ManagedValue
	typ        swiftruntime.Type
	cell       uintptr
	setContext uintptr
}

// Binding returns an owned two-way binding holding initial. The value type
// is Swift Int; no other element type is supported.
func (a *App) Binding(initial int64) (*Binding, error) {
	if a == nil || a.rt == nil {
		return nil, errors.New("swiftui: nil app")
	}
	if err := initBinding(); err != nil {
		return nil, err
	}
	intMeta, err := a.rt.Symbol("$sSiN")
	if err != nil {
		return nil, err
	}
	typ, err := a.bindingType(intMeta)
	if err != nil {
		return nil, err
	}
	cell, err := bindingCellNew(initial)
	if err != nil {
		return nil, err
	}
	getCtx, err := a.bindingContext(cell)
	if err != nil {
		bindingCellFree(cell)
		return nil, err
	}
	setCtx, err := a.bindingContext(cell)
	if err != nil {
		a.rt.Release(getCtx)
		bindingCellFree(cell)
		return nil, err
	}
	init, err := a.rt.Symbol("$s7SwiftUI7BindingV3get3setACyxGxyc_yxctcfC")
	if err != nil {
		a.rt.Release(getCtx)
		a.rt.Release(setCtx)
		bindingCellFree(cell)
		return nil, err
	}
	value, err := swiftruntime.NewManagedValue(typ)
	if err != nil {
		a.rt.Release(getCtx)
		a.rt.Release(setCtx)
		bindingCellFree(cell)
		return nil, err
	}
	_, err = swiftcall.Invoke(init, 0, uintptr(value.Pointer()), []swiftcall.Arg{
		swiftcall.Int(bindingGetTrampolineAddr), swiftcall.Int(getCtx),
		swiftcall.Int(bindingSetTrampolineAddr), swiftcall.Int(setCtx),
		swiftcall.Int(intMeta),
	})
	if err != nil {
		_ = value.Destroy()
		a.rt.Release(getCtx)
		a.rt.Release(setCtx)
		bindingCellFree(cell)
		return nil, fmt.Errorf("Binding.init(get:set:): %w", err)
	}
	value.SetInitialized()
	b := &Binding{app: a, value: value, typ: typ, cell: cell}
	a.addBinding(b)
	return b, nil
}

// BoolBinding returns an owned two-way binding holding initial. Its value type
// is Swift Bool.
func (a *App) BoolBinding(initial bool) (*BoolBinding, error) {
	if a == nil || a.rt == nil {
		return nil, errors.New("swiftui: nil app")
	}
	if err := initBinding(); err != nil {
		return nil, err
	}
	boolMeta, err := a.rt.Symbol("$sSbN")
	if err != nil {
		return nil, err
	}
	typ, err := a.bindingType(boolMeta)
	if err != nil {
		return nil, err
	}
	var initialWord int64
	if initial {
		initialWord = 1
	}
	cell, err := bindingCellNew(initialWord)
	if err != nil {
		return nil, err
	}
	getCtx, err := a.bindingContext(cell)
	if err != nil {
		bindingCellFree(cell)
		return nil, err
	}
	setCtx, err := a.bindingContext(cell)
	if err != nil {
		a.rt.Release(getCtx)
		bindingCellFree(cell)
		return nil, err
	}
	init, err := a.rt.Symbol("$s7SwiftUI7BindingV3get3setACyxGxyc_yxctcfC")
	if err != nil {
		a.rt.Release(getCtx)
		a.rt.Release(setCtx)
		bindingCellFree(cell)
		return nil, err
	}
	value, err := swiftruntime.NewManagedValue(typ)
	if err != nil {
		a.rt.Release(getCtx)
		a.rt.Release(setCtx)
		bindingCellFree(cell)
		return nil, err
	}
	_, err = swiftcall.Invoke(init, 0, uintptr(value.Pointer()), []swiftcall.Arg{
		swiftcall.Int(boolBindingGetTrampolineAddr), swiftcall.Int(getCtx),
		swiftcall.Int(boolBindingSetTrampolineAddr), swiftcall.Int(setCtx),
		swiftcall.Int(boolMeta),
	})
	if err != nil {
		_ = value.Destroy()
		a.rt.Release(getCtx)
		a.rt.Release(setCtx)
		bindingCellFree(cell)
		return nil, fmt.Errorf("Binding<Bool>.init(get:set:): %w", err)
	}
	value.SetInitialized()
	b := &BoolBinding{app: a, value: value, typ: typ, cell: cell, setContext: setCtx}
	a.addBoolBinding(b)
	return b, nil
}

// Value reads the binding through Swift's wrappedValue getter.
func (b *Binding) Value() (int64, error) {
	if b == nil || b.value == nil {
		return 0, errors.New("swiftui: closed binding")
	}
	getter, err := b.app.rt.Symbol("$s7SwiftUI7BindingV12wrappedValuexvg")
	if err != nil {
		return 0, err
	}
	var out int64
	var p runtime.Pinner
	p.Pin(&out)
	_, err = swiftcall.Invoke(getter, uintptr(b.value.Pointer()), uintptr(unsafe.Pointer(&out)), []swiftcall.Arg{
		swiftcall.Int(b.typ.Pointer()),
	})
	p.Unpin()
	if err != nil {
		return 0, fmt.Errorf("Binding.wrappedValue get: %w", err)
	}
	return out, nil
}

// Set writes v through Swift's wrappedValue setter.
func (b *Binding) Set(v int64) error {
	if b == nil || b.value == nil {
		return errors.New("swiftui: closed binding")
	}
	setter, err := b.app.rt.Symbol("$s7SwiftUI7BindingV12wrappedValuexvs")
	if err != nil {
		return err
	}
	var p runtime.Pinner
	p.Pin(&v)
	_, err = swiftcall.Invoke(setter, uintptr(b.value.Pointer()), 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(unsafe.Pointer(&v))), swiftcall.Int(b.typ.Pointer()),
	})
	p.Unpin()
	if err != nil {
		return fmt.Errorf("Binding.wrappedValue set: %w", err)
	}
	return nil
}

// Value reads b through Swift's Binding<Bool>.wrappedValue getter.
func (b *BoolBinding) Value() (bool, error) {
	if b == nil || b.value == nil {
		return false, errors.New("swiftui: closed bool binding")
	}
	getter, err := b.app.rt.Symbol("$s7SwiftUI7BindingV12wrappedValuexvg")
	if err != nil {
		return false, err
	}
	var out byte
	var p runtime.Pinner
	p.Pin(&out)
	_, err = swiftcall.Invoke(getter, uintptr(b.value.Pointer()), uintptr(unsafe.Pointer(&out)), []swiftcall.Arg{swiftcall.Int(b.typ.Pointer())})
	p.Unpin()
	if err != nil {
		return false, fmt.Errorf("Binding<Bool>.wrappedValue get: %w", err)
	}
	return out != 0, nil
}

// Set writes v through Swift's Binding<Bool>.wrappedValue setter.
func (b *BoolBinding) Set(v bool) error {
	if b == nil || b.value == nil {
		return errors.New("swiftui: closed bool binding")
	}
	setter, err := b.app.rt.Symbol("$s7SwiftUI7BindingV12wrappedValuexvs")
	if err != nil {
		return err
	}
	var in byte
	if v {
		in = 1
	}
	var p runtime.Pinner
	p.Pin(&in)
	_, err = swiftcall.Invoke(setter, uintptr(b.value.Pointer()), 0, []swiftcall.Arg{swiftcall.Int(uintptr(unsafe.Pointer(&in))), swiftcall.Int(b.typ.Pointer())})
	p.Unpin()
	if err != nil {
		return fmt.Errorf("Binding<Bool>.wrappedValue set: %w", err)
	}
	return nil
}

// Close releases the binding and its storage. It is safe to call more than
// once.
func (b *Binding) Close() error {
	if b == nil || b.value == nil {
		return nil
	}
	err := b.value.Destroy()
	b.app.removeBinding(b)
	b.value = nil
	bindingCellFree(b.cell)
	b.cell = 0
	return err
}

// Close releases b and its storage. It is safe to call more than once.
func (b *BoolBinding) Close() error {
	if b == nil || b.value == nil {
		return nil
	}
	err := b.value.Destroy()
	b.app.removeBoolBinding(b)
	b.value = nil
	bindingCellFree(b.cell)
	b.cell = 0
	return err
}

func (b *BoolBinding) setInvocationCount() uintptr {
	if b == nil || b.setContext == 0 {
		return 0
	}
	return *(*uintptr)(foreignPointer(b.setContext + 24))
}

func (a *App) bindingType(typeMeta uintptr) (swiftruntime.Type, error) {
	fn, err := a.rt.Symbol("swift_getGenericMetadata")
	if err != nil {
		return swiftruntime.Type{}, err
	}
	desc, err := a.rt.Symbol("$s7SwiftUI7BindingVMn")
	if err != nil {
		return swiftruntime.Type{}, err
	}
	args := [1]uintptr{typeMeta}
	var p runtime.Pinner
	p.Pin(&args[0])
	r, err := swiftcall.Invoke(fn, 0, 0, []swiftcall.Arg{
		swiftcall.Int(0), swiftcall.Int(uintptr(unsafe.Pointer(&args[0]))), swiftcall.Int(desc),
	})
	p.Unpin()
	runtime.KeepAlive(args)
	if err != nil || r.R1 == 0 {
		return swiftruntime.Type{}, fmt.Errorf("Binding<Int> metadata: %#x, %w", r.R1, err)
	}
	return a.rt.TypeFromPointer(r.R1)
}

func (a *App) bindingContext(cell uintptr) (uintptr, error) {
	alloc, err := a.rt.Symbol("swift_allocObject")
	if err != nil {
		return 0, err
	}
	isa, err := bindingContextISA()
	if err != nil {
		return 0, err
	}
	r, err := swiftcall.Invoke(alloc, 0, 0, []swiftcall.Arg{
		swiftcall.Int(isa), swiftcall.Int(48), swiftcall.Int(7),
	})
	if err != nil || r.R1 == 0 {
		return 0, fmt.Errorf("swift_allocObject(binding context): %#x, %w", r.R1, err)
	}
	bindingContextFill(r.R1, cell)
	return r.R1, nil
}
