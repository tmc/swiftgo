//go:build darwin && arm64

package swiftobjc

import (
	"fmt"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
)

// This file is the block half of the Objective-C adjunct: a block object
// fabricated in Go, carrying a Go func, that Objective-C and Swift copy,
// invoke and release as their own.
//
// It is deliberately separate from the selector half above it. A message send
// places a receiver in x0 and a selector in x1; a block is one pointer whose
// invoke slot is entered with the block itself as argument zero. Nothing is
// shared between them but the package.
//
// The layout is not read from a header. Block_private.h is absent from this
// SDK, so struct Block_layout, the flag bits and the descriptor shape were
// measured from blocks clang emitted -- see internal/objcblock and
// docs/specs/block-lifetime-2026-08-07.md -- and the constants below are that
// measurement, re-asserted in this package's own tests against a block the
// compiler wrote.

// blockCaptureOffset is where a fabricated block's context word sits:
// immediately past the five-field header. It is the only capture the blocks
// this package builds have, and it holds a registry token rather than a
// pointer, so nothing the Go garbage collector owns is ever stored in memory
// the Objective-C runtime copies.
const blockCaptureOffset = 32

// Block flag bits, and the two facts about the low half-word that a test which
// reads one bit at a time cannot establish.
//
// BLOCK_NEEDS_FREE, not the isa, is what makes _Block_copy a retain in place
// rather than a promotion: a literal without it is copied into a fresh
// allocation and its copy helper is called, whatever its isa says. It sits one
// bit below BLOCK_HAS_COPY_DISPOSE, so a mask check for either one passes for
// the other; the tests here assert the whole word.
const (
	blockRefCountMask   = 0xffff  // the low half of flags
	blockDeallocating   = 1 << 0  // the bottom bit of that half is a flag, not the count
	blockRefCountStep   = 2       // so the count moves by two
	blockNeedsFree      = 1 << 24 //
	blockHasCopyDispose = 1 << 25 //
	blockIsGlobal       = 1 << 28 //
	blockHasStret       = 1 << 29 // recorded, not measured: no block here sets it
	blockHasSignature   = 1 << 30 //
)

// blockLayout is the header the Objective-C runtime reads, plus this package's
// one capture word. Every offset in it is asserted against a compiler-emitted
// block in this package's tests.
type blockLayout struct {
	isa        uintptr
	flags      uint32
	reserved   uint32
	invoke     uintptr
	descriptor uintptr
	capture    uintptr
}

// blockDescriptor is the BLOCK_HAS_COPY_DISPOSE|BLOCK_HAS_SIGNATURE shape:
// five words, with the two helper slots between size and signature.
type blockDescriptor struct {
	reserved  uintptr
	size      uintptr
	copy      uintptr
	dispose   uintptr
	signature uintptr
}

// ErrBlockRevoked is reported by a block that was invoked after it was closed,
// and by one whose capture word names an earlier generation of a reused
// registry slot. It wraps [swiftcall.ErrClosed], so a caller testing for a
// closed handle finds one.
var ErrBlockRevoked = fmt.Errorf("objc block revoked: %w", swiftcall.ErrClosed)

// An IntBlock is a Go func(int) int lent to Objective-C as a capturing block
// of type Int -> Int.
//
// The block is heap-resident from birth. It declares BLOCK_NEEDS_FREE, so
// _Block_copy is a retain in place and the runtime never duplicates it behind
// this package's back; the copy helper slot is filled, because the flag that
// says the descriptor holds one must be honest, but nothing ever enters it.
// The Go func is deleted exactly once, by the dispose helper, when the last
// reference goes away -- and that release may be issued by any holder on any
// thread, which is why the deletion path is a callback rather than something
// this package schedules.
//
// The zero value is not usable; call [LendIntBlock]. The caller owns one
// reference and owes it a [IntBlock.Close]. Close ends the loan; the block
// object itself lives until every reference, this package's and every one the
// callee made, is gone. [IntBlock.Disposed] reports the second, and reports it
// because the runtime told this package so.
type IntBlock struct {
	token uintptr // slot index in the high word, generation in the low word
	ptr   uintptr // the block literal, in malloc memory

	mu       sync.Mutex
	err      error
	closed   bool
	disposed bool
}

