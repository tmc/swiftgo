//go:build darwin && arm64

package swiftasync

import (
	"errors"
	"fmt"
	"math"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/swiftcall"
)

const (
	asyncContextHeaderSize = 16

	asyncCtxParent      = 0
	asyncCtxResume      = 8
	asyncCtxCalleeEntry = 16
	asyncCtxCalleeSize  = 24
	asyncCtxCalleeCtx   = 32
	asyncCtxToken       = 40
	asyncCtxArgs        = 48
	asyncCtxSelf        = 112
	asyncCtxFloatArgs   = 128
	asyncCtxTotal       = 192
)

type asyncOutcome struct {
	Words  [MaxResultWords]uintptr
	Floats [MaxResultFloats]float64
	Err    uintptr
}

type asyncTask struct {
	plan     Plan
	rt       *swiftcall.AsyncRuntime
	task     uintptr
	ctx      uintptr
	token    uintptr
	done     chan struct{}
	outcome  asyncOutcome
	delivers atomic.Uint32
	released atomic.Bool

	// cancelMu serializes swift_task_cancel against asyncDeliver marking the
	// task completed. Because asyncDeliver runs inside asyncResumeTrampoline
	// strictly before ResumeParent (completeTaskAndRelease), holding cancelMu
	// across swift_task_cancel guarantees the AsyncTask* cannot be reclaimed
	// by Swift while swift_task_cancel is executing.
	cancelMu  sync.Mutex
	completed bool
	cancelled bool
}

var asyncCalls struct {
	sync.Mutex
	next uintptr
	m    map[uintptr]*asyncTask
}

var (
	asyncDoubleCompletions atomic.Uint64
	asyncOrphanCompletions atomic.Uint64

	asyncTaskAllocFn   uintptr
	asyncTaskDeallocFn uintptr
	asyncDeliverFn     uintptr
	asyncResumeAddr    uintptr
	asyncEntryAddr     uintptr
	asyncEntryPointer  [2]uint32

	asyncInitOnce sync.Once
	asyncInitErr  error
)

func asyncEntryTrampolinePC() uintptr
func asyncResumeTrampolinePC() uintptr

