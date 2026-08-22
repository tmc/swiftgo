//go:build darwin && arm64

package swiftui

import (
	"errors"
	"fmt"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

func vstackCopyTrampoline()

var vstackCopyTrampolineAddr uintptr

func init() {
	fn := vstackCopyTrampoline
	vstackCopyTrampolineAddr = **(**uintptr)(unsafe.Pointer(&fn))
}

func vstackCopyCallbackAddress() uintptr {
	return vstackCopyTrampolineAddr
}

type vstackCopyState struct {
	source *swiftruntime.ManagedValue
	called int
	err    error
}

// SwiftUI.TupleView<(SwiftUI.AnyView, SwiftUI.ForEach<[Swift.Int], Swift.Int, SwiftUI.AnyView>)>
// mixedTupleForEachMangled is the keyed shape returned by forEachValue.
// Its layout is checked below from the runtime value witnesses.
const mixedTupleForEachMangled = "7SwiftUI9TupleViewVyAA03AnyD0V_AA7ForEachVySaySiGSiAEGtG"

// vstackCopies holds the state a VStack copy callback needs, keyed by the
// context handed to Swift. Unlike App's registries it is package-level and
// unguarded, which is deliberate but rests on an assumption that has not been
// measured. In detail:
//
// The entry is written, used, and removed inside a single frame: the write is
// at :193, the deferred delete at :194, and the swiftcall.Invoke that makes
// Swift call back is at :195. vstackCopy (:220) reads the map from inside the
// purego callback installed in vstack_copy_export_darwin_arm64.go.
//
// No lock is held because SwiftUI's VStack initializer is BELIEVED to invoke
// the copy callback synchronously, on the calling thread, before Invoke
// returns — so the read at :221 cannot overlap the write at :193 or the delete
// at :194, and there is only ever one frame in flight per context.
//
// That synchronicity is UNPROVEN. It was read off the control flow above, not
// measured: no witness records which thread the copy callback arrives on, or
// whether it can arrive after Invoke has returned. A witness is owed before
// anyone relies on this. What would falsify it: any off-thread arrival of the
// copy callback, or any arrival outside the Invoke at :195 — either makes this
// map a "fatal error: concurrent map writes" waiting to happen, exactly like
// the App registries before they were guarded.
//
// Do not "fix" this by taking a lock around the Invoke at :195. Holding a lock
// across a call into Swift is the deadlock this package's App.mu is documented
// to avoid; the real fix is the call-plan migration that reworks these sites.
var vstackCopies = map[uintptr]*vstackCopyState{}

// vstackCopyForTest is an isolated re-entry canary. It is deliberately not a
// View API: it checks that a generic VStack initializer can call Go to
// copy-initialize its indirect result through swiftcall.
func (a *App) vstackCopyForTest(child *View) (*View, error) {
	if child == nil || child.app != a || child.value == nil {
		return nil, errors.New("swiftui: invalid VStack child")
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
	return a.vstackValueCopyForTest(child.value, any, anyWitness, child.Close)
}

func (a *App) vstackForEachCopyForTest(value *forEachValue) (*View, error) {
	if value == nil || value.value == nil {
		return nil, errors.New("swiftui: nil ForEach value")
	}
	return a.vstackValueCopyForTest(value.value, value.typ, value.witness, value.value.Destroy)
}

// vstackMixedForEachCopyForTest measures the smallest counter-shaped
// container: one erased static child plus one concrete ForEach child.
func (a *App) vstackMixedForEachCopyForTest(static *View, value *forEachValue) (*View, error) {
	root, err := a.vstackMixedForEachCopyRawForTest(static, value)
	if err != nil {
		return nil, err
	}
	return a.erase(root.value, root.typ, root.witness)
}

func (a *App) vstackMixedForEachCopyRawForTest(static *View, value *forEachValue) (*forEachValue, error) {
	if static == nil || static.app != a || static.value == nil || value == nil || value.value == nil {
		return nil, errors.New("swiftui: invalid mixed VStack copy children")
	}
	view, err := a.rt.ProtocolBySymbol("$s7SwiftUI4ViewMp")
	if err != nil {
		return nil, err
	}
	tuple, err := a.rt.TypeByMangledName(mixedTupleForEachMangled)
	if err != nil {
		return nil, fmt.Errorf("mixed TupleView metadata: %w", err)
	}
	tupleWitness, ok := tuple.Conformance(view)
	if !ok {
		return nil, errors.New("mixed TupleView does not conform to View")
	}
	any, err := a.rt.TypeByMangledName("7SwiftUI7AnyViewV")
	if err != nil {
		return nil, err
	}
	anyLayout, forEachLayout, tupleLayout := any.Layout(), value.typ.Layout(), tuple.Layout()
	if anyLayout.Stride == 0 || forEachLayout.Stride == 0 || tupleLayout.Stride != anyLayout.Stride+forEachLayout.Stride {
		return nil, fmt.Errorf("mixed TupleView layout = %d, want %d", tupleLayout.Stride, anyLayout.Stride+forEachLayout.Stride)
	}
	pair, err := swiftruntime.NewManagedValue(tuple)
	if err != nil {
		return nil, err
	}
	if err := any.Copy(pair.Pointer(), static.pointer()); err != nil {
		_ = pair.Destroy()
		return nil, err
	}
	if err := value.typ.Copy(unsafe.Add(pair.Pointer(), anyLayout.Stride), value.value.Pointer()); err != nil {
		pair.SetInitialized()
		_ = pair.Destroy()
		return nil, err
	}
	pair.SetInitialized()
	if err := static.Close(); err != nil {
		_ = pair.Destroy()
		return nil, err
	}
	value.value.Discard()
	return a.vstackValueCopyRawForTest(pair, tuple, tupleWitness, pair.Destroy)
}

func (a *App) vstackValueCopyForTest(source *swiftruntime.ManagedValue, content swiftruntime.Type, contentWitness uintptr, release func() error) (*View, error) {
	value, err := a.vstackValueCopyRawForTest(source, content, contentWitness, release)
	if err != nil {
		return nil, err
	}
	return a.erase(value.value, value.typ, value.witness)
}

func (a *App) vstackValueCopyRawForTest(source *swiftruntime.ManagedValue, content swiftruntime.Type, contentWitness uintptr, release func() error) (*forEachValue, error) {
	if source == nil || release == nil {
		return nil, errors.New("swiftui: nil VStack copy source")
	}
	view, err := a.rt.ProtocolBySymbol("$s7SwiftUI4ViewMp")
	if err != nil {
		return nil, err
	}
	stackType, err := a.vstackType(content, contentWitness)
	if err != nil {
		return nil, err
	}
	stackWitness, ok := stackType.Conformance(view)
	if !ok {
		return nil, errors.New("VStack does not conform to View")
	}
	center, err := a.rt.Symbol("$s7SwiftUI19HorizontalAlignmentV6centerACvgZ")
	if err != nil {
		return nil, err
	}
	c, err := swiftcall.Invoke(center, 0, 0, nil)
	if err != nil {
		return nil, err
	}
	init, err := a.rt.Symbol("$s7SwiftUI6VStackV9alignment7spacing7contentACyxGAA19HorizontalAlignmentV_12CoreGraphics7CGFloatVSgxyXEtcfC")
	if err != nil {
		return nil, err
	}
	stack, err := swiftruntime.NewManagedValue(stackType)
	if err != nil {
		return nil, err
	}
	context := uintptr(source.Pointer())
	state := &vstackCopyState{source: source}
	vstackCopies[context] = state
	defer delete(vstackCopies, context)
	_, err = swiftcall.Invoke(init, 0, uintptr(stack.Pointer()), []swiftcall.Arg{
		swiftcall.Int(c.R1), swiftcall.Int(0), swiftcall.Int(1),
		swiftcall.Int(vstackCopyCallbackAddress()), swiftcall.Int(context),
		swiftcall.Int(content.Pointer()), swiftcall.Int(contentWitness),
	})
	if err != nil {
		_ = stack.Destroy()
		return nil, fmt.Errorf("VStack copy canary init: %w", err)
	}
	if state.err != nil {
		_ = stack.Destroy()
		return nil, state.err
	}
	if state.called != 1 {
		_ = stack.Destroy()
		return nil, fmt.Errorf("VStack copy canary callback calls = %d, want 1", state.called)
	}
	stack.SetInitialized()
	if err := release(); err != nil {
		_ = stack.Destroy()
		return nil, err
	}
	return &forEachValue{value: stack, typ: stackType, witness: stackWitness}, nil
}

func vstackCopy(context uintptr, dst unsafe.Pointer) {
	state := vstackCopies[context]
	if state == nil {
		return
	}
	state.called++
	if state.called != 1 {
		state.err = fmt.Errorf("VStack copy canary callback calls = %d, want 1", state.called)
		return
	}
	state.err = state.source.Type().Copy(dst, state.source.Pointer())
}
