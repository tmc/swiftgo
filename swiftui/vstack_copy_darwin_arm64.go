//go:build darwin && arm64 && cgo

package swiftui

/*
#include <stdint.h>

extern void goSwiftUIVStackCopy(uintptr_t dst, uintptr_t context);

__attribute__((naked)) static void swiftgo_vstack_copy_callback(void) {
	__asm__ volatile("mov x0, x8\nmov x1, x20\nb _goSwiftUIVStackCopy\n");
}

static uintptr_t swiftgo_vstack_copy_callback_address(void) {
	return (uintptr_t)swiftgo_vstack_copy_callback;
}

void *swiftgo_vstack_copy_pointer(uintptr_t p) {
	return (void *)p;
}
*/
import "C"

import (
	"errors"
	"fmt"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

type vstackCopyState struct {
	source *swiftruntime.ManagedValue
	called int
	err    error
}

// SwiftUI.TupleView<(SwiftUI.AnyView, SwiftUI.ForEach<[Swift.Int], Swift.Int, SwiftUI.AnyView>)>
// mixedTupleForEachMangled is the keyed shape returned by forEachValue.
// Its layout is checked below from the runtime value witnesses.
const mixedTupleForEachMangled = "7SwiftUI9TupleViewVyAA03AnyD0V_AA7ForEachVySaySiGSiAEGtG"

var vstackCopies = map[uintptr]*vstackCopyState{}

// vstackCopyForTest is an isolated re-entry canary. It is deliberately not a
// View API: it checks that a generic VStack initializer can call Go to
// copy-initialize its indirect result through swiftcall.
func (a *App) vstackCopyForTest(child *View) (*View, error) {
	if child == nil || child.app != a || child.value == nil {
		return nil, errors.New("swiftui: invalid VStack child")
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
	return a.vstackValueCopyForTest(child.value, any, anyWitness, child.Close)
}

func (a *App) vstackForEachCopyForTest(value *forEachValue) (*View, error) {
	if value == nil || value.value == nil {
		return nil, errors.New("swiftui: nil ForEach value")
	}
	return a.vstackValueCopyForTest(value.value, value.typ, value.witness, value.value.Destroy)
}

// vstackMixedForEachCopyForTest measures the smallest counter-shaped
// container: one erased static child plus one concrete ForEach child.
func (a *App) vstackMixedForEachCopyForTest(static *View, value *forEachValue) (*View, error) {
	root, err := a.vstackMixedForEachCopyRawForTest(static, value)
	if err != nil {
		return nil, err
	}
	return a.erase(root.value, root.typ, root.witness)
}

func (a *App) vstackMixedForEachCopyRawForTest(static *View, value *forEachValue) (*forEachValue, error) {
	if static == nil || static.app != a || static.value == nil || value == nil || value.value == nil {
		return nil, errors.New("swiftui: invalid mixed VStack copy children")
	}
	view, err := a.rt.ProtocolBySymbol("$s7SwiftUI4ViewMp")
	if err != nil {
		return nil, err
	}
	tuple, err := a.rt.TypeByMangledName(mixedTupleForEachMangled)
	if err != nil {
		return nil, fmt.Errorf("mixed TupleView metadata: %w", err)
	}
	tupleWitness, ok := tuple.Conformance(view)
	if !ok {
		return nil, errors.New("mixed TupleView does not conform to View")
	}
	any, err := a.rt.TypeByMangledName("7SwiftUI7AnyViewV")
	if err != nil {
		return nil, err
	}
	anyLayout, forEachLayout, tupleLayout := any.Layout(), value.typ.Layout(), tuple.Layout()
	if anyLayout.Stride == 0 || forEachLayout.Stride == 0 || tupleLayout.Stride != anyLayout.Stride+forEachLayout.Stride {
		return nil, fmt.Errorf("mixed TupleView layout = %d, want %d", tupleLayout.Stride, anyLayout.Stride+forEachLayout.Stride)
	}
	pair, err := swiftruntime.NewManagedValue(tuple)
	if err != nil {
		return nil, err
	}
	if err := any.Copy(pair.Pointer(), static.pointer()); err != nil {
		_ = pair.Destroy()
		return nil, err
	}
	if err := value.typ.Copy(unsafe.Add(pair.Pointer(), anyLayout.Stride), value.value.Pointer()); err != nil {
		pair.SetInitialized()
		_ = pair.Destroy()
		return nil, err
	}
	pair.SetInitialized()
	if err := static.Close(); err != nil {
		_ = pair.Destroy()
		return nil, err
	}
	if err := value.value.Destroy(); err != nil {
		_ = pair.Destroy()
		return nil, err
	}
	return a.vstackValueCopyRawForTest(pair, tuple, tupleWitness, pair.Destroy)
}

func (a *App) vstackValueCopyForTest(source *swiftruntime.ManagedValue, content swiftruntime.Type, contentWitness uintptr, release func() error) (*View, error) {
	value, err := a.vstackValueCopyRawForTest(source, content, contentWitness, release)
	if err != nil {
		return nil, err
	}
	return a.erase(value.value, value.typ, value.witness)
}

func (a *App) vstackValueCopyRawForTest(source *swiftruntime.ManagedValue, content swiftruntime.Type, contentWitness uintptr, release func() error) (*forEachValue, error) {
	if source == nil || release == nil {
		return nil, errors.New("swiftui: nil VStack copy source")
	}
	view, err := a.rt.ProtocolBySymbol("$s7SwiftUI4ViewMp")
	if err != nil {
		return nil, err
	}
	stackType, err := a.vstackType(content, contentWitness)
	if err != nil {
		return nil, err
	}
	stackWitness, ok := stackType.Conformance(view)
	if !ok {
		return nil, errors.New("VStack does not conform to View")
	}
	center, err := a.rt.Symbol("$s7SwiftUI19HorizontalAlignmentV6centerACvgZ")
	if err != nil {
		return nil, err
	}
	c, err := swiftcall.Invoke(center, 0, 0, nil)
	if err != nil {
		return nil, err
	}
	init, err := a.rt.Symbol("$s7SwiftUI6VStackV9alignment7spacing7contentACyxGAA19HorizontalAlignmentV_12CoreGraphics7CGFloatVSgxyXEtcfC")
	if err != nil {
		return nil, err
	}
	stack, err := swiftruntime.NewManagedValue(stackType)
	if err != nil {
		return nil, err
	}
	context := uintptr(source.Pointer())
	state := &vstackCopyState{source: source}
	vstackCopies[context] = state
	defer delete(vstackCopies, context)
	_, err = swiftcall.Invoke(init, 0, uintptr(stack.Pointer()), []swiftcall.Arg{
		swiftcall.Int(c.R1), swiftcall.Int(0), swiftcall.Int(1),
		swiftcall.Int(uintptr(C.swiftgo_vstack_copy_callback_address())), swiftcall.Int(context),
		swiftcall.Int(content.Pointer()), swiftcall.Int(contentWitness),
	})
	if err != nil {
		_ = stack.Destroy()
		return nil, fmt.Errorf("VStack copy canary init: %w", err)
	}
	if state.err != nil {
		_ = stack.Destroy()
		return nil, state.err
	}
	if state.called != 1 {
		_ = stack.Destroy()
		return nil, fmt.Errorf("VStack copy canary callback calls = %d, want 1", state.called)
	}
	stack.SetInitialized()
	if err := release(); err != nil {
		_ = stack.Destroy()
		return nil, err
	}
	return &forEachValue{value: stack, typ: stackType, witness: stackWitness}, nil
}

func vstackCopy(context uintptr, dst unsafe.Pointer) {
	state := vstackCopies[context]
	if state == nil {
		return
	}
	state.called++
	if state.called != 1 {
		state.err = fmt.Errorf("VStack copy canary callback calls = %d, want 1", state.called)
		return
	}
	state.err = state.source.Type().Copy(dst, state.source.Pointer())
}
