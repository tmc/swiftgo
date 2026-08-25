//go:build darwin && arm64

package swiftui

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
	"github.com/tmc/swiftgo/swiftstring"
)

const swiftUIPath = "/System/Library/Frameworks/SwiftUI.framework/SwiftUI"

// An App owns views made during one Run callback.
type App struct {
	rt *swiftruntime.Runtime
	// mu guards the six registry maps below. They are mutated from Go and
	// from inside Swift-invoked callbacks, which arrive on whatever thread
	// dropped the last reference, so an unguarded map write here is
	// "fatal error: concurrent map writes" rather than a catchable panic.
	//
	// mu is never held across a call into Swift. Look up under the lock,
	// copy what is needed, unlock, then call: a user action func may call
	// back into App methods that take mu, and Swift may reenter through a
	// callback.
	mu             sync.Mutex
	views          map[*View]bool
	hosts          map[*Host]bool
	bindings       map[*Binding]bool
	boolBindings   map[*BoolBinding]bool
	actions        map[uintptr]func()
	actionContexts map[uintptr]bool
	forEachKeyPath uintptr
	forEachPattern uintptr
}

func (a *App) addView(v *View)    { a.mu.Lock(); a.views[v] = true; a.mu.Unlock() }
func (a *App) removeView(v *View) { a.mu.Lock(); delete(a.views, v); a.mu.Unlock() }
func (a *App) addHost(h *Host)    { a.mu.Lock(); a.hosts[h] = true; a.mu.Unlock() }
func (a *App) removeHost(h *Host) { a.mu.Lock(); delete(a.hosts, h); a.mu.Unlock() }

func (a *App) addBinding(b *Binding)    { a.mu.Lock(); a.bindings[b] = true; a.mu.Unlock() }
func (a *App) removeBinding(b *Binding) { a.mu.Lock(); delete(a.bindings, b); a.mu.Unlock() }

func (a *App) addBoolBinding(b *BoolBinding) {
	a.mu.Lock()
	a.boolBindings[b] = true
	a.mu.Unlock()
}

func (a *App) removeBoolBinding(b *BoolBinding) {
	a.mu.Lock()
	delete(a.boolBindings, b)
	a.mu.Unlock()
}

// addAction registers fn under context. The action and its context are one
// registration, so they are added and removed under a single acquisition.
func (a *App) addAction(context uintptr, fn func()) {
	a.mu.Lock()
	a.actions[context] = fn
	a.actionContexts[context] = true
	a.mu.Unlock()
}

func (a *App) removeAction(context uintptr) {
	a.mu.Lock()
	delete(a.actions, context)
	delete(a.actionContexts, context)
	a.mu.Unlock()
}

// action returns the func registered for context, or nil. The caller must
// invoke the result after this returns, never under mu: the action is user
// code and may reenter App.
func (a *App) action(context uintptr) func() {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.actions[context]
}

func (a *App) hostCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.hosts)
}

// The snapshot accessors copy a registry's keys so that Run's teardown can
// iterate it while calling into Swift, which reenters App and takes mu.
func (a *App) snapshotHosts() []*Host {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]*Host, 0, len(a.hosts))
	for h := range a.hosts {
		out = append(out, h)
	}
	return out
}

func (a *App) snapshotViews() []*View {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]*View, 0, len(a.views))
	for v := range a.views {
		out = append(out, v)
	}
	return out
}

func (a *App) snapshotBindings() ([]*Binding, []*BoolBinding) {
	a.mu.Lock()
	defer a.mu.Unlock()
	ints := make([]*Binding, 0, len(a.bindings))
	for b := range a.bindings {
		ints = append(ints, b)
	}
	bools := make([]*BoolBinding, 0, len(a.boolBindings))
	for b := range a.boolBindings {
		bools = append(bools, b)
	}
	return ints, bools
}

func (a *App) snapshotActionContexts() []uintptr {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]uintptr, 0, len(a.actionContexts))
	for context := range a.actionContexts {
		out = append(out, context)
	}
	return out
}

