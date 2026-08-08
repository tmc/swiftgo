//go:build darwin && arm64 && cgo

package swiftui

import (
	"errors"
	"fmt"
	"runtime"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
	"github.com/tmc/swiftgo/swiftstring"
)

const swiftUIPath = "/System/Library/Frameworks/SwiftUI.framework/SwiftUI"

// An App owns views made during one Run callback.
type App struct {
	rt    *swiftruntime.Runtime
	views map[*View]bool
	hosts map[*Host]bool
}

// A View is an owned, erased SwiftUI view.
type View struct {
	app   *App
	value *swiftruntime.ManagedValue
}

// Run invokes f on the process main thread. It closes any values f leaves
// open before returning.
func Run(f func(*App) error) error {
	if !mainThread() {
		return errors.New("swiftui.Run must be called on the process main thread")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rt, err := swiftruntime.Open()
	if err != nil {
		return err
	}
	defer rt.Close()
	if err := rt.Load(swiftUIPath); err != nil {
		return err
	}
	a := &App{rt: rt, views: make(map[*View]bool), hosts: make(map[*Host]bool)}
	err = f(a)
	for h := range a.hosts {
		_ = h.Close()
	}
	for v := range a.views {
		_ = v.Close()
	}
	return err
}

// Text returns an owned view containing s verbatim.
func (a *App) Text(s string) (*View, error) {
	if a == nil || a.rt == nil {
		return nil, errors.New("swiftui: nil app")
	}
	text, err := a.rt.TypeByMangledName("7SwiftUI4TextV")
	if err != nil {
		return nil, err
	}
	init, err := a.rt.Symbol("$s7SwiftUI4TextV8verbatimACSS_tcfC")
	if err != nil {
		return nil, err
	}
	str, err := swiftstring.FromUTF8(s)
	if err != nil {
		return nil, err
	}
	value, err := swiftruntime.NewManagedValue(text)
	if err != nil {
		return nil, err
	}
	r, err := swiftcall.Invoke(init, 0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(str.CountAndFlags)), swiftcall.Int(str.Object)})
	if err != nil {
		value.Discard()
		return nil, fmt.Errorf("Text.init(verbatim:): %w", err)
	}
	*(*[4]uintptr)(value.Pointer()) = [4]uintptr{r.R1, r.R2, r.R3, r.R4}
	value.SetInitialized()
	view, err := a.rt.ProtocolBySymbol("$s7SwiftUI4ViewMp")
	if err != nil {
		_ = value.Destroy()
		return nil, err
	}
	witness, ok := text.Conformance(view)
	if !ok {
		_ = value.Destroy()
		return nil, errors.New("Text does not conform to View")
	}
	any, err := a.rt.TypeByMangledName("7SwiftUI7AnyViewV")
	if err != nil {
		_ = value.Destroy()
		return nil, err
	}
	erase, err := a.rt.Symbol("$s7SwiftUI7AnyViewVyACxcAA0D0RzlufC")
	if err != nil {
		_ = value.Destroy()
		return nil, err
	}
	r, err = swiftcall.Invoke(erase, 0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(value.Pointer())), swiftcall.Int(text.Pointer()), swiftcall.Int(witness)})
	if err != nil || r.R1 == 0 {
		_ = value.Destroy()
		return nil, fmt.Errorf("AnyView.init(Text): %#x, %w", r.R1, err)
	}
	value.Discard()
	erased, err := swiftruntime.NewManagedValue(any)
	if err != nil {
		return nil, err
	}
	*(*uintptr)(erased.Pointer()) = r.R1
	erased.SetInitialized()
	v := &View{app: a, value: erased}
	a.views[v] = true
	return v, nil
}