// A blockSlot is one registry slot. Slots are reused, so the generation is
// what tells a live block from a closed predecessor that names the same slot.
type blockSlot struct {
	gen     uint32
	fn      func(int) int
	current *IntBlock
	// retired is the IntBlock of the generation immediately before the
	// current one, kept so a revoked invocation has somewhere to report.
	retired *IntBlock
}

var blocks struct {
	sync.Mutex
	slots []*blockSlot
	free  []uint32
	// live names the IntBlock that owns each block object still in
	// existence, keyed by the token in that object's capture word. It is
	// what the dispose helper looks in, and it is the one place that
	// outlives Close: the slot is reissued at Close, the block object is
	// not gone until the runtime says so.
	live map[uintptr]*IntBlock
}

var (
	// blockRevoked counts invocations that found no live block: a closed
	// one, a generation that is not the slot's, or a slot never issued.
	blockRevoked atomic.Uint64
	// blockDisposed counts entries into the dispose helper, which is once
	// per block object the runtime has freed.
	blockDisposed atomic.Uint64
	// lastDisposeThread is the pthread identity the most recent dispose
	// helper read from inside its own frame. A dispose can arrive on any
	// thread, including one the Go runtime never created, and the frame
	// the helper runs in is the only place that identity exists.
	lastDisposeThread atomic.Uint64
	// blockPromoted counts entries into the copy helper. It is zero in a
	// correct program: a block carrying BLOCK_NEEDS_FREE is retained in
	// place and never promoted, so reaching the copy helper at all means
	// the literal lost that bit and the runtime has made a duplicate this
	// package does not own.
	blockPromoted atomic.Uint64
)

// BlockRevoked reports how many block invocations arrived after the block was
// closed. It is zero in a correct program.
func BlockRevoked() uint64 { return blockRevoked.Load() }

// BlockDisposed reports how many fabricated block objects the Objective-C
// runtime has freed, counted by this package's dispose helper as the runtime
// calls it.
func BlockDisposed() uint64 { return blockDisposed.Load() }

// BlockPromoted reports how many times the runtime entered this package's copy
// helper. A block that declares BLOCK_NEEDS_FREE is never promoted, so this is
// zero in a correct program and a non-zero value means a duplicate exists that
// no [IntBlock] owns.
func BlockPromoted() uint64 { return blockPromoted.Load() }

// BlocksLive reports how many lent blocks have not been closed.
func BlocksLive() int {
	blocks.Lock()
	defer blocks.Unlock()
	n := 0
	for _, s := range blocks.slots {
		if s.fn != nil {
			n++
		}
	}
	return n
}

// BlockObjectsLive reports how many fabricated block objects exist: the ones
// this package still holds a reference to and the ones a callee kept past a
// Close. A program that closes what it lends and whose callees let go leaves
// this at zero.
func BlockObjectsLive() int {
	blocks.Lock()
	defer blocks.Unlock()
	return len(blocks.live)
}

// LendIntBlock lends fn to Objective-C as a capturing Int -> Int block. The
// caller owns the result and owes it a [IntBlock.Close]; until then a callee
// may copy the block, store it, and invoke it long after the call that was
// handed it returned, including from a thread this program did not create.
func LendIntBlock(fn func(int) int) (*IntBlock, error) {
	if fn == nil {
		return nil, fmt.Errorf("swiftobjc: LendIntBlock: nil func")
	}
	if err := initBlocks(); err != nil {
		return nil, err
	}
	p, err := allocBlock()
	if err != nil {
		return nil, err
	}

	blocks.Lock()
	var idx uint32
	if n := len(blocks.free); n > 0 {
		idx = blocks.free[n-1]
		blocks.free = blocks.free[:n-1]
	} else {
		idx = uint32(len(blocks.slots))
		blocks.slots = append(blocks.slots, &blockSlot{})
	}
	s := blocks.slots[idx]
	s.gen++
	b := &IntBlock{token: uintptr(idx)<<32 | uintptr(s.gen), ptr: p}
	s.fn = fn
	s.current = b
	if blocks.live == nil {
		blocks.live = make(map[uintptr]*IntBlock)
	}
	blocks.live[b.token] = b
	blocks.Unlock()

	l := (*blockLayout)(unsafe.Add(nil, p))
	l.isa = nsConcreteMallocBlock
	// The whole word, written once. A fresh heap block is what
	// _Block_copy's own promotion path produces: BLOCK_NEEDS_FREE set and
	// a retain count of one, which the runtime spells as 2 because the
	// bottom bit of the half-word is a deallocating flag.
	l.flags = blockNeedsFree | blockHasCopyDispose | blockHasSignature | blockRefCountStep
	l.reserved = 0
	l.invoke = cbBlockInvoke
	l.descriptor = blockDescriptorAddr
	l.capture = b.token
	return b, nil
}