// runningApp is non-nil only while Run owns the main-thread SwiftUI runtime.
// Run is main-thread-only, but the callbacks that load it are not: a Swift
// context destroy can arrive on any thread, including during Run's teardown,
// so the pointer itself is published atomically.
var runningApp atomic.Pointer[App]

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
	if runningApp.Load() != nil {
		return errors.New("swiftui.Run cannot be called recursively")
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
	runningApp.Store(a)
	defer runningApp.Store(nil)
	err = f(a)
	// Teardown iterates snapshots, not the maps: every call below reenters
	// App and takes mu, and a Swift destroy may arrive here concurrently.
	for _, h := range a.snapshotHosts() {
		h.closeNative()
	}
	for _, v := range a.snapshotViews() {
		_ = v.Close()
	}
	bindings, boolBindings := a.snapshotBindings()
	for _, b := range bindings {
		_ = b.Close()
	}
	for _, b := range boolBindings {
		_ = b.Close()
	}
	for _, context := range a.snapshotActionContexts() {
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
	text, err := a.rt.TypeByMangledName(s1TypeText)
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
	r, err := a.executeS1(s1TextInit, 0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(str.CountAndFlags)), swiftcall.Int(str.Object)}, nil)
	if err != nil {
		value.Discard()
		return nil, fmt.Errorf("Text.init(verbatim:): %w", err)
	}
	*(*[4]uintptr)(value.Pointer()) = [4]uintptr{r.R1, r.R2, r.R3, r.R4}
	value.SetInitialized()
	view, err := a.rt.ProtocolBySymbol(s1ProtocolView)
	if err != nil {
		_ = value.Destroy()
		return nil, err
	}
	witness, ok := text.Conformance(view)
	if !ok {
		_ = value.Destroy()
		return nil, errors.New("Text does not conform to View")
	}
	any, err := a.rt.TypeByMangledName(s1TypeAnyView)
	if err != nil {
		_ = value.Destroy()
		return nil, err
	}
	r, err = a.executeS1(s1AnyViewInit, 0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(value.Pointer()))}, map[string]uintptr{
		"value-metadata": text.Pointer(),
		"value-witness":  witness,
	})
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
	a.addView(v)
	return v, nil
}

// Mangled SwiftUI symbols used by VStack. The comment above each constant is
// its `swift demangle` output.
const (
	// nominal type descriptor for SwiftUI.VStack
	vstackDescriptor = "$s7SwiftUI6VStackVMn"
	// static SwiftUI.HorizontalAlignment.center.getter : SwiftUI.HorizontalAlignment
	horizontalAlignmentCenter = "$s7SwiftUI19HorizontalAlignmentV6centerACvgZ"
)

// HorizontalAlignment identifies a supported VStack alignment.
type HorizontalAlignment uint8

const (
	// HorizontalAlignmentLeading aligns children on their leading edges.
	HorizontalAlignmentLeading HorizontalAlignment = iota
)

// VStack consumes children and returns their balanced binary TupleView fold.
func (a *App) VStack(children ...*View) (*View, error) {
	return a.stack("VStack", vstackDescriptor, horizontalAlignmentCenter, s1SymbolVStackInit, children)
}

// VStackAligned consumes children and returns their balanced binary TupleView
// fold with the requested horizontal alignment.
func (a *App) VStackAligned(alignment HorizontalAlignment, children ...*View) (*View, error) {
	switch alignment {
	case HorizontalAlignmentLeading:
		return a.stackS1("VStack", vstackDescriptor, s1HorizontalAlignmentLeading, s1VStackInit, nil, children)
	default:
		return nil, fmt.Errorf("swiftui: unsupported horizontal alignment %d", alignment)
	}
}

// VStackAlignedSpaced is VStackAligned with non-nil spacing.
func (a *App) VStackAlignedSpaced(alignment HorizontalAlignment, spacing float64, children ...*View) (*View, error) {
	switch alignment {
	case HorizontalAlignmentLeading:
		return a.stackS1("VStack", vstackDescriptor, s1HorizontalAlignmentLeading, s1VStackInit, &spacing, children)
	default:
		return nil, fmt.Errorf("swiftui: unsupported horizontal alignment %d", alignment)
	}
}

// stack folds children into a TupleView and wraps it in the stack whose
// descriptor, alignment getter, and initializer symbols are given.
// VStack and HStack share every step; only those three symbols differ.
func (a *App) stack(name, descriptor, center, initializer string, children []*View) (*View, error) {
	return a.buildStack(name, descriptor, children, []swiftcall.Arg{swiftcall.Int(0), swiftcall.Int(1)},
		func() ([]uintptr, error) {
			fn, err := a.rt.Symbol(center)
			if err != nil {
				return nil, err
			}
			r, err := swiftcall.Invoke(fn, 0, 0, nil)
			return []uintptr{r.R1}, err
		},
		func(result uintptr, args []swiftcall.Arg, hidden map[string]uintptr) error {
			fn, err := a.rt.Symbol(initializer)
			if err != nil {
				return err
			}
			args = append(args, swiftcall.Int(hidden["content-metadata"]), swiftcall.Int(hidden["content-witness"]))
			_, err = swiftcall.Invoke(fn, 0, result, args)
			return err
		})
}