// VStack consumes children and returns their balanced binary TupleView fold.
func (a *App) VStack(children ...*View) (*View, error) {
	if len(children) == 0 {
		return nil, errors.New("swiftui: VStack needs a child")
	}
	for _, child := range children {
		if child == nil || child.app != a || child.value == nil {
			return nil, errors.New("swiftui: invalid VStack child")
		}
	}
	view, err := a.rt.ProtocolBySymbol("$s7SwiftUI4ViewMp")
	if err != nil {
		return nil, err
	}
	any, err := a.rt.TypeByMangledName("7SwiftUI7AnyViewV")
	if err != nil {
		return nil, err
	}
	anyWitness, ok := any.Conformance(view)
	if !ok {
		return nil, errors.New("AnyView does not conform to View")
	}
	tuple, err := a.rt.TypeByMangledName("7SwiftUI9TupleViewVyAA03AnyD0V_AEtG")
	if err != nil {
		return nil, err
	}
	tupleWitness, ok := tuple.Conformance(view)
	if !ok {
		return nil, errors.New("TupleView does not conform to View")
	}
	root, err := a.fold(any, tuple, tupleWitness, children)
	if err != nil {
		return nil, err
	}
	stackType, err := a.vstackType(any, anyWitness)
	if err != nil {
		_ = root.Close()
		return nil, err
	}
	stackWitness, ok := stackType.Conformance(view)
	if !ok {
		_ = root.Close()
		return nil, errors.New("VStack does not conform to View")
	}
	center, err := a.rt.Symbol("$s7SwiftUI19HorizontalAlignmentV6centerACvgZ")
	if err != nil {
		_ = root.Close()
		return nil, err
	}
	c, err := swiftcall.Invoke(center, 0, 0, nil)
	if err != nil {
		_ = root.Close()
		return nil, err
	}
	init, err := a.rt.Symbol("$s7SwiftUI6VStackV9alignment7spacing7contentACyxGAA19HorizontalAlignmentV_12CoreGraphics7CGFloatVSgxyXEtcfC")
	if err != nil {
		_ = root.Close()
		return nil, err
	}
	stack, err := swiftruntime.NewManagedValue(stackType)
	if err != nil {
		_ = root.Close()
		return nil, err
	}
	_, err = swiftcall.Invoke(init, 0, uintptr(stack.Pointer()), []swiftcall.Arg{swiftcall.Int(c.R1), swiftcall.Int(0), swiftcall.Int(1), swiftcall.Int(anyViewCallback()), swiftcall.Int(uintptr(root.pointer())), swiftcall.Int(any.Pointer()), swiftcall.Int(anyWitness)})
	if err != nil {
		_ = stack.Destroy()
		_ = root.Close()
		return nil, err
	}
	stack.SetInitialized()
	a.consume(root)
	return a.erase(stack, stackType, stackWitness)
}

func (a *App) fold(any, tuple swiftruntime.Type, witness uintptr, xs []*View) (*View, error) {
	if len(xs) == 1 {
		return xs[0], nil
	}
	mid := len(xs) / 2
	left, err := a.fold(any, tuple, witness, xs[:mid])
	if err != nil {
		return nil, err
	}
	right, err := a.fold(any, tuple, witness, xs[mid:])
	if err != nil {
		return nil, err
	}
	value, err := swiftruntime.NewManagedValue(tuple)
	if err != nil {
		return nil, err
	}
	*(*[2]uintptr)(value.Pointer()) = [2]uintptr{*(*uintptr)(left.pointer()), *(*uintptr)(right.pointer())}
	value.SetInitialized()
	a.consume(left)
	a.consume(right)
	return a.erase(value, tuple, witness)
}

func (a *App) erase(value *swiftruntime.ManagedValue, typ swiftruntime.Type, witness uintptr) (*View, error) {
	any, err := a.rt.TypeByMangledName("7SwiftUI7AnyViewV")
	if err != nil {
		return nil, err
	}
	init, err := a.rt.Symbol("$s7SwiftUI7AnyViewVyACxcAA0D0RzlufC")
	if err != nil {
		return nil, err
	}
	r, err := swiftcall.Invoke(init, 0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(value.Pointer())), swiftcall.Int(typ.Pointer()), swiftcall.Int(witness)})
	if err != nil || r.R1 == 0 {
		return nil, fmt.Errorf("AnyView.init: %#x, %w", r.R1, err)
	}
	value.Discard()
	out, err := swiftruntime.NewManagedValue(any)
	if err != nil {
		return nil, err
	}
	*(*uintptr)(out.Pointer()) = r.R1
	out.SetInitialized()
	v := &View{app: a, value: out}
	a.views[v] = true
	return v, nil
}

func (a *App) vstackType(content swiftruntime.Type, witness uintptr) (swiftruntime.Type, error) {
	fn, err := a.rt.Symbol("swift_getGenericMetadata")
	if err != nil {
		return swiftruntime.Type{}, err
	}
	desc, err := a.rt.Symbol("$s7SwiftUI6VStackVMn")
	if err != nil {
		return swiftruntime.Type{}, err
	}
	args := [2]uintptr{content.Pointer(), witness}
	var p runtime.Pinner
	p.Pin(&args[0])
	r, err := swiftcall.Invoke(fn, 0, 0, []swiftcall.Arg{swiftcall.Int(0), swiftcall.Int(uintptr(unsafe.Pointer(&args[0]))), swiftcall.Int(desc)})
	p.Unpin()
	runtime.KeepAlive(args)
	if err != nil || r.R1 == 0 {
		return swiftruntime.Type{}, fmt.Errorf("VStack metadata: %#x, %w", r.R1, err)
	}
	return a.rt.TypeFromPointer(r.R1)
}

func (a *App) consume(v *View) { delete(a.views, v); v.value.Discard(); v.value = nil }

// Close releases v. It is safe to call more than once.
func (v *View) Close() error {
	if v == nil || v.value == nil {
		return nil
	}
	err := v.value.Destroy()
	delete(v.app.views, v)
	v.value = nil
	return err
}

func (v *View) pointer() unsafe.Pointer { return v.value.Pointer() }
