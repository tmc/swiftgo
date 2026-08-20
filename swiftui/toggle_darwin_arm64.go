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
	s, err := swiftstring.FromUTF8(label)
	if err != nil {
		return nil, err
	}
	key, err := a.executeS1(s1LocalizedStringKeyInit, 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(s.CountAndFlags)), swiftcall.Int(s.Object),
	}, nil)
	if err != nil {
		return nil, fmt.Errorf("LocalizedStringKey.init(stringLiteral:): %w", err)
	}
	typ, err := a.rt.TypeByMangledName(s1TypeToggleText)
	if err != nil {
		return nil, err
	}
	view, err := a.rt.ProtocolBySymbol(s1ProtocolView)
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
	words := (*[3]uintptr)(unsafe.Pointer(ownedBinding.Pointer()))
	value, err := swiftruntime.NewManagedValue(typ)
	if err != nil {
		_ = ownedBinding.Destroy()
		return nil, err
	}
	if _, err := a.executeS1(s1ToggleTextInit, 0, uintptr(value.Pointer()), []swiftcall.Arg{
		swiftcall.Int(key.R1), swiftcall.Int(key.R2), swiftcall.Int(key.R3), swiftcall.Int(key.R4),
		swiftcall.Int(words[0]), swiftcall.Int(words[1]), swiftcall.Int(words[2] & 1),
	}, nil); err != nil {
		_ = value.Destroy()
		_ = ownedBinding.Destroy()
		return nil, fmt.Errorf("Toggle.init(_:isOn:): %w", err)
	}
	ownedBinding.Discard()
	value.SetInitialized()
	return a.erase(value, typ, witness)
}
