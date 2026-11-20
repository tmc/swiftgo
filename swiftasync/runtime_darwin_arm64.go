//go:build darwin && arm64

package swiftasync

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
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

// LiveCalls reports how many async calls currently hold a process-wide resume
// registry entry. A cleanly shut down program leaves this at zero.
func LiveCalls() int { return swiftcall.AsyncCallsLive() }

// DoubleCompletions reports how many times an already-completed call received
// a second completion delivery.
func DoubleCompletions() uint64 { return swiftcall.AsyncDoubleCompletions() }

// OrphanCompletions reports how many completions arrived for a released call.
func OrphanCompletions() uint64 { return swiftcall.AsyncOrphanCompletions() }

// RuntimeStats returns a snapshot of the process-wide async registry counters.
func RuntimeStats() Stats {
	return Stats{
		Live:              LiveCalls(),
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
		rt.Close()
		return nil, err
	}
	r.ownsRT = true
	return r, nil
}

// New constructs a Runtime from caller-owned [swiftruntime.Runtime] and
// [swiftruntime.Concurrency] handles. [Runtime.Close] and [Runtime.Shutdown]
// drain in-flight calls without closing the caller's swiftruntime.Runtime.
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
		asyncRT: asyncRT,
	}, nil
}

// Lookup resolves afpSymbol in the runtime's loaded images and decodes it as a
// [Function]. afpSymbol may be a direct async function pointer (ending in Tu)
// or an actor dispatch thunk async function pointer (ending in TjTu).
func (r *Runtime) Lookup(afpSymbol string) (Function, error) {
	if r == nil {
		return Function{}, errors.New("swiftasync: nil Runtime")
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

// Shutdown rejects any new calls on r and waits until every in-flight call
// started through r has completed and released its registry entry, or until ctx
// expires. Once drained, it closes the [swiftruntime.Runtime] if [Open] created
// it.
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
			r.rt.Close()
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
			r.rt.Close()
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

// CallWord calls an async Swift entry point that returns a single integer or
// pointer word in x0 (p.Result must be [ResultWord]).
//
// The calling goroutine parks on a channel until Swift delivers completion; it
// does not pin an OS thread. If ctx is already cancelled before enqueue, the
// Swift task is cooperatively cancelled prior to enqueue and the callee's own
// completion result is still returned.
//
// When p.Self is true, self must be a valid Swift class or actor reference; r
// retains self before task creation and releases it after completion.
func (r *Runtime) CallWord(ctx context.Context, p Plan, fn Function, self uintptr, args ...uintptr) (uintptr, error) {
	if p.Result != ResultWord {
		return 0, fmt.Errorf("swiftasync: CallWord requires ResultWord, plan %s has %v", p.Symbol, p.Result)
	}
	out, err := r.invoke(ctx, p, fn, self, 0, args)
	if err != nil {
		return 0, err
	}
	return out.Value, nil
}

// CallVoid calls an async Swift entry point returning Void (p.Result must be
// [ResultVoid]). See [Runtime.CallWord] for cancellation and receiver lifetime
// semantics.
func (r *Runtime) CallVoid(ctx context.Context, p Plan, fn Function, self uintptr, args ...uintptr) error {
	if p.Result != ResultVoid {
		return fmt.Errorf("swiftasync: CallVoid requires ResultVoid, plan %s has %v", p.Symbol, p.Result)
	}
	_, err := r.invoke(ctx, p, fn, self, 0, args)
	return err
}

// CallIndirect calls an async Swift entry point returning an indirect value of
// type resultType (p.Result must be [ResultIndirect]).
//
// CallIndirect allocates and pins a [swiftruntime.ManagedValue] sized from
// resultType's value witness table, passes its address in x0 ahead of args, and
// waits for completion. On a throwing callee, x20 is checked before the buffer
// is exposed; if the callee threw, the uninitialized buffer is discarded
// without running resultType's destroy witness, the +1 error box is released,
// and the extracted [*swiftruntime.SwiftError] is returned. On success, the
// returned ManagedValue is marked initialized and owned by the caller, who must
// call [swiftruntime.ManagedValue.Destroy].
func (r *Runtime) CallIndirect(ctx context.Context, p Plan, fn Function, self uintptr, resultType swiftruntime.Type, args ...uintptr) (*swiftruntime.ManagedValue, error) {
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
	if _, err := r.invoke(ctx, p, fn, self, uintptr(mv.Pointer()), args); err != nil {
		mv.Discard()
		return nil, err
	}
	mv.SetInitialized()
	return mv, nil
}

func (r *Runtime) beginCall() error {
	if r == nil {
		return errors.New("swiftasync: nil Runtime")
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

func (r *Runtime) invoke(ctx context.Context, p Plan, fn Function, self, resultBuf uintptr, args []uintptr) (swiftcall.AsyncOutcome, error) {
	if ctx == nil {
		return swiftcall.AsyncOutcome{}, ErrNilContext
	}
	if err := p.Validate(); err != nil {
		return swiftcall.AsyncOutcome{}, err
	}
	if err := r.beginCall(); err != nil {
		return swiftcall.AsyncOutcome{}, err
	}
	defer r.finishCall()

	// Validate receiver presence before retaining so a mismatched self is
	// refused without touching reference counts.
	if p.Self && self == 0 {
		return swiftcall.AsyncOutcome{}, fmt.Errorf("swiftasync: %s: plan declares a receiver in x20 and was given none", p.Symbol)
	}
	if !p.Self && self != 0 {
		return swiftcall.AsyncOutcome{}, fmt.Errorf("swiftasync: %s: plan declares no receiver and was given %#x", p.Symbol, self)
	}
	if p.Self {
		retained, err := r.rt.Retain(self)
		if err != nil {
			return swiftcall.AsyncOutcome{}, fmt.Errorf("swiftasync: %s: retain receiver: %w", p.Symbol, err)
		}
		// Release runs after <-call.Done() because Swift's async call path
		// borrows self without retaining it across suspensions.
		defer r.rt.Release(retained)
	}

	scPlan := swiftcall.AsyncPlan{
		Symbol: p.Symbol,
		Args:   p.Args,
		Result: toSwiftcallResultKind(p.Result),
		Throws: p.Throws,
		Self:   p.Self,
	}
	scFn := swiftcall.AsyncFunction{
		Entry:       fn.Entry,
		ContextSize: fn.ContextSize,
	}
	call, err := scPlan.StartWith(r.asyncRT, scFn, self, resultBuf, args)
	if err != nil {
		return swiftcall.AsyncOutcome{}, fmt.Errorf("swiftasync: %s: %w", p.Symbol, err)
	}
	// Release the registry entry on every exit path, including pre-enqueue errors.
	defer call.Release()

	// Cooperative cancellation is decided strictly before Enqueue. Cancelling
	// concurrently with completion would risk calling swift_task_cancel on a
	// task address the Swift runtime has already reclaimed.
	if ctx.Err() != nil {
		if err := call.Cancel(); err != nil {
			return swiftcall.AsyncOutcome{}, fmt.Errorf("swiftasync: %s: cancel: %w", p.Symbol, err)
		}
	}
	if err := call.Enqueue(); err != nil {
		return swiftcall.AsyncOutcome{}, fmt.Errorf("swiftasync: %s: %w", p.Symbol, err)
	}

	out := call.Wait()
	if p.Throws && out.Err != 0 {
		thrown := swiftruntime.ExtractError(out.Err)
		r.rt.ErrorRelease(out.Err)
		return swiftcall.AsyncOutcome{}, fmt.Errorf("swiftasync: %s: %w", p.Symbol, thrown)
	}
	return out, nil
}

func toSwiftcallResultKind(k ResultKind) swiftcall.AsyncResultKind {
	switch k {
	case ResultWord:
		return swiftcall.AsyncResultInt
	case ResultIndirect:
		return swiftcall.AsyncResultIndirect
	default:
		return swiftcall.AsyncResultNone
	}
}