// rawPointer converts an ABI pointer word to an unsafe.Pointer without pointer
// arithmetic from nil, which -race's checkptr rejects for Go heap addresses.
func rawPointer(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

func asyncInit(rt *swiftcall.AsyncRuntime) error {
	asyncInitOnce.Do(func() {
		asyncEntryAddr = asyncEntryTrampolinePC()
		asyncResumeAddr = asyncResumeTrampolinePC()
		asyncDeliverFn = purego.NewCallback(asyncDeliver)
		asyncTaskAllocFn = rt.TaskAlloc
		asyncTaskDeallocFn = rt.TaskDealloc

		afp := uintptr(unsafe.Pointer(&asyncEntryPointer[0]))
		delta := int64(asyncEntryAddr) - int64(afp)
		if delta < -(1<<31) || delta > (1<<31)-1 {
			asyncInitErr = fmt.Errorf("swiftasync: async entry is %d bytes from its function pointer, past 32-bit self-relative reach", delta)
			return
		}
		asyncEntryPointer[0] = uint32(int32(delta))
		asyncEntryPointer[1] = asyncCtxTotal
		asyncCalls.m = make(map[uintptr]*asyncTask)
	})
	if asyncInitErr != nil {
		return asyncInitErr
	}
	if asyncTaskAllocFn != rt.TaskAlloc || asyncTaskDeallocFn != rt.TaskDealloc {
		return errors.New("swiftasync: a second Swift concurrency runtime was supplied; async funclets bind one swift_task_alloc and swift_task_dealloc for the life of the process")
	}
	return nil
}

func startTask(rt *swiftcall.AsyncRuntime, p Plan, fn Function, self, resultBuf, errBuf uintptr, intArgs []uintptr, floatArgs []float64) (*asyncTask, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	hasSelf := p.Self || p.ValueSelf
	if hasSelf && self == 0 {
		return nil, fmt.Errorf("swiftasync: %s: plan declares a receiver in x20 and was given none", p.Symbol)
	}
	if !hasSelf && self != 0 {
		return nil, fmt.Errorf("swiftasync: %s: plan declares no receiver and was given %#x", p.Symbol, self)
	}
	if p.Result == ResultIndirect && resultBuf == 0 {
		return nil, fmt.Errorf("swiftasync: %s: plan returns indirectly and was given no result buffer", p.Symbol)
	}
	if p.Result != ResultIndirect && resultBuf != 0 {
		return nil, fmt.Errorf("swiftasync: %s: plan does not return indirectly and was given a result buffer", p.Symbol)
	}
	if p.TypedError == TypedErrorIndirect && errBuf == 0 {
		return nil, fmt.Errorf("swiftasync: %s: plan uses TypedErrorIndirect and was given no error buffer", p.Symbol)
	}
	if p.TypedError != TypedErrorIndirect && errBuf != 0 {
		return nil, fmt.Errorf("swiftasync: %s: plan does not use TypedErrorIndirect and was given an error buffer", p.Symbol)
	}
	if len(intArgs) != p.Args {
		return nil, fmt.Errorf("swiftasync: %s: got %d integer arguments, plan declares %d", p.Symbol, len(intArgs), p.Args)
	}
	if len(floatArgs) != p.FloatArgs {
		return nil, fmt.Errorf("swiftasync: %s: got %d float arguments, plan declares %d", p.Symbol, len(floatArgs), p.FloatArgs)
	}
	if fn.Entry == 0 {
		return nil, fmt.Errorf("swiftasync: %s: function has zero entry point", p.Symbol)
	}
	if fn.ContextSize < asyncContextHeaderSize {
		return nil, fmt.Errorf("swiftasync: %s: context size %d is smaller than %d-byte header", p.Symbol, fn.ContextSize, asyncContextHeaderSize)
	}
	if err := rt.Validate(); err != nil {
		return nil, fmt.Errorf("swiftasync: %w", err)
	}
	if err := asyncInit(rt); err != nil {
		return nil, err
	}

	c := &asyncTask{plan: p, rt: rt, done: make(chan struct{})}

	asyncCalls.Lock()
	asyncCalls.next++
	c.token = asyncCalls.next
	asyncCalls.m[c.token] = c
	asyncCalls.Unlock()

	var a [7]uintptr
	a[0] = 0 // flags
	a[1] = 0 // options
	a[2] = 0 // futureResultType
	a[3] = uintptr(unsafe.Pointer(&asyncEntryPointer[0]))
	a[4] = 0 // closureContext
	task, ctx, _, _, err := swiftcall.Call(rt.TaskCreate, 0, &a, 5)
	if err != nil {
		c.release()
		return nil, fmt.Errorf("swiftasync: %s: swift_task_create: %w", p.Symbol, err)
	}
	if task == 0 || ctx == 0 {
		c.release()
		return nil, fmt.Errorf("swiftasync: %s: swift_task_create returned task=%#x context=%#x", p.Symbol, task, ctx)
	}
	c.task, c.ctx = task, ctx

	put := func(off, v uintptr) { *(*uintptr)(rawPointer(ctx + off)) = v }
	put(asyncCtxCalleeEntry, fn.Entry)
	put(asyncCtxCalleeSize, uintptr(fn.ContextSize))
	put(asyncCtxCalleeCtx, 0)
	put(asyncCtxToken, c.token)
	put(asyncCtxSelf, self)

	var regs [MaxArgs]uintptr
	nregs := 0
	if p.Result == ResultIndirect {
		regs[nregs] = resultBuf
		nregs++
	}
	nregs += copy(regs[nregs:], intArgs)
	if p.TypedError == TypedErrorIndirect {
		regs[nregs] = errBuf
		nregs++
	}
	for i := 0; i < MaxArgs; i++ {
		var v uintptr
		if i < nregs {
			v = regs[i]
		}
		put(asyncCtxArgs+uintptr(i)*8, v)
	}
	for i := 0; i < MaxFloatArgs; i++ {
		var bits uint64
		if i < len(floatArgs) {
			bits = math.Float64bits(floatArgs[i])
		}
		*(*uint64)(rawPointer(ctx + asyncCtxFloatArgs + uintptr(i)*8)) = bits
	}
	return c, nil
}

// cancel delivers cooperative swift_task_cancel to c.task at most once and
// strictly before asyncDeliver returns to Swift's task completion funclet.
// It is safe to call both before enqueue and concurrently while in flight.
func (c *asyncTask) cancel() error {
	c.cancelMu.Lock()
	defer c.cancelMu.Unlock()
	if c.completed || c.cancelled {
		return nil
	}
	if c.task == 0 {
		return fmt.Errorf("swiftasync: %s: no task to cancel", c.plan.Symbol)
	}
	c.cancelled = true
	var a [7]uintptr
	a[0] = c.task
	if _, _, _, _, err := swiftcall.Call(c.rt.TaskCancel, 0, &a, 1); err != nil {
		return fmt.Errorf("swiftasync: %s: swift_task_cancel: %w", c.plan.Symbol, err)
	}
	return nil
}

func (c *asyncTask) enqueue() error {
	if c.task == 0 {
		return fmt.Errorf("swiftasync: %s: no task to enqueue", c.plan.Symbol)
	}
	var a [7]uintptr
	a[0] = c.task
	if _, _, _, _, err := swiftcall.Call(c.rt.TaskEnqueueGlobal, 0, &a, 1); err != nil {
		return fmt.Errorf("swiftasync: %s: swift_task_enqueueGlobal: %w", c.plan.Symbol, err)
	}
	return nil
}

func (c *asyncTask) wait() asyncOutcome {
	<-c.done
	return c.outcome
}

func (c *asyncTask) release() {
	if c.released.Swap(true) {
		return
	}
	asyncCalls.Lock()
	delete(asyncCalls.m, c.token)
	asyncCalls.Unlock()
}

// asyncDeliver runs on the Swift executor thread inside asyncResumeTrampoline.
// framePtr points to [9]uint64 on the trampoline stack: x0..x3, d0..d3, x20.
// It must not panic and must copy all needed words before returning.
func asyncDeliver(token, framePtr uintptr) uintptr {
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

	frame := *(*[9]uint64)(rawPointer(framePtr))
	if c.plan.Throws || c.plan.TypedError != TypedErrorNone {
		c.outcome.Err = uintptr(frame[8])
	}
	// On the thrown path, untyped throws and indirect typed throws leave
	// x0..x3 and d0..d3 undefined. Direct typed throws deliver the concrete
	// error value in x0..x3 / d0..d3 with x20 = 1.
	if c.outcome.Err != 0 {
		if c.plan.TypedError == TypedErrorDirect {
			for i := 0; i < MaxResultWords; i++ {
				c.outcome.Words[i] = uintptr(frame[i])
			}
			for i := 0; i < MaxResultFloats; i++ {
				c.outcome.Floats[i] = math.Float64frombits(frame[4+i])
			}
		}
	} else {
		switch c.plan.Result {
		case ResultWord:
			c.outcome.Words[0] = uintptr(frame[0])
		case ResultString:
			c.outcome.Words[0] = uintptr(frame[0])
			c.outcome.Words[1] = uintptr(frame[1])
		case ResultDirect:
			for i := 0; i < c.plan.ResultWords; i++ {
				c.outcome.Words[i] = uintptr(frame[i])
			}
			for i := 0; i < c.plan.ResultFloats; i++ {
				c.outcome.Floats[i] = math.Float64frombits(frame[4+i])
			}
		}
	}

	// Mark completed under cancelMu before returning to asyncResumeTrampoline
	// so any concurrent swift_task_cancel either finishes while the AsyncTask
	// is still live or observes completed == true and skips cancellation.
	c.cancelMu.Lock()
	c.completed = true
	c.cancelMu.Unlock()

	close(c.done)
	return 0
}
