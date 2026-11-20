//go:build darwin && arm64

package swiftobjc

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
)

// D2b-2's package-level gates: what the Objective-C runtime does to a block
// this package fabricated, measured rather than assumed.
//
// The order matters. TestBlockLayoutMatchesTheCompiler comes first because
// every test below it reads fields through blockLayout, so if that struct is
// wrong they are all reading the wrong words and would still agree with each
// other.

// compilerBlockSource exports one capturing block, produced by copying a stack
// block in a load-time constructor, so that the flags and the descriptor shape
// this package writes can be compared against what clang and the runtime
// produce for a block of the same kind.
const compilerBlockSource = `
#include <stdlib.h>
extern void *_Block_copy(const void *);

void *swiftgoHeapBlock;

__attribute__((constructor))
static void init(void) {
	int captured = 42;
	void (^inner)(void) = ^{ (void)captured; };
	void (^outer)(void) = ^{ inner(); };
	swiftgoHeapBlock = _Block_copy((const void *)outer);
}
`

func compilerHeapBlock(t *testing.T) *blockLayout {
	t.Helper()
	clang, err := exec.LookPath("clang")
	if err != nil {
		t.Skipf("clang unavailable: %v", err)
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "block.c")
	if err := os.WriteFile(src, []byte(compilerBlockSource), 0o644); err != nil {
		t.Fatal(err)
	}
	lib := filepath.Join(dir, "libblock.dylib")
	if out, err := exec.Command(clang, "-dynamiclib", "-fblocks", "-O0", "-o", lib, src).CombinedOutput(); err != nil {
		t.Skipf("clang: %v\n%s", err, out)
	}
	h, err := dl.Dlopen(lib, dl.RTLD_NOW)
	if err != nil {
		t.Skipf("dlopen: %v", err)
	}
	t.Cleanup(func() { dl.Dlclose(h) })
	p, err := dl.Dlsym(h, "swiftgoHeapBlock")
	if err != nil {
		t.Fatalf("dlsym swiftgoHeapBlock: %v", err)
	}
	b := *(*uintptr)(unsafe.Add(nil, p))
	if b == 0 {
		t.Fatal("swiftgoHeapBlock is null")
	}
	return (*blockLayout)(unsafe.Add(nil, b))
}

func lendBlock(t *testing.T, fn func(int) int) *IntBlock {
	t.Helper()
	b, err := LendIntBlock(fn)
	if err != nil {
		t.Fatalf("LendIntBlock: %v", err)
	}
	return b
}

// blockCopy and blockRelease issue the runtime's own copy and release the way
// a callee would, from this thread.
func blockCopy(t *testing.T, p uintptr) uintptr {
	t.Helper()
	if err := initBlocks(); err != nil {
		t.Fatal(err)
	}
	r, err := swiftcall.Invoke(blockCopyAddr, 0, 0, []swiftcall.Arg{swiftcall.Int(p)})
	if err != nil {
		t.Fatal(err)
	}
	return r.R1
}

func blockRelease(t *testing.T, p uintptr) {
	t.Helper()
	if err := initBlocks(); err != nil {
		t.Fatal(err)
	}
	if _, err := swiftcall.Invoke(blockReleaseAddr, 0, 0, []swiftcall.Arg{swiftcall.Int(p)}); err != nil {
		t.Fatal(err)
	}
}

// blockInvoke enters a block through its own invoke slot, the way the runtime
// does, so that argument zero is supplied by the call and not by Go.
func blockInvoke(t *testing.T, p uintptr, arg int64) int64 {
	t.Helper()
	l := (*blockLayout)(unsafe.Add(nil, p))
	r, err := swiftcall.Invoke(l.invoke, 0, 0, []swiftcall.Arg{swiftcall.Int(p), swiftcall.Int(uintptr(arg))})
	if err != nil {
		t.Fatal(err)
	}
	return int64(r.R1)
}

