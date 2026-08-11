//go:build darwin && arm64 && cgo

package swiftui

import (
	"errors"
	"fmt"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
	"github.com/tmc/swiftgo/swiftstring"
)

const (
	// SwiftUI.Toggle<SwiftUI.Text>
	toggleTextMangled = "7SwiftUI6ToggleVyAA4TextVG"
	// (extension in SwiftUI):SwiftUI.Toggle< where A == SwiftUI.Text>.init(_: SwiftUI.LocalizedStringKey, isOn: SwiftUI.Binding<Swift.Bool>) -> SwiftUI.Toggle<SwiftUI.Text>
	toggleTextInit = "$s7SwiftUI6ToggleVA2A4TextVRszrlE_4isOnACyAEGAA18LocalizedStringKeyV_AA7BindingVySbGtcfC"
)

// Toggle returns a toggle labeled label and bound to binding. A press updates
// the binding. A caller that wants the displayed state to change rebuilds its
// root with Host.Replace.
func (a *App) Toggle(label string, binding *BoolBinding) (*View, error) {
	if a == nil || a.rt == nil {
		return nil, errors.New("swiftui: nil app")
	}
	if binding == nil || binding.app != a || binding.value == nil {
		return nil, errors.New("swiftui: invalid Toggle binding")
	}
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
	typ, err := a.rt.TypeByMangledName(toggleTextMangled)
	if err != nil {
		return nil, err
	}
	view, err := a.rt.ProtocolBySymbol("$s7SwiftUI4ViewMp")
	if err != nil {
		return nil, err
	}
	witness, ok := typ.Conformance(view)
	if !ok {
		return nil, errors.New("Toggle<Text> does not conform to View")
	}
	ownedBinding, err := swiftruntime.NewManagedValue(binding.typ)
	if err != nil {
		return nil, err
	}
	if err := binding.typ.Copy(ownedBinding.Pointer(), binding.value.Pointer()); err != nil {
		return nil, err
	}
	ownedBinding.SetInitialized()
	value, err := swiftruntime.NewManagedValue(typ)
	if err != nil {
		_ = ownedBinding.Destroy()
		return nil, err
	}
	words := (*[3]uintptr)(unsafe.Pointer(ownedBinding.Pointer()))
	init, err := a.rt.Symbol(toggleTextInit)
	if err != nil {
		_ = value.Destroy()
		_ = ownedBinding.Destroy()
		return nil, err
	}
	if _, err := swiftcall.Invoke(init, 0, uintptr(value.Pointer()), []swiftcall.Arg{
		swiftcall.Int(key.R1), swiftcall.Int(key.R2), swiftcall.Int(key.R3), swiftcall.Int(key.R4),
		swiftcall.Int(words[0]), swiftcall.Int(words[1]), swiftcall.Int(words[2] & 1),
	}); err != nil {
		_ = value.Destroy()
		_ = ownedBinding.Destroy()
		return nil, fmt.Errorf("Toggle.init(_:isOn:): %w", err)
	}
	ownedBinding.Discard()
	value.SetInitialized()
	return a.erase(value, typ, witness)
}
