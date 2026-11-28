//go:build darwin && arm64

package swiftobjc

import (
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
)

var _ io.Closer = (*IntBlock)(nil)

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
// measured from blocks clang emitted, and the constants below are that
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

// ErrBlockRevoked is recorded on [IntBlock.Err] when an Objective-C block is
// invoked after [IntBlock.Close] or with a stale registry generation. It wraps
// [swiftcall.ErrClosed].
var ErrBlockRevoked = fmt.Errorf("objc block revoked: %w", swiftcall.ErrClosed)

// IntBlock is a Go func(int) int lent to Objective-C or Swift as a capturing,
// heap-allocated Objective-C block of type Int -> Int.
//
// The block carries BLOCK_NEEDS_FREE from allocation so _Block_copy retains it
// in place without duplicating it. Its dispose helper runs when the last
// reference is released (on whichever thread performs that release).
//
// The zero value is not usable; call [LendIntBlock]. Call [IntBlock.Close] to
// end the loan and release this package's reference. If a callee retains a
// copy past Close, the block object stays alive until all references are
// released ([IntBlock.Disposed]); invocations in that window are safely revoked
// and return 0. Its methods are safe for concurrent use.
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

// BlockRevoked reports the total number of block invocations that arrived
// after the block was closed.
func BlockRevoked() uint64 { return blockRevoked.Load() }

// BlockDisposed reports the total number of fabricated block objects freed by
// the Objective-C runtime via this package's dispose helper.
func BlockDisposed() uint64 { return blockDisposed.Load() }

// BlockPromoted reports how many times the Objective-C runtime entered this
// package's copy helper. Heap blocks carrying BLOCK_NEEDS_FREE are retained in
// place, so this remains zero in normal operation.
func BlockPromoted() uint64 { return blockPromoted.Load() }

// BlocksLive reports how many lent [IntBlock] handles have not yet been closed.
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

// BlockObjectsLive reports how many fabricated Objective-C block objects have
// not yet been disposed by the runtime, including closed blocks still retained
// by a callee.
func BlockObjectsLive() int {
	blocks.Lock()
	defer blocks.Unlock()
	return len(blocks.live)
}

// LendIntBlock lends fn to Objective-C or Swift as a heap-allocated capturing
// Int -> Int block.
//
// The caller owns the returned [*IntBlock] and must call [IntBlock.Close] when
// done. Callees may copy, store, and invoke the block from any thread until
// closed. LendIntBlock returns an error if fn is nil.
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
	if s.gen == 0 {
		s.gen = 1
	}
	b := &IntBlock{token: uintptr(idx)<<32 | uintptr(s.gen), ptr: p}
	s.fn = fn
	s.current = b
	if blocks.live == nil {
		blocks.live = make(map[uintptr]*IntBlock)
	}
	blocks.live[b.token] = b
	blocks.Unlock()

	l := (*blockLayout)(rawPointer(p))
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