// Pointer is the block object, the single word a callee is handed. It answers
// zero once the block has been disposed: the address is freed memory from then
// on, and an address the allocator has given to somebody else is the one thing
// this package will not return.
func (b *IntBlock) Pointer() uintptr {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.disposed {
		return 0
	}
	return b.ptr
}

// RetainWord is the low half of the block's flags word: the runtime's own
// reference count, in the runtime's own units. It steps by two, because the
// bottom bit is a deallocating flag rather than part of the count, so a
// freshly lent block reads 2 and one further retain takes it to 4.
//
// The second result is false once the block has been disposed, when there is
// no word left to read.
//
// This is an observation of the runtime's state, not of this package's: it is
// what separates a block the runtime treats as heap-resident from one it
// treats as global or as needing promotion, none of which a returned value can
// tell apart.
func (b *IntBlock) RetainWord() (uint32, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.disposed || b.ptr == 0 {
		return 0, false
	}
	return (*blockLayout)(unsafe.Add(nil, b.ptr)).flags & blockRefCountMask, true
}

// Flags is the block's whole flags word above the reference count. It is the
// value the runtime tests, and it is answered whole rather than masked because
// BLOCK_NEEDS_FREE sits one bit below BLOCK_HAS_COPY_DISPOSE and a check of
// either bit alone passes for the other.
//
// The second result is false once the block has been disposed.
func (b *IntBlock) Flags() (uint32, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.disposed || b.ptr == 0 {
		return 0, false
	}
	return (*blockLayout)(unsafe.Add(nil, b.ptr)).flags &^ blockRefCountMask, true
}

// Close ends the loan and gives up this package's one reference to the block
// object. A callee may still hold one, in which case the object outlives
// Close; an invocation in that window is revoked, not a use after free.
//
// Close is idempotent, and releases at most once however many times it is
// called. It does not block waiting for a callee to let go, for the reason
// [swiftcall.ErrClosed] gives: a closed thing is refused, not destroyed.
// [IntBlock.Disposed] and [BlockObjectsLive] are what report the difference.
func (b *IntBlock) Close() {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return
	}
	b.closed = true
	ptr, gone := b.ptr, b.disposed
	b.mu.Unlock()

	// The slot is retired before the release, not after. The release may
	// take the count to zero, which enters the dispose helper on this
	// thread; retiring first means the helper never finds a live func.
	idx := uint32(b.token >> 32)
	blocks.Lock()
	s := blocks.slots[idx]
	if s.current == b {
		s.fn = nil
		s.retired = b
		s.current = nil
		blocks.free = append(blocks.free, idx)
	}
	blocks.Unlock()

	if gone {
		// The object is already freed, so there is no reference left to
		// give up and the address belongs to the allocator. This is
		// reachable when a callee is handed ownership of this package's
		// reference and drops it -- the foreign-thread gate does
		// exactly that -- and releasing here would be a second free of
		// memory somebody else may already hold. A correct callee that
		// merely borrows the block cannot reach it.
		return
	}
	swiftcall.Invoke(blockReleaseAddr, 0, 0, []swiftcall.Arg{swiftcall.Int(ptr)})
}