// TestBlockLayoutMatchesTheCompiler pins this package's struct against the one
// clang used. Block_private.h is not in this SDK, so the layout is not read
// from a header: the compiler's own heap block is the oracle.
func TestBlockLayoutMatchesTheCompiler(t *testing.T) {
	tests := []struct {
		field string
		got   uintptr
		want  uintptr
	}{
		{"isa", unsafe.Offsetof(blockLayout{}.isa), 0},
		{"flags", unsafe.Offsetof(blockLayout{}.flags), 8},
		{"reserved", unsafe.Offsetof(blockLayout{}.reserved), 12},
		{"invoke", unsafe.Offsetof(blockLayout{}.invoke), 16},
		{"descriptor", unsafe.Offsetof(blockLayout{}.descriptor), 24},
		{"capture", unsafe.Offsetof(blockLayout{}.capture), blockCaptureOffset},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("offsetof(blockLayout.%s) = %d, want %d", tt.field, tt.got, tt.want)
		}
	}
	if got, want := unsafe.Sizeof(blockLayout{}), uintptr(blockCaptureOffset+8); got != want {
		t.Errorf("sizeof(blockLayout) = %d, want %d: the header plus one capture word", got, want)
	}
	if got := unsafe.Sizeof(blockDescriptor{}); got != 40 {
		t.Errorf("sizeof(blockDescriptor) = %d, want 40: five words", got)
	}

	c := compilerHeapBlock(t)
	isa, err := dl.Dlsym(dl.RTLD_DEFAULT, "_NSConcreteMallocBlock")
	if err != nil {
		t.Fatalf("dlsym _NSConcreteMallocBlock: %v", err)
	}
	if c.isa != isa {
		t.Errorf("the compiler's heap block isa = %#x, want _NSConcreteMallocBlock at %#x", c.isa, isa)
	}
	// The whole word above the reference count, not a mask: BLOCK_NEEDS_FREE
	// sits one bit below BLOCK_HAS_COPY_DISPOSE, so a mask check for one
	// passes for the other and a wrong bit number survives.
	if want := uint32(blockNeedsFree | blockHasCopyDispose | blockHasSignature); c.flags&^blockRefCountMask != want {
		t.Errorf("the compiler's heap block flags = %#08x, want exactly %#08x above the count", c.flags, want)
	}
	// The compiler's block is what pins the units of the low half-word: a
	// block the runtime has just promoted holds one reference and spells it
	// 2, because the bottom bit is a deallocating flag.
	if got := c.flags & blockRefCountMask; got != blockRefCountStep {
		t.Errorf("the compiler's freshly copied heap block reads %d, want %d: the count steps by two and the bottom bit is %#x",
			got, blockRefCountStep, uint32(blockDeallocating))
	}
}

// TestLentBlockIsTheHeapShape is the fabrication gate: the literal this
// package writes carries exactly the words the runtime will read, before any
// runtime call touches it, and it carries the same flags the compiler's own
// heap block does.
func TestLentBlockIsTheHeapShape(t *testing.T) {
	b := lendBlock(t, func(x int) int { return x })
	defer b.Close()

	p := b.Pointer()
	if p == 0 {
		t.Fatal("Pointer is zero on a freshly lent block")
	}
	l := (*blockLayout)(unsafe.Add(nil, p))

	isa, err := dl.Dlsym(dl.RTLD_DEFAULT, "_NSConcreteMallocBlock")
	if err != nil {
		t.Fatal(err)
	}
	if l.isa != isa {
		t.Errorf("isa = %#x, want _NSConcreteMallocBlock at %#x", l.isa, isa)
	}
	want := uint32(blockNeedsFree | blockHasCopyDispose | blockHasSignature)
	if got, ok := b.Flags(); !ok || got != want {
		t.Errorf("flags above the count = %#08x (ok=%v), want exactly %#08x", got, ok, want)
	}
	if got, ok := b.RetainWord(); !ok || got != blockRefCountStep {
		t.Errorf("retain word = %d (ok=%v), want %d, one reference in the runtime's units", got, ok, blockRefCountStep)
	}
	if l.reserved != 0 {
		t.Errorf("reserved = %#x, want 0", l.reserved)
	}
	if l.invoke == 0 {
		t.Error("invoke is null")
	}
	if l.capture != b.token {
		t.Errorf("capture = %#x, want the registry token %#x", l.capture, b.token)
	}

	d := (*blockDescriptor)(unsafe.Add(nil, l.descriptor))
	if d.reserved != 0 {
		t.Errorf("descriptor.reserved = %#x, want 0", d.reserved)
	}
	if want := unsafe.Sizeof(blockLayout{}); d.size != want {
		t.Errorf("descriptor.size = %d, want %d: the header plus one capture word", d.size, want)
	}
	if d.copy == 0 || d.dispose == 0 {
		t.Errorf("copy = %#x, dispose = %#x, want both non-null when BLOCK_HAS_COPY_DISPOSE is set", d.copy, d.dispose)
	}
	if d.signature == 0 {
		t.Error("descriptor.signature is null while BLOCK_HAS_SIGNATURE is set")
	}
	if got := unsafe.String((*byte)(unsafe.Add(nil, d.signature)), len(blockSignature)); got != blockSignature {
		t.Errorf("descriptor.signature = %q, want %q", got, blockSignature)
	}
}

