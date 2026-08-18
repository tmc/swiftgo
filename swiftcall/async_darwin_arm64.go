//go:build darwin && arm64

package swiftcall

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
)

// An AsyncFunction is a Swift async entry point together with the size of the
// frame its caller owes it.
//
// Both fields come from the async function pointer the compiler exports beside
// every async declaration: the symbol with Tu appended. Neither is derivable
// from the declaration. The entry is a self-relative pointer, so the same
// declaration in a different image has a different one, and the size varies
// per callee — 16, 48, 80 and 112 all occur in this project's own fixture, and
// the same declaration compiled at -O and at -Onone gives two different sizes.
// A binding that hardcodes either is wrong for every callee but one.
type AsyncFunction struct {
	// Entry is the direct entry point, resolved from the async function
	// pointer's self-relative first word.
	Entry uintptr
	// ContextSize is the frame the caller must allocate from the task
	// allocator before branching to Entry.
	ContextSize uint32
}

// asyncContextHeaderSize is the two-word {Parent, ResumeParent} header every
// async context begins with. A callee whose async function pointer declares
// less than this does not describe a frame the ABI can use.
const asyncContextHeaderSize = 16

// asyncMaxContextSize bounds what is believed from an image. The largest
// measured on darwin/arm64 is 176 bytes; a value far above that means the word
// read was not an ExpectedContextSize.
const asyncMaxContextSize = 1 << 16