// Err reports the first failure this block contained: a panic in the lent
// func, [ErrBlockRevoked] from an invocation after Close, or the promotion a
// block that lost BLOCK_NEEDS_FREE suffers. Objective-C is told none of them --
// an invocation of a revoked block answers zero -- so this is where the caller
// finds out.
func (b *IntBlock) Err() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.err
}

// Disposed reports whether the runtime has freed this block object: whether
// every reference to it, this package's and every one a callee made, is gone.
// It is false between a Close and a callee's last release, which is exactly
// the window in which an invocation arrives at a revoked block rather than at
// freed memory.
func (b *IntBlock) Disposed() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.disposed
}

func (b *IntBlock) fail(err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.err == nil {
		b.err = err
	}
}

// dispatchBlock is the body of every block invocation: the capture word names
// a registry slot and a generation, and only a live func of that exact
// generation runs.
func dispatchBlock(blk uintptr, arg int64) int64 {
	token := *(*uintptr)(unsafe.Add(nil, blk+blockCaptureOffset))
	idx, gen := uint32(token>>32), uint32(token)

	blocks.Lock()
	var s *blockSlot
	if int(idx) < len(blocks.slots) {
		s = blocks.slots[idx]
	}
	var fn func(int) int
	var owner, retired *IntBlock
	if s != nil {
		retired = s.retired
		if s.gen == gen {
			fn, owner = s.fn, s.current
		}
	}
	blocks.Unlock()

	if fn == nil {
		blockRevoked.Add(1)
		if retired != nil && retired.token == token {
			retired.fail(ErrBlockRevoked)
		}
		return 0
	}
	return int64(runBlock(owner, fn, int(arg)))
}

// runBlock invokes the lent func, containing a panic: above this frame is an
// Objective-C or Swift frame, which carries no Go unwind information.
func runBlock(b *IntBlock, fn func(int) int, arg int) (result int) {
	if b.Err() != nil {
		return 0
	}
	defer func() {
		if v := recover(); v != nil {
			if err, ok := v.(error); ok {
				b.fail(fmt.Errorf("panic in an objc block: %w", err))
			} else {
				b.fail(fmt.Errorf("panic in an objc block: %v", v))
			}
			result = 0
		}
	}()
	return fn(arg)
}

// disposeBlock is the descriptor's dispose helper: the runtime's only notice
// that a block object is gone. It runs on whichever thread dropped the last
// reference, which is frequently a thread the Go runtime did not create, and
// it must not free the block -- _Block_release does that itself once this
// returns.
func disposeBlock(blk uintptr) {
	token := *(*uintptr)(unsafe.Add(nil, blk+blockCaptureOffset))
	blockDisposed.Add(1)
	// The thread a dispose arrives on is a property of this tier and the
	// only place to read it is inside the helper's own frame: by the time
	// the release returns, the thread that issued it is gone. It is
	// recorded rather than asserted here, so that a gate can compare it
	// against the worker it created.
	if r, err := swiftcall.Invoke(pthreadSelfAddr, 0, 0, nil); err == nil {
		lastDisposeThread.Store(uint64(r.R1))
	}

	blocks.Lock()
	b := blocks.live[token]
	delete(blocks.live, token)
	blocks.Unlock()
	if b != nil {
		b.mu.Lock()
		b.disposed = true
		b.mu.Unlock()
	}
}

// copyBlock is the descriptor's copy helper. With BLOCK_NEEDS_FREE set it is
// unreachable, and it is filled anyway because BLOCK_HAS_COPY_DISPOSE promises
// the runtime a descriptor of the five-word shape and a null slot there would
// be a lie the runtime calls through.
//
// Reaching it is a fault, not a case to handle: the runtime has made a
// duplicate whose lifetime this package does not control, and both the
// duplicate and the original will eventually dispose the same token.
func copyBlock(dst, src uintptr) {
	blockPromoted.Add(1)
	token := *(*uintptr)(unsafe.Add(nil, dst+blockCaptureOffset))
	blocks.Lock()
	b := blocks.live[token]
	blocks.Unlock()
	if b != nil {
		b.fail(fmt.Errorf("swiftobjc: block %#x was promoted to %#x; the literal did not declare BLOCK_NEEDS_FREE", src, dst))
	}
}