func (a *App) stackS1(name, descriptor string, alignment, initializer s1CallSpec, spacing *float64, children []*View) (*View, error) {
	spacingArgs := []swiftcall.Arg{swiftcall.Int(0), swiftcall.Int(1)}
	var optional *swiftruntime.ManagedValue
	if spacing != nil {
		var err error
		optional, spacingArgs, err = a.optionalDoubleArgs(*spacing)
		if err != nil {
			return nil, err
		}
		defer optional.Destroy()
	}
	return a.buildStack(name, descriptor, children, spacingArgs,
		func() ([]uintptr, error) {
			r, err := a.executeS1(alignment, 0, 0, nil, nil)
			if err != nil {
				return nil, err
			}
			return []uintptr{r.R1}, nil
		},
		func(result uintptr, args []swiftcall.Arg, hidden map[string]uintptr) error {
			_, err := a.executeS1(initializer, 0, result, args, hidden)
			return err
		})
}

var (
	stackSpacingPayload = func(bits uint64) uint64 { return bits }
	stackSpacingTag     = func(tag byte) byte { return tag }
)

func (a *App) optionalDoubleArgs(value float64) (*swiftruntime.ManagedValue, []swiftcall.Arg, error) {
	typ, err := a.rt.TypeByMangledName("Sd")
	if err != nil {
		return nil, nil, fmt.Errorf("Double metadata: %w", err)
	}
	payload, err := swiftruntime.NewManagedValue(typ)
	if err != nil {
		return nil, nil, err
	}
	*(*float64)(payload.Pointer()) = value
	payload.SetInitialized()
	optional, err := a.rt.NewOptionalSome(payload)
	_ = payload.Destroy()
	if err != nil {
		return nil, nil, err
	}
	b := unsafe.Slice((*byte)(optional.Pointer()), optional.Type().Layout().Size)
	if len(b) != 9 {
		_ = optional.Destroy()
		return nil, nil, fmt.Errorf("Optional<Double> size = %d, want 9", len(b))
	}
	return optional, []swiftcall.Arg{
		swiftcall.Int(uintptr(stackSpacingPayload(*(*uint64)(optional.Pointer())))),
		swiftcall.Int(uintptr(stackSpacingTag(b[8]))),
	}, nil
}

func (a *App) buildStack(name, descriptor string, children []*View, spacing []swiftcall.Arg, alignment func() ([]uintptr, error), initialize func(uintptr, []swiftcall.Arg, map[string]uintptr) error) (*View, error) {
	if len(children) == 0 {
		return nil, fmt.Errorf("swiftui: %s needs a child", name)
	}
	for _, child := range children {
		if child == nil || child.app != a || child.value == nil {
			return nil, fmt.Errorf("swiftui: invalid %s child", name)
		}
	}
	view, err := a.rt.ProtocolBySymbol(s1ProtocolView)
	if err != nil {
		return nil, err
	}
	any, err := a.rt.TypeByMangledName(s1TypeAnyView)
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
	words, err := alignment()
	if err != nil {
		_ = root.Close()
		return nil, err
	}
	stack, err := swiftruntime.NewManagedValue(stackType)
	if err != nil {
		_ = root.Close()
		return nil, err
	}
	args := make([]swiftcall.Arg, 0, len(words)+len(spacing)+2)
	for _, word := range words {
		args = append(args, swiftcall.Int(word))
	}
	args = append(args, spacing...)
	args = append(args, swiftcall.Int(anyViewCallback()), swiftcall.Int(uintptr(root.pointer())))
	err = initialize(uintptr(stack.Pointer()), args, map[string]uintptr{
		"content-metadata": any.Pointer(),
		"content-witness":  anyWitness,
	})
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
	any, err := a.rt.TypeByMangledName(s1TypeAnyView)
	if err != nil {
		return nil, err
	}
	r, err := a.executeS1(s1AnyViewInit, 0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(value.Pointer()))}, map[string]uintptr{
		"value-metadata": typ.Pointer(),
		"value-witness":  witness,
	})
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
	a.addView(v)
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

func (a *App) consume(v *View) { a.removeView(v); v.value.Discard(); v.value = nil }

// Opacity consumes v and returns v with opacity applied.
func (v *View) Opacity(opacity float64) (*View, error) {
	return v.modify("opacity", s1ModifierOpacity, nil, swiftcall.Float(math.Float64bits(opacity)))
}

// ToolbarRoleEditor consumes v and applies the editor toolbar role.
func (v *View) ToolbarRoleEditor() (*View, error) {
	return v.toolbarRole(s1ToolbarRoleEditor, s1ModifierToolbarRole)
}

