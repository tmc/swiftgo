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
	typ, witness, err := a.viewType(s1TypeImage, "Image")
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
	return a.leafView(s1TypeRectangle, "Rectangle", s1RectangleInit)
}

// Circle returns a circle filled with the current foreground style.
func (a *App) Circle() (*View, error) {
	return a.leafView(s1TypeCircle, "Circle", s1CircleInit)
}

// Divider returns a visual separator.
func (a *App) Divider() (*View, error) {
	return a.leafView(s1TypeDivider, "Divider", s1DividerInit)
}

// EmptyView returns a view with no content.
func (a *App) EmptyView() (*View, error) {
	return a.leafView(s1TypeEmptyView, "EmptyView", s1EmptyViewInit)
}

func (a *App) leafView(mangled, name string, spec s1CallSpec) (*View, error) {
	if a == nil || a.rt == nil {
		return nil, errors.New("swiftui: nil app")
	}
	typ, witness, err := a.viewType(mangled, name)
	if err != nil {
		return nil, err
	}
	// A direct no-result plan models an empty-struct initializer: it writes
	// nothing, so the constructed value is whatever zero bytes NewManagedValue
	// provided. If the resolved type has size, the plan mis-describes the
	// initializer; refuse instead of silently constructing garbage.
	if !spec.Plan.IndirectResult && spec.Plan.Result.Kind == swiftcall.ResultNone {
		if size := typ.Layout().Size; size != 0 {
			return nil, fmt.Errorf("swiftui: %s size = %d, want 0", name, size)
		}
	}
	value, err := swiftruntime.NewManagedValue(typ)
	if err != nil {
		return nil, err
	}
	var result uintptr
	if spec.Plan.IndirectResult {
		result = uintptr(value.Pointer())
	}
	if _, err := a.executeS1(spec, 0, result, nil, nil); err != nil {
		value.Discard()
		return nil, err
	}
	value.SetInitialized()
	return a.erase(value, typ, witness)
}

func (a *App) viewType(mangled, name string) (swiftruntime.Type, uintptr, error) {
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
