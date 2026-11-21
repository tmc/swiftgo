//go:build darwin && arm64

package swiftcall

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"
)

var activeCoroutines atomic.Int64

// CoroutinesLive reports the number of suspended yield_once coroutines that
// have not yet been resumed or aborted.
func CoroutinesLive() int {
	return int(activeCoroutines.Load())
}

// Coroutine represents a suspended Swift yield_once coroutine (_read or
// _modify, mangled vr/vM/ir/iM) begun through [BeginCoroutine] or
// [Plan.BeginCoroutine].
//
// The 32-byte coroutine buffer stays pinned at a fixed address for the entire
// lifetime of the suspension. Every suspended Coroutine must be completed by
// calling either [Coroutine.Resume] or [Coroutine.Abort] exactly once; failing
// to do so leaks any heap coroutine frame allocated by swift_coroFrameAlloc,
// leaves any dynamic exclusivity access open, and skips post-yield cleanup.
//
// The zero value is not usable; obtain one from [BeginCoroutine] or
// [Plan.BeginCoroutine].
type Coroutine struct {
	// buf is the 32-byte, 8-byte-aligned scratch buffer passed in x0 to both
	// the begin function and the resume funclet.
	buf [CoroutineBufferSize / 8]uintptr

	// Immutable after Begin returns.
	resumeFn uintptr
	yielded  uintptr
	result   Result

	mu     sync.Mutex
	pinner runtime.Pinner
	done   bool
}

// Yielded returns the x1 register returned by the coroutine begin function.
//
// For _modify (vM/iM) coroutines this is the mutable address of the yielded
// storage. For _read (vr/ir) coroutines it is the borrowed address for an
// indirect/resilient yield, or the first word of a direct integer/pointer
// yield. For multi-word or floating-point _read yields, inspect [Coroutine.Result].
func (c *Coroutine) Yielded() uintptr {
	if c == nil {
		return 0
	}
	return c.yielded
}

// YieldedPointer returns [Coroutine.Yielded] as an unsafe.Pointer for
// coroutines that yield an address (_modify and indirect/resilient _read).
//
// Callers must only call YieldedPointer when the coroutine yields a valid
// address (never when a direct _read yields an integer scalar in x1). The
// yielded pointer may address either Swift-owned storage or caller-pinned Go
// storage and remains valid only until [Coroutine.Resume] or [Coroutine.Abort]
// returns.
//
//go:nocheckptr
func (c *Coroutine) YieldedPointer() unsafe.Pointer {
	if c == nil || c.yielded == 0 {
		return nil
	}
	return unsafe.Add(nil, c.yielded)
}

// Result returns the full register snapshot captured when the coroutine
// yielded: R1 is the resume funclet pointer (x0), R2..R4 are x1..x3, and
// F[0..3] are v0..v3.
func (c *Coroutine) Result() Result {
	if c == nil {
		return Result{}
	}
	return c.result
}

// ResumeFunc returns the continuation funclet pointer returned in x0 by the
// coroutine begin function.
func (c *Coroutine) ResumeFunc() uintptr {
	if c == nil {
		return 0
	}
	return c.resumeFn
}

// Active reports whether c is still suspended and awaiting [Coroutine.Resume]
// or [Coroutine.Abort].
func (c *Coroutine) Active() bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return !c.done && c.resumeFn != 0
}

// Resume completes the suspended coroutine normally by calling its continuation
// funclet with (buffer, isAbort=0). It commits post-yield mutations and runs
// normal cleanup, then unpins the coroutine buffer.
//
// Calling Resume or Abort a second time returns [ErrCoroutineFinished] without
// re-entering Swift.
func (c *Coroutine) Resume() error {
	return c.finish(false)
}

// Abort unwinds the suspended coroutine by calling its continuation funclet
// with (buffer, isAbort=1). It runs unwind/defer cleanup without committing
// normal post-yield completion, then unpins the coroutine buffer.
//
// Calling Resume or Abort a second time returns [ErrCoroutineFinished] without
// re-entering Swift.
func (c *Coroutine) Abort() error {
	return c.finish(true)
}

func (c *Coroutine) finish(abort bool) error {
	if c == nil {
		return ErrCoroutineFinished
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.done || c.resumeFn == 0 {
		return ErrCoroutineFinished
	}
	c.done = true
	var regs [maxArguments]uintptr
	regs[0] = uintptr(unsafe.Pointer(&c.buf[0]))
	if abort {
		regs[1] = 1
	}
	_, _, _, _, err := Call(c.resumeFn, 0, &regs, 2)
	c.pinner.Unpin()
	activeCoroutines.Add(-1)
	runtime.KeepAlive(c)
	return err
}

// BeginCoroutine starts a Swift yield_once coroutine (_read or _modify) at fn
// with self in x20 and explicit arguments args.
//
// The 32-byte coroutine buffer is allocated inside the returned [Coroutine],
// pinned for the lifetime of the suspension, and passed in x0 ahead of args
// (so the first integer argument in args occupies x1, matching Swift's
// yield_once ABI on darwin/arm64).
//
// Any Go memory addressed by self or args must remain pinned and alive by the
// caller until [Coroutine.Resume] or [Coroutine.Abort] returns, because the
// coroutine may retain pointers into self or yielded storage across the
// suspension.
func BeginCoroutine(fn, self uintptr, args []Arg) (*Coroutine, error) {
	if fn == 0 {
		return nil, errors.New("nil Swift target")
	}
	co := &Coroutine{}
	co.pinner.Pin(&co.buf[0])
	bufPtr := uintptr(unsafe.Pointer(&co.buf[0]))

	fullArgs := make([]Arg, 1+len(args))
	fullArgs[0] = Int(bufPtr)
	copy(fullArgs[1:], args)

	res, err := Invoke(fn, self, 0, fullArgs)
	if err != nil {
		co.pinner.Unpin()
		return nil, err
	}
	if res.R1 == 0 {
		co.pinner.Unpin()
		return nil, ErrCoroutineNilResume
	}
	co.resumeFn = res.R1
	co.yielded = res.R2
	co.result = res
	activeCoroutines.Add(1)
	return co, nil
}

// BeginCoroutine validates p and starts the yield_once coroutine it describes.
//
// p must have Coroutine set to true, with explicit and hidden arguments placed
// without occupying x0 (which BeginCoroutine populates with the pinned 32-byte
// coroutine buffer). The caller must keep any Go memory addressed by self,
// args, or hidden pinned and alive until [Coroutine.Resume] or
// [Coroutine.Abort] returns.
func (p Plan) BeginCoroutine(fn, self uintptr, args []Arg, hidden ...uintptr) (*Coroutine, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	if !p.Coroutine {
		return nil, fmt.Errorf("plan %s: not a coroutine plan", p.Symbol)
	}
	c := new(callArgs)
	stackBuf, err := populateCallArgs(c, p, fn, self, 0, 0, args, hidden)
	if err != nil {
		return nil, err
	}
	co := &Coroutine{}
	co.pinner.Pin(&co.buf[0])
	c.a[0] = uintptr(unsafe.Pointer(&co.buf[0]))
	do(c, stackBuf)
	if c.r1 == 0 {
		co.pinner.Unpin()
		return nil, ErrCoroutineNilResume
	}
	co.resumeFn = c.r1
	co.yielded = c.r2
	co.result = Result{R1: c.r1, R2: c.r2, R3: c.r3, R4: c.r4, F: c.fr}
	activeCoroutines.Add(1)
	return co, nil
}
