//go:build darwin && arm64

package swiftui

import (
	"errors"
	"fmt"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
	"github.com/tmc/swiftgo/swiftstring"
)

// Image returns an SF Symbol image named systemName.
func (a *App) Image(systemName string) (*View, error) {
	if a == nil || a.rt == nil {
		return nil, errors.New("swiftui: nil app")
	}
	typ, witness, err := a.s1ViewType(s1TypeImage, "Image")
	if err != nil {
		return nil, err
	}
	if size := typ.Layout().Size; size != 8 {
		return nil, fmt.Errorf("swiftui: Image size = %d, want 8", size)
	}
	s, err := swiftstring.FromUTF8(systemName)
	if err != nil {
		return nil, err
	}
	r, err := a.executeS1(s1ImageSystemNameInit, 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(s.CountAndFlags)),
		swiftcall.Int(s.Object),
	}, nil)
	if err != nil {
		return nil, err
	}
	value, err := swiftruntime.NewManagedValue(typ)
	if err != nil {
		return nil, err
	}
	*(*uintptr)(value.Pointer()) = r.R1
	value.SetInitialized()
	return a.erase(value, typ, witness)
}

// Rectangle returns a rectangle filled with the current foreground style.
func (a *App) Rectangle() (*View, error) {
	if a == nil || a.rt == nil {
		return nil, errors.New("swiftui: nil app")
	}
	typ, witness, err := a.s1ViewType(s1TypeRectangle, "Rectangle")
	if err != nil {
		return nil, err
	}
	value, err := swiftruntime.NewManagedValue(typ)
	if err != nil {
		return nil, err
	}
	if _, err := a.executeS1(s1RectangleInit, 0, 0, nil, nil); err != nil {
		value.Discard()
		return nil, err
	}
	value.SetInitialized()
	return a.erase(value, typ, witness)
}

func (a *App) s1ViewType(mangled, name string) (swiftruntime.Type, uintptr, error) {
	typ, err := a.rt.TypeByMangledName(mangled)
	if err != nil {
		return swiftruntime.Type{}, 0, err
	}
	view, err := a.rt.ProtocolBySymbol(s1ProtocolView)
	if err != nil {
		return swiftruntime.Type{}, 0, err
	}
	witness, ok := typ.Conformance(view)
	if !ok {
		return swiftruntime.Type{}, 0, fmt.Errorf("%s does not conform to View", name)
	}
	return typ, witness, nil
}
