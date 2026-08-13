//go:build darwin && arm64

package swiftui

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
	"github.com/tmc/swiftgo/swiftstring"
)

const swiftUIPath = "/System/Library/Frameworks/SwiftUI.framework/SwiftUI"

// An App owns views made during one Run callback.
type App struct {
	rt             *swiftruntime.Runtime
	views          map[*View]bool
	hosts          map[*Host]bool
	bindings       map[*Binding]bool
	boolBindings   map[*BoolBinding]bool
	actions        map[uintptr]func()
	actionContexts map[uintptr]bool
	forEachKeyPath uintptr
	forEachPattern uintptr
	deferredViews  []*swiftruntime.ManagedValue
}

// runningApp is non-nil only while Run owns the main-thread SwiftUI runtime.
// Run is main-thread-only, so callbacks cannot race with another App.
var runningApp *App

var deferHostClose bool

var deferViewClose bool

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
	a := &App{rt: rt, views: make(map[*View]bool), hosts: make(map[*Host]bool), bindings: make(map[*Binding]bool), boolBindings: make(map[*BoolBinding]bool), actions: make(map[uintptr]func()), actionContexts: make(map[uintptr]bool)}
	runningApp = a
	defer func() { runningApp = nil }()
	err = f(a)
	for h := range a.hosts {
		h.closeNative()
	}
	for v := range a.views {
		_ = v.Close()
	}
	for _, value := range a.deferredViews {
		_ = value.Destroy()
	}
	for b := range a.bindings {
		_ = b.Close()
	}
	for b := range a.boolBindings {
		_ = b.Close()
	}
	for context := range a.actionContexts {
		rt.Release(context)
	}
	if a.forEachKeyPath != 0 {
		rt.Release(a.forEachKeyPath)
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

// Mangled SwiftUI symbols used by VStack. The comment above each constant is
// its `swift demangle` output.
const (
	// nominal type descriptor for SwiftUI.VStack
	vstackDescriptor = "$s7SwiftUI6VStackVMn"
	// SwiftUI.VStack.init(alignment: SwiftUI.HorizontalAlignment, spacing: CoreGraphics.CGFloat?, content: () -> A) -> SwiftUI.VStack<A>
	vstackInit = "$s7SwiftUI6VStackV9alignment7spacing7contentACyxGAA19HorizontalAlignmentV_12CoreGraphics7CGFloatVSgxyXEtcfC"
	// static SwiftUI.HorizontalAlignment.center.getter : SwiftUI.HorizontalAlignment
	horizontalAlignmentCenter = "$s7SwiftUI19HorizontalAlignmentV6centerACvgZ"
)

// VStack consumes children and returns their balanced binary TupleView fold.
func (a *App) VStack(children ...*View) (*View, error) {
	return a.stack("VStack", vstackDescriptor, horizontalAlignmentCenter, vstackInit, children)
}

// stack folds children into a TupleView and wraps it in the stack whose
// descriptor, center-alignment getter, and initializer symbols are given.
// VStack and HStack share every step; only those three symbols differ.
func (a *App) stack(name, descriptor, center, initializer string, children []*View) (*View, error) {
	if len(children) == 0 {
		return nil, fmt.Errorf("swiftui: %s needs a child", name)
	}
	for _, child := range children {
		if child == nil || child.app != a || child.value == nil {
			return nil, fmt.Errorf("swiftui: invalid %s child", name)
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
	stackType, err := a.stackType(name, descriptor, any, anyWitness)
	if err != nil {
		_ = root.Close()
		return nil, err
	}
	stackWitness, ok := stackType.Conformance(view)
	if !ok {
		_ = root.Close()
		return nil, fmt.Errorf("%s does not conform to View", name)
	}
	centerFn, err := a.rt.Symbol(center)
	if err != nil {
		_ = root.Close()
		return nil, err
	}
	c, err := swiftcall.Invoke(centerFn, 0, 0, nil)
	if err != nil {
		_ = root.Close()
		return nil, err
	}
	init, err := a.rt.Symbol(initializer)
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
	return a.stackType("VStack", vstackDescriptor, content, witness)
}

func (a *App) stackType(name, descriptor string, content swiftruntime.Type, witness uintptr) (swiftruntime.Type, error) {
	fn, err := a.rt.Symbol("swift_getGenericMetadata")
	if err != nil {
		return swiftruntime.Type{}, err
	}
	desc, err := a.rt.Symbol(descriptor)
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
		return swiftruntime.Type{}, fmt.Errorf("%s metadata: %#x, %w", name, r.R1, err)
	}
	return a.rt.TypeFromPointer(r.R1)
}

func (a *App) consume(v *View) { delete(a.views, v); v.value.Discard(); v.value = nil }

// Opacity consumes v and returns v with opacity applied.
func (v *View) Opacity(opacity float64) (*View, error) {
	return v.modify("opacity", "$s7SwiftUI4ViewPAAE7opacityyQrSdF", "$s7SwiftUI4ViewPAAE7opacityyQrSdFQOMQ", false, nil, swiftcall.Float(math.Float64bits(opacity)))
}

// Offset consumes v and returns v offset by x and y points.
func (v *View) Offset(x, y float64) (*View, error) {
	return v.modify("offset", "$s7SwiftUI4ViewPAAE6offset1x1yQr12CoreGraphics7CGFloatV_AItF", "$s7SwiftUI4ViewPAAE6offset1x1yQr12CoreGraphics7CGFloatV_AItFQOMQ", false, nil, swiftcall.Float(math.Float64bits(x)), swiftcall.Float(math.Float64bits(y)))
}

// Bold consumes v and returns v with a bold font weight.
func (v *View) Bold() (*View, error) {
	return v.modify("bold", "$s7SwiftUI4ViewPAAE4boldyQrSbF", "$s7SwiftUI4ViewPAAE4boldyQrSbFQOMQ", true, nil, swiftcall.Int(1))
}

// Italic consumes v and returns v with an italic font.
func (v *View) Italic() (*View, error) {
	return v.modify("italic", "$s7SwiftUI4ViewPAAE6italicyQrSbF", "$s7SwiftUI4ViewPAAE6italicyQrSbFQOMQ", true, nil, swiftcall.Int(1))
}

// Scale consumes v and returns v scaled about its center.
func (v *View) Scale(scale float64) (*View, error) {
	if v == nil || v.app == nil || v.value == nil {
		return nil, errors.New("swiftui: invalid view")
	}
	center, err := v.app.rt.Symbol("$s7SwiftUI9UnitPointV6centerACvgZ")
	if err != nil {
		return nil, err
	}
	p, err := swiftcall.Invoke(center, 0, 0, nil)
	if err != nil {
		return nil, fmt.Errorf("UnitPoint.center: %w", err)
	}
	return v.modify("scaleEffect", "$s7SwiftUI4ViewPAAE11scaleEffect_6anchorQr12CoreGraphics7CGFloatV_AA9UnitPointVtF", "$s7SwiftUI4ViewPAAE11scaleEffect_6anchorQr12CoreGraphics7CGFloatV_AA9UnitPointVtFQOMQ", false, nil, swiftcall.Float(math.Float64bits(scale)), swiftcall.Float(uint64(p.F[0][0])), swiftcall.Float(uint64(p.F[1][0])))
}

// Rotate consumes v and returns v rotated by degrees about its center.
func (v *View) Rotate(degrees float64) (*View, error) {
	if v == nil || v.app == nil || v.value == nil {
		return nil, errors.New("swiftui: invalid view")
	}
	angle, err := v.app.rt.Symbol("$s7SwiftUI5AngleV7degreesyACSdFZ")
	if err != nil {
		return nil, err
	}
	a, err := swiftcall.Invoke(angle, 0, 0, []swiftcall.Arg{swiftcall.Float(math.Float64bits(degrees))})
	if err != nil {
		return nil, fmt.Errorf("Angle.degrees: %w", err)
	}
	center, err := v.app.rt.Symbol("$s7SwiftUI9UnitPointV6centerACvgZ")
	if err != nil {
		return nil, err
	}
	p, err := swiftcall.Invoke(center, 0, 0, nil)
	if err != nil {
		return nil, fmt.Errorf("UnitPoint.center: %w", err)
	}
	return v.modify("rotationEffect", "$s7SwiftUI4ViewPAAE14rotationEffect_6anchorQrAA5AngleV_AA9UnitPointVtF", "$s7SwiftUI4ViewPAAE14rotationEffect_6anchorQrAA5AngleV_AA9UnitPointVtFQOMQ", false, nil, swiftcall.Float(uint64(a.F[0][0])), swiftcall.Float(uint64(p.F[0][0])), swiftcall.Float(uint64(p.F[1][0])))
}

// Frame consumes v and returns v in a centered frame of width and height.
func (v *View) Frame(width, height float64) (*View, error) {
	if v == nil || v.app == nil || v.value == nil {
		return nil, errors.New("swiftui: invalid view")
	}
	center, err := v.app.rt.Symbol("$s7SwiftUI9AlignmentV6centerACvgZ")
	if err != nil {
		return nil, err
	}
	a, err := swiftcall.Invoke(center, 0, 0, nil)
	if err != nil {
		return nil, fmt.Errorf("Alignment.center: %w", err)
	}
	return v.modify("frame", "$s7SwiftUI4ViewPAAE5frame5width6height9alignmentQr12CoreGraphics7CGFloatVSg_AkA9AlignmentVtF", "$s7SwiftUI4ViewPAAE5frame5width6height9alignmentQr12CoreGraphics7CGFloatVSg_AkA9AlignmentVtFQOMQ", true, nil, swiftcall.Int(uintptr(math.Float64bits(width))), swiftcall.Int(0), swiftcall.Int(uintptr(math.Float64bits(height))), swiftcall.Int(0), swiftcall.Int(a.R1), swiftcall.Int(a.R2))
}

// Padding consumes v and returns v padded on all edges by length points.
func (v *View) Padding(length float64) (*View, error) {
	if v == nil || v.app == nil || v.value == nil {
		return nil, errors.New("swiftui: invalid view")
	}
	init, err := v.app.rt.Symbol("$s7SwiftUI4EdgeO3SetV8rawValueAEs4Int8V_tcfC")
	if err != nil {
		return nil, err
	}
	edges, err := swiftcall.Invoke(init, 0, 0, []swiftcall.Arg{swiftcall.Int(15)})
	if err != nil {
		return nil, fmt.Errorf("Edge.Set.init(rawValue:): %w", err)
	}
	return v.modify("padding", "$s7SwiftUI4ViewPAAE7paddingyQrAA4EdgeO3SetV_12CoreGraphics7CGFloatVSgtF", "$s7SwiftUI4ViewPAAE7paddingyQrAA4EdgeO3SetV_12CoreGraphics7CGFloatVSgtFQOMQ", true, nil, swiftcall.Int(edges.R1), swiftcall.Int(uintptr(math.Float64bits(length))), swiftcall.Int(0))
}

// Shadow consumes v and returns v with a red shadow.
func (v *View) Shadow(radius, x, y float64) (*View, error) {
	color, err := v.color(1, 0, 0, 1)
	if err != nil {
		return nil, err
	}
	defer color.Destroy()
	return v.modify("shadow", "$s7SwiftUI4ViewPAAE6shadow5color6radius1x1yQrAA5ColorV_12CoreGraphics7CGFloatVA2MtF", "$s7SwiftUI4ViewPAAE6shadow5color6radius1x1yQrAA5ColorV_12CoreGraphics7CGFloatVA2MtFQOMQ", true, nil, swiftcall.Int(*(*uintptr)(color.Pointer())), swiftcall.Float(math.Float64bits(radius)), swiftcall.Float(math.Float64bits(x)), swiftcall.Float(math.Float64bits(y)))
}

// Foreground consumes v and returns v with an sRGB foreground color.
func (v *View) Foreground(red, green, blue, opacity float64) (*View, error) {
	color, err := v.color(red, green, blue, opacity)
	if err != nil {
		return nil, err
	}
	defer color.Destroy()
	shape, err := v.app.rt.ProtocolBySymbol("$s7SwiftUI10ShapeStyleMp")
	if err != nil {
		return nil, err
	}
	colorType, err := v.app.rt.TypeByMangledName("7SwiftUI5ColorV")
	if err != nil {
		return nil, err
	}
	colorWitness, ok := colorType.Conformance(shape)
	if !ok {
		return nil, errors.New("Color does not conform to ShapeStyle")
	}
	return v.modify("foregroundStyle", "$s7SwiftUI4ViewPAAE15foregroundStyleyQrqd__AA05ShapeE0Rd__lF", "$s7SwiftUI4ViewPAAE15foregroundStyleyQrqd__AA05ShapeE0Rd__lFQOMQ", true, []uintptr{colorType.Pointer(), colorWitness}, swiftcall.Int(uintptr(color.Pointer())))
}

func (v *View) color(red, green, blue, opacity float64) (*swiftruntime.ManagedValue, error) {
	if v == nil || v.app == nil || v.value == nil {
		return nil, errors.New("swiftui: invalid view")
	}
	colorType, err := v.app.rt.TypeByMangledName("7SwiftUI5ColorV")
	if err != nil {
		return nil, err
	}
	spaceType, err := v.app.rt.TypeByMangledName("7SwiftUI5ColorV13RGBColorSpaceO")
	if err != nil {
		return nil, err
	}
	space, err := swiftruntime.NewManagedValue(spaceType)
	if err != nil {
		return nil, err
	}
	space.SetInitialized() // Frozen sRGB enum, tag zero.
	defer space.Destroy()
	init, err := v.app.rt.Symbol("$s7SwiftUI5ColorV_3red5green4blue7opacityA2C13RGBColorSpaceO_S4dtcfC")
	if err != nil {
		return nil, err
	}
	r, err := swiftcall.Invoke(init, 0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(space.Pointer())), swiftcall.Float(math.Float64bits(red)), swiftcall.Float(math.Float64bits(green)), swiftcall.Float(math.Float64bits(blue)), swiftcall.Float(math.Float64bits(opacity))})
	if err != nil || r.R1 == 0 {
		return nil, fmt.Errorf("Color.init: %#x, %w", r.R1, err)
	}
	color, err := swiftruntime.NewManagedValue(colorType)
	if err != nil {
		return nil, err
	}
	*(*uintptr)(color.Pointer()) = r.R1
	color.SetInitialized()
	return color, nil
}