func (v *View) toolbarRole(roleSpec, modifierSpec s1CallSpec) (*View, error) {
	if v == nil || v.app == nil || v.value == nil {
		return nil, errors.New("swiftui: invalid view")
	}
	role, err := v.app.toolbarRoleValue(roleSpec)
	if err != nil {
		return nil, err
	}
	defer role.Destroy()
	return v.modify("toolbarRole", modifierSpec, nil, swiftcall.Int(uintptr(role.Pointer())))
}

func (a *App) toolbarRoleValue(spec s1CallSpec) (*swiftruntime.ManagedValue, error) {
	typ, err := a.rt.TypeByMangledName(s1TypeToolbarRole)
	if err != nil {
		return nil, fmt.Errorf("ToolbarRole metadata: %w", err)
	}
	role, err := swiftruntime.NewManagedValue(typ)
	if err != nil {
		return nil, err
	}
	if _, err := a.executeS1(spec, 0, uintptr(role.Pointer()), nil, nil); err != nil {
		_ = role.Destroy()
		return nil, fmt.Errorf("ToolbarRole.editor: %w", err)
	}
	role.SetInitialized()
	return role, nil
}

// SubmitLabelDone consumes v and applies the done submit label.
func (v *View) SubmitLabelDone() (*View, error) {
	return v.indirectValueModifier("submitLabel", "SubmitLabel", s1TypeSubmitLabel, s1SubmitLabelDone, s1ModifierSubmitLabel)
}

// GlassEffectTransitionIdentity consumes v and applies the identity glass
// effect transition.
//
// The Swift declaration is @MainActor @preconcurrency. That is compile-time
// isolation only: its IR declares the same (sret, swiftself) shape as the
// nonisolated submitLabel and toolbarRole consumers, so it needs no separate
// call plan treatment. It does have to be called on the main thread, which
// Run already guarantees; see TestGlassEffectTransitionOracle.
func (v *View) GlassEffectTransitionIdentity() (*View, error) {
	return v.indirectValueModifier("glassEffectTransition", "GlassEffectTransition", s1TypeGlassEffectTransition, s1GlassEffectTransitionIdentity, s1ModifierGlassEffectTransition)
}

// ScrollBounceBehaviorAlways consumes v and applies the always scroll bounce
// behavior on both axes.
func (v *View) ScrollBounceBehaviorAlways() (*View, error) {
	return v.scrollBounceBehavior(s1ScrollBounceBehaviorAlways, s1ModifierScrollBounceBehavior, s1AxisSetHorizontal, s1AxisSetVertical)
}

// scrollBounceBehavior consumes v and applies behaviorSpec across the axes
// composed from the given Axis.Set member getters.
//
// Two conventions meet here. ScrollBounceBehavior is not @frozen, so its
// getter returns indirectly and the value travels to the consumer as a
// pointer. Axis.Set is @frozen, so its member getters return a direct i8 and
// the composed set travels as an immediate. Both types are one byte wide:
// indirectness follows resilience, not size.
func (v *View) scrollBounceBehavior(behaviorSpec, modifierSpec s1CallSpec, axisSpecs ...s1CallSpec) (*View, error) {
	if v == nil || v.app == nil || v.value == nil {
		return nil, errors.New("swiftui: invalid view")
	}
	axes, err := v.app.axisSet(axisSpecs...)
	if err != nil {
		return nil, err
	}
	behavior, err := v.app.staticIndirectValue("ScrollBounceBehavior", s1TypeScrollBounceBehavior, behaviorSpec)
	if err != nil {
		return nil, err
	}
	defer behavior.Destroy()
	return v.modify("scrollBounceBehavior", modifierSpec, nil,
		swiftcall.Int(uintptr(behavior.Pointer())), swiftcall.Int(uintptr(axes)))
}

// axisSet composes an Axis.Set from its member getters.
//
// This is the owned injection: Swift builds an option set from an array
// literal, and there is no exported symbol for the composed value, so the
// bitwise OR is ours to perform. Each member is read through its own call
// plan rather than assumed, so a wrong member value is a call plan defect
// rather than a constant that silently disagrees with the framework.
//
// The getters return Int8. Only the low byte is meaningful; see correction 13
// in docs/specs/swiftui-leaves-handoff-2026-08-22.md for why the plan cannot
// yet say so and why the mask lives here in the meantime.
func (a *App) axisSet(specs ...s1CallSpec) (uint8, error) {
	if len(specs) == 0 {
		return 0, errors.New("swiftui: no Axis.Set members")
	}
	var axes uint8
	for _, spec := range specs {
		r, err := a.executeS1(spec, 0, 0, nil, nil)
		if err != nil {
			return 0, fmt.Errorf("Axis.Set member: %w", err)
		}
		axes |= uint8(r.R1)
	}
	if axes == 0 {
		return 0, errors.New("swiftui: Axis.Set composed to empty")
	}
	return axes, nil
}