// ReadAsyncFunction decodes the async function pointer at afp.
//
// The layout is measured, not documented: word 0 is a signed 32-bit
// self-relative pointer to the direct entry and word 1 is the expected context
// size. Verified for all five of this project's async fixtures by resolving
// the direct symbol with dlsym and comparing.
func ReadAsyncFunction(afp uintptr) (AsyncFunction, error) {
	if afp == 0 {
		return AsyncFunction{}, errors.New("swiftcall: async function pointer is nil")
	}
	rel := *(*int32)(unsafe.Pointer(afp))
	size := *(*uint32)(unsafe.Pointer(afp + 4))
	if rel == 0 {
		return AsyncFunction{}, errors.New("swiftcall: async function pointer has a zero relative entry")
	}
	if size < asyncContextHeaderSize {
		return AsyncFunction{}, fmt.Errorf("swiftcall: async context size %d is smaller than the %d-byte header", size, asyncContextHeaderSize)
	}
	if size > asyncMaxContextSize {
		return AsyncFunction{}, fmt.Errorf("swiftcall: async context size %d is implausible; the word read is probably not an ExpectedContextSize", size)
	}
	return AsyncFunction{Entry: uintptr(int64(afp) + int64(rel)), ContextSize: size}, nil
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

// An AsyncResultKind is the shape of an async callee's result.
type AsyncResultKind uint8

const (
	// AsyncResultNone is a callee returning Void.
	AsyncResultNone AsyncResultKind = iota
	// AsyncResultInt is a single integer or pointer word, delivered in x0
	// to the resume funclet.
	AsyncResultInt
	// AsyncResultIndirect is a value the callee writes into a buffer the
	// CALLER owns, whose address it receives in x0 as a LEADING argument.
	//
	// It is x0 and not the x8 of the synchronous path, so every formal
	// parameter shifts up one register. Measured under controlled
	// variation and run: a poisoned buffer passed as the leading argument
	// comes back holding exactly the value the callee computed, at three
	// different addresses, while a decoy buffer passed in a register the
	// callee does not declare is untouched every time; and swiftcall's own
	// entry trampoline never writes x8, so a callee that returned through
	// x8 would have left the poison intact.
	//
	// Nothing about the result arrives in the resume funclet. x0 there is
	// not the value — on the thrown path it held a text-segment address at
	// -O and 1 at -Onone — so a plan with this result kind reports no
	// [AsyncOutcome.Value] at all and the buffer is the only answer.
	AsyncResultIndirect
)

// AsyncMaxArgs is the number of arguments an async call accepts.
//
// It is eight, not more. The ninth argument goes on the outgoing stack; that
// placement was read out of the compiler's disassembly and never run, so it is
// refused by name rather than attempted.
const AsyncMaxArgs = 8

// An AsyncPlan is the measured shape of one async call.
//
// The shape is deliberately narrow. Every refusal below names something this
// project measured the ABI of but never drove to completion, or never measured
// at all; a plan that accepted them would be guessing.
type AsyncPlan struct {
	// Symbol is the callee's mangled name, carried for diagnostics.
	Symbol string
	// Args is how many integer or pointer arguments the callee takes.
	Args int
	// Result is the result shape.
	Result AsyncResultKind
	// Throws is whether the callee is declared throws. The error register
	// of an async callee is x20, not the x21 a synchronous throwing callee
	// uses, and x20 is defined only for a callee declared throws: a
	// non-throwing callee never writes it, so a plan that read it
	// unconditionally would report a fabricated error out of whatever the
	// register happened to hold.
	Throws bool
	// Self is whether the callee takes a receiver in x20 at ENTRY.
	//
	// x20 is the same register the error comes back in, and the two are
	// not a conflict: they are different phases of one call. Measured on
	// this project's fixture, a final class's async method begins
	// "mov x8, x20; str x8, [x22, #0x48]" — the receiver arrives in x20
	// and is spilled into the callee's own async context before the first
	// suspension, and the resume funclet reloads it from there. So a
	// binding writes x20 before the branch and reads x20 after the resume,
	// and must never treat one as the other.
	//
	// The receiver is BORROWED for the whole call and nobody on the path
	// retains it: measured, a module that defines and calls an async
	// instance method imports no swift_retain at all. The caller's own
	// reference is the entire lifetime guarantee and it must span the
	// completion, not the enqueue. [AsyncPlan.StartWith] does not take
	// that reference — it cannot, having no runtime of its own — so the
	// caller owes it.
	Self bool
}

// Validate reports whether the plan is a shape this package measured.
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

// An AsyncOutcome is what the resume funclet delivered.
type AsyncOutcome struct {
	// Value is x0 on resume. It is meaningful only for a call whose plan
	// says AsyncResultInt and which did not throw: on the thrown path x0
	// held a text-segment address at -O and 1 at -Onone for the same
	// declaration, so it is not a value to report.
	Value uintptr
	// Err is x20 on resume, the thrown error box, owned at +1 by the
	// caller. It is zero when the call did not throw, and is read only for
	// a plan that says Throws.
	Err uintptr
}

// An AsyncCall is one in-flight async call.
//
// The lifecycle is three explicit steps, because the runtime's own is:
// [AsyncPlan.Start] creates the task and fills in its initial context,
// [AsyncCall.Enqueue] hands it to the executor, and [AsyncCall.Wait] blocks
// the calling goroutine until the resume funclet delivers. Separating create
// from enqueue is what makes a cancellation delivered before the first
// suspension expressible at all.
//
// [AsyncCall.Release] gives up the registry entry the resume funclet finds the
// call through. It is owed on every path out, including a call that was never
// enqueued.
type AsyncCall struct {
	plan     AsyncPlan
	rt       *AsyncRuntime
	task     uintptr
	ctx      uintptr
	token    uintptr
	done     chan struct{}
	outcome  AsyncOutcome
	delivers atomic.Uint32
	released atomic.Bool
}

// Offsets into the initial context swiftcall owns. The first two words are the
// ABI's; the rest are this package's own bookkeeping, which is why the async
// function pointer at ·asyncEntryPointer declares a frame large enough for
// them.
const (
	asyncCtxParent      = 0
	asyncCtxResume      = 8
	asyncCtxCalleeEntry = 16
	asyncCtxCalleeSize  = 24
	asyncCtxCalleeCtx   = 32
	asyncCtxToken       = 40
	asyncCtxArgs        = 48
	// asyncCtxSelf holds the receiver the entry funclet puts in x20. It is
	// written for every call, zero where the callee declares no receiver:
	// x20 is callee-saved, so a funclet that left the previous call's
	// value there would hand the next callee a stale receiver, and a
	// register this package writes on every path is one it can reason
	// about.
	asyncCtxSelf  = 112
	asyncCtxTotal = 128
)

var asyncCalls struct {
	sync.Mutex
	next uintptr
	m    map[uintptr]*AsyncCall
}

// asyncDoubleCompletions counts deliveries into a call that was already
// complete. It is zero in a correct program: a task completes once. A double
// resume of a Swift continuation is a segfault with no diagnostic at all, so
// counting it here is the difference between a named failure and a dead
// process.
var asyncDoubleCompletions atomic.Uint64

// asyncOrphanCompletions counts deliveries whose token names no live call:
// a resume that arrived after the call was released.
var asyncOrphanCompletions atomic.Uint64

// AsyncCallsLive is how many async calls hold a registry entry. A program that
// releases what it starts leaves this at zero, which is what the shutdown gate
// reads.
func AsyncCallsLive() int {
	asyncCalls.Lock()
	defer asyncCalls.Unlock()
	return len(asyncCalls.m)
}

// AsyncDoubleCompletions is how many times a completed call was completed
// again.
func AsyncDoubleCompletions() uint64 { return asyncDoubleCompletions.Load() }

// AsyncOrphanCompletions is how many completions arrived for a released call.
func AsyncOrphanCompletions() uint64 { return asyncOrphanCompletions.Load() }

// The globals the two funclets read. They are set once, from the first
// runtime a call is started with, and a later call with different entry points
// is refused rather than silently calling the first library's.
var (
	asyncTaskAllocFn   uintptr
	asyncTaskDeallocFn uintptr
	asyncDeliverFn     uintptr
	asyncResumeAddr    uintptr
	asyncEntryAddr     uintptr

	// asyncEntryPointer is this package's own async function pointer: a
	// self-relative pointer to asyncEntryTrampoline and the size of the
	// initial context the runtime must allocate for it. It is a package
	// global rather than a heap allocation so that its address is stable
	// and within the 32-bit self-relative reach of Go text.
	asyncEntryPointer [2]uint32

	asyncInitOnce sync.Once
	asyncInitErr  error
)

func asyncEntryTrampoline()
func asyncResumeTrampoline()

func asyncInit(rt *AsyncRuntime) error {
	asyncInitOnce.Do(func() {
		e := asyncEntryTrampoline
		asyncEntryAddr = **(**uintptr)(unsafe.Pointer(&e))
		r := asyncResumeTrampoline
		asyncResumeAddr = **(**uintptr)(unsafe.Pointer(&r))
		asyncDeliverFn = purego.NewCallback(asyncDeliver)
		asyncTaskAllocFn = rt.TaskAlloc
		asyncTaskDeallocFn = rt.TaskDealloc

		// The self-relative entry. A relative pointer is 32-bit signed,
		// so this is checked rather than assumed: if Go's data and text
		// were ever more than 2GB apart the truncation would be a
		// branch to nowhere.
		afp := uintptr(unsafe.Pointer(&asyncEntryPointer[0]))
		delta := int64(asyncEntryAddr) - int64(afp)
		if delta < -(1<<31) || delta > (1<<31)-1 {
			asyncInitErr = fmt.Errorf("swiftcall: async entry is %d bytes from its function pointer, past the 32-bit self-relative reach", delta)
			return
		}
		asyncEntryPointer[0] = uint32(int32(delta))
		asyncEntryPointer[1] = asyncCtxTotal
		asyncCalls.m = make(map[uintptr]*AsyncCall)
	})
	if asyncInitErr != nil {
		return asyncInitErr
	}
	if asyncTaskAllocFn != rt.TaskAlloc || asyncTaskDeallocFn != rt.TaskDealloc {
		return errors.New("swiftcall: a second Swift concurrency runtime was supplied; the async funclets bind one swift_task_alloc and swift_task_dealloc for the life of the process")
	}
	return nil
}

// Start creates the task for one call of fn and fills in its initial context.
// The task is not scheduled; call [AsyncCall.Enqueue].
//
// args are the callee's integer or pointer arguments, in declaration order.
// The caller owes [AsyncCall.Release] on every path out.
//
// It is [AsyncPlan.StartWith] with no receiver and no result buffer, which is
// the whole of A1's shape.
func (p AsyncPlan) Start(rt *AsyncRuntime, fn AsyncFunction, args []uintptr) (*AsyncCall, error) {
	return p.StartWith(rt, fn, 0, 0, args)
}

// StartWith creates the task for one call of fn with the two placements that
// are not ordinary arguments: self, which travels in x20 at entry, and result,
// the buffer an indirect result is written through, which travels in x0 ahead
// of every declared argument.
//
// Each is required exactly when the plan says the callee takes it, and refused
// otherwise. A zero self for a callee that reads one is a null receiver
// dereferenced after the suspension; a buffer passed to a callee that returns
// in registers is a value silently ignored.
//
// The buffer must be at least the result type's value witness Size, and must
// stay alive and unmoved until the completion arrives — it is written by the
// callee, on a thread the runtime chose, after this function has returned.
// Measured: the compiler's own caller takes it from swift_task_alloc at
// roundUp(Size, 16), and the ABI contract at the callee is only "a pointer to
// writable memory of at least Size bytes, suitably aligned" — a malloc'd
// buffer is written correctly and is never freed by the callee. This package
// does not allocate it, because a Go binding cannot call swift_task_alloc from
// outside the task.
func (p AsyncPlan) StartWith(rt *AsyncRuntime, fn AsyncFunction, self, result uintptr, args []uintptr) (*AsyncCall, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	if p.Self && self == 0 {
		return nil, fmt.Errorf("swiftcall: async call %s declares a receiver in x20 and was given none", p.Symbol)
	}
	if !p.Self && self != 0 {
		return nil, fmt.Errorf("swiftcall: async call %s was given a receiver and declares none; x20 is the error register on resume and this package will not write it speculatively", p.Symbol)
	}
	if p.Result == AsyncResultIndirect && result == 0 {
		return nil, fmt.Errorf("swiftcall: async call %s returns indirectly and was given no result buffer", p.Symbol)
	}
	if p.Result != AsyncResultIndirect && result != 0 {
		return nil, fmt.Errorf("swiftcall: async call %s was given a result buffer and does not return indirectly", p.Symbol)
	}
	if err := rt.Validate(); err != nil {
		return nil, err
	}
	if len(args) != p.Args {
		return nil, fmt.Errorf("swiftcall: async call %s got %d arguments, plan says %d", p.Symbol, len(args), p.Args)
	}
	if fn.Entry == 0 {
		return nil, fmt.Errorf("swiftcall: async call %s has no entry point", p.Symbol)
	}
	if fn.ContextSize < asyncContextHeaderSize {
		return nil, fmt.Errorf("swiftcall: async call %s declares a %d-byte context, smaller than the %d-byte header", p.Symbol, fn.ContextSize, asyncContextHeaderSize)
	}
	if err := asyncInit(rt); err != nil {
		return nil, err
	}

	c := &AsyncCall{plan: p, rt: rt, done: make(chan struct{})}

	asyncCalls.Lock()
	asyncCalls.next++
	c.token = asyncCalls.next
	asyncCalls.m[c.token] = c
	asyncCalls.Unlock()

	// swift_task_create(flags, options, futureResultType, closureEntry,
	// closureContext). closureEntry is this package's async function
	// pointer, from which the runtime reads both the entry and the size of
	// the initial context it allocates. futureResultType is nil: the
	// result is delivered by the resume funclet, not through a future, so
	// the task needs no future fragment and nothing has to be a Swift
	// HeapObject.
	var a [7]uintptr
	a[0] = 0 // flags
	a[1] = 0 // options
	a[2] = 0 // futureResultType
	a[3] = uintptr(unsafe.Pointer(&asyncEntryPointer[0]))
	a[4] = 0 // closureContext
	task, ctx, _, _, err := Call(rt.TaskCreate, 0, &a, 5)
	if err != nil {
		c.Release()
		return nil, fmt.Errorf("swiftcall: async call %s: swift_task_create: %w", p.Symbol, err)
	}
	if task == 0 || ctx == 0 {
		c.Release()
		return nil, fmt.Errorf("swiftcall: async call %s: swift_task_create returned task=%#x context=%#x", p.Symbol, task, ctx)
	}
	c.task, c.ctx = task, ctx

	put := func(off uintptr, v uintptr) { *(*uintptr)(unsafe.Pointer(ctx + off)) = v }
	put(asyncCtxCalleeEntry, fn.Entry)
	put(asyncCtxCalleeSize, uintptr(fn.ContextSize))
	put(asyncCtxCalleeCtx, 0)
	put(asyncCtxToken, c.token)
	put(asyncCtxSelf, self)
	// The register vector, composed here rather than in the funclet: for
	// an indirect result the buffer is x0 and every declared argument
	// shifts up one, which is a property of the plan and not of the
	// trampoline.
	regs := args
	if p.Result == AsyncResultIndirect {
		regs = append([]uintptr{result}, args...)
	}
	for i := 0; i < AsyncMaxArgs; i++ {
		var v uintptr
		if i < len(regs) {
			v = regs[i]
		}
		put(asyncCtxArgs+uintptr(i)*8, v)
	}
	return c, nil
}

// Enqueue hands the task to the global executor. The call runs on a thread the
// runtime chooses, which is never the caller's.
func (c *AsyncCall) Enqueue() error {
	if c.task == 0 {
		return fmt.Errorf("swiftcall: async call %s has no task to enqueue", c.plan.Symbol)
	}
	var a [7]uintptr
	a[0] = c.task
	if _, _, _, _, err := Call(c.rt.TaskEnqueueGlobal, 0, &a, 1); err != nil {
		return fmt.Errorf("swiftcall: async call %s: swift_task_enqueueGlobal: %w", c.plan.Symbol, err)
	}
	return nil
}

// Cancel marks the task cancelled. Cancellation in Swift is cooperative: it
// never severs the completion, so a cancelled call still completes and Wait
// still returns. A callee that does not look at Task.isCancelled answers
// exactly as it would have.
//
// Cancelling runs Swift on the calling thread: a withTaskCancellationHandler
// handler installed by the callee executes synchronously inside this call.
//
// A call that has already completed is refused rather than cancelled. The
// lifetime of an AsyncTask across its own completion is unmeasured, and a
// swift_task_cancel that lands after the runtime has reclaimed the task writes
// a cancellation bit into whatever now occupies that address. This refusal is
// not a substitute for ordering: it closes the window it can see, and the
// window between the last check and the runtime's own completion it cannot.
// The safe arrangement, and the only one this package's generated bindings
// use, is to cancel before [AsyncCall.Enqueue].
func (c *AsyncCall) Cancel() error {
	if c.task == 0 {
		return fmt.Errorf("swiftcall: async call %s has no task to cancel", c.plan.Symbol)
	}
	select {
	case <-c.done:
		return fmt.Errorf("swiftcall: async call %s has already completed; cancelling it would use a task the runtime may have reclaimed", c.plan.Symbol)
	default:
	}
	var a [7]uintptr
	a[0] = c.task
	if _, _, _, _, err := Call(c.rt.TaskCancel, 0, &a, 1); err != nil {
		return fmt.Errorf("swiftcall: async call %s: swift_task_cancel: %w", c.plan.Symbol, err)
	}
	return nil
}

// Done is closed when the resume funclet has delivered.
func (c *AsyncCall) Done() <-chan struct{} { return c.done }

// Wait blocks the calling goroutine until the call completes and returns what
// the resume funclet delivered. It does not block a thread: the goroutine
// parks on a channel and the delivering thread is one the Go scheduler never
// sees.
func (c *AsyncCall) Wait() AsyncOutcome {
	<-c.done
	return c.Outcome()
}

// Outcome is what was delivered, or the zero outcome if nothing has been.
// A caller that reads it without waiting reads zero, which is a wrong answer
// rather than a race: the field is written once, before Done is closed.
func (c *AsyncCall) Outcome() AsyncOutcome {
	select {
	case <-c.done:
		return c.outcome
	default:
		return AsyncOutcome{}
	}
}

// Release gives up the registry entry. It is idempotent and is owed on every
// path out of Start, including a call that was cancelled and one that was
// never enqueued.
func (c *AsyncCall) Release() {
	if c.released.Swap(true) {
		return
	}
	asyncCalls.Lock()
	delete(asyncCalls.m, c.token)
	asyncCalls.Unlock()
}

// asyncDeliver is the Go end of the resume funclet. It runs on whatever thread
// the executor resumed the task on, which is a thread this program did not
// create; nothing has to be registered with the Go runtime for that, the same
// way swiftclosure's escaping callbacks arrive on foreign threads.
//
// It must not panic. It returns into a Swift async funclet, which no Go
// recovery can unwind.
func asyncDeliver(token, value, errBox uintptr) uintptr {
	asyncCalls.Lock()
	c := asyncCalls.m[token]
	asyncCalls.Unlock()
	if c == nil {
		asyncOrphanCompletions.Add(1)
		return 0
	}
	if c.delivers.Add(1) != 1 {
		asyncDoubleCompletions.Add(1)
		return 0
	}
	if c.plan.Result == AsyncResultInt {
		c.outcome.Value = value
	}
	if c.plan.Throws {
		c.outcome.Err = errBox
	}
	close(c.done)
	return 0
}
