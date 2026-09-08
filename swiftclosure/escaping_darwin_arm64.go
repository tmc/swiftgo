//go:build darwin && arm64

package swiftclosure

import (
	"fmt"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftstring"
)

// ErrRevoked is reported by an escaping closure that was invoked after it was
// revoked, and by one whose context belongs to an earlier generation of a
// reused registry slot. It wraps [swiftcall.ErrClosed]: revoking is what
// closing the owning handle does, so a caller that tests for a closed handle
// finds one.
var ErrRevoked = fmt.Errorf("escaping closure revoked: %w", swiftcall.ErrClosed)

// An Escaping holds shared state for a Go func lent to Swift as one of the
// measured escaping closure types.
//
// It is the case [Loan] refuses. An escaping callee retains the context past
// the call it was given the closure in, so the context cannot be an integer
// token: it must be an object the Swift runtime can retain and release. This
// package allocates one, a reference-counted heap box holding a single Int,
// and keeps a reference to it for as long as the closure is live. The Int the
// box holds is the closure's token, which names a registry slot and the
// generation of that slot.
//
// The zero value is not usable; call [LendEscapingIntFunc]. An Escaping
// belongs to the handle whose binding lends it, and [Escaping.Close] revokes
// it. Invoking a revoked closure is neither a crash nor silence: the closure
// answers zero, [EscapingRevoked] counts it, and [Escaping.Err] reports
// [ErrRevoked].
//
// Close and the context's lifetime are two different events, and this package
// reports both. Close ends the closure; the context lives until the last
// reference to it -- this package's and every one the callee made -- is gone.
// [Escaping.Destroyed] reports the second, and reports it because the Swift
// runtime told this package so: see [Escaping.Context].
type Escaping struct {
	token uintptr // slot index in the high word, generation in the low word
	box   uintptr // the context object, retained by this Escaping until Close
	// tramp is the invocation function for this closure's Swift type. The
	// two shapes differ only in how the closure's own arguments arrive, so
	// each has its own trampoline and they share everything else.
	tramp uintptr

	mu          sync.Mutex
	err         error
	stringFn    func() string
	stringArgFn func(string)
	closed      bool
	destroyed   bool
}

// EscapingString is an escaping () -> String callback. It shares the
// registry and context lifetime of Escaping while using the measured direct
// x0/x1 String result path.
type EscapingString struct{ *Escaping }

func (e *EscapingString) Function() uintptr { return e.Escaping.tramp }
func (e *EscapingString) Context() uintptr  { return e.Escaping.Context() }
func (e *EscapingString) Close()            { e.Escaping.Close() }
func (e *EscapingString) Err() error        { return e.Escaping.Err() }
func (e *EscapingString) Destroyed() bool   { return e.Escaping.Destroyed() }

// LendEscapingStringFunc lends fn to Swift as an escaping () -> String.
func LendEscapingStringFunc(fn func() string) (*EscapingString, error) {
	if fn == nil {
		return nil, fmt.Errorf("nil String callback")
	}
	e, err := lendEscapingFunc(func(int) int { return 0 }, false)
	if err != nil {
		return nil, err
	}
	e.stringFn = fn
	e.tramp = escapingStringTrampolineAddr
	return &EscapingString{Escaping: e}, nil
}

// EscapingStringArg is an escaping (String) -> Void callback.
type EscapingStringArg struct{ *Escaping }

func (e *EscapingStringArg) Function() uintptr { return e.Escaping.tramp }
func (e *EscapingStringArg) Context() uintptr  { return e.Escaping.Context() }
func (e *EscapingStringArg) Close()            { e.Escaping.Close() }
func (e *EscapingStringArg) Err() error        { return e.Escaping.Err() }
func (e *EscapingStringArg) Destroyed() bool   { return e.Escaping.Destroyed() }

// LendEscapingStringArgFunc lends fn to Swift as an escaping (String) -> Void.
func LendEscapingStringArgFunc(fn func(string)) (*EscapingStringArg, error) {
	if fn == nil {
		return nil, fmt.Errorf("nil String callback")
	}
	e, err := lendEscapingFunc(func(int) int { return 0 }, false)
	if err != nil {
		return nil, err
	}
	e.stringArgFn = fn
	e.tramp = escapingStringArgTrampolineAddr
	return &EscapingStringArg{Escaping: e}, nil
}

