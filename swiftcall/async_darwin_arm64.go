//go:build darwin && arm64

package swiftcall

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/internal/dl"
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

// asyncContextHeaderSize is the two-word {Parent, ResumeParent} header every
// async context begins with. A callee whose async function pointer declares
// less than this does not describe a frame the ABI can use.
const asyncContextHeaderSize = 16

// asyncMaxContextSize bounds what is accepted from an async function pointer.
const asyncMaxContextSize = 1 << 16

// rawPointer converts an ABI pointer word to an unsafe.Pointer without pointer
// arithmetic from nil, which -race's checkptr rejects for Go heap addresses.
func rawPointer(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

// ReadAsyncFunction decodes the Swift async function pointer at afp: a signed
// 32-bit self-relative entry offset followed by the uint32 expected context
// size. It returns an error if afp is zero, the offset is zero, or the context
// size is smaller than the 16-byte header or implausibly large.
func ReadAsyncFunction(afp uintptr) (AsyncFunction, error) {
	if afp == 0 {
		return AsyncFunction{}, errors.New("swiftcall: async function pointer is nil")
	}
	rel := *(*int32)(rawPointer(afp))
	size := *(*uint32)(rawPointer(afp + 4))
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

// AsyncCall represents a single Swift async task started by [AsyncPlan.Start]
// or [AsyncPlan.StartWith].
//
// The lifecycle has three explicit steps: Start creates the task and
// initializes its context, [AsyncCall.Enqueue] schedules it onto Swift's
// global executor, and [AsyncCall.Wait] blocks the calling goroutine until the
// resume funclet completes. Separating creation from enqueue allows cancelling
// a task before it starts running.
//
// Call [AsyncCall.Release] on every exit path (including calls that were never
// enqueued) to remove the call from the process-wide completion registry.
// The zero value is not usable.
type AsyncCall struct {
	plan     AsyncPlan
	rt       *AsyncRuntime
	task     uintptr
	ctx      uintptr
	token    uintptr
	done     chan struct{}
	outcome  AsyncOutcome
	delivers atomic.Uint32

	// mu serializes Enqueue, Cancel, and Release transitions on c.task so an
	// un-enqueued task is released by swift_release at most once and never
	// concurrently with swift_task_enqueueGlobal or swift_task_cancel.
	mu       sync.Mutex
	enqueued atomic.Bool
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

// AsyncCallsLive reports how many [AsyncCall] values currently hold an entry
// in the process-wide completion registry.
func AsyncCallsLive() int {
	asyncCalls.Lock()
	defer asyncCalls.Unlock()
	return len(asyncCalls.m)
}

// AsyncDoubleCompletions reports how many times an already-completed
// [AsyncCall] received a second completion delivery.
func AsyncDoubleCompletions() uint64 { return asyncDoubleCompletions.Load() }

// AsyncOrphanCompletions reports how many completions arrived for an
// [AsyncCall] that had already been released.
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

	asyncSwiftReleaseOnce sync.Once
	asyncSwiftReleaseFn   uintptr
)

func asyncSwiftRelease() uintptr {
	asyncSwiftReleaseOnce.Do(func() {
		if fn, err := dl.Dlsym(dl.RTLD_DEFAULT, "swift_release"); err == nil && fn != 0 {
			asyncSwiftReleaseFn = fn
			return
		}
		if h, err := dl.Dlopen("/usr/lib/swift/libswiftCore.dylib", dl.RTLD_LAZY); err == nil && h != 0 {
			if fn, err := dl.Dlsym(h, "swift_release"); err == nil && fn != 0 {
				asyncSwiftReleaseFn = fn
			}
		}
	})
	return asyncSwiftReleaseFn
}

func asyncEntryTrampolinePC() uintptr
func asyncResumeTrampolinePC() uintptr

func asyncInit(rt *AsyncRuntime) error {
	asyncInitOnce.Do(func() {
		asyncEntryAddr = asyncEntryTrampolinePC()
		asyncResumeAddr = asyncResumeTrampolinePC()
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

// Start creates a Swift task for fn with no receiver and no indirect result
// buffer. It is shorthand for [AsyncPlan.StartWith] with self=0 and result=0.
// Call [AsyncCall.Enqueue] to schedule the task and [AsyncCall.Release] on
// every exit path.
func (p AsyncPlan) Start(rt *AsyncRuntime, fn AsyncFunction, args []uintptr) (*AsyncCall, error) {
	return p.StartWith(rt, fn, 0, 0, args)
}

// StartWith creates a Swift task for fn with an optional borrowed receiver in
// x20 (self, required iff p.Self is true) and an optional indirect result
// buffer in x0 ahead of args (result, required iff p.Result is
// [AsyncResultIndirect]).
//
// Any receiver or result buffer must remain valid, pinned, and unmoved until
// [AsyncCall.Wait] returns; result must point to writable memory of at least
// the result type's value-witness size and alignment. Call [AsyncCall.Enqueue]
// to schedule the task and [AsyncCall.Release] on every exit path.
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

	put := func(off uintptr, v uintptr) { *(*uintptr)(rawPointer(ctx + off)) = v }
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
// runtime chooses, which is never the caller's. Enqueue may be called at most
// once; calling it again, after completion, or after [AsyncCall.Release]
// returns an error without re-enqueuing the Swift task.
func (c *AsyncCall) Enqueue() error {
	if c == nil {
		return errors.New("swiftcall: nil async call")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.released.Load() {
		return fmt.Errorf("swiftcall: async call %s has already been released", c.plan.Symbol)
	}
	select {
	case <-c.done:
		return fmt.Errorf("swiftcall: async call %s has already completed", c.plan.Symbol)
	default:
	}
	if c.task == 0 {
		return fmt.Errorf("swiftcall: async call %s has no task to enqueue", c.plan.Symbol)
	}
	if c.enqueued.Swap(true) {
		return fmt.Errorf("swiftcall: async call %s has already been enqueued", c.plan.Symbol)
	}
	var a [7]uintptr
	a[0] = c.task
	if _, _, _, _, err := Call(c.rt.TaskEnqueueGlobal, 0, &a, 1); err != nil {
		return fmt.Errorf("swiftcall: async call %s: swift_task_enqueueGlobal: %w", c.plan.Symbol, err)
	}
	return nil
}

// Cancel marks the task cancelled via swift_task_cancel. Cancellation in Swift
// is cooperative: a cancelled call still runs to completion and [AsyncCall.Wait]
// still returns. Any withTaskCancellationHandler registered by the callee
// executes synchronously on the calling thread.
//
// Cancel returns an error if the task has already completed, because cancelling
// a completed task could touch memory the Swift runtime has reclaimed. Because
// low-level [AsyncCall] does not synchronize Cancel against in-flight task
// completion, callers should call Cancel only before [AsyncCall.Enqueue] (for
// synchronized mid-flight cancellation, use [github.com/tmc/swiftgo/swiftasync]).
func (c *AsyncCall) Cancel() error {
	if c == nil {
		return errors.New("swiftcall: nil async call")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.released.Load() {
		return fmt.Errorf("swiftcall: async call %s has already been released", c.plan.Symbol)
	}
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

// Release gives up the registry entry and, if the task was never enqueued,
// releases the unscheduled Swift AsyncTask via swift_release. It is idempotent
// and is owed on every path out of Start, including a call that was cancelled
// and one that was never enqueued.
func (c *AsyncCall) Release() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.released.Swap(true) {
		c.mu.Unlock()
		return
	}
	var unEnqueuedTask uintptr
	if !c.enqueued.Load() && c.task != 0 {
		unEnqueuedTask = c.task
		c.task = 0
	}
	c.mu.Unlock()

	asyncCalls.Lock()
	delete(asyncCalls.m, c.token)
	asyncCalls.Unlock()

	if unEnqueuedTask != 0 {
		if rel := asyncSwiftRelease(); rel != 0 {
			var a [7]uintptr
			a[0] = unEnqueuedTask
			_, _, _, _, _ = Call(rel, 0, &a, 1)
		}
	}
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
	if c.plan.Throws {
		c.outcome.Err = errBox
	}
	if c.plan.Result == AsyncResultInt && c.outcome.Err == 0 {
		c.outcome.Value = value
	}
	close(c.done)
	return 0
}