// TestLentBlockInvokeCarriesItsCapture is the property the whole tier rests
// on: invoke receives the block as argument zero, so the Go func reached
// through it recovers its own registry token from offset 32 rather than from
// anything Go already held.
func TestLentBlockInvokeCarriesItsCapture(t *testing.T) {
	tests := []struct {
		name string
		arg  int64
		want int64
	}{
		{"positive", 3, 3*7 + 1},
		{"zero", 0, 1},
		{"negative", -5, -5*7 + 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ran := 0
			b := lendBlock(t, func(x int) int { ran++; return x*7 + 1 })
			defer b.Close()
			if got := blockInvoke(t, b.Pointer(), tt.arg); got != tt.want {
				t.Errorf("invoke(%d) = %d, want %d", tt.arg, got, tt.want)
			}
			if ran != 1 {
				t.Errorf("the lent func ran %d times, want 1", ran)
			}
			if err := b.Err(); err != nil {
				t.Errorf("Err = %v, want nil", err)
			}
		})
	}
}

// TestTwoLentBlocksAreDistinct measures that the capture word, not the invoke
// pointer, is what selects the Go func. Every block this package fabricates
// shares one invoke trampoline and one descriptor, so two blocks that ran the
// same func would be indistinguishable from a tier that ignored the capture.
func TestTwoLentBlocksAreDistinct(t *testing.T) {
	one := lendBlock(t, func(x int) int { return x + 1 })
	defer one.Close()
	two := lendBlock(t, func(x int) int { return x + 2 })
	defer two.Close()

	lo := (*blockLayout)(unsafe.Add(nil, one.Pointer()))
	lt := (*blockLayout)(unsafe.Add(nil, two.Pointer()))
	if lo.invoke != lt.invoke {
		t.Fatalf("the two blocks have different invoke pointers, %#x and %#x; the capture is not what distinguishes them", lo.invoke, lt.invoke)
	}
	if lo.descriptor != lt.descriptor {
		t.Fatalf("the two blocks have different descriptors, %#x and %#x", lo.descriptor, lt.descriptor)
	}
	if lo.capture == lt.capture {
		t.Fatalf("both blocks carry capture %#x; the tokens are not distinct", lo.capture)
	}
	if got := blockInvoke(t, one.Pointer(), 10); got != 11 {
		t.Errorf("first block answered %d, want 11", got)
	}
	if got := blockInvoke(t, two.Pointer(), 10); got != 12 {
		t.Errorf("second block answered %d, want 12", got)
	}
}

