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
	a := &App{rt: rt, views: make(map[*View]bool)}
	err = f(a)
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