var (
	blockOnce sync.Once
	blockErr  error

	nsConcreteMallocBlock uintptr
	blockCopyAddr         uintptr
	blockReleaseAddr      uintptr
	mallocAddr            uintptr
	freeAddr              uintptr
	pthreadSelfAddr       uintptr

	cbBlockInvoke  uintptr
	cbBlockCopy    uintptr
	cbBlockDispose uintptr

	// blockDescriptorAddr is the one descriptor every block this package
	// fabricates shares. It is in malloc memory rather than in a Go
	// variable: the runtime keeps the pointer inside an object it owns,
	// and a Go address handed across that boundary is neither pinned nor
	// legal, whatever a package-level variable happens to do today.
	blockDescriptorAddr uintptr
)

// blockSignature is the Objective-C type encoding of Int -> Int: a long long
// result, a block at offset 0 and a long long at offset 8, with a frame size
// of 16. It is what BLOCK_HAS_SIGNATURE promises is present.
const blockSignature = "q16@?0q8"

func initBlocks() error {
	blockOnce.Do(func() {
		for _, e := range []struct {
			name string
			dst  *uintptr
		}{
			{"_NSConcreteMallocBlock", &nsConcreteMallocBlock},
			{"_Block_copy", &blockCopyAddr},
			{"_Block_release", &blockReleaseAddr},
			{"malloc", &mallocAddr},
			{"free", &freeAddr},
			{"pthread_self", &pthreadSelfAddr},
		} {
			p, err := dl.Dlsym(dl.RTLD_DEFAULT, e.name)
			if err != nil {
				blockErr = fmt.Errorf("swiftobjc: %s: %w", e.name, err)
				return
			}
			*e.dst = p
		}

		cbBlockInvoke = purego.NewCallback(func(blk, arg uintptr) uintptr {
			return uintptr(dispatchBlock(blk, int64(arg)))
		})
		cbBlockCopy = purego.NewCallback(copyBlock)
		cbBlockDispose = purego.NewCallback(disposeBlock)

		sig, err := cAlloc(uintptr(len(blockSignature) + 1))
		if err != nil {
			blockErr = err
			return
		}
		copy(unsafe.Slice((*byte)(unsafe.Add(nil, sig)), len(blockSignature)+1), append([]byte(blockSignature), 0))

		desc, err := cAlloc(unsafe.Sizeof(blockDescriptor{}))
		if err != nil {
			blockErr = err
			return
		}
		*(*blockDescriptor)(unsafe.Add(nil, desc)) = blockDescriptor{
			reserved: 0,
			// The size the runtime is told is the size of the whole
			// literal, header and capture, which is what it copies
			// on a promotion and what it frees on a dispose.
			size:      unsafe.Sizeof(blockLayout{}),
			copy:      cbBlockCopy,
			dispose:   cbBlockDispose,
			signature: sig,
		}
		blockDescriptorAddr = desc
	})
	return blockErr
}

// allocBlock returns zeroed malloc memory the size of one block literal.
func allocBlock() (uintptr, error) {
	p, err := cAlloc(unsafe.Sizeof(blockLayout{}))
	if err != nil {
		return 0, err
	}
	return p, nil
}

// cAlloc allocates n zeroed bytes outside the Go heap. Every word the
// Objective-C runtime reads or writes lives here: it copies block literals,
// stores the descriptor pointer, and frees the literal itself, none of which
// Go memory may be subjected to.
func cAlloc(n uintptr) (uintptr, error) {
	r, err := swiftcall.Invoke(mallocAddr, 0, 0, []swiftcall.Arg{swiftcall.Int(n)})
	if err != nil {
		return 0, err
	}
	if r.R1 == 0 {
		return 0, fmt.Errorf("swiftobjc: malloc(%d) answered null", n)
	}
	for i := uintptr(0); i < n; i++ {
		*(*byte)(unsafe.Add(nil, r.R1+i)) = 0
	}
	return r.R1, nil
}