// TestBlockCopyIsARetainInPlace is the lifetime contract stated directly.
// BLOCK_NEEDS_FREE, not the isa, is what decides: with it, _Block_copy hands
// back the same pointer, steps the count by two and never consults the
// descriptor. Without it the runtime would promote, and the copy helper this
// package fills would run -- which is what BlockPromoted counts.
func TestBlockCopyIsARetainInPlace(t *testing.T) {
	promotedBefore := BlockPromoted()
	disposedBefore := BlockDisposed()
	b := lendBlock(t, func(x int) int { return x })
	p := b.Pointer()

	steps := []struct {
		name string
		do   func()
		want uint32
	}{
		{"as lent", func() {}, 2},
		{"after copy #1", func() {
			if c := blockCopy(t, p); c != p {
				t.Fatalf("_Block_copy returned %#x, want the same pointer %#x: the literal did not declare BLOCK_NEEDS_FREE", c, p)
			}
		}, 4},
		{"after copy #2", func() {
			if c := blockCopy(t, p); c != p {
				t.Fatalf("_Block_copy returned %#x, want the same pointer %#x", c, p)
			}
		}, 6},
		{"after release #1", func() { blockRelease(t, p) }, 4},
		{"after release #2", func() { blockRelease(t, p) }, 2},
	}
	for _, s := range steps {
		s.do()
		got, ok := b.RetainWord()
		if !ok {
			t.Fatalf("%s: the block is already disposed", s.name)
		}
		if got != s.want {
			t.Errorf("%s: retain word = %d, want %d", s.name, got, s.want)
		}
		if got := BlockPromoted() - promotedBefore; got != 0 {
			t.Fatalf("%s: the copy helper ran %d times; a BLOCK_NEEDS_FREE block is never promoted", s.name, got)
		}
		if got := BlockDisposed() - disposedBefore; got != 0 {
			t.Fatalf("%s: the dispose helper ran %d times before the last release", s.name, got)
		}
	}

	// The last reference is this package's, and Close gives it up.
	b.Close()
	if got := BlockDisposed() - disposedBefore; got != 1 {
		t.Errorf("dispose ran %d times after the final release, want 1", got)
	}
	if !b.Disposed() {
		t.Error("Disposed is false after the last release")
	}
	if b.Pointer() != 0 {
		t.Error("Pointer answers a freed address")
	}
	if _, ok := b.RetainWord(); ok {
		t.Error("RetainWord reads a freed block")
	}
}

// TestBlockOutlivesCloseWhileHeld is the window Close does not close. A callee
// that copied the block still holds a reference, so Close revokes the loan
// without freeing the object; an invocation that arrives in that window is
// refused rather than running freed Go state, and the object disposes when the
// callee finally lets go.
func TestBlockOutlivesCloseWhileHeld(t *testing.T) {
	revokedBefore := BlockRevoked()
	disposedBefore := BlockDisposed()
	ran := 0
	b := lendBlock(t, func(x int) int { ran++; return x })
	p := b.Pointer()

	if c := blockCopy(t, p); c != p {
		t.Fatalf("_Block_copy returned %#x, want %#x", c, p)
	}
	b.Close()

	if b.Disposed() {
		t.Fatal("the block was disposed while the callee still held it")
	}
	if got := BlockDisposed() - disposedBefore; got != 0 {
		t.Fatalf("dispose ran %d times while a reference was outstanding", got)
	}
	if got := blockInvoke(t, p, 5); got != 0 {
		t.Errorf("an invocation after Close answered %d, want 0", got)
	}
	if ran != 0 {
		t.Errorf("the lent func ran %d times after Close, want 0", ran)
	}
	if got := BlockRevoked() - revokedBefore; got != 1 {
		t.Errorf("BlockRevoked rose by %d, want 1", got)
	}
	if !errors.Is(b.Err(), ErrBlockRevoked) {
		t.Errorf("Err after a revoked invocation = %v, want ErrBlockRevoked", b.Err())
	}

	blockRelease(t, p)
	if got := BlockDisposed() - disposedBefore; got != 1 {
		t.Errorf("dispose ran %d times after the callee released, want 1", got)
	}
	if !b.Disposed() {
		t.Error("Disposed is false after the callee released")
	}
}

// TestCloseIsIdempotent states the other half of the contract: Close releases
// at most once however many times it is called, so a deferred Close beside an
// explicit one does not free a block twice.
func TestCloseIsIdempotent(t *testing.T) {
	disposedBefore := BlockDisposed()
	b := lendBlock(t, func(x int) int { return x })
	b.Close()
	b.Close()
	b.Close()
	if got := BlockDisposed() - disposedBefore; got != 1 {
		t.Errorf("dispose ran %d times for three Closes, want 1", got)
	}
}

// TestLendAndCloseBalance requires a loop that lends and closes to leave the
// registry and the runtime where it found them. A slot that is not reissued,
// or a block object that never disposes, is invisible in every other test here
// because each of them answers the right number regardless.
func TestLendAndCloseBalance(t *testing.T) {
	liveBefore, objectsBefore := BlocksLive(), BlockObjectsLive()
	disposedBefore := BlockDisposed()
	const n = 64
	for i := range n {
		b := lendBlock(t, func(x int) int { return x + i })
		if got := blockInvoke(t, b.Pointer(), 1); got != int64(1+i) {
			t.Fatalf("round %d answered %d, want %d", i, got, 1+i)
		}
		b.Close()
	}
	if got := BlocksLive(); got != liveBefore {
		t.Errorf("BlocksLive = %d, want %d: a slot was not reissued", got, liveBefore)
	}
	if got := BlockObjectsLive(); got != objectsBefore {
		t.Errorf("BlockObjectsLive = %d, want %d: a block object was not disposed", got, objectsBefore)
	}
	if got := BlockDisposed() - disposedBefore; got != n {
		t.Errorf("dispose ran %d times for %d blocks, want %d", got, n, n)
	}
}

