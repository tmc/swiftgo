//go:build darwin && arm64

package swiftasync

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
	"github.com/tmc/swiftgo/swiftstring"
)

// ReadFunction decodes a Swift async function pointer (a direct Tu symbol or an
// actor dispatch thunk TjTu symbol) at afp.
func ReadFunction(afp uintptr) (Function, error) {
	fn, err := swiftcall.ReadAsyncFunction(afp)
	if err != nil {
		return Function{}, fmt.Errorf("swiftasync: %w", err)
	}
	return Function{Entry: fn.Entry, ContextSize: fn.ContextSize}, nil
}

// CallsLive reports how many async calls currently hold a process-wide resume
// registry entry. A cleanly shut down program leaves this at zero.
func CallsLive() int {
	asyncCalls.Lock()
	defer asyncCalls.Unlock()
	return len(asyncCalls.m)
}

// DoubleCompletions reports how many times an already-completed call received
// a second completion delivery.
func DoubleCompletions() uint64 { return asyncDoubleCompletions.Load() }

// OrphanCompletions reports how many completions arrived for a released call.
func OrphanCompletions() uint64 { return asyncOrphanCompletions.Load() }

// RuntimeStats returns a snapshot of the process-wide async registry counters.
func RuntimeStats() Stats {
	return Stats{
		Live:              CallsLive(),
		DoubleCompletions: DoubleCompletions(),
		OrphanCompletions: OrphanCompletions(),
	}
}

// Runtime drives Swift async calls using libswiftCore and libswift_Concurrency.
// It owns no executor hook and never donates Go threads to Swift's global
// executor. Its methods are safe for concurrent use.
//
// The zero value is not usable; call [Open] or [New].
type Runtime struct {
	rt      *swiftruntime.Runtime
	conc    *swiftruntime.Concurrency
	ownsRT  bool
	asyncRT *swiftcall.AsyncRuntime

	mu      sync.Mutex
	closed  bool
	active  int
	drained chan struct{}
}

// Open loads the system libswiftCore and libswift_Concurrency runtimes and
// returns a ready-to-use Runtime. Call [Runtime.Close] or [Runtime.Shutdown]
// when finished.
func Open() (*Runtime, error) {
	rt, err := swiftruntime.Open()
	if err != nil {
		return nil, fmt.Errorf("swiftasync: open runtime: %w", err)
	}
	conc, err := swiftruntime.OpenConcurrency()
	if err != nil {
		rt.Close()
		return nil, fmt.Errorf("swiftasync: open concurrency: %w", err)
	}
	r, err := New(rt, conc)
	if err != nil {
		conc.Close()
		rt.Close()
		return nil, err
	}
	r.ownsRT = true
	return r, nil
}

// New constructs a Runtime from caller-owned [swiftruntime.Runtime] and
// [swiftruntime.Concurrency] handles. [Runtime.Close] and [Runtime.Shutdown]
// drain in-flight calls without closing the caller's swiftruntime.Runtime or
// swiftruntime.Concurrency.
func New(rt *swiftruntime.Runtime, conc *swiftruntime.Concurrency) (*Runtime, error) {
	if rt == nil {
		return nil, errors.New("swiftasync: nil swiftruntime.Runtime")
	}
	if conc == nil {
		return nil, errors.New("swiftasync: nil swiftruntime.Concurrency")
	}
	asyncRT := &swiftcall.AsyncRuntime{
		TaskCreate:        conc.TaskCreate(),
		TaskEnqueueGlobal: conc.TaskEnqueueGlobal(),
		TaskAlloc:         conc.TaskAlloc(),
		TaskDealloc:       conc.TaskDealloc(),
		TaskCancel:        conc.TaskCancel(),
	}
	if err := asyncRT.Validate(); err != nil {
		return nil, fmt.Errorf("swiftasync: %w", err)
	}
	return &Runtime{
		rt:      rt,
		conc:    conc,
		asyncRT: asyncRT,
	}, nil
}

// Lookup resolves afpSymbol in the runtime's loaded images and decodes it as a
// [Function]. afpSymbol may be a direct async function pointer (ending in Tu)
// or an actor dispatch thunk async function pointer (ending in TjTu).
func (r *Runtime) Lookup(afpSymbol string) (Function, error) {
	if r == nil || r.rt == nil {
		return Function{}, fmt.Errorf("swiftasync: nil Runtime: %w", ErrClosed)
	}
	addr, err := r.rt.Symbol(afpSymbol)
	if err != nil {
		return Function{}, fmt.Errorf("swiftasync: lookup %s: %w", afpSymbol, err)
	}
	return ReadFunction(addr)
}