// indirectValueModifier consumes v and applies a modifier whose only argument
// is a resilient value returned by a static getter. Both calls return
// indirectly, so the value travels to the modifier as a pointer.
func (v *View) indirectValueModifier(method, name, mangled string, valueSpec, modifierSpec s1CallSpec) (*View, error) {
	if v == nil || v.app == nil || v.value == nil {
		return nil, errors.New("swiftui: invalid view")
	}
	value, err := v.app.staticIndirectValue(name, mangled, valueSpec)
	if err != nil {
		return nil, err
	}
	defer value.Destroy()
	return v.modify(method, modifierSpec, nil, swiftcall.Int(uintptr(value.Pointer())))
}

// shapeProtocolSymbol names the SwiftUI.Shape protocol descriptor. It is a
// variable rather than the generated constant so that a mutation test can
// fabricate it and prove this lookup is load-bearing. Nothing else assigns to
// it.
var shapeProtocolSymbol = s1ProtocolShape

// shapeConformance returns the metadata of the named type and the witness
// table proving it conforms to SwiftUI.Shape.
//
// The compiler reaches the same witness through the conformance descriptor
// symbol and swift_getWitnessTable. That route is not available here, so the
// witness is resolved from the protocol descriptor instead; the two produce
// the same table.
func (a *App) shapeConformance(mangled string) (swiftruntime.Type, uintptr, error) {
	shape, err := a.rt.ProtocolBySymbol(shapeProtocolSymbol)
	if err != nil {
		return swiftruntime.Type{}, 0, err
	}
	typ, err := a.rt.TypeByMangledName(mangled)
	if err != nil {
		return swiftruntime.Type{}, 0, err
	}
	witness, ok := typ.Conformance(shape)
	if !ok {
		return swiftruntime.Type{}, 0, fmt.Errorf("%s does not conform to SwiftUI.Shape", typ.Name())
	}
	return typ, witness, nil
}

// GlassEffect consumes v and applies the regular glass effect in the default
// glass effect shape.
//
// glassEffect is generic over its shape, so the call carries four hidden
// arguments where a non-generic modifier carries two: metadata and a View
// witness for the receiver, and metadata and a Shape witness for the shape.
// Those same four values, in that same order, are the generic arguments of the
// opaque result type.
//
// Glass is not @frozen, so it returns indirectly regardless of its size, and
// the shape argument is generic and therefore also indirect. Both travel to
// the modifier as pointers.
func (v *View) GlassEffect() (*View, error) {
	if v == nil || v.app == nil || v.value == nil {
		return nil, errors.New("swiftui: invalid view")
	}
	a := v.app
	glass, err := a.staticIndirectValue("Glass", s1TypeGlass, s1GlassRegular)
	if err != nil {
		return nil, err
	}
	defer glass.Destroy()
	shape, err := a.staticIndirectValue("DefaultGlassEffectShape", s1TypeDefaultGlassEffectShape, s1DefaultGlassEffectShapeInit)
	if err != nil {
		return nil, err
	}
	defer shape.Destroy()
	shapeType, shapeWitness, err := a.shapeConformance(s1TypeDefaultGlassEffectShape)
	if err != nil {
		return nil, err
	}
	hidden := map[string]uintptr{
		"shape-metadata": shapeType.Pointer(),
		"shape-witness":  shapeWitness,
	}
	return v.modify("glassEffect", s1ModifierGlassEffect, hidden,
		swiftcall.Int(uintptr(glass.Pointer())), swiftcall.Int(uintptr(shape.Pointer())))
}

// SymbolRenderingModeMonochrome consumes v and applies monochrome symbol rendering.
func (v *View) SymbolRenderingModeMonochrome() (*View, error) {
	if v == nil || v.app == nil || v.value == nil {
		return nil, errors.New("swiftui: invalid view")
	}
	payload, err := v.app.staticIndirectValue("SymbolRenderingMode", s1TypeSymbolRenderingMode, s1SymbolRenderingModeMonochrome)
	if err != nil {
		return nil, err
	}
	defer payload.Destroy()
	optional, err := v.app.rt.NewOptionalSome(payload)
	if err != nil {
		return nil, err
	}
	defer optional.Destroy()
	return v.modify("symbolRenderingMode", s1ModifierSymbolRenderingMode, nil, swiftcall.Int(uintptr(optional.Pointer())))
}

