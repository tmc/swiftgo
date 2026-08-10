//go:build darwin && arm64 && cgo

package swiftui

/*
#include <stdint.h>
#include <stdlib.h>

// A Binding closure context is a Swift heap object with the @isolated(any)
// layout measured by T22: a 16-byte header, the erased isolation (nil) at
// +16..+31, and the cell address as the single capture at +32. The object's
// isa points 16 bytes into the metadata below, so the destroyer sits at
// isa-16. swiftgo_binding_dealloc_fn holds swift_deallocObject and is set
// before the first context is allocated.
uintptr_t swiftgo_binding_dealloc_fn;

void swiftgo_binding_context_destroy_impl(void *object) {
	((void (*)(void *, uintptr_t, uintptr_t))swiftgo_binding_dealloc_fn)(object, 48, 7);
}

__attribute__((naked)) void swiftgo_binding_context_destroy(void) {
	__asm__ volatile(
		"mov x0, x20\n"
		"b _swiftgo_binding_context_destroy_impl\n"
	);
}

struct swiftgo_binding_metadata {
	void (*destroy)(void);
	uint64_t pad;
	uint64_t kind;
	uint32_t firstCapture;
	uint32_t pad2;
	const void *reflection;
};

static struct swiftgo_binding_metadata swiftgo_binding_context_metadata = {
	swiftgo_binding_context_destroy, 0, 0x400, 32, 0, 0,
};

static uintptr_t swiftgo_binding_context_isa(void) {
	return (uintptr_t)&swiftgo_binding_context_metadata.kind;
}

static void swiftgo_binding_set_dealloc(uintptr_t fn) { swiftgo_binding_dealloc_fn = fn; }

static void swiftgo_binding_context_fill(uintptr_t object, uintptr_t payload) {
	uintptr_t *words = (uintptr_t *)object;
	words[2] = 0;
	words[3] = 0;
	words[4] = payload;
}

static uintptr_t swiftgo_binding_cell_new(int64_t initial) {
	int64_t *cell = malloc(sizeof(int64_t));
	if (cell != 0) *cell = initial;
	return (uintptr_t)cell;
}

static void swiftgo_binding_cell_free(uintptr_t cell) { free((void *)cell); }

// get: @isolated(any) @callee_guaranteed @substituted <T> () -> @out T.
// x20 holds the context, the cell address is its capture at +32, and the
// substituted generic value is stored indirectly through x8.
__attribute__((naked)) static void swiftgo_binding_get(void) {
	__asm__ volatile(
		"ldr x9, [x20, #32]\n"
		"ldr x9, [x9]\n"
		"str x9, [x8]\n"
		"ret\n"
	);
}

// set: @isolated(any) @callee_guaranteed @substituted <T> (@in_guaranteed T)
// -> (). x0 points at the incoming value, x20 holds the context.
__attribute__((naked)) static void swiftgo_binding_set(void) {
	__asm__ volatile(
		"ldr x9, [x0]\n"
		"ldr x10, [x20, #32]\n"
		"str x9, [x10]\n"
		"ret\n"
	);
}

// Bool uses one byte in Swift. Its callback carrier is otherwise the same
// measured indirect generic Binding convention as Int.
__attribute__((naked)) static void swiftgo_bool_binding_get(void) {
	__asm__ volatile(
		"ldr x9, [x20, #32]\n"
		"ldrb w9, [x9]\n"
		"strb w9, [x8]\n"
		"ret\n"
	);
}

__attribute__((naked)) static void swiftgo_bool_binding_set(void) {
	__asm__ volatile(
		"ldrb w9, [x0]\n"
		"ldr x10, [x20, #32]\n"
		"strb w9, [x10]\n"
		"ret\n"
	);
}

static uintptr_t swiftgo_binding_get_address(void) { return (uintptr_t)swiftgo_binding_get; }
static uintptr_t swiftgo_binding_set_address(void) { return (uintptr_t)swiftgo_binding_set; }
static uintptr_t swiftgo_bool_binding_get_address(void) { return (uintptr_t)swiftgo_bool_binding_get; }
static uintptr_t swiftgo_bool_binding_set_address(void) { return (uintptr_t)swiftgo_bool_binding_set; }
*/
import "C"

import (
	"errors"
	"fmt"
	"runtime"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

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
	app   *App
	value *swiftruntime.ManagedValue
	typ   swiftruntime.Type
	cell  uintptr
}

