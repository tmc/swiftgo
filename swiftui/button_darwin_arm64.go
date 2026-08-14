//go:build darwin && arm64

package swiftui

import (
	"errors"
	"fmt"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
	"github.com/tmc/swiftgo/swiftstring"
)

// swiftgoButtonMetadata is the heap metadata for a Button's closure context.
// It matches swift.full_boxmetadata, the record swiftc emits ahead of every
// closure context it allocates:
//
//	{ destroy, valueWitnesses, kind, offsetToFirstCapture, captureDescriptor }
//
// buttonContextISA points at kind, sixteen bytes in, which is the address
// swift_allocObject takes; the two header words sit behind it. A compiled box
// leaves valueWitnesses null too, and carries a capture descriptor naming the
// types it captures. This context captures nothing Swift can name -- the Go
// action is held in a Go map keyed by the context address -- so it has none.
type swiftgoButtonMetadata struct {
	destroy      uintptr
	valueWitness uintptr
	kind         uint64
	firstCapture uint32
	pad          uint32
	reflection   uintptr
}

var (
	buttonDeallocFn       uintptr
	buttonContextMetadata swiftgoButtonMetadata

	buttonControlSentinel uintptr
	buttonControlContext  uintptr
)

func initButton() {
	if buttonContextDestroyTrampolineAddr != 0 {
		return
	}
	fnDestroy := buttonContextDestroyTrampoline
	buttonContextDestroyTrampolineAddr = **(**uintptr)(unsafe.Pointer(&fnDestroy))
	buttonContextMetadata = swiftgoButtonMetadata{
		destroy:      buttonContextDestroyTrampolineAddr,
		valueWitness: 0,
		kind:         0x400, // MetadataKind.heapLocalVariable
		firstCapture: 16,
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
	context, err := a.buttonContext(32)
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
	context, err := a.buttonContext(32)
	if err != nil {
		return nil, err
	}
	a.actions[context] = func() {
		buttonControlSentinel = 1
	}
	buttonControlContext = context
	a.actionContexts[context] = true
	v, err := a.button(label, buttonActionAddress(), context)
	if err != nil {
		delete(a.actions, context)
		delete(a.actionContexts, context)
		a.rt.Release(context)
	}
	return v, err
}

func buttonControlInvocationCount() uintptr {
	if buttonControlContext == 0 {
		return 0
	}
	return *(*uintptr)(foreignPointer(buttonControlContext + 24))
}

func (a *App) buttonContext(size uintptr) (uintptr, error) {
	alloc, err := a.rt.Symbol("swift_allocObject")
	if err != nil {
		return 0, err
	}
	r, err := swiftcall.Invoke(alloc, 0, 0, []swiftcall.Arg{
		swiftcall.Int(buttonContextISA()), swiftcall.Int(size), swiftcall.Int(7),
	})
	if err != nil || r.R1 == 0 {
		return 0, fmt.Errorf("swift_allocObject(Button context): %#x, %w", r.R1, err)
	}
	*(*uintptr)(foreignPointer(r.R1 + 24)) = 0
	return r.R1, nil
}