// PointerStyleLink consumes v and applies the link pointer style.
func (v *View) PointerStyleLink() (*View, error) {
	if v == nil || v.app == nil || v.value == nil {
		return nil, errors.New("swiftui: invalid view")
	}
	payload, err := v.app.staticIndirectValue("PointerStyle", s1TypePointerStyle, s1PointerStyleLink)
	if err != nil {
		return nil, err
	}
	defer payload.Destroy()
	optional, err := v.app.rt.NewOptionalSome(payload)
	if err != nil {
		return nil, err
	}
	defer optional.Destroy()
	return v.modify("pointerStyle", s1ModifierPointerStyle, nil, swiftcall.Int(uintptr(optional.Pointer())))
}

// FontWeightBold consumes v and applies the bold font weight.
func (v *View) FontWeightBold() (*View, error) {
	if v == nil || v.app == nil || v.value == nil {
		return nil, errors.New("swiftui: invalid view")
	}
	payload, err := v.app.fontWeightValue(s1FontWeightBold)
	if err != nil {
		return nil, err
	}
	defer payload.Destroy()
	optional, err := v.app.rt.NewOptionalSome(payload)
	if err != nil {
		return nil, err
	}
	defer optional.Destroy()
	bytes := unsafe.Slice((*byte)(optional.Pointer()), optional.Type().Layout().Size)
	if len(bytes) != 9 {
		return nil, fmt.Errorf("Optional<Font.Weight> size = %d, want 9", len(bytes))
	}
	return v.modify("fontWeight", s1ModifierFontWeight, nil,
		swiftcall.Int(uintptr(*(*uint64)(optional.Pointer()))),
		swiftcall.Int(uintptr(bytes[8])))
}

func (a *App) fontWeightValue(spec s1CallSpec) (*swiftruntime.ManagedValue, error) {
	typ, err := a.rt.TypeByMangledName(s1TypeFontWeight)
	if err != nil {
		return nil, fmt.Errorf("Font.Weight metadata: %w", err)
	}
	payload, err := swiftruntime.NewManagedValue(typ)
	if err != nil {
		return nil, err
	}
	r, err := a.executeS1(spec, 0, 0, nil, nil)
	if err != nil {
		payload.Discard()
		return nil, fmt.Errorf("Font.Weight static value: %w", err)
	}
	*(*uint64)(payload.Pointer()) = uint64(r.F[0][0])
	payload.SetInitialized()
	return payload, nil
}

func (a *App) staticIndirectValue(name, mangled string, spec s1CallSpec) (*swiftruntime.ManagedValue, error) {
	typ, err := a.rt.TypeByMangledName(mangled)
	if err != nil {
		return nil, fmt.Errorf("%s metadata: %w", name, err)
	}
	value, err := swiftruntime.NewManagedValue(typ)
	if err != nil {
		return nil, err
	}
	if _, err := a.executeS1(spec, 0, uintptr(value.Pointer()), nil, nil); err != nil {
		value.Discard()
		return nil, fmt.Errorf("%s static value: %w", name, err)
	}
	value.SetInitialized()
	return value, nil
}

// Offset consumes v and returns v offset by x and y points.
func (v *View) Offset(x, y float64) (*View, error) {
	return v.modify("offset", s1ModifierOffset, nil, swiftcall.Float(math.Float64bits(x)), swiftcall.Float(math.Float64bits(y)))
}

// Disabled consumes v and returns v with the control-disabled flag set.
func (v *View) Disabled(disabled bool) (*View, error) {
	arg := uintptr(0)
	if disabled {
		arg = 1
	}
	return v.modify("disabled", s1ModifierDisabled, nil, swiftcall.Int(arg))
}

// Blur consumes v and returns v blurred by radius with the default opaque=false.
func (v *View) Blur(radius float64) (*View, error) {
	return v.modify("blur", s1ModifierBlur, nil, swiftcall.Float(math.Float64bits(radius)), swiftcall.Int(0))
}

// Underline consumes v and returns v underlined with the solid pattern and no color.
func (v *View) Underline() (*View, error) {
	if v == nil || v.app == nil || v.value == nil {
		return nil, errors.New("swiftui: invalid view")
	}
	pattern, err := v.app.staticIndirectValue("Text.LineStyle.Pattern.solid", s1TypeTextLineStylePattern, s1TextLineStylePatternSolid)
	if err != nil {
		return nil, err
	}
	defer pattern.Destroy()
	return v.modify("underline", s1ModifierUnderline, nil,
		swiftcall.Int(1),
		swiftcall.Int(uintptr(pattern.Pointer())),
		swiftcall.Int(0))
}