// Active reports how many async calls started through r are currently in flight.
func (r *Runtime) Active() int {
	if r == nil {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.active
}

func (r *Runtime) closeOwned() error {
	var err1, err2 error
	if r.conc != nil {
		err1 = r.conc.Close()
	}
	if r.rt != nil {
		err2 = r.rt.Close()
	}
	return errors.Join(err1, err2)
}

// Shutdown rejects any new calls on r (returning [ErrClosed]) and waits until
// every in-flight call started through r has completed and released its
// registry entry, or until ctx expires. Once drained, it closes the
// [swiftruntime.Runtime] and [swiftruntime.Concurrency] handles if [Open]
// created them. Shutdown returns [ErrNilContext] if ctx is nil and is safe to
// call multiple times or on a nil receiver.
func (r *Runtime) Shutdown(ctx context.Context) error {
	if r == nil {
		return nil
	}
	if ctx == nil {
		return ErrNilContext
	}
	r.mu.Lock()
	r.closed = true
	if r.active == 0 {
		ownsRT := r.ownsRT
		r.ownsRT = false
		r.mu.Unlock()
		if ownsRT {
			return r.closeOwned()
		}
		return nil
	}
	if r.drained == nil {
		r.drained = make(chan struct{})
	}
	ch := r.drained
	r.mu.Unlock()

	select {
	case <-ch:
		r.mu.Lock()
		ownsRT := r.ownsRT
		r.ownsRT = false
		r.mu.Unlock()
		if ownsRT {
			return r.closeOwned()
		}
		return nil
	case <-ctx.Done():
		return fmt.Errorf("swiftasync: shutdown: %w", ctx.Err())
	}
}

// Close shuts down r and waits for all in-flight calls to complete.
func (r *Runtime) Close() error {
	return r.Shutdown(context.Background())
}

// ManagedValue returns the initialized Swift error value for a
// [TypedErrorIndirect] error, or nil for a [TypedErrorDirect] error. The caller
// owns the value and must call Destroy on either the TypedError or the returned
// ManagedValue.
func (e *TypedError) ManagedValue() *swiftruntime.ManagedValue {
	if e == nil {
		return nil
	}
	mv, _ := e.value.(*swiftruntime.ManagedValue)
	return mv
}

// CallWord calls an async Swift entry point that returns a single integer or
// pointer word in x0 (p.Result must be [ResultWord]).
//
// The calling goroutine parks on a channel until Swift delivers completion; it
// does not pin an OS thread. If ctx is cancelled before enqueue or while the
// Swift task is in flight, swift_task_cancel is delivered cooperatively to the
// active task and the callee's own completion result is still returned.
//
// When p.Self is true, self must be a valid Swift class or actor reference; r
// retains self before task creation and releases it after completion. When
// p.ValueSelf is true, self must be a caller-pinned value pointer kept alive
// until CallWord returns. Returns [ErrNilContext] if ctx is nil and [ErrClosed]
// if r has been shut down.
func (r *Runtime) CallWord(ctx context.Context, p Plan, fn Function, self uintptr, args ...uintptr) (uintptr, error) {
	if p.Result != ResultWord {
		return 0, fmt.Errorf("swiftasync: CallWord requires ResultWord, plan %s has %v", p.Symbol, p.Result)
	}
	out, err := r.invoke(ctx, p, fn, self, 0, nil, args, nil)
	if err != nil {
		return 0, err
	}
	return out.Words[0], nil
}

// CallVoid calls an async Swift entry point returning Void (p.Result must be
// [ResultVoid]). See [Runtime.CallWord] for cancellation and receiver lifetime
// semantics.
func (r *Runtime) CallVoid(ctx context.Context, p Plan, fn Function, self uintptr, args ...uintptr) error {
	if p.Result != ResultVoid {
		return fmt.Errorf("swiftasync: CallVoid requires ResultVoid, plan %s has %v", p.Symbol, p.Result)
	}
	_, err := r.invoke(ctx, p, fn, self, 0, nil, args, nil)
	return err
}

// CallString calls an async Swift entry point returning a Swift.String directly
// in x0 and x1 (p.Result must be [ResultString]).
//
// On a throwing callee, x20 is checked before x0 and x1 are interpreted; if the
// callee threw, x0 and x1 are ignored, the +1 error box is extracted and
// released once, and the error is returned. On success, the +1 Swift.String is
// copied into a Go string and released via [swiftstring.String.Release].
func (r *Runtime) CallString(ctx context.Context, p Plan, fn Function, self uintptr, args ...uintptr) (string, error) {
	if p.Result != ResultString {
		return "", fmt.Errorf("swiftasync: CallString requires ResultString, plan %s has %v", p.Symbol, p.Result)
	}
	out, err := r.invoke(ctx, p, fn, self, 0, nil, args, nil)
	if err != nil {
		return "", err
	}
	s := swiftstring.String{
		CountAndFlags: uint64(out.Words[0]),
		Object:        out.Words[1],
	}
	defer s.Release()
	text, err := s.UTF8()
	if err != nil {
		return "", fmt.Errorf("swiftasync: %s: decode String: %w", p.Symbol, err)
	}
	return text, nil
}

// CallDirect calls an async Swift entry point returning zero or more direct
// register values in x0..x3 and/or d0..d3 (p.Result must be [ResultDirect]),
// optionally passing floating-point arguments in d0..d7 alongside integer
// arguments in x0..x7. Use ResultWords == 0 && ResultFloats == 0 for Void
// async entry points that accept floating-point arguments.
//
// Callers receiving owned references or Strings through CallDirect assume
// ownership of the returned words and must release them appropriately.
func (r *Runtime) CallDirect(ctx context.Context, p Plan, fn Function, self uintptr, intArgs []uintptr, floatArgs []float64) (Result, error) {
	if p.Result != ResultDirect {
		return Result{}, fmt.Errorf("swiftasync: CallDirect requires ResultDirect, plan %s has %v", p.Symbol, p.Result)
	}
	out, err := r.invoke(ctx, p, fn, self, 0, nil, intArgs, floatArgs)
	if err != nil {
		return Result{}, err
	}
	return Result{Words: out.Words, Floats: out.Floats}, nil
}

// CallIndirect calls an async Swift entry point returning an indirect value of
// type resultType (p.Result must be [ResultIndirect]).
//
// CallIndirect allocates and pins a [swiftruntime.ManagedValue] sized from
// resultType's value witness table, passes its address in x0 ahead of args, and
// waits for completion. On a throwing callee, x20 is checked before the buffer
// is exposed; if the callee threw, the uninitialized buffer is discarded
// without running resultType's destroy witness, the +1 error box is extracted
// and released once, and the error is returned. On success, the returned
// ManagedValue is marked initialized and owned by the caller, who must call
// [swiftruntime.ManagedValue.Destroy].
func (r *Runtime) CallIndirect(ctx context.Context, p Plan, fn Function, self uintptr, resultType swiftruntime.Type, args ...uintptr) (*swiftruntime.ManagedValue, error) {
	return r.CallIndirectWithFloats(ctx, p, fn, self, resultType, args, nil)
}

// CallIndirectWithFloats calls an async Swift entry point returning an indirect
// value of type resultType (p.Result must be [ResultIndirect]), passing
// floating-point arguments in d0..d7 alongside integer arguments in x1..x7
// (after the indirect result pointer in x0). See [Runtime.CallIndirect] for
// buffer ownership and error-release semantics.
func (r *Runtime) CallIndirectWithFloats(ctx context.Context, p Plan, fn Function, self uintptr, resultType swiftruntime.Type, intArgs []uintptr, floatArgs []float64) (*swiftruntime.ManagedValue, error) {
	if p.Result != ResultIndirect {
		return nil, fmt.Errorf("swiftasync: CallIndirect requires ResultIndirect, plan %s has %v", p.Symbol, p.Result)
	}
	if !resultType.Valid() {
		return nil, fmt.Errorf("swiftasync: CallIndirect %s: invalid result type", p.Symbol)
	}
	mv, err := swiftruntime.NewManagedValue(resultType)
	if err != nil {
		return nil, fmt.Errorf("swiftasync: CallIndirect %s: allocate result: %w", p.Symbol, err)
	}
	if _, err := r.invoke(ctx, p, fn, self, uintptr(mv.Pointer()), nil, intArgs, floatArgs); err != nil {
		mv.Discard()
		return nil, err
	}
	mv.SetInitialized()
	return mv, nil
}

// CallTypedError calls a Swift 6 typed-throws async entry point whose concrete
// error travels in a caller-allocated trailing buffer (p.TypedError must be
// [TypedErrorIndirect] and p.Result must not be [ResultIndirect]).
//
// On success, the uninitialized error buffer is discarded and the direct return
// words/floats (if any) are returned (for ResultString, Words[0..1] carry the
// owned +1 swiftstring.String). On a typed throw (x20 = 1), the error buffer is
// marked initialized and returned inside [*TypedError]; the caller owns the
// error value and must call [TypedError.Destroy].
func (r *Runtime) CallTypedError(ctx context.Context, p Plan, fn Function, self uintptr, errorType swiftruntime.Type, intArgs []uintptr, floatArgs []float64) (Result, error) {
	if p.TypedError != TypedErrorIndirect {
		return Result{}, fmt.Errorf("swiftasync: CallTypedError requires TypedErrorIndirect, plan %s has %v", p.Symbol, p.TypedError)
	}
	if p.Result == ResultIndirect {
		return Result{}, fmt.Errorf("swiftasync: CallTypedError %s does not accept ResultIndirect; use CallIndirectTypedError", p.Symbol)
	}
	if !errorType.Valid() {
		return Result{}, fmt.Errorf("swiftasync: CallTypedError %s: invalid error type", p.Symbol)
	}
	errMV, err := swiftruntime.NewManagedValue(errorType)
	if err != nil {
		return Result{}, fmt.Errorf("swiftasync: CallTypedError %s: allocate error buffer: %w", p.Symbol, err)
	}
	out, err := r.invoke(ctx, p, fn, self, 0, errMV, intArgs, floatArgs)
	if err != nil {
		return Result{}, err
	}
	return Result{Words: out.Words, Floats: out.Floats}, nil
}

// CallIndirectTypedError calls a Swift 6 typed-throws async entry point that
// returns both an indirect result of type resultType (in leading x0) and an
// indirect concrete error of type errorType (in the trailing integer register).
// p.Result must be [ResultIndirect] and p.TypedError must be [TypedErrorIndirect].
//
// On success, the error buffer is discarded and the initialized result
// ManagedValue is returned. On a typed throw (x20 = 1), the result buffer is
// discarded and the initialized error value is returned inside [*TypedError].
func (r *Runtime) CallIndirectTypedError(ctx context.Context, p Plan, fn Function, self uintptr, resultType, errorType swiftruntime.Type, args ...uintptr) (*swiftruntime.ManagedValue, error) {
	if p.Result != ResultIndirect {
		return nil, fmt.Errorf("swiftasync: CallIndirectTypedError requires ResultIndirect, plan %s has %v", p.Symbol, p.Result)
	}
	if p.TypedError != TypedErrorIndirect {
		return nil, fmt.Errorf("swiftasync: CallIndirectTypedError requires TypedErrorIndirect, plan %s has %v", p.Symbol, p.TypedError)
	}
	if !resultType.Valid() {
		return nil, fmt.Errorf("swiftasync: CallIndirectTypedError %s: invalid result type", p.Symbol)
	}
	if !errorType.Valid() {
		return nil, fmt.Errorf("swiftasync: CallIndirectTypedError %s: invalid error type", p.Symbol)
	}
	resMV, err := swiftruntime.NewManagedValue(resultType)
	if err != nil {
		return nil, fmt.Errorf("swiftasync: CallIndirectTypedError %s: allocate result: %w", p.Symbol, err)
	}
	errMV, err := swiftruntime.NewManagedValue(errorType)
	if err != nil {
		resMV.Discard()
		return nil, fmt.Errorf("swiftasync: CallIndirectTypedError %s: allocate error buffer: %w", p.Symbol, err)
	}
	if _, err := r.invoke(ctx, p, fn, self, uintptr(resMV.Pointer()), errMV, args, nil); err != nil {
		resMV.Discard()
		return nil, err
	}
	resMV.SetInitialized()
	return resMV, nil
}

func (r *Runtime) beginCall() error {
	if r == nil || r.rt == nil || r.asyncRT == nil {
		return fmt.Errorf("swiftasync: nil Runtime: %w", ErrClosed)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return ErrClosed
	}
	r.active++
	return nil
}

func (r *Runtime) finishCall() {
	r.mu.Lock()
	r.active--
	if r.closed && r.active == 0 && r.drained != nil {
		close(r.drained)
		r.drained = nil
	}
	r.mu.Unlock()
}

func (r *Runtime) invoke(ctx context.Context, p Plan, fn Function, self, resultBuf uintptr, errMV *swiftruntime.ManagedValue, intArgs []uintptr, floatArgs []float64) (asyncOutcome, error) {
	discardErrMV := true
	defer func() {
		if discardErrMV && errMV != nil {
			errMV.Discard()
		}
	}()

	if ctx == nil {
		return asyncOutcome{}, ErrNilContext
	}
	if err := p.Validate(); err != nil {
		return asyncOutcome{}, err
	}
	if p.TypedError == TypedErrorIndirect && errMV == nil {
		return asyncOutcome{}, fmt.Errorf("swiftasync: %s: plan uses TypedErrorIndirect; use CallTypedError or CallIndirectTypedError", p.Symbol)
	}
	if p.TypedError != TypedErrorIndirect && errMV != nil {
		return asyncOutcome{}, fmt.Errorf("swiftasync: %s: plan does not use TypedErrorIndirect and was given an error buffer", p.Symbol)
	}
	if err := r.beginCall(); err != nil {
		return asyncOutcome{}, err
	}
	defer r.finishCall()

	// Validate receiver presence before retaining so a mismatched self is
	// refused without touching reference counts.
	hasSelf := p.Self || p.ValueSelf
	if hasSelf && self == 0 {
		return asyncOutcome{}, fmt.Errorf("swiftasync: %s: plan declares a receiver in x20 and was given none", p.Symbol)
	}
	if !hasSelf && self != 0 {
		return asyncOutcome{}, fmt.Errorf("swiftasync: %s: plan declares no receiver and was given %#x", p.Symbol, self)
	}
	if p.Self {
		retained, err := r.rt.Retain(self)
		if err != nil {
			return asyncOutcome{}, fmt.Errorf("swiftasync: %s: retain receiver: %w", p.Symbol, err)
		}
		// Release runs strictly after call.wait() because Swift's async call
		// path borrows self without retaining it across suspensions.
		defer r.rt.Release(retained)
	}

	var errBuf uintptr
	if errMV != nil {
		errBuf = uintptr(errMV.Pointer())
	}

	call, err := startTask(r.asyncRT, p, fn, self, resultBuf, errBuf, intArgs, floatArgs)
	if err != nil {
		return asyncOutcome{}, err
	}
	// Release the registry entry on every exit path, including pre-enqueue errors.
	defer call.release()

	preCancelled := ctx.Err() != nil
	if preCancelled {
		if err := call.cancel(); err != nil {
			return asyncOutcome{}, err
		}
	}
	if err := call.enqueue(); err != nil {
		return asyncOutcome{}, err
	}

	// Wire cooperative mid-flight cancellation when ctx is cancellable and was
	// not already cancelled before enqueue. call.cancel synchronizes against
	// asyncDeliver via cancelMu before ResumeParent runs, so swift_task_cancel
	// never touches a reclaimed task.
	var stopCancel func() bool
	var cancelDone chan struct{}
	if !preCancelled && ctx.Done() != nil {
		cancelDone = make(chan struct{})
		stopCancel = context.AfterFunc(ctx, func() {
			defer close(cancelDone)
			_ = call.cancel()
		})
	}

	out := call.wait()
	if stopCancel != nil && !stopCancel() {
		<-cancelDone
	}

	if out.Err != 0 {
		if p.Throws {
			return asyncOutcome{}, extractAndReleaseError(r.rt, p.Symbol, out.Err)
		}
		if p.TypedError == TypedErrorDirect {
			return asyncOutcome{}, &TypedError{
				Symbol: p.Symbol,
				Direct: Result{Words: out.Words, Floats: out.Floats},
			}
		}
		if p.TypedError == TypedErrorIndirect {
			errMV.SetInitialized()
			discardErrMV = false
			return asyncOutcome{}, &TypedError{
				Symbol:   p.Symbol,
				TypeName: errMV.Type().Name(),
				Indirect: true,
				value:    errMV,
				destroy:  errMV.Destroy,
			}
		}
	}
	return out, nil
}