// TestBlockPanicIsContained requires a panic in a lent func to stop at the
// block boundary rather than unwind into a frame with no Go unwind
// information, and to be reported to the owner.
func TestBlockPanicIsContained(t *testing.T) {
	b := lendBlock(t, func(x int) int { panic("block panic") })
	defer b.Close()
	if got := blockInvoke(t, b.Pointer(), 1); got != 0 {
		t.Errorf("a panicking block answered %d, want the shape's zero value", got)
	}
	if b.Err() == nil {
		t.Error("Err is nil after a panic in the lent func")
	}
}

// TestBlockDisposeArrivesFromAnUnattachedThread is D2b-2's foreign-thread
// measurement, and it is deliberately not the shape internal/objcblock uses.
//
// That package spawns its worker with a purego callback as the pthread start
// routine, so the thread is already executing Go -- and therefore already
// attached -- before it issues the copy and release that reach the helpers.
// The identities it compares are real, but the property "the helper entered Go
// from a thread the runtime had never seen" is not what it measures.
//
// Here the start routine is _Block_release itself, the address dlsym answers,
// with the block as its argument. A pthread start routine and _Block_release
// have compatible arm64 signatures -- one pointer in, a result register the
// caller ignores -- so the worker runs no Go code at all until the runtime
// drops the last reference and calls this package's dispose helper. There is
// no Go frame beneath that entry.
func TestBlockDisposeArrivesFromAnUnattachedThread(t *testing.T) {
	if err := initBlocks(); err != nil {
		t.Fatal(err)
	}
	create, err := dl.Dlsym(dl.RTLD_DEFAULT, "pthread_create")
	if err != nil {
		t.Fatal(err)
	}
	join, err := dl.Dlsym(dl.RTLD_DEFAULT, "pthread_join")
	if err != nil {
		t.Fatal(err)
	}
	self, err := dl.Dlsym(dl.RTLD_DEFAULT, "pthread_self")
	if err != nil {
		t.Fatal(err)
	}

	// The start routine is the runtime's own release, not a callback of
	// ours. Asserting that is what makes the thread unattached rather than
	// merely different: a purego callback here would attach the thread
	// before the helper ever ran.
	if blockReleaseAddr == cbBlockDispose || blockReleaseAddr == cbBlockInvoke || blockReleaseAddr == cbBlockCopy {
		t.Fatalf("the start routine %#x is one of this package's callbacks; the thread would be attached before the helper ran", blockReleaseAddr)
	}

	b := lendBlock(t, func(x int) int { return x })
	// The dispose helper does not run the lent func, so the identity it
	// reports is the one it read inside its own frame and stored. A hop
	// back onto the test's thread, or a helper that never reached Go,
	// would leave that equal to the home thread or unchanged.
	lastDisposeThread.Store(0)

	home, err := swiftcall.Invoke(self, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}

	var thread uintptr
	r, err := swiftcall.Invoke(create, 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(unsafe.Pointer(&thread))),
		swiftcall.Int(0),
		swiftcall.Int(blockReleaseAddr),
		swiftcall.Int(b.Pointer()),
	})
	if err != nil {
		t.Fatal(err)
	}
	if int32(r.R1) != 0 {
		t.Fatalf("pthread_create = %d", int32(r.R1))
	}
	if _, err := swiftcall.Invoke(join, 0, 0, []swiftcall.Arg{swiftcall.Int(thread), swiftcall.Int(0)}); err != nil {
		t.Fatal(err)
	}

	if !b.Disposed() {
		t.Fatal("the block was not disposed by the foreign thread's release")
	}
	helperThread := uintptr(lastDisposeThread.Load())
	if helperThread == 0 {
		t.Fatal("the dispose helper did not reach Go from the foreign thread")
	}
	if helperThread == home.R1 {
		t.Fatalf("the dispose helper ran on the test's own thread %#x; nothing unattached was exercised", home.R1)
	}
	if helperThread != thread {
		t.Errorf("the dispose helper ran on pthread %#x, want the worker %#x", helperThread, thread)
	}
	t.Logf("lent on pthread %#x, disposed on pthread %#x", home.R1, helperThread)

	// The worker was handed this package's only reference and dropped it,
	// so the object is already gone. Close must not release again: the
	// address belongs to the allocator now, and a second _Block_release on
	// it is a free of memory somebody else may hold. It survives here only
	// because the freed bytes still read as a latched-zero count, which is
	// luck rather than a contract.
	disposedAfter := BlockDisposed()
	b.Close()
	b.Close()
	if got := BlockDisposed() - disposedAfter; got != 0 {
		t.Errorf("Close after the object was freed disposed %d more blocks, want 0", got)
	}
}