// Bold consumes v and returns v with a bold font weight.
func (v *View) Bold() (*View, error) {
	return v.modify("bold", s1ModifierBold, nil, swiftcall.Int(1))
}

// Italic consumes v and returns v with an italic font.
func (v *View) Italic() (*View, error) {
	return v.modify("italic", s1ModifierItalic, nil, swiftcall.Int(1))
}

// Scale consumes v and returns v scaled about its center.
func (v *View) Scale(scale float64) (*View, error) {
	if v == nil || v.app == nil || v.value == nil {
		return nil, errors.New("swiftui: invalid view")
	}
	p, err := v.app.executeS1(s1UnitPointCenter, 0, 0, nil, nil)
	if err != nil {
		return nil, fmt.Errorf("UnitPoint.center: %w", err)
	}
	return v.modify("scaleEffect", s1ModifierScale, nil, swiftcall.Float(math.Float64bits(scale)), swiftcall.Float(uint64(p.F[0][0])), swiftcall.Float(uint64(p.F[1][0])))
}

// Rotate consumes v and returns v rotated by degrees about its center.
func (v *View) Rotate(degrees float64) (*View, error) {
	if v == nil || v.app == nil || v.value == nil {
		return nil, errors.New("swiftui: invalid view")
	}
	a, err := v.app.executeS1(s1AngleDegrees, 0, 0, []swiftcall.Arg{swiftcall.Float(math.Float64bits(degrees))}, nil)
	if err != nil {
		return nil, fmt.Errorf("Angle.degrees: %w", err)
	}
	p, err := v.app.executeS1(s1UnitPointCenter, 0, 0, nil, nil)
	if err != nil {
		return nil, fmt.Errorf("UnitPoint.center: %w", err)
	}
	return v.modify("rotationEffect", s1ModifierRotation, nil, swiftcall.Float(uint64(a.F[0][0])), swiftcall.Float(uint64(p.F[0][0])), swiftcall.Float(uint64(p.F[1][0])))
}

// Frame consumes v and returns v in a centered frame of width and height.
func (v *View) Frame(width, height float64) (*View, error) {
	if v == nil || v.app == nil || v.value == nil {
		return nil, errors.New("swiftui: invalid view")
	}
	a, err := v.app.executeS1(s1AlignmentCenter, 0, 0, nil, nil)
	if err != nil {
		return nil, fmt.Errorf("Alignment.center: %w", err)
	}
	return v.modify("frame", s1ModifierFrame, nil, swiftcall.Int(uintptr(math.Float64bits(width))), swiftcall.Int(0), swiftcall.Int(uintptr(math.Float64bits(height))), swiftcall.Int(0), swiftcall.Int(a.R1), swiftcall.Int(a.R2))
}

// Padding consumes v and returns v padded on all edges by length points.
func (v *View) Padding(length float64) (*View, error) {
	if v == nil || v.app == nil || v.value == nil {
		return nil, errors.New("swiftui: invalid view")
	}
	edges, err := v.app.executeS1(s1EdgeSetInit, 0, 0, []swiftcall.Arg{swiftcall.Int(15)}, nil)
	if err != nil {
		return nil, fmt.Errorf("Edge.Set.init(rawValue:): %w", err)
	}
	return v.modify("padding", s1ModifierPadding, nil, swiftcall.Int(edges.R1), swiftcall.Int(uintptr(math.Float64bits(length))), swiftcall.Int(0))
}

// Shadow consumes v and returns v with a red shadow.
func (v *View) Shadow(radius, x, y float64) (*View, error) {
	color, err := v.color(1, 0, 0, 1)
	if err != nil {
		return nil, err
	}
	defer color.Destroy()
	return v.modify("shadow", s1ModifierShadow, nil, swiftcall.Int(*(*uintptr)(color.Pointer())), swiftcall.Float(math.Float64bits(radius)), swiftcall.Float(math.Float64bits(x)), swiftcall.Float(math.Float64bits(y)))
}

// Foreground consumes v and returns v with an sRGB foreground color.
func (v *View) Foreground(red, green, blue, opacity float64) (*View, error) {
	color, err := v.color(red, green, blue, opacity)
	if err != nil {
		return nil, err
	}
	defer color.Destroy()
	shape, err := v.app.rt.ProtocolBySymbol(s1ProtocolShapeStyle)
	if err != nil {
		return nil, err
	}
	colorType, err := v.app.rt.TypeByMangledName(s1TypeColor)
	if err != nil {
		return nil, err
	}
	colorWitness, ok := colorType.Conformance(shape)
	if !ok {
		return nil, errors.New("Color does not conform to ShapeStyle")
	}
	return v.modify("foregroundStyle", s1ModifierForeground, map[string]uintptr{
		"style-metadata": colorType.Pointer(),
		"style-witness":  colorWitness,
	}, swiftcall.Int(uintptr(color.Pointer())))
}

