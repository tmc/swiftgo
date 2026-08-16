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
)

// ErrRevoked is reported by an escaping closure that was invoked after it was
// revoked, and by one whose context belongs to an earlier generation of a
// reused registry slot. It wraps [swiftcall.ErrClosed]: revoking is what
// closing the owning handle does, so a caller that tests for a closed handle
// finds one.
var ErrRevoked = fmt.Errorf("escaping closure revoked: %w", swiftcall.ErrClosed)

// An Escaping is a Go func lent to Swift as an escaping closure of Swift type
// () -> Int.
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
type Escaping struct {
	token uintptr // slot index in the high word, generation in the low word
	box   uintptr // the heap box, retained by this Escaping until Close

	mu     sync.Mutex
	err    error
	closed bool
}

// An escSlot is one registry slot. Slots are reused, so the generation is
// what tells a live context from a revoked predecessor that happens to name
// the same slot: an invocation whose token carries a generation other than
// the slot's is revoked, however much of the token matches.
type escSlot struct {
	gen     uint32
	fn      func() int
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
}

// escapingRevoked counts invocations that found no live closure: a revoked
// one, a generation that is not the slot's, or a slot that was never issued.
var escapingRevoked atomic.Uint64

// EscapingRevoked reports how many escaping closures were invoked after they
// were revoked. It is zero in a correct program.
func EscapingRevoked() uint64 { return escapingRevoked.Load() }

// LendEscapingIntFunc lends fn to Swift as an escaping () -> Int closure.
// The caller owns the result and owes it a [Escaping.Close]; until then the
// Swift runtime may retain the closure and invoke it long after the call that
// installed it has returned.
func LendEscapingIntFunc(fn func() int) (*Escaping, error) {
	if err := initEscaping(); err != nil {
		return nil, err
	}
	box, err := allocBox()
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
	e := &Escaping{token: uintptr(idx)<<32 | uintptr(s.gen), box: box}
	s.fn = fn
	s.current = e
	escapings.Unlock()

	*(*uintptr)(unsafe.Pointer(box + boxPayload)) = e.token
	return e, nil
}

// Function is the first word of the thick closure value: the invocation
// function pointer.
func (e *Escaping) Function() uintptr { return escapingTrampolineAddr }

// Context is the second word: the heap box, which the callee may retain.
func (e *Escaping) Context() uintptr { return e.box }

// Close revokes the closure and releases this package's reference to the
// context box. Swift may still hold one, in which case the box outlives the
// call; invoking it then is revoked, not a use after free.
//
// Close is idempotent.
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

func (e *Escaping) fail(err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.err == nil {
		e.err = err
	}
}

// invokeEscaping is the Go callback every escaping closure is invoked
// through. Its argument is the context box the trampoline moved out of x20.
func invokeEscaping(box uintptr) int64 {
	token := *(*uintptr)(unsafe.Pointer(box + boxPayload))
	idx, gen := uint32(token>>32), uint32(token)

	escapings.Lock()
	var s *escSlot
	if int(idx) < len(escapings.slots) {
		s = escapings.slots[idx]
	}
	var fn func() int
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
	return int64(runEscaping(owner, fn))
}

// runEscaping invokes the lent func, containing a panic for the reason
// loanBody.run does: above this frame is a Swift frame, which carries no Go
// unwind information.
func runEscaping(e *Escaping, fn func() int) (result int) {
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
	return fn()
}

// escapingTrampoline is the invocation function Swift calls for every
// escaping closure. See the assembly.
func escapingTrampoline()

var (
	escapingOnce           sync.Once
	escapingInitErr        error
	escapingCallback       uintptr
	escapingTrampolineAddr uintptr

	swiftAllocBoxAddr uintptr
	swiftReleaseAddr  uintptr
	swiftIntMetadata  uintptr

	// boxPayload is the distance from a box's object pointer to the Int it
	// holds. It is measured from the two words swift_allocBox answers, not
	// assumed, and every later allocation is checked against it.
	boxPayload uintptr
)

const corePath = "/usr/lib/swift/libswiftCore.dylib"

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

		// Measure the payload offset from a box that is allocated and
		// immediately released.
		r, err := swiftcall.Invoke(swiftAllocBoxAddr, 0, 0, []swiftcall.Arg{swiftcall.Int(swiftIntMetadata)})
		if err != nil {
			escapingInitErr = err
			return
		}
		boxPayload = r.R2 - r.R1
		swiftcall.Invoke(swiftReleaseAddr, 0, 0, []swiftcall.Arg{swiftcall.Int(r.R1)})
	})
	return escapingInitErr
}

// allocBox answers a reference-counted heap box holding one Int, owned at +1
// by the caller. The box is what Swift retains when it stores the closure.
func allocBox() (uintptr, error) {
	r, err := swiftcall.Invoke(swiftAllocBoxAddr, 0, 0, []swiftcall.Arg{swiftcall.Int(swiftIntMetadata)})
	if err != nil {
		return 0, err
	}
	if r.R1 == 0 {
		return 0, fmt.Errorf("swiftclosure: swift_allocBox answered a null box")
	}
	if r.R2-r.R1 != boxPayload {
		swiftcall.Invoke(swiftReleaseAddr, 0, 0, []swiftcall.Arg{swiftcall.Int(r.R1)})
		return 0, fmt.Errorf("swiftclosure: box payload at %d, want %d", r.R2-r.R1, boxPayload)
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