// An escSlot is one registry slot. Slots are reused, so the generation is
// what tells a live context from a revoked predecessor that happens to name
// the same slot: an invocation whose token carries a generation other than
// the slot's is revoked, however much of the token matches.
type escSlot struct {
	gen uint32
	// fn is the lent func in the one shape the registry stores. A () -> Int
	// closure is stored as a func(int) int that ignores its argument, so
	// there is one slot kind and one revocation rule rather than two.
	fn      func(int) int
	current *Escaping
	// retired is the Escaping of the generation immediately before the
	// current one. It is kept so that a revoked invocation has somewhere
	// to report; older generations are counted by EscapingRevoked but
	// have no owner left to tell.
	retired *Escaping
}

var escapings struct {
	sync.Mutex
	slots []*escSlot
	free  []uint32
	// ctx names the Escaping that owns each live context object, keyed by
	// the token in that object. It is what the destroy hook looks in, and
	// it is the one place that outlives Close: the slot is reissued at
	// Close, the context is not gone until Swift says so. An entry is
	// removed by the destroy hook, so this map is the size of the number
	// of live contexts and not of the number ever lent.
	ctx map[uintptr]*Escaping
}

// escapingRevoked counts invocations that found no live closure: a revoked
// one, a generation that is not the slot's, or a slot that was never issued.
var escapingRevoked atomic.Uint64

// escapingDestroyed counts the times the Swift runtime called this package's
// destroy hook, which is once per context object that has been freed.
var escapingDestroyed atomic.Uint64

// EscapingRevoked reports how many escaping closures were invoked after they
// were revoked. It is zero in a correct program.
func EscapingRevoked() uint64 { return escapingRevoked.Load() }

// LendEscapingIntFunc lends fn to Swift as an escaping () -> Int closure.
// The caller owns the result and owes it a [Escaping.Close]; until then the
// Swift runtime may retain the closure and invoke it long after the call that
// installed it has returned.
func LendEscapingIntFunc(fn func() int) (*Escaping, error) {
	return lendEscapingFunc(func(int) int { return fn() }, false)
}

// LendEscapingIntArgFunc lends fn to Swift as an escaping (Int) -> Int
// closure. It is [LendEscapingIntFunc] for the shape that takes a value: the
// context, the registry slot, the generation and the revocation rule are the
// same, and what differs is the trampoline, because the closure's own
// argument arrives in x0 and has to move out of the way of the context.
func LendEscapingIntArgFunc(fn func(int) int) (*Escaping, error) {
	return lendEscapingFunc(fn, true)
}

// lendEscapingFunc is the body both lends share. takesArg picks the
// trampoline: the two Swift function types differ in nothing else.
func lendEscapingFunc(fn func(int) int, takesArg bool) (*Escaping, error) {
	if err := initEscaping(); err != nil {
		return nil, err
	}
	tramp := escapingTrampolineAddr
	if takesArg {
		tramp = escapingArgTrampolineAddr
	}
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
	e := &Escaping{token: uintptr(idx)<<32 | uintptr(s.gen), box: box, tramp: tramp}
	s.fn = fn
	s.current = e
	if escapings.ctx == nil {
		escapings.ctx = make(map[uintptr]*Escaping)
	}
	escapings.ctx[e.token] = e
	escapings.Unlock()

	*(*uintptr)(unsafe.Pointer(box + boxPayload)) = e.token
	return e, nil
}

// Function is the first word of the thick closure value: the invocation
// function pointer.
func (e *Escaping) Function() uintptr { return e.tramp }

// Context is the second word: the context object, which the callee may
// retain. It is a Swift heap object whose metadata this package writes, so
// that the metadata's destroy function -- the entry point the runtime calls
// when the strong count reaches zero -- is a Go func. That is the whole
// reason the object is not a plain swift_allocBox box: a box's destroy
// belongs to libswiftCore and the Go side never learns that the context is
// gone. See [Escaping.Destroyed].
//
// Context answers zero once the context has been destroyed, and it is the
// destroy hook that decides that: the address is freed memory from then on,
// and an address the allocator has handed to somebody else is the one thing
// this package will not return. A closed closure whose context a callee still
// holds is not destroyed, and Context still answers it -- refusing there would
// refuse a live object.
func (e *Escaping) Context() uintptr {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.destroyed {
		return 0
	}
	return e.box
}

// Close revokes the closure and releases this package's reference to the
// context object. Swift may still hold one, in which case the context
// outlives the call; invoking it then is revoked, not a use after free.
//
// Close with a context Swift still holds revokes and succeeds. It does not
// fail and it does not block waiting for the callee to let go, for the reason
// [swiftcall.ErrClosed]'s contract gives: a closed thing is refused, not
// destroyed, and nothing here can make a callee drop a closure it stored.
// What the caller gets instead is a report -- [Escaping.Destroyed] and
// [EscapingContextsLive] -- so a program that must not exit with a context
// outstanding can see that it would.
//
// Close is idempotent, and releases at most once however many times it is
// called.
func (e *Escaping) Close() {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return
	}
	e.closed = true
	e.mu.Unlock()

	idx := uint32(e.token >> 32)
	escapings.Lock()
	s := escapings.slots[idx]
	if s.current == e {
		s.fn = nil
		s.retired = e
		s.current = nil
		escapings.free = append(escapings.free, idx)
	}
	escapings.Unlock()

	swiftcall.Invoke(swiftReleaseAddr, 0, 0, []swiftcall.Arg{swiftcall.Int(e.box)})
}

