//go:build darwin && arm64

package swiftclosure

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftstring"
)

// rawPointer converts an ABI pointer word (either Swift/C memory or a pinned
// Go buffer echoed back through a Swift register) to an unsafe.Pointer without
// pointer arithmetic from nil, which -race's checkptr rejects for Go heap
// addresses.
func rawPointer(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

// ErrRevoked is recorded on [Escaping.Err] (and thrown to Swift for throwing
// closures) when an escaping or throwing closure is invoked after revocation
// or with a stale registry generation. It wraps [swiftcall.ErrClosed].
var ErrRevoked = fmt.Errorf("escaping closure revoked: %w", swiftcall.ErrClosed)

// Escaping represents a Go function lent to Swift as an escaping (or async)
// thick closure backed by a reference-counted Swift heap context.
//
// The zero value is not usable; call one of the LendEscaping constructors.
// Call [Escaping.Close] to revoke the closure, release the lent Go func for
// garbage collection, and drop this package's reference to the context. Or call
// [Escaping.Detach] after transferring the closure to Swift to hand ownership
// of the slot and Go func to Swift ARC so Swift's final release reclaims them
// automatically without premature revocation. If Swift still holds a copy after
// Close, invocations return the shape's fallback (or throw [ErrRevoked]),
// increment [EscapingRevoked], and record [ErrRevoked] on [Escaping.Err].
// [Escaping.Destroyed] reports when Swift has released the final reference to
// the context object.
//
// All methods on Escaping are safe for concurrent use.
type Escaping struct {
	token uintptr // slot index in the high word, generation in the low word
	box   uintptr // the context object, retained by this Escaping until Close or Detach
	// tramp is the invocation function for this closure's Swift type.
	tramp uintptr

	// zero and consume are shape-only fallback hooks retained until
	// destroyContext frees the context object, so a revoked invocation even
	// many generations after slot reuse still writes a valid zero result and
	// releases any consumed input. They must not capture the user's lent func.
	zero    func(*Frame)
	consume func(*Frame)
	throws  bool

	mu        sync.Mutex
	err       error
	closed    bool
	detached  bool
	destroyed bool
}

// EscapingString is an escaping () -> String callback returning a direct
// Swift.String in x0/x1. The zero value is not usable; call
// [LendEscapingStringFunc].
type EscapingString struct{ *Escaping }

// Function returns the invocation function pointer (word 0 of the thick closure).
func (e *EscapingString) Function() uintptr {
	if e == nil {
		return 0
	}
	return e.Escaping.Function()
}

// Context returns the borrowed context pointer (word 1 of the thick closure),
// or 0 once destroyed.
func (e *EscapingString) Context() uintptr {
	if e == nil {
		return 0
	}
	return e.Escaping.Context()
}

// RetainContext retains the context object (+1) for @owned Swift parameters
// and returns its address, or 0 if closed or destroyed.
func (e *EscapingString) RetainContext() uintptr {
	if e == nil {
		return 0
	}
	return e.Escaping.RetainContext()
}

// Close revokes the closure and releases this package's context reference.
func (e *EscapingString) Close() {
	if e == nil {
		return
	}
	e.Escaping.Close()
}

// Detach transfers ownership of the closure slot and Go callback to Swift ARC.
func (e *EscapingString) Detach() {
	if e == nil {
		return
	}
	e.Escaping.Detach()
}

// Err returns the first failure contained by the closure.
func (e *EscapingString) Err() error {
	if e == nil {
		return nil
	}
	return e.Escaping.Err()
}

// Destroyed reports whether the Swift runtime has freed the context object.
func (e *EscapingString) Destroyed() bool {
	if e == nil {
		return false
	}
	return e.Escaping.Destroyed()
}

// SetIsolation configures the @isolated(any) actor isolation pair stored in
// the closure context.
func (e *EscapingString) SetIsolation(actor, witnessTable uintptr) error {
	if e == nil {
		return errors.New("swiftclosure: nil escaping closure")
	}
	return e.Escaping.SetIsolation(actor, witnessTable)
}

// SetMainActorIsolation configures the closure context for Swift's MainActor.
func (e *EscapingString) SetMainActorIsolation() error {
	if e == nil {
		return errors.New("swiftclosure: nil escaping closure")
	}
	return e.Escaping.SetMainActorIsolation()
}

// Isolation returns the borrowed @isolated(any) actor isolation pair stored in
// the closure context, or (0, 0) if nonisolated or inactive.
func (e *EscapingString) Isolation() (actor, witnessTable uintptr) {
	if e == nil {
		return 0, 0
	}
	return e.Escaping.Isolation()
}

// LendEscapingStringFunc lends fn to Swift as a direct escaping () -> String
// (owned result in x0/x1, context in x20).
func LendEscapingStringFunc(fn func() string) (*EscapingString, error) {
	if fn == nil {
		return nil, fmt.Errorf("nil String callback")
	}
	e, err := lendEscapingFrame(
		func(f *Frame) error {
			out, err := swiftstring.FromUTF8(fn())
			if err != nil {
				return fmt.Errorf("build Swift String result: %w", err)
			}
			f.X[0] = uintptr(out.CountAndFlags)
			f.X[1] = out.Object
			return nil
		},
		writeEmptyDirectString,
		nil,
	)
	if err != nil {
		return nil, err
	}
	return &EscapingString{Escaping: e}, nil
}

// EscapingStringArg is a direct escaping (String) -> Void callback. The zero
// value is not usable; call [LendEscapingStringArgFunc] or
// [LendEscapingStringArgFuncWithOwnership].
type EscapingStringArg struct{ *Escaping }

// Function returns the invocation function pointer (word 0 of the thick closure).
func (e *EscapingStringArg) Function() uintptr {
	if e == nil {
		return 0
	}
	return e.Escaping.Function()
}

// Context returns the borrowed context pointer (word 1 of the thick closure),
// or 0 once destroyed.
func (e *EscapingStringArg) Context() uintptr {
	if e == nil {
		return 0
	}
	return e.Escaping.Context()
}

// RetainContext retains the context object (+1) for @owned Swift parameters
// and returns its address, or 0 if closed or destroyed.
func (e *EscapingStringArg) RetainContext() uintptr {
	if e == nil {
		return 0
	}
	return e.Escaping.RetainContext()
}

// Close revokes the closure and releases this package's context reference.
func (e *EscapingStringArg) Close() {
	if e == nil {
		return
	}
	e.Escaping.Close()
}

// Detach transfers ownership of the closure slot and Go callback to Swift ARC.
func (e *EscapingStringArg) Detach() {
	if e == nil {
		return
	}
	e.Escaping.Detach()
}

// Err returns the first failure contained by the closure.
func (e *EscapingStringArg) Err() error {
	if e == nil {
		return nil
	}
	return e.Escaping.Err()
}

// Destroyed reports whether the Swift runtime has freed the context object.
func (e *EscapingStringArg) Destroyed() bool {
	if e == nil {
		return false
	}
	return e.Escaping.Destroyed()
}

// SetIsolation configures the @isolated(any) actor isolation pair stored in
// the closure context.
func (e *EscapingStringArg) SetIsolation(actor, witnessTable uintptr) error {
	if e == nil {
		return errors.New("swiftclosure: nil escaping closure")
	}
	return e.Escaping.SetIsolation(actor, witnessTable)
}

// SetMainActorIsolation configures the closure context for Swift's MainActor.
func (e *EscapingStringArg) SetMainActorIsolation() error {
	if e == nil {
		return errors.New("swiftclosure: nil escaping closure")
	}
	return e.Escaping.SetMainActorIsolation()
}

// Isolation returns the borrowed @isolated(any) actor isolation pair stored in
// the closure context, or (0, 0) if nonisolated or inactive.
func (e *EscapingStringArg) Isolation() (actor, witnessTable uintptr) {
	if e == nil {
		return 0, 0
	}
	return e.Escaping.Isolation()
}

// LendEscapingStringArgFunc lends fn to Swift as a direct escaping
// (@guaranteed String) -> Void (borrowed argument in x0/x1, context in x20).
func LendEscapingStringArgFunc(fn func(string)) (*EscapingStringArg, error) {
	return LendEscapingStringArgFuncWithOwnership(Borrow, fn)
}

// An escSlot is one registry slot. Slots are reused, so the generation is
// what tells a live context from a revoked predecessor that happens to name
// the same slot: an invocation whose token carries a generation other than
// the slot's is revoked, however much of the token matches.
type escSlot struct {
	gen uint32
	// fn is the lent func for the scalar () -> Int and (Int) -> Int shapes.
	fn func(int) int
	// frameFn is the lent func for all general escaping value and indirect
	// result shapes.
	frameFn func(*Frame) error
	current *Escaping
}

var escapings struct {
	sync.Mutex
	slots []*escSlot
	free  []uint32
	// ctx names the Escaping that owns each live context object, keyed by
	// the token in that object. It is what the destroy hook and revoked
	// dispatch look in, and it is the one place that outlives Close: the slot
	// is reissued at Close, while the context is not gone until Swift says so.
	// An entry is removed by the destroy hook, so this map is the size of the
	// number of live contexts and not of the number ever lent.
	ctx map[uintptr]*Escaping
}

// escapingRevoked counts invocations that found no live closure: a revoked
// one, a generation that is not the slot's, or a slot that was never issued.
var escapingRevoked atomic.Uint64

// escapingDestroyed counts the times the Swift runtime called this package's
// destroy hook, which is once per context object that has been freed.
var escapingDestroyed atomic.Uint64

// EscapingRevoked reports how many escaping closure invocations arrived after
// the closure was closed or with a stale registry generation.
func EscapingRevoked() uint64 { return escapingRevoked.Load() }

// LendEscapingIntFunc lends fn to Swift as an escaping () -> Int closure.
// Call [Escaping.Close] when finished; until then Swift may retain and invoke
// the closure on any thread.
func LendEscapingIntFunc(fn func() int) (*Escaping, error) {
	if fn == nil {
		return nil, fmt.Errorf("swiftclosure: nil Int callback")
	}
	return lendEscapingFunc(func(int) int { return fn() }, false)
}

// LendEscapingIntArgFunc lends fn to Swift as an escaping (Int) -> Int
// closure. Call [Escaping.Close] when finished.
func LendEscapingIntArgFunc(fn func(int) int) (*Escaping, error) {
	if fn == nil {
		return nil, fmt.Errorf("swiftclosure: nil Int callback")
	}
	return lendEscapingFunc(fn, true)
}

// lendEscapingFunc is the body both scalar lends share. takesArg picks the
// trampoline: the two Swift function types differ in nothing else.
func lendEscapingFunc(fn func(int) int, takesArg bool) (*Escaping, error) {
	if err := initEscaping(); err != nil {
		return nil, err
	}
	tramp := escapingTrampolineAddr
	if takesArg {
		tramp = escapingArgTrampolineAddr
	}
	return registerEscaping(tramp, fn, nil, nil, nil, false)
}

// lendEscapingFrame registers a general value-shaped or indirect-result
// escaping closure on the shared register-capturing trampoline.
func lendEscapingFrame(call func(*Frame) error, zero, consume func(*Frame)) (*Escaping, error) {
	if err := initEscaping(); err != nil {
		return nil, err
	}
	return registerEscaping(escapingValueTrampolineAddr, nil, call, zero, consume, false)
}

// lendEscapingThrowingFrame registers a throwing escaping closure on the shared
// register-capturing trampoline.
func lendEscapingThrowingFrame(call func(*Frame) error, consume func(*Frame)) (*Escaping, error) {
	if err := initEscaping(); err != nil {
		return nil, err
	}
	if err := initErrorBridge(); err != nil {
		return nil, err
	}
	return registerEscaping(escapingValueTrampolineAddr, nil, call, nil, consume, true)
}

func registerEscaping(tramp uintptr, intFn func(int) int, frameFn func(*Frame) error, zero, consume func(*Frame), throws bool) (*Escaping, error) {
	box, err := allocContext()
	if err != nil {
		return nil, err
	}

	escapings.Lock()
	var idx uint32
	if n := len(escapings.free); n > 0 {
		idx = escapings.free[n-1]
		escapings.free = escapings.free[:n-1]
	} else {
		idx = uint32(len(escapings.slots))
		escapings.slots = append(escapings.slots, &escSlot{})
	}
	s := escapings.slots[idx]
	s.gen++
	if s.gen == 0 {
		s.gen = 1
	}
	e := &Escaping{
		token:   uintptr(idx)<<32 | uintptr(s.gen),
		box:     box,
		tramp:   tramp,
		zero:    zero,
		consume: consume,
		throws:  throws,
	}
	s.fn = intFn
	s.frameFn = frameFn
	s.current = e
	if escapings.ctx == nil {
		escapings.ctx = make(map[uintptr]*Escaping)
	}
	escapings.ctx[e.token] = e
	escapings.Unlock()

	*(*uintptr)(rawPointer(box + boxIsolationObj)) = 0
	*(*uintptr)(rawPointer(box + boxIsolationWT)) = 0
	*(*uintptr)(rawPointer(box + boxPayload)) = e.token
	return e, nil
}

// Function returns the invocation function pointer (or AsyncFunctionPointer
// for async closures): word 0 of the thick closure value. It returns 0 on a
// nil receiver.
func (e *Escaping) Function() uintptr {
	if e == nil {
		return 0
	}
	return e.tramp
}

// Context returns the Swift heap context object pointer (word 1 of the thick
// closure value), passed in x20 for borrowed (@guaranteed) Swift parameters.
// It returns 0 on a nil receiver, after [Escaping.Detach], or once the Swift
// runtime has destroyed the context object.
func (e *Escaping) Context() uintptr {
	if e == nil {
		return 0
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.detached || e.destroyed {
		return 0
	}
	return e.box
}

// RetainContext retains the context object once (+1) and returns its address,
// for Swift entry points whose closure parameter is @owned (such as Swift
// initializers like Binding.init(get:set:), which consume the passed closure
// reference rather than borrowing it).
//
// It returns 0 if e is nil, the closure has already been closed or detached,
// or its context is destroyed. The caller must pass the returned reference to
// a Swift callee that consumes it (or release it if the call is skipped); this
// Escaping still retains its own reference until [Escaping.Close] or
// [Escaping.Detach].
func (e *Escaping) RetainContext() uintptr {
	if e == nil || e.box == 0 {
		return 0
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed || e.detached || e.destroyed {
		return 0
	}
	swiftcall.Invoke(swiftRetainAddr, 0, 0, []swiftcall.Arg{swiftcall.Int(e.box)})
	return e.box
}

// Close revokes the closure, drops the lent Go func from the registry so its
// captures can be garbage-collected, and releases this package's reference to
// the context object once.
//
// Close never blocks waiting for a Swift callee to drop its own retained
// references; invocations in that window are safely revoked until the context
// is destroyed ([Escaping.Destroyed] and [EscapingContextsLive]). If
// [Escaping.Detach] has already transferred ownership to Swift ARC, Close is a
// no-op. Close is idempotent and safe to call on a nil receiver.
func (e *Escaping) Close() {
	if e == nil || e.box == 0 {
		return
	}
	e.mu.Lock()
	if e.closed || e.detached {
		e.mu.Unlock()
		return
	}
	e.closed = true
	e.mu.Unlock()

	idx := uint32(e.token >> 32)
	escapings.Lock()
	if int(idx) < len(escapings.slots) {
		s := escapings.slots[idx]
		if s.current == e {
			s.fn = nil
			s.frameFn = nil
			s.current = nil
			escapings.free = append(escapings.free, idx)
		}
	}
	escapings.Unlock()

	swiftcall.Invoke(swiftReleaseAddr, 0, 0, []swiftcall.Arg{swiftcall.Int(e.box)})
}

// Detach transfers ownership of the closure slot and lent Go callback to Swift
// ARC by releasing this package's reference to the context object without
// revoking the slot.
//
// Callers must have already retained or transferred the context to Swift (for
// example via [Escaping.RetainContext] or by passing [Escaping.Context] to a
// Swift callee that retains the closure) before calling Detach. While Swift
// holds any reference, the closure remains live and callable; when Swift drops
// its final reference, the context's destroy hook reclaims the registry slot
// and releases the Go callback and its captures automatically. If Swift has
// not retained the context, Detach drops the final reference and reclaims the
// slot immediately.
//
// After Detach, [Escaping.Context] and [Escaping.RetainContext] return 0 and
// [Escaping.Close] becomes a no-op. Detach is idempotent, safe to call after
// [Escaping.Close], and safe to call on a nil receiver.
func (e *Escaping) Detach() {
	if e == nil || e.box == 0 {
		return
	}
	e.mu.Lock()
	if e.closed || e.detached {
		e.mu.Unlock()
		return
	}
	e.detached = true
	e.mu.Unlock()

	swiftcall.Invoke(swiftReleaseAddr, 0, 0, []swiftcall.Arg{swiftcall.Int(e.box)})
}

// Err reports the first failure this closure contained: a panic or returned
// error in the lent func, or [ErrRevoked] from an invocation after Close. It
// returns nil on a nil receiver.
func (e *Escaping) Err() error {
	if e == nil {
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.err
}

// Destroyed reports whether the Swift runtime has freed this closure's
// context: whether every reference to it, this package's and every one the
// callee made, is gone. It is false on a nil receiver and between a
// [Escaping.Close] and the callee's last release, which is exactly the window
// in which an invocation arrives at a revoked closure rather than at freed
// memory.
func (e *Escaping) Destroyed() bool {
	if e == nil {
		return false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.destroyed
}

// SetIsolation configures the SE-0431 @isolated(any) actor isolation pair
// (Optional<any Actor>: object pointer and Actor protocol witness table) in
// the first 16-byte payload slot of e's Swift heap context.
//
// Every escaping closure starts nonisolated ((0, 0)). Passing (0, 0) clears
// any previously configured isolation. Passing a non-zero (actor, witnessTable)
// pair retains actor (+1) via swift_unknownObjectRetain; the context owns that
// reference and releases it via swift_unknownObjectRelease when replaced or
// when Swift destroys the context object. Either both words must be zero or
// both must be non-zero.
//
// Callers must configure isolation before transferring or exposing the closure
// to Swift. SetIsolation fails if e is nil, closed, detached, or destroyed.
func (e *Escaping) SetIsolation(actor, witnessTable uintptr) error {
	if e == nil || e.box == 0 {
		return errors.New("swiftclosure: nil escaping closure")
	}
	if (actor == 0) != (witnessTable == 0) {
		return errors.New("swiftclosure: isolation actor and witness table must both be zero or both non-zero")
	}
	if err := initEscaping(); err != nil {
		return err
	}

	e.mu.Lock()
	if e.closed || e.detached || e.destroyed {
		e.mu.Unlock()
		return fmt.Errorf("swiftclosure: set isolation on inactive closure: %w", swiftcall.ErrClosed)
	}
	oldActor := *(*uintptr)(rawPointer(e.box + boxIsolationObj))
	if actor != 0 {
		if _, err := swiftcall.Invoke(swiftUnknownRetainAddr, 0, 0, []swiftcall.Arg{swiftcall.Int(actor)}); err != nil {
			e.mu.Unlock()
			return fmt.Errorf("swiftclosure: retain isolation actor: %w", err)
		}
	}
	*(*uintptr)(rawPointer(e.box + boxIsolationObj)) = actor
	*(*uintptr)(rawPointer(e.box + boxIsolationWT)) = witnessTable
	e.mu.Unlock()

	if oldActor != 0 {
		swiftcall.Invoke(swiftUnknownReleaseAddr, 0, 0, []swiftcall.Arg{swiftcall.Int(oldActor)})
	}
	return nil
}

// SetMainActorIsolation configures e's @isolated(any) context slot with
// Swift's MainActor.shared and its Actor protocol witness table, resolved
// lazily from libswift_Concurrency.dylib.
//
// Callers must configure isolation before transferring or exposing the closure
// to Swift.
func (e *Escaping) SetMainActorIsolation() error {
	if e == nil || e.box == 0 {
		return errors.New("swiftclosure: nil escaping closure")
	}
	if err := initEscaping(); err != nil {
		return err
	}
	if err := initMainActor(); err != nil {
		return err
	}
	metaRes, err := swiftcall.Invoke(mainActorMetaAddr, 0, 0, []swiftcall.Arg{swiftcall.Int(0)})
	if err != nil {
		return fmt.Errorf("swiftclosure: MainActor metadata: %w", err)
	}
	if metaRes.R1 == 0 {
		return errors.New("swiftclosure: MainActor metadata returned null")
	}
	sharedRes, err := swiftcall.Invoke(mainActorSharedAddr, metaRes.R1, 0, nil)
	if err != nil {
		return fmt.Errorf("swiftclosure: MainActor.shared: %w", err)
	}
	if sharedRes.R1 == 0 {
		return errors.New("swiftclosure: MainActor.shared returned null")
	}
	// $sScM6sharedScMvgZ returns a +1 owned MainActor instance; SetIsolation
	// retains it for the context box, so drop our temporary +1 afterwards.
	setErr := e.SetIsolation(sharedRes.R1, mainActorPWTAddr)
	swiftcall.Invoke(swiftReleaseAddr, 0, 0, []swiftcall.Arg{swiftcall.Int(sharedRes.R1)})
	return setErr
}

// Isolation returns the borrowed @isolated(any) actor object pointer and Actor
// protocol witness table stored in e's context. It returns (0, 0) when e is
// nonisolated, nil, closed, detached, or destroyed.
func (e *Escaping) Isolation() (actor, witnessTable uintptr) {
	if e == nil || e.box == 0 {
		return 0, 0
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed || e.detached || e.destroyed {
		return 0, 0
	}
	return *(*uintptr)(rawPointer(e.box + boxIsolationObj)), *(*uintptr)(rawPointer(e.box + boxIsolationWT))
}

// EscapingDestroyed reports how many context objects the Swift runtime has
// freed, counted by this package's destroy hook as the runtime calls it.
func EscapingDestroyed() uint64 { return escapingDestroyed.Load() }

// EscapingContextsLive reports how many context objects have been allocated
// and not yet freed. It counts the contexts of closed closures that a callee
// still holds, which [EscapingLive] does not.
func EscapingContextsLive() int {
	escapings.Lock()
	defer escapings.Unlock()
	return len(escapings.ctx)
}

// destroyContext is the destroy function of every context object's metadata.
// The Swift runtime calls it, with the object in the first argument register,
// when the object's strong count reaches zero; it is this package's only
// notice that a context is gone. It must free the object, because it has
// replaced the function that would have.
func destroyContext(obj uintptr) uintptr {
	if obj == 0 {
		return 0
	}
	isoActor := *(*uintptr)(rawPointer(obj + boxIsolationObj))
	token := *(*uintptr)(rawPointer(obj + boxPayload))
	escapingDestroyed.Add(1)

	escapings.Lock()
	e := escapings.ctx[token]
	delete(escapings.ctx, token)
	if e != nil {
		e.zero = nil
		e.consume = nil
		idx := uint32(token >> 32)
		if int(idx) < len(escapings.slots) {
			s := escapings.slots[idx]
			if s.current == e {
				s.fn = nil
				s.frameFn = nil
				s.current = nil
				escapings.free = append(escapings.free, idx)
			}
		}
	}
	escapings.Unlock()
	if e != nil {
		e.mu.Lock()
		e.destroyed = true
		e.mu.Unlock()
	}

	if isoActor != 0 {
		swiftcall.Invoke(swiftUnknownReleaseAddr, 0, 0, []swiftcall.Arg{swiftcall.Int(isoActor)})
	}
	swiftcall.Invoke(swiftDeallocObjectAddr, 0, 0, []swiftcall.Arg{
		swiftcall.Int(obj), swiftcall.Int(contextSize), swiftcall.Int(contextAlignMask),
	})
	return 0
}

func (e *Escaping) fail(err error) {
	if e == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.err == nil {
		e.err = err
	}
}

// invokeEscaping is the Go callback an escaping () -> Int closure is invoked
// through. Its argument is the context box the trampoline moved out of x20.
func invokeEscaping(box uintptr) int64 { return dispatchEscaping(box, 0) }

// invokeEscapingArg is the same for an escaping (Int) -> Int closure: the
// trampoline moved the context out of x20 and the closure's own argument out
// of x0.
func invokeEscapingArg(box uintptr, arg int64) int64 { return dispatchEscaping(box, arg) }

func dispatchEscaping(box uintptr, arg int64) int64 {
	if box == 0 {
		escapingRevoked.Add(1)
		return 0
	}
	token := *(*uintptr)(rawPointer(box + boxPayload))
	idx, gen := uint32(token>>32), uint32(token)

	escapings.Lock()
	var fn func(int) int
	var owner, ctxOwner *Escaping
	if int(idx) < len(escapings.slots) {
		s := escapings.slots[idx]
		if s.gen == gen {
			fn, owner = s.fn, s.current
		}
	}
	ctxOwner = escapings.ctx[token]
	escapings.Unlock()

	if fn == nil {
		escapingRevoked.Add(1)
		if ctxOwner != nil {
			ctxOwner.fail(ErrRevoked)
		}
		return 0
	}
	return int64(runEscaping(owner, fn, int(arg)))
}

// runEscaping invokes the lent func, containing a panic for the reason
// loanBody.run does: above this frame is a Swift frame, which carries no Go
// unwind information.
func runEscaping(e *Escaping, fn func(int) int, arg int) (result int) {
	if e.Err() != nil {
		return 0
	}
	defer func() {
		if v := recover(); v != nil {
			e.fail(wrapEscapingPanic(v))
			result = 0
		}
	}()
	return fn(arg)
}

// escapingTrampolinePC returns the raw ABI0 address of escapingTrampoline.
func escapingTrampolinePC() uintptr

// escapingArgTrampolinePC returns the raw ABI0 address of escapingArgTrampoline.
func escapingArgTrampolinePC() uintptr

var (
	escapingOnce                sync.Once
	escapingInitErr             error
	escapingCallback            uintptr
	escapingTrampolineAddr      uintptr
	escapingArgCallback         uintptr
	escapingArgTrampolineAddr   uintptr
	escapingValueCallback       uintptr
	escapingValueTrampolineAddr uintptr

	swiftAllocBoxAddr       uintptr
	swiftAllocObjectAddr    uintptr
	swiftDeallocObjectAddr  uintptr
	swiftRetainAddr         uintptr
	swiftReleaseAddr        uintptr
	swiftUnknownRetainAddr  uintptr
	swiftUnknownReleaseAddr uintptr
	swiftIntMetadata        uintptr

	mainActorOnce       sync.Once
	mainActorInitErr    error
	mainActorMetaAddr   uintptr
	mainActorSharedAddr uintptr
	mainActorPWTAddr    uintptr

	// contextMetadata is this package's own heap metadata: a copy of the
	// metadata libswiftCore gives a Box<Int>, with the destroy function in
	// its header replaced by destroyContext. Every field but that one is
	// copied rather than invented, so nothing here is an assumption about
	// what a heap metadata contains.
	contextMetadata uintptr
	contextSize     uintptr

	// Layout of each context object after the HeapObject header:
	//   +boxIsolationObj (16): SE-0431 @isolated(any) actor object pointer (0 = nonisolated)
	//   +boxIsolationWT  (24): Actor protocol witness table (0 = nonisolated)
	//   +boxPayload      (32): generation-stamped registry token
	// boxIsolationObj is measured from swift_allocBox rather than assumed.
	boxIsolationObj uintptr
	boxIsolationWT  uintptr
	boxPayload      uintptr
)

const corePath = "/usr/lib/swift/libswiftCore.dylib"

// contextAlignMask is the alignment mask of a context object's payload, one
// Int. metadataWordsBack and metadataWordsAhead bound the exact 5-word
// FullMetadata<HeapLocalVariableMetadata> record: two header words before the
// metadata pointer (destroy at -16, valueWitnesses at -8) and three body words
// starting at it (kind at +0, offsetToFirstCapture at +8, captureDescription
// at +16).
const (
	contextAlignMask   = 7
	metadataWordsBack  = 2
	metadataWordsAhead = 3
)

func initEscaping() error {
	escapingOnce.Do(func() {
		h, err := dl.Dlopen(corePath, dl.RTLD_NOW|dl.RTLD_GLOBAL)
		if err != nil {
			escapingInitErr = err
			return
		}
		for _, s := range []struct {
			name string
			dst  *uintptr
		}{
			{"swift_allocBox", &swiftAllocBoxAddr},
			{"swift_allocObject", &swiftAllocObjectAddr},
			{"swift_deallocObject", &swiftDeallocObjectAddr},
			{"swift_retain", &swiftRetainAddr},
			{"swift_release", &swiftReleaseAddr},
			{"swift_unknownObjectRetain", &swiftUnknownRetainAddr},
			{"swift_unknownObjectRelease", &swiftUnknownReleaseAddr},
			{"$sSiN", &swiftIntMetadata},
		} {
			p, err := dl.Dlsym(h, s.name)
			if err != nil {
				escapingInitErr = fmt.Errorf("swiftclosure: %s: %w", s.name, err)
				return
			}
			*s.dst = p
		}
		escapingCallback = purego.NewCallback(invokeEscaping)
		escapingTrampolineAddr = escapingTrampolinePC()
		escapingArgCallback = purego.NewCallback(invokeEscapingArg)
		escapingArgTrampolineAddr = escapingArgTrampolinePC()
		escapingValueCallback = purego.NewCallback(invokeEscapingValue)
		escapingValueTrampolineAddr = escapingValueTrampolinePC()

		// One real Box<Int>, allocated and released, is where both the
		// first payload offset and the metadata come from. Neither is assumed.
		r, err := swiftcall.Invoke(swiftAllocBoxAddr, 0, 0, []swiftcall.Arg{swiftcall.Int(swiftIntMetadata)})
		if err != nil {
			escapingInitErr = err
			return
		}
		boxIsolationObj = r.R2 - r.R1
		boxIsolationWT = boxIsolationObj + 8
		boxPayload = boxIsolationObj + 16
		contextSize = boxPayload + 8
		escapingInitErr = cloneBoxMetadata(*(*uintptr)(rawPointer(r.R1)))
		swiftcall.Invoke(swiftReleaseAddr, 0, 0, []swiftcall.Arg{swiftcall.Int(r.R1)})
	})
	return escapingInitErr
}

func initMainActor() error {
	mainActorOnce.Do(func() {
		h, err := dl.Dlopen(concurrencyPath, dl.RTLD_NOW|dl.RTLD_GLOBAL)
		if err != nil {
			mainActorInitErr = fmt.Errorf("swiftclosure: open %s: %w", concurrencyPath, err)
			return
		}
		for _, s := range []struct {
			name string
			dst  *uintptr
		}{
			{"$sScMMa", &mainActorMetaAddr},
			{"$sScM6sharedScMvgZ", &mainActorSharedAddr},
			{"$sScMScAsWP", &mainActorPWTAddr},
		} {
			p, err := dl.Dlsym(h, s.name)
			if err != nil {
				mainActorInitErr = fmt.Errorf("swiftclosure: %s: %w", s.name, err)
				return
			}
			*s.dst = p
		}
	})
	return mainActorInitErr
}

// cloneBoxMetadata copies the heap metadata of a Box<Int> into memory this
// package owns and replaces the destroy function in its header with
// destroyContext. The copy is in malloc memory, not Go memory: the Swift
// runtime stores the metadata pointer in every object made from it, and a Go
// pointer handed to Swift is neither pinned nor legal.
//
// The header layout the replacement relies on is the one word this package
// reads by name: the destroy function sits two words before the metadata
// pointer, and the value witness table one word before it. Everything else is
// copied verbatim, including the kind, so a context object differs from a box
// in exactly one field.
func cloneBoxMetadata(md uintptr) error {
	mallocAddr, err := dl.Dlsym(dl.RTLD_DEFAULT, "malloc")
	if err != nil {
		return fmt.Errorf("swiftclosure: malloc: %w", err)
	}
	n := uintptr(metadataWordsBack+metadataWordsAhead) * 8
	r, err := swiftcall.Invoke(mallocAddr, 0, 0, []swiftcall.Arg{swiftcall.Int(n)})
	if err != nil {
		return err
	}
	if r.R1 == 0 {
		return fmt.Errorf("swiftclosure: malloc answered null")
	}
	for i := uintptr(0); i < n; i += 8 {
		*(*uintptr)(rawPointer(r.R1 + i)) = *(*uintptr)(rawPointer(md - metadataWordsBack*8 + i))
	}
	contextMetadata = r.R1 + metadataWordsBack*8
	*(*uintptr)(rawPointer(contextMetadata - 16)) = purego.NewCallback(destroyContext)
	return nil
}

// allocContext answers a reference-counted heap object holding one Int, owned
// at +1 by the caller. It is what Swift retains when it stores the closure,
// and what Swift releases when it drops it; its metadata is this package's,
// so the release that takes the count to zero reaches destroyContext.
func allocContext() (uintptr, error) {
	if contextMetadata == 0 {
		return 0, fmt.Errorf("swiftclosure: no context metadata")
	}
	r, err := swiftcall.Invoke(swiftAllocObjectAddr, 0, 0, []swiftcall.Arg{
		swiftcall.Int(contextMetadata), swiftcall.Int(contextSize), swiftcall.Int(contextAlignMask),
	})
	if err != nil {
		return 0, err
	}
	if r.R1 == 0 {
		return 0, fmt.Errorf("swiftclosure: swift_allocObject answered a null context")
	}
	return r.R1, nil
}

// EscapingLive reports how many escaping closures have not yet been closed.
func EscapingLive() int {
	escapings.Lock()
	defer escapings.Unlock()
	n := 0
	for _, s := range escapings.slots {
		if s.current != nil {
			n++
		}
	}
	return n
}