// Pointer returns the Objective-C block object pointer to pass to a callee.
// It returns 0 if b is nil or once the block has been disposed by the runtime.
func (b *IntBlock) Pointer() uintptr {
	if b == nil {
		return 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.disposed {
		return 0
	}
	return b.ptr
}

// RetainWord returns the low 16 bits of the block's flags word (the runtime's
// reference count, which increments by 2 because bit 0 is the deallocating
// flag; a newly lent block reads 2). The second result is false if b is nil or
// has been disposed.
func (b *IntBlock) RetainWord() (uint32, bool) {
	if b == nil {
		return 0, false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.disposed || b.ptr == 0 {
		return 0, false
	}
	flags := atomic.LoadUint32(&(*blockLayout)(rawPointer(b.ptr)).flags)
	return flags & blockRefCountMask, true
}

// Flags returns the upper flag bits of the block's flags word (with the
// reference count masked off). The second result is false if b is nil or has
// been disposed.
func (b *IntBlock) Flags() (uint32, bool) {
	if b == nil {
		return 0, false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.disposed || b.ptr == 0 {
		return 0, false
	}
	flags := atomic.LoadUint32(&(*blockLayout)(rawPointer(b.ptr)).flags)
	return flags &^ blockRefCountMask, true
}

// Close revokes the block, drops the lent Go func from the registry, and
// releases this package's reference to the block object once via
// _Block_release.
//
// Close does not block if a callee still retains a copy; invocations in that
// window return 0 and record [ErrBlockRevoked]. Close is idempotent and safe
// to call on a nil receiver. Use [IntBlock.Disposed] and [BlockObjectsLive] to
// observe when the runtime frees the underlying block object.
func (b *IntBlock) Close() error {
	if b == nil || b.ptr == 0 {
		return nil
	}
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return nil
	}
	b.closed = true
	ptr, gone := b.ptr, b.disposed
	b.mu.Unlock()

	// The slot is retired before the release, not after. The release may
	// take the count to zero, which enters the dispose helper on this
	// thread; retiring first means the helper never finds a live func.
	idx := uint32(b.token >> 32)
	blocks.Lock()
	if int(idx) < len(blocks.slots) {
		s := blocks.slots[idx]
		if s.current == b {
			s.fn = nil
			s.current = nil
			blocks.free = append(blocks.free, idx)
		}
	}
	blocks.Unlock()

	if gone {
		// The object is already freed, so there is no reference left to
		// release and the address belongs to the allocator.
		return nil
	}
	if _, err := swiftcall.Invoke(blockReleaseAddr, 0, 0, []swiftcall.Arg{swiftcall.Int(ptr)}); err != nil {
		return fmt.Errorf("swiftobjc: _Block_release: %w", err)
	}
	return nil
}

// Err returns the first failure contained by b: a recovered panic in the lent
// func, [ErrBlockRevoked] from a post-Close invocation, or an unexpected block
// promotion. It returns nil on a nil receiver.
func (b *IntBlock) Err() error {
	if b == nil {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.err
}

// Disposed reports whether the Objective-C runtime has freed the underlying
// block object via its dispose helper. It returns false on a nil receiver.
func (b *IntBlock) Disposed() bool {
	if b == nil {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.disposed
}

func (b *IntBlock) fail(err error) {
	if b == nil {
		return
	}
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
	token := *(*uintptr)(rawPointer(blk + blockCaptureOffset))
	idx, gen := uint32(token>>32), uint32(token)

	blocks.Lock()
	var fn func(int) int
	var owner, liveOwner *IntBlock
	if int(idx) < len(blocks.slots) {
		s := blocks.slots[idx]
		if s.gen == gen {
			fn, owner = s.fn, s.current
		}
	}
	liveOwner = blocks.live[token]
	blocks.Unlock()

	if fn == nil {
		blockRevoked.Add(1)
		if liveOwner != nil {
			liveOwner.fail(ErrBlockRevoked)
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
	token := *(*uintptr)(rawPointer(blk + blockCaptureOffset))
	blockDisposed.Add(1)
	// Record the OS thread identity inside the dispose helper so tests can
	// verify foreign-thread disposal after the worker thread exits.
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
	token := *(*uintptr)(rawPointer(dst + blockCaptureOffset))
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
		copy(unsafe.Slice((*byte)(rawPointer(sig)), len(blockSignature)+1), append([]byte(blockSignature), 0))

		desc, err := cAlloc(unsafe.Sizeof(blockDescriptor{}))
		if err != nil {
			blockErr = err
			return
		}
		*(*blockDescriptor)(rawPointer(desc)) = blockDescriptor{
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
		*(*byte)(rawPointer(r.R1 + i)) = 0
	}
	return r.R1, nil
}

// rawPointer converts an ABI pointer word to an unsafe.Pointer without pointer
// arithmetic from nil, which -race's checkptr rejects for Go heap addresses.
func rawPointer(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}