// Err reports the first failure this closure contained: a panic in the lent
// func, or [ErrRevoked] from an invocation after Close.
func (e *Escaping) Err() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.err
}

// Destroyed reports whether the Swift runtime has freed this closure's
// context: whether every reference to it, this package's and every one the
// callee made, is gone. It is false between a [Escaping.Close] and the
// callee's last release, which is exactly the window in which an invocation
// arrives at a revoked closure rather than at freed memory.
func (e *Escaping) Destroyed() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.destroyed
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
	token := *(*uintptr)(unsafe.Pointer(obj + boxPayload))
	escapingDestroyed.Add(1)

	escapings.Lock()
	e := escapings.ctx[token]
	delete(escapings.ctx, token)
	escapings.Unlock()
	if e != nil {
		e.mu.Lock()
		e.destroyed = true
		e.mu.Unlock()
	}

	swiftcall.Invoke(swiftDeallocObjectAddr, 0, 0, []swiftcall.Arg{
		swiftcall.Int(obj), swiftcall.Int(contextSize), swiftcall.Int(contextAlignMask),
	})
	return 0
}

func (e *Escaping) fail(err error) {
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
	token := *(*uintptr)(unsafe.Pointer(box + boxPayload))
	idx, gen := uint32(token>>32), uint32(token)

	escapings.Lock()
	var s *escSlot
	if int(idx) < len(escapings.slots) {
		s = escapings.slots[idx]
	}
	var fn func(int) int
	var owner, retired *Escaping
	if s != nil {
		retired = s.retired
		if s.gen == gen {
			fn, owner = s.fn, s.current
		}
	}
	escapings.Unlock()

	if fn == nil {
		escapingRevoked.Add(1)
		if retired != nil && retired.token == token {
			retired.fail(ErrRevoked)
		}
		return 0
	}
	return int64(runEscaping(owner, fn, int(arg)))
}

func invokeEscapingString(box, frame uintptr) { dispatchEscapingString(box, frame) }

func dispatchEscapingString(box, frame uintptr) {
	token := *(*uintptr)(unsafe.Pointer(box + boxPayload))
	idx, gen := uint32(token>>32), uint32(token)
	escapings.Lock()
	var owner, retired *Escaping
	if int(idx) < len(escapings.slots) {
		s := escapings.slots[idx]
		retired = s.retired
		if s.gen == gen {
			owner = s.current
		}
	}
	escapings.Unlock()
	if owner == nil || owner.stringFn == nil {
		escapingRevoked.Add(1)
		if retired != nil && retired.token == token {
			retired.fail(ErrRevoked)
		}
		writeEmptyString(frame)
		return
	}
	value := ""
	func() {
		defer func() {
			if v := recover(); v != nil {
				owner.fail(fmt.Errorf("panic in an escaping closure: %v", v))
			}
		}()
		value = owner.stringFn()
	}()
	out, err := swiftstring.FromUTF8(value)
	if err != nil {
		owner.fail(err)
		out, _ = swiftstring.FromUTF8("")
	}
	*(*swiftstring.String)(unsafe.Pointer(frame)) = out
}

func invokeEscapingStringArg(box, frame uintptr) { dispatchEscapingStringArg(box, frame) }

func dispatchEscapingStringArg(box, frame uintptr) {
	token := *(*uintptr)(unsafe.Pointer(box + boxPayload))
	idx, gen := uint32(token>>32), uint32(token)
	escapings.Lock()
	var owner, retired *Escaping
	if int(idx) < len(escapings.slots) {
		s := escapings.slots[idx]
		retired = s.retired
		if s.gen == gen {
			owner = s.current
		}
	}
	escapings.Unlock()
	if owner == nil || owner.stringArgFn == nil {
		escapingRevoked.Add(1)
		if retired != nil && retired.token == token {
			retired.fail(ErrRevoked)
		}
		return
	}
	func() {
		defer func() {
			if v := recover(); v != nil {
				owner.fail(fmt.Errorf("panic in an escaping closure: %v", v))
			}
		}()
		value, err := (*swiftstring.String)(unsafe.Pointer(frame)).GoString()
		if err != nil {
			owner.fail(err)
			return
		}
		owner.stringArgFn(value)
	}()
}

