package swiftgo

import (
	"fmt"
	"slices"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

// A BoundPlan pairs a validated [swiftcall.Plan] with its resolved symbol
// address in a specific [Library].
//
// The zero value is closed and not usable; obtain one from [Library.Bind].
// BoundPlan methods are safe for concurrent use and check the owning [Library]'s
// generation before entering Swift.
type BoundPlan struct {
	lib  *Library
	gen  uint64
	plan swiftcall.Plan
	fn   uintptr
}

func clonePlan(p swiftcall.Plan) swiftcall.Plan {
	p.Args = slices.Clone(p.Args)
	p.Hidden = slices.Clone(p.Hidden)
	if p.ErrorSlot != nil {
		slot := *p.ErrorSlot
		p.ErrorSlot = &slot
	}
	return p
}

func (bp *BoundPlan) checkOpen() error {
	if bp == nil || bp.lib == nil || bp.gen == 0 || bp.lib.gen.Load() != bp.gen {
		return ErrClosed
	}
	return nil
}

// Plan returns a copy of the bound [swiftcall.Plan].
func (bp *BoundPlan) Plan() swiftcall.Plan {
	if bp == nil {
		return swiftcall.Plan{}
	}
	return clonePlan(bp.plan)
}

// Symbol returns the mangled symbol name of bp, or "" for a nil or zero
// BoundPlan.
func (bp *BoundPlan) Symbol() string {
	if bp == nil {
		return ""
	}
	return bp.plan.Symbol
}

// Library returns the [Library] that bp is bound to, or nil for a nil or zero
// BoundPlan.
func (bp *BoundPlan) Library() *Library {
	if bp == nil {
		return nil
	}
	return bp.lib
}

// Addr returns the resolved symbol address if the owning [Library] is still
// open, or [ErrClosed] otherwise.
func (bp *BoundPlan) Addr() (uintptr, error) {
	if err := bp.checkOpen(); err != nil {
		return 0, err
	}
	return bp.fn, nil
}

// Execute invokes bp if its owning [Library] is still open, returning
// [ErrClosed] otherwise.
//
// If the plan uses untyped throws (ThrowKind is [swiftcall.ThrowUntyped], or
// [swiftcall.ThrowNone] with Throws set) and Swift returns an error box in x21,
// Execute extracts the error as a [*swiftruntime.SwiftError], releases the
// Swift error object with swift_errorRelease, and returns a non-nil error.
//
// For [swiftcall.ThrowTypedDirect], Execute returns the raw [swiftcall.Result]
// directly (with Result.Err == 1 and the concrete error in R1..R4 when Swift
// threw), without calling ExtractError. [swiftcall.ThrowTypedIndirect] is
// rejected by [swiftcall.Plan.Execute].
func (bp *BoundPlan) Execute(self, resultPtr uintptr, args []swiftcall.Arg, hidden ...uintptr) (swiftcall.Result, error) {
	if err := bp.checkOpen(); err != nil {
		return swiftcall.Result{}, err
	}
	return bp.executeUnchecked(self, resultPtr, args, hidden...)
}

// ExecuteOn borrows recv for bp's owning [Library] and invokes bp with recv's
// storage pointer in x20. The bound plan must declare [swiftcall.SelfPointer].
//
// ExecuteOn returns [ErrClosed] if bp, its owning [Library], or recv is closed,
// and [ErrForeignLibrary] if recv belongs to a different [Library]. No Swift
// code runs when any of those checks fail.
func (bp *BoundPlan) ExecuteOn(recv *Value, resultPtr uintptr, args []swiftcall.Arg, hidden ...uintptr) (swiftcall.Result, error) {
	if err := bp.checkOpen(); err != nil {
		return swiftcall.Result{}, err
	}
	if bp.plan.Self != swiftcall.SelfPointer {
		return swiftcall.Result{}, fmt.Errorf("swiftgo: plan %s does not accept a self pointer", bp.plan.Symbol)
	}
	var res swiftcall.Result
	err := recv.BorrowFor(bp.lib, func(ptr unsafe.Pointer) error {
		if err := bp.checkOpen(); err != nil {
			return err
		}
		var callErr error
		res, callErr = bp.executeUnchecked(uintptr(ptr), resultPtr, args, hidden...)
		return callErr
	})
	if err != nil {
		return swiftcall.Result{}, err
	}
	return res, nil
}

func (bp *BoundPlan) executeUnchecked(self, resultPtr uintptr, args []swiftcall.Arg, hidden ...uintptr) (swiftcall.Result, error) {
	res, err := bp.plan.Execute(bp.fn, self, resultPtr, args, hidden...)
	if err != nil {
		return swiftcall.Result{}, err
	}
	isUntypedThrow := bp.plan.ThrowKind == swiftcall.ThrowUntyped ||
		(bp.plan.ThrowKind == swiftcall.ThrowNone && bp.plan.Throws)
	if isUntypedThrow && res.Err != 0 {
		swiftErr := swiftruntime.ExtractError(res.Err)
		bp.lib.rt.ErrorRelease(res.Err)
		return swiftcall.Result{}, fmt.Errorf("%s: %w", bp.plan.Symbol, swiftErr)
	}
	return res, nil
}