// Border consumes v and returns v with a red border of the given width.
// The generic ShapeStyle consumer machinery matches Foreground; the width
// rides in the float class after the indirect style pointer.
func (v *View) Border(width float64) (*View, error) {
	if v == nil || v.app == nil || v.value == nil {
		return nil, errors.New("swiftui: invalid view")
	}
	color, err := v.color(1, 0, 0, 1)
	if err != nil {
		return nil, err
	}
	defer color.Destroy()
	shape, err := v.app.rt.ProtocolBySymbol(s1ProtocolShapeStyle)
	if err != nil {
		return nil, err
	}
	colorType, err := v.app.rt.TypeByMangledName(s1TypeColor)
	if err != nil {
		return nil, err
	}
	colorWitness, ok := colorType.Conformance(shape)
	if !ok {
		return nil, errors.New("Color does not conform to ShapeStyle")
	}
	return v.modify("border", s1ModifierBorder, map[string]uintptr{
		"style-metadata": colorType.Pointer(),
		"style-witness":  colorWitness,
	}, swiftcall.Int(uintptr(color.Pointer())), swiftcall.Float(math.Float64bits(width)))
}

// AspectRatio consumes v and returns v constrained to the given aspect ratio.
// The optional CGFloat rides as an integer-register payload plus a zero nil
// tag; ContentMode is a raw frozen-enum byte (0 fit, 1 fill).
func (v *View) AspectRatio(ratio float64, fill bool) (*View, error) {
	mode := uintptr(0)
	if fill {
		mode = 1
	}
	return v.modify("aspectRatio", s1ModifierAspect, nil,
		swiftcall.Int(uintptr(math.Float64bits(ratio))),
		swiftcall.Int(0),
		swiftcall.Int(mode))
}

func (v *View) color(red, green, blue, opacity float64) (*swiftruntime.ManagedValue, error) {
	if v == nil || v.app == nil || v.value == nil {
		return nil, errors.New("swiftui: invalid view")
	}
	colorType, err := v.app.rt.TypeByMangledName(s1TypeColor)
	if err != nil {
		return nil, err
	}
	spaceType, err := v.app.rt.TypeByMangledName(s1TypeRGBColorSpace)
	if err != nil {
		return nil, err
	}
	space, err := swiftruntime.NewManagedValue(spaceType)
	if err != nil {
		return nil, err
	}
	space.SetInitialized() // Frozen sRGB enum, tag zero.
	defer space.Destroy()
	r, err := v.app.executeS1(s1ColorInit, 0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(space.Pointer())), swiftcall.Float(math.Float64bits(red)), swiftcall.Float(math.Float64bits(green)), swiftcall.Float(math.Float64bits(blue)), swiftcall.Float(math.Float64bits(opacity))}, nil)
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

func (v *View) modify(name string, spec s1CallSpec, extraHidden map[string]uintptr, args ...swiftcall.Arg) (*View, error) {
	if v == nil || v.app == nil || v.value == nil {
		return nil, errors.New("swiftui: invalid view")
	}
	a := v.app
	view, err := a.rt.ProtocolBySymbol(s1ProtocolView)
	if err != nil {
		return nil, err
	}
	any, err := a.rt.TypeByMangledName(s1TypeAnyView)
	if err != nil {
		return nil, err
	}
	anyWitness, ok := any.Conformance(view)
	if !ok {
		return nil, errors.New("AnyView does not conform to View")
	}
	desc, err := a.rt.Symbol(spec.Descriptor)
	if err != nil {
		return nil, err
	}
	hidden := map[string]uintptr{
		"receiver-metadata": any.Pointer(),
		"receiver-witness":  anyWitness,
	}
	for name, value := range extraHidden {
		hidden[name] = value
	}
	ordered, err := s1Hidden(spec, hidden)
	if err != nil {
		return nil, err
	}
	typ, err := a.rt.OpaqueType(desc, ordered, 0)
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
	if _, err := a.executeS1(spec, uintptr(v.pointer()), uintptr(result.Pointer()), args, hidden); err != nil {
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
	v.app.removeView(v)
	v.value = nil
	return value.Destroy()
}

func (v *View) pointer() unsafe.Pointer { return v.value.Pointer() }