// Binding returns an owned two-way binding holding initial. The value type
// is Swift Int; no other element type is supported.
func (a *App) Binding(initial int64) (*Binding, error) {
	if a == nil || a.rt == nil {
		return nil, errors.New("swiftui: nil app")
	}
	dealloc, err := a.rt.Symbol("swift_deallocObject")
	if err != nil {
		return nil, err
	}
	C.swiftgo_binding_set_dealloc(C.uintptr_t(dealloc))
	intMeta, err := a.rt.Symbol("$sSiN")
	if err != nil {
		return nil, err
	}
	typ, err := a.bindingType(intMeta)
	if err != nil {
		return nil, err
	}
	cell := uintptr(C.swiftgo_binding_cell_new(C.int64_t(initial)))
	if cell == 0 {
		return nil, errors.New("swiftui: binding cell allocation failed")
	}
	getCtx, err := a.bindingContext(cell)
	if err != nil {
		C.swiftgo_binding_cell_free(C.uintptr_t(cell))
		return nil, err
	}
	setCtx, err := a.bindingContext(cell)
	if err != nil {
		a.rt.Release(getCtx)
		C.swiftgo_binding_cell_free(C.uintptr_t(cell))
		return nil, err
	}
	init, err := a.rt.Symbol("$s7SwiftUI7BindingV3get3setACyxGxyc_yxctcfC")
	if err != nil {
		return nil, err
	}
	value, err := swiftruntime.NewManagedValue(typ)
	if err != nil {
		return nil, err
	}
	if _, err := swiftcall.Invoke(init, 0, uintptr(value.Pointer()), []swiftcall.Arg{
		swiftcall.Int(uintptr(C.swiftgo_binding_get_address())), swiftcall.Int(getCtx),
		swiftcall.Int(uintptr(C.swiftgo_binding_set_address())), swiftcall.Int(setCtx),
		swiftcall.Int(intMeta),
	}); err != nil {
		_ = value.Destroy()
		C.swiftgo_binding_cell_free(C.uintptr_t(cell))
		return nil, fmt.Errorf("Binding.init(get:set:): %w", err)
	}
	value.SetInitialized()
	b := &Binding{app: a, value: value, typ: typ, cell: cell}
	a.bindings[b] = true
	return b, nil
}

// BoolBinding returns an owned two-way binding holding initial. Its value type
// is Swift Bool.
func (a *App) BoolBinding(initial bool) (*BoolBinding, error) {
	if a == nil || a.rt == nil {
		return nil, errors.New("swiftui: nil app")
	}
	dealloc, err := a.rt.Symbol("swift_deallocObject")
	if err != nil {
		return nil, err
	}
	C.swiftgo_binding_set_dealloc(C.uintptr_t(dealloc))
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
	cell := uintptr(C.swiftgo_binding_cell_new(C.int64_t(initialWord)))
	if cell == 0 {
		return nil, errors.New("swiftui: binding cell allocation failed")
	}
	getCtx, err := a.bindingContext(cell)
	if err != nil {
		C.swiftgo_binding_cell_free(C.uintptr_t(cell))
		return nil, err
	}
	setCtx, err := a.bindingContext(cell)
	if err != nil {
		a.rt.Release(getCtx)
		C.swiftgo_binding_cell_free(C.uintptr_t(cell))
		return nil, err
	}
	init, err := a.rt.Symbol("$s7SwiftUI7BindingV3get3setACyxGxyc_yxctcfC")
	if err != nil {
		return nil, err
	}
	value, err := swiftruntime.NewManagedValue(typ)
	if err != nil {
		return nil, err
	}
	if _, err := swiftcall.Invoke(init, 0, uintptr(value.Pointer()), []swiftcall.Arg{
		swiftcall.Int(uintptr(C.swiftgo_bool_binding_get_address())), swiftcall.Int(getCtx),
		swiftcall.Int(uintptr(C.swiftgo_bool_binding_set_address())), swiftcall.Int(setCtx),
		swiftcall.Int(boolMeta),
	}); err != nil {
		_ = value.Destroy()
		C.swiftgo_binding_cell_free(C.uintptr_t(cell))
		return nil, fmt.Errorf("Binding<Bool>.init(get:set:): %w", err)
	}
	value.SetInitialized()
	b := &BoolBinding{app: a, value: value, typ: typ, cell: cell}
	a.boolBindings[b] = true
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
	delete(b.app.bindings, b)
	b.value = nil
	C.swiftgo_binding_cell_free(C.uintptr_t(b.cell))
	b.cell = 0
	return err
}

// Close releases b and its storage. It is safe to call more than once.
func (b *BoolBinding) Close() error {
	if b == nil || b.value == nil {
		return nil
	}
	err := b.value.Destroy()
	delete(b.app.boolBindings, b)
	b.value = nil
	C.swiftgo_binding_cell_free(C.uintptr_t(b.cell))
	b.cell = 0
	return err
}

func (a *App) bindingType(intMeta uintptr) (swiftruntime.Type, error) {
	fn, err := a.rt.Symbol("swift_getGenericMetadata")
	if err != nil {
		return swiftruntime.Type{}, err
	}
	desc, err := a.rt.Symbol("$s7SwiftUI7BindingVMn")
	if err != nil {
		return swiftruntime.Type{}, err
	}
	args := [1]uintptr{intMeta}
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
	r, err := swiftcall.Invoke(alloc, 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(C.swiftgo_binding_context_isa())), swiftcall.Int(48), swiftcall.Int(7),
	})
	if err != nil || r.R1 == 0 {
		return 0, fmt.Errorf("swift_allocObject(binding context): %#x, %w", r.R1, err)
	}
	C.swiftgo_binding_context_fill(C.uintptr_t(r.R1), C.uintptr_t(cell))
	return r.R1, nil
}
