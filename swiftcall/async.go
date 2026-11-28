package swiftcall

import (
	"errors"
	"fmt"
)

// AsyncFunction holds a decoded Swift async entry point and the task-allocator
// frame size its caller must allocate before entering it.
//
// Both fields are read from the async function pointer symbol (ending in Tu or
// TjTu) exported beside an async declaration using [ReadAsyncFunction]. The
// entry address is image-relative and ContextSize depends on optimization
// level and callee layout.
type AsyncFunction struct {
	// Entry is the direct entry point decoded from the async function
	// pointer's signed 32-bit self-relative offset.
	Entry uintptr
	// ContextSize is the byte size of the async frame the caller must allocate
	// from the task allocator before branching to Entry.
	ContextSize uint32
}

// An AsyncRuntime holds the Swift concurrency entry points an async call
// needs. They are supplied by the caller rather than resolved here so that
// this package keeps no library handle of its own; swiftruntime.Concurrency
// fills one in.
type AsyncRuntime struct {
	TaskCreate        uintptr // swift_task_create
	TaskEnqueueGlobal uintptr // swift_task_enqueueGlobal
	TaskAlloc         uintptr // swift_task_alloc
	TaskDealloc       uintptr // swift_task_dealloc
	TaskCancel        uintptr // swift_task_cancel
}

// Validate reports whether every entry point resolved.
func (r *AsyncRuntime) Validate() error {
	if r == nil {
		return errors.New("swiftcall: nil async runtime")
	}
	for _, f := range []struct {
		name string
		p    uintptr
	}{
		{"swift_task_create", r.TaskCreate},
		{"swift_task_enqueueGlobal", r.TaskEnqueueGlobal},
		{"swift_task_alloc", r.TaskAlloc},
		{"swift_task_dealloc", r.TaskDealloc},
		{"swift_task_cancel", r.TaskCancel},
	} {
		if f.p == 0 {
			return fmt.Errorf("swiftcall: async runtime entry point %s did not resolve", f.name)
		}
	}
	return nil
}

// AsyncResultKind describes how an async Swift callee returns its result.
type AsyncResultKind uint8

const (
	// AsyncResultNone is a callee returning Void.
	AsyncResultNone AsyncResultKind = iota
	// AsyncResultInt is a single integer or pointer word delivered in x0 to
	// the resume funclet.
	AsyncResultInt
	// AsyncResultIndirect is a value written into a caller-owned buffer whose
	// address travels in x0 as a leading argument (shifting all declared
	// arguments up one register). On resume, [AsyncOutcome.Value] is left zero
	// and the initialized value resides in the caller's buffer if the call did
	// not throw.
	AsyncResultIndirect
)

// AsyncMaxArgs is the maximum number of integer/pointer register arguments
// (x0..x7) supported by [AsyncPlan]. For [AsyncResultIndirect], x0 holds the
// result buffer so at most AsyncMaxArgs-1 declared arguments are accepted.
const AsyncMaxArgs = 8

// AsyncPlan describes the ABI shape of a low-level darwin/arm64 async call.
type AsyncPlan struct {
	// Symbol is the callee's mangled name, used in diagnostics.
	Symbol string
	// Args is the number of declared integer or pointer arguments (excluding
	// any indirect result buffer in x0 and any receiver in x20).
	Args int
	// Result is the return-value convention.
	Result AsyncResultKind
	// Throws reports whether the callee is declared with untyped throws.
	// On darwin/arm64, a throwing async callee returns its +1 error box in x20
	// on resume; a non-throwing callee never writes x20.
	Throws bool
	// Self reports whether the callee expects a borrowed receiver in x20 at
	// entry. (x20 carries the receiver at entry and any thrown error on resume.)
	// Neither [AsyncPlan.StartWith] nor Swift's async call path retains self,
	// so the caller must keep the receiver alive until [AsyncCall.Wait] returns.
	Self bool
}

// Validate reports whether p describes a supported async call shape.
func (p AsyncPlan) Validate() error {
	if p.Args < 0 || p.Args > AsyncMaxArgs {
		return fmt.Errorf("swiftcall: async call %s takes %d arguments; only %d integer registers are measured, and the ninth argument's stack slot was read from disassembly and never run", p.Symbol, p.Args, AsyncMaxArgs)
	}
	switch p.Result {
	case AsyncResultNone, AsyncResultInt:
	case AsyncResultIndirect:
		// The buffer consumes x0, so a declaration with eight ordinary
		// arguments and an indirect result already needs the outgoing
		// stack slot this package refuses.
		if p.Args+1 > AsyncMaxArgs {
			return fmt.Errorf("swiftcall: async call %s takes %d arguments and an indirect result, which needs %d registers; the indirect result consumes x0 and only %d are measured", p.Symbol, p.Args, p.Args+1, AsyncMaxArgs)
		}
	default:
		return fmt.Errorf("swiftcall: async call %s has an unmeasured result kind %d", p.Symbol, p.Result)
	}
	return nil
}

// AsyncOutcome holds the values delivered by the async resume funclet.
type AsyncOutcome struct {
	// Value is x0 on resume. It is populated only when the plan declares
	// [AsyncResultInt] and the callee did not throw.
	Value uintptr
	// Err is x20 on resume: a +1 Swift error box owned by the caller (release
	// with swift_errorRelease). It is zero when the callee did not throw and
	// is read only when the plan declares Throws.
	Err uintptr
}