func writeEmptyString(frame uintptr) {
	out, _ := swiftstring.FromUTF8("")
	*(*swiftstring.String)(unsafe.Pointer(frame)) = out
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
			if err, ok := v.(error); ok {
				e.fail(fmt.Errorf("panic in an escaping closure: %w", err))
			} else {
				e.fail(fmt.Errorf("panic in an escaping closure: %v", v))
			}
			result = 0
		}
	}()
	return fn(arg)
}

// escapingTrampoline is the invocation function Swift calls for every
// escaping () -> Int closure. See the assembly.
func escapingTrampoline()

// escapingArgTrampoline is the invocation function Swift calls for every
// escaping (Int) -> Int closure. See the assembly.
func escapingArgTrampoline()

func escapingStringTrampoline()
func escapingStringArgTrampoline()

var (
	escapingOnce                    sync.Once
	escapingInitErr                 error
	escapingCallback                uintptr
	escapingTrampolineAddr          uintptr
	escapingArgCallback             uintptr
	escapingArgTrampolineAddr       uintptr
	escapingStringCallback          uintptr
	escapingStringTrampolineAddr    uintptr
	escapingStringArgCallback       uintptr
	escapingStringArgTrampolineAddr uintptr

	swiftAllocBoxAddr      uintptr
	swiftAllocObjectAddr   uintptr
	swiftDeallocObjectAddr uintptr
	swiftReleaseAddr       uintptr
	swiftIntMetadata       uintptr

	// contextMetadata is this package's own heap metadata: a copy of the
	// metadata libswiftCore gives a Box<Int>, with the destroy function in
	// its header replaced by destroyContext. Every field but that one is
	// copied rather than invented, so nothing here is an assumption about
	// what a heap metadata contains.
	contextMetadata uintptr
	contextSize     uintptr

	// boxPayload is the distance from a box's object pointer to the Int it
	// holds. It is measured from the two words swift_allocBox answers, not
	// assumed, and every later allocation is checked against it.
	boxPayload uintptr
)

const corePath = "/usr/lib/swift/libswiftCore.dylib"

// contextAlignMask is the alignment mask of a context object's payload, one
// Int. metadataWords is how much of the metadata around the metadata pointer
// is copied: four words before it, which covers the two-word heap metadata
// header, and six after.
const (
	contextAlignMask   = 7
	metadataWordsBack  = 4
	metadataWordsAhead = 6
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
			{"swift_release", &swiftReleaseAddr},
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
		fn := escapingTrampoline
		escapingTrampolineAddr = **(**uintptr)(unsafe.Pointer(&fn))
		escapingArgCallback = purego.NewCallback(invokeEscapingArg)
		argFn := escapingArgTrampoline
		escapingArgTrampolineAddr = **(**uintptr)(unsafe.Pointer(&argFn))
		escapingStringCallback = purego.NewCallback(invokeEscapingString)
		stringFn := escapingStringTrampoline
		escapingStringTrampolineAddr = **(**uintptr)(unsafe.Pointer(&stringFn))
		escapingStringArgCallback = purego.NewCallback(invokeEscapingStringArg)
		stringArgFn := escapingStringArgTrampoline
		escapingStringArgTrampolineAddr = **(**uintptr)(unsafe.Pointer(&stringArgFn))

		// One real Box<Int>, allocated and released, is where both the
		// payload offset and the metadata come from. Neither is assumed.
		r, err := swiftcall.Invoke(swiftAllocBoxAddr, 0, 0, []swiftcall.Arg{swiftcall.Int(swiftIntMetadata)})
		if err != nil {
			escapingInitErr = err
			return
		}
		boxPayload = r.R2 - r.R1
		contextSize = boxPayload + 8
		escapingInitErr = cloneBoxMetadata(*(*uintptr)(unsafe.Pointer(r.R1)))
		swiftcall.Invoke(swiftReleaseAddr, 0, 0, []swiftcall.Arg{swiftcall.Int(r.R1)})
	})
	return escapingInitErr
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
		*(*uintptr)(unsafe.Pointer(r.R1 + i)) = *(*uintptr)(unsafe.Pointer(md - metadataWordsBack*8 + i))
	}
	contextMetadata = r.R1 + metadataWordsBack*8
	*(*uintptr)(unsafe.Pointer(contextMetadata - 16)) = purego.NewCallback(destroyContext)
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

// EscapingLive is how many escaping closures are live. A lender that closes
// what it lends leaves this where it found it.
func EscapingLive() int {
	escapings.Lock()
	defer escapings.Unlock()
	n := 0
	for _, s := range escapings.slots {
		if s.fn != nil {
			n++
		}
	}
	return n
}