// TestBlockInvokeArrivesFromAnUnattachedThread is the invocation half of the
// same property. The start routine is the block's own invoke slot, which takes
// the block in the first argument register exactly as a pthread start routine
// takes its argument, so the Go func runs on a thread that has executed no Go
// code before it.
func TestBlockInvokeArrivesFromAnUnattachedThread(t *testing.T) {
	if err := initBlocks(); err != nil {
		t.Fatal(err)
	}
	create, err := dl.Dlsym(dl.RTLD_DEFAULT, "pthread_create")
	if err != nil {
		t.Fatal(err)
	}
	join, err := dl.Dlsym(dl.RTLD_DEFAULT, "pthread_join")
	if err != nil {
		t.Fatal(err)
	}
	self, err := dl.Dlsym(dl.RTLD_DEFAULT, "pthread_self")
	if err != nil {
		t.Fatal(err)
	}
	home, err := swiftcall.Invoke(self, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}

	var ran int
	var funcThread uintptr
	b := lendBlock(t, func(x int) int {
		ran++
		if r, err := swiftcall.Invoke(self, 0, 0, nil); err == nil {
			funcThread = r.R1
		}
		return x
	})
	defer b.Close()

	p := b.Pointer()
	invoke := (*blockLayout)(unsafe.Add(nil, p)).invoke
	var thread uintptr
	r, err := swiftcall.Invoke(create, 0, 0, []swiftcall.Arg{
		swiftcall.Int(uintptr(unsafe.Pointer(&thread))),
		swiftcall.Int(0),
		swiftcall.Int(invoke),
		swiftcall.Int(p),
	})
	if err != nil {
		t.Fatal(err)
	}
	if int32(r.R1) != 0 {
		t.Fatalf("pthread_create = %d", int32(r.R1))
	}
	if _, err := swiftcall.Invoke(join, 0, 0, []swiftcall.Arg{swiftcall.Int(thread), swiftcall.Int(0)}); err != nil {
		t.Fatal(err)
	}

	if ran != 1 {
		t.Fatalf("the lent func ran %d times on the foreign thread, want 1", ran)
	}
	if funcThread == 0 {
		t.Fatal("the lent func read no thread identity")
	}
	if funcThread == home.R1 {
		t.Fatalf("the lent func ran on the test's own thread %#x", home.R1)
	}
	if funcThread != thread {
		t.Errorf("the lent func ran on pthread %#x, want the worker %#x", funcThread, thread)
	}
	if err := b.Err(); err != nil {
		t.Errorf("Err after a foreign-thread invocation = %v, want nil", err)
	}
	t.Logf("invoked on pthread %#x, home is %#x", funcThread, home.R1)
}

// TestBlockHasStretIsNotMeasured states what this package does not establish,
// so the constant is not mistaken for a measured one. BLOCK_HAS_STRET concerns
// indirect struct return, which arm64 handles through the indirect result
// register rather than a separate convention, and no block here sets it.
func TestBlockHasStretIsNotMeasured(t *testing.T) {
	if blockHasStret != 1<<29 {
		t.Fatalf("blockHasStret = %#x, want 1<<29", uint32(blockHasStret))
	}
	if blockIsGlobal != 1<<28 {
		t.Fatalf("blockIsGlobal = %#x, want 1<<28", uint32(blockIsGlobal))
	}
	t.Log("BLOCK_HAS_STRET is recorded from documentation, not measured here")
}
