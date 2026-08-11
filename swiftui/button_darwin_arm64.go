//go:build darwin && arm64 && cgo

package swiftui

/*
#include <stdint.h>

extern void goSwiftUIButtonAction(uintptr_t context);
extern void goSwiftUIButtonRelease(uintptr_t context);

uintptr_t swiftgo_button_dealloc_fn;

void swiftgo_button_context_destroy_impl(void *object) {
	goSwiftUIButtonRelease((uintptr_t)object);
	((void (*)(void *, uintptr_t, uintptr_t))swiftgo_button_dealloc_fn)(object, 24, 7);
}

__attribute__((naked)) static void swiftgo_button_context_destroy(void) {
	__asm__ volatile("mov x0, x20\nb _swiftgo_button_context_destroy_impl\n");
}

// Button's action is () -> (). Swift passes its thick-closure context in x20.
// The generated cgo entry performs the C-to-Go runtime transition.
__attribute__((naked)) static void swiftgo_button_action(void) {
	__asm__ volatile("mov x0, x20\nb _goSwiftUIButtonAction\n");
}

struct swiftgo_button_metadata {
	void (*destroy)(void);
	uint64_t pad;
	uint64_t kind;
	uint32_t firstCapture;
	uint32_t pad2;
	const void *reflection;
};

static struct swiftgo_button_metadata swiftgo_button_context_metadata = {
	swiftgo_button_context_destroy, 0, 0x400, 16, 0, 0,
};

static uintptr_t swiftgo_button_context_isa(void) {
	return (uintptr_t)&swiftgo_button_context_metadata.kind;
}
static uintptr_t swiftgo_button_action_address(void) { return (uintptr_t)swiftgo_button_action; }
static void swiftgo_button_set_dealloc(uintptr_t fn) { swiftgo_button_dealloc_fn = fn; }
static uintptr_t swiftgo_button_control_sentinel;
static void swiftgo_button_control_action(void) { swiftgo_button_control_sentinel = 1; }
static uintptr_t swiftgo_button_control_action_address(void) { return (uintptr_t)swiftgo_button_control_action; }
static void swiftgo_button_control_reset(void) { swiftgo_button_control_sentinel = 0; }
static uintptr_t swiftgo_button_control_value(void) { return swiftgo_button_control_sentinel; }
*/
import "C"

import (
	"errors"
	"fmt"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
	"github.com/tmc/swiftgo/swiftstring"
)

const (
	// SwiftUI.Button<SwiftUI.Text>
	buttonTextMangled = "7SwiftUI6ButtonVyAA4TextVG"
	// SwiftUI.LocalizedStringKey.init(stringLiteral: Swift.String) -> SwiftUI.LocalizedStringKey
	buttonKeyInit = "$s7SwiftUI18LocalizedStringKeyV13stringLiteralACSS_tcfC"
	// (extension in SwiftUI):SwiftUI.Button< where A == SwiftUI.Text>.init(_: SwiftUI.LocalizedStringKey, action: () -> ()) -> SwiftUI.Button<SwiftUI.Text>
	buttonTextInit = "$s7SwiftUI6ButtonVA2A4TextVRszrlE_6actionACyAEGAA18LocalizedStringKeyV_yyctcfC"
)

// Button returns an owned Button with label and action. The action runs on
// SwiftUI's main-thread event path. It remains live until Run returns.
func (a *App) Button(label string, action func()) (*View, error) {
	if a == nil || a.rt == nil {
		return nil, errors.New("swiftui: nil app")
	}
	if action == nil {
		return nil, errors.New("swiftui: nil Button action")
	}
	dealloc, err := a.rt.Symbol("swift_deallocObject")
	if err != nil {
		return nil, err
	}
	C.swiftgo_button_set_dealloc(C.uintptr_t(dealloc))
	context, err := a.buttonContext()
	if err != nil {
		return nil, err
	}
	a.actions[context] = action
	a.actionContexts[context] = true

	fail := func(err error) (*View, error) {
		delete(a.actions, context)
		delete(a.actionContexts, context)
		a.rt.Release(context)
		return nil, err
	}
	v, err := a.button(label, uintptr(C.swiftgo_button_action_address()), context)
	if err != nil {
		return fail(err)
	}
	return v, nil
}

func (a *App) button(label string, callback, context uintptr) (*View, error) {
	keyInit, err := a.rt.Symbol(buttonKeyInit)
	if err != nil {
		return nil, err
	}
	s, err := swiftstring.FromUTF8(label)
	if err != nil {
		return nil, err
	}
	key, err := swiftcall.Invoke(keyInit, 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(s.CountAndFlags)), swiftcall.Int(s.Object),
	})
	if err != nil {
		return nil, fmt.Errorf("LocalizedStringKey.init(stringLiteral:): %w", err)
	}
	typ, err := a.rt.TypeByMangledName(buttonTextMangled)
	if err != nil {
		return nil, err
	}
	value, err := swiftruntime.NewManagedValue(typ)
	if err != nil {
		return nil, err
	}
	init, err := a.rt.Symbol(buttonTextInit)
	if err != nil {
		value.Discard()
		return nil, err
	}
	if _, err := swiftcall.Invoke(init, 0, uintptr(value.Pointer()), []swiftcall.Arg{
		swiftcall.Int(key.R1), swiftcall.Int(key.R2), swiftcall.Int(key.R3), swiftcall.Int(key.R4),
		swiftcall.Int(callback), swiftcall.Int(context),
	}); err != nil {
		value.Discard()
		return nil, fmt.Errorf("Button.init(_:action:): %w", err)
	}
	value.SetInitialized()
	view, err := a.rt.ProtocolBySymbol("$s7SwiftUI4ViewMp")
	if err != nil {
		_ = value.Destroy()
		return nil, err
	}
	witness, ok := typ.Conformance(view)
	if !ok {
		_ = value.Destroy()
		return nil, errors.New("Button<Text> does not conform to View")
	}
	return a.erase(value, typ, witness)
}

func (a *App) buttonControl(label string) (*View, error) {
	context, err := a.buttonContext()
	if err != nil {
		return nil, err
	}
	a.actionContexts[context] = true
	v, err := a.button(label, uintptr(C.swiftgo_button_control_action_address()), context)
	if err != nil {
		delete(a.actionContexts, context)
		a.rt.Release(context)
	}
	return v, err
}

func buttonControlReset() { C.swiftgo_button_control_reset() }

func buttonControlValue() uintptr { return uintptr(C.swiftgo_button_control_value()) }

func (a *App) buttonContext() (uintptr, error) {
	alloc, err := a.rt.Symbol("swift_allocObject")
	if err != nil {
		return 0, err
	}
	r, err := swiftcall.Invoke(alloc, 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(C.swiftgo_button_context_isa())), swiftcall.Int(24), swiftcall.Int(7),
	})
	if err != nil || r.R1 == 0 {
		return 0, fmt.Errorf("swift_allocObject(Button context): %#x, %w", r.R1, err)
	}
	return r.R1, nil
}
