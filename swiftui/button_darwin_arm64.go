//go:build darwin && arm64

package swiftui

import (
	"errors"
	"fmt"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
	"github.com/tmc/swiftgo/swiftstring"
)

type swiftgoButtonMetadata struct {
	destroy      uintptr
	pad          uint64
	kind         uint64
	firstCapture uint32
	pad2         uint32
	reflection   uintptr
}

var (
	buttonDeallocFn       uintptr
	buttonContextMetadata swiftgoButtonMetadata

	buttonControlSentinel uintptr
	buttonControlActionCb uintptr
)

func initButton() {
	if buttonContextDestroyTrampolineAddr != 0 {
		return
	}
	fnDestroy := buttonContextDestroyTrampoline
	buttonContextDestroyTrampolineAddr = **(**uintptr)(unsafe.Pointer(&fnDestroy))
	buttonContextMetadata = swiftgoButtonMetadata{
		destroy:      buttonContextDestroyTrampolineAddr,
		pad:          0,
		kind:         0x400,
		firstCapture: 16,
		pad2:         0,
		reflection:   0,
	}
	fnAction := buttonActionTrampoline
	buttonActionTrampolineAddr = **(**uintptr)(unsafe.Pointer(&fnAction))
}

func buttonActionTrampoline()
func buttonContextDestroyTrampoline()

var (
	buttonActionTrampolineAddr         uintptr
	buttonContextDestroyTrampolineAddr uintptr
)

func buttonContextISA() uintptr {
	initButton()
	return uintptr(unsafe.Pointer(&buttonContextMetadata.kind))
}

func buttonActionAddress() uintptr {
	initButton()
	return buttonActionTrampolineAddr
}

func buttonSetDealloc(fn uintptr) {
	buttonDeallocFn = fn
}

func buttonControlActionAddress() uintptr {
	if buttonControlActionCb == 0 {
		buttonControlActionCb = purego.NewCallback(func(context uintptr) {
			fmt.Printf("buttonControlActionCb invoked with context=%#x!\n", context)
			buttonControlSentinel = 1
		})
	}
	return buttonControlActionCb
}

func buttonControlReset() {
	buttonControlSentinel = 0
}

func buttonControlValue() uintptr {
	return buttonControlSentinel
}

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
	buttonSetDealloc(dealloc)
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
	v, err := a.button(label, buttonActionAddress(), context)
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
	a.actions[context] = func() {
		buttonControlSentinel = 1
	}
	a.actionContexts[context] = true
	v, err := a.button(label, buttonActionAddress(), context)
	if err != nil {
		delete(a.actions, context)
		delete(a.actionContexts, context)
		a.rt.Release(context)
	}
	return v, err
}

func (a *App) buttonContext() (uintptr, error) {
	alloc, err := a.rt.Symbol("swift_allocObject")
	if err != nil {
		return 0, err
	}
	r, err := swiftcall.Invoke(alloc, 0, 0, []swiftcall.Arg{
		swiftcall.Int(buttonContextISA()), swiftcall.Int(24), swiftcall.Int(7),
	})
	if err != nil || r.R1 == 0 {
		return 0, fmt.Errorf("swift_allocObject(Button context): %#x, %w", r.R1, err)
	}
	return r.R1, nil
}