func (v *View) modify(name, symbol, descriptor string, explicitFirst bool, extraGeneric []uintptr, args ...swiftcall.Arg) (*View, error) {
	if v == nil || v.app == nil || v.value == nil {
		return nil, errors.New("swiftui: invalid view")
	}
	a := v.app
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
	generic := []uintptr{any.Pointer(), anyWitness}
	if len(extraGeneric) == 2 {
		generic = []uintptr{any.Pointer(), extraGeneric[0], anyWitness, extraGeneric[1]}
	}
	desc, err := a.rt.Symbol(descriptor)
	if err != nil {
		return nil, err
	}
	typ, err := a.rt.OpaqueType(desc, generic, 0)
	if err != nil {
		return nil, fmt.Errorf("%s opaque metadata: %w", name, err)
	}
	witness, ok := typ.Conformance(view)
	if !ok {
		return nil, fmt.Errorf("%s result does not conform to View", name)
	}
	result, err := swiftruntime.NewManagedValue(typ)
	if err != nil {
		return nil, err
	}
	initialized := false
	defer func() {
		if !initialized {
			_ = result.Destroy()
		}
	}()
	fn, err := a.rt.Symbol(symbol)
	if err != nil {
		return nil, err
	}
	trailing := make([]swiftcall.Arg, len(generic))
	for i, arg := range generic {
		trailing[i] = swiftcall.Int(arg)
	}
	if explicitFirst {
		args = append(args, trailing...)
	} else {
		args = append(trailing, args...)
	}
	if _, err := swiftcall.Invoke(fn, uintptr(v.pointer()), uintptr(result.Pointer()), args); err != nil {
		return nil, fmt.Errorf("View.%s: %w", name, err)
	}
	result.SetInitialized()
	initialized = true
	out, err := a.erase(result, typ, witness)
	if err != nil {
		return nil, err
	}
	a.consume(v)
	return out, nil
}

// Close releases v. It is safe to call more than once.
func (v *View) Close() error {
	if v == nil || v.value == nil {
		return nil
	}
	value := v.value
	delete(v.app.views, v)
	v.value = nil
	if deferViewClose {
		v.app.deferredViews = append(v.app.deferredViews, value)
		return nil
	}
	return value.Destroy()
}

func (v *View) pointer() unsafe.Pointer { return v.value.Pointer() }
