//go:build darwin && cgo

package objcblock

// synth_darwin.go synthesises the block the callbacks specification says a
// Go-side callback would have to be, so that the runtime's behaviour on it can
// be measured rather than reasoned about. Nothing here is compiled Swift: the
// block is a malloc'd C structure whose isa, copy helper, dispose helper and
// invoke pointer are all resolved or written by hand, and every helper leads
// back into Go through cgo's //export in helper_darwin.go.
//
// This code is scaffolding for internal/objcblock's measurement, not a
// callback implementation. swiftgo still refuses block-shaped callbacks; what
// this establishes is the lifetime contract such an implementation would owe.
// It lives outside _test.go only because cgo is not permitted in test files.

/*
#include <stdint.h>
#include <stdlib.h>
#include <dlfcn.h>
#include <pthread.h>

extern void *_Block_copy(const void *);
extern void _Block_release(const void *);

// The three entry points helper_darwin.go exports through cgo. They are
// declared by hand rather than by including _cgo_export.h, because that header
// is generated from these same files and is not on the include path while
// their preambles are being compiled. cgo emits unmangled C symbols for
// //export, and GoInt64 is long long, so these declarations are what the
// linker resolves against.
extern void goBlockCopyHelper(void *dst, void *src);
extern void goBlockDisposeHelper(void *blk);
extern long long goBlockInvoke(void *blk, long long arg);

// sgBlock is the literal under test: the five-field header the package's other
// measurement pinned, plus one capture word at offset 32 standing in for a
// cgo.Handle.
struct sgBlock {
	void     *isa;
	uint32_t  flags;
	uint32_t  reserved;
	void     *invoke;
	void     *descriptor;
	uintptr_t capture;
};

// sgDescriptor is the BLOCK_HAS_COPY_DISPOSE|BLOCK_HAS_SIGNATURE shape: five
// words, with the two helper slots between size and signature.
struct sgDescriptor {
	uintptr_t reserved;
	uintptr_t size;
	void (*copy)(void *dst, const void *src);
	void (*dispose)(const void *blk);
	const char *signature;
};

static void sgCopyHelper(void *dst, const void *src) {
	goBlockCopyHelper(dst, (void *)src);
}

static void sgDisposeHelper(const void *blk) {
	goBlockDisposeHelper((void *)blk);
}

static int64_t sgInvoke(void *blk, int64_t arg) {
	return goBlockInvoke(blk, arg);
}

static struct sgDescriptor sgDesc = {
	0,
	sizeof(struct sgBlock),
	sgCopyHelper,
	sgDisposeHelper,
	"q16@?0q8"
};

static uintptr_t sgMallocBlockISA(void) {
	return (uintptr_t)dlsym(RTLD_DEFAULT, "_NSConcreteMallocBlock");
}

// sgNewBlock allocates a block literal with the given flags and capture word.
static void *sgNewBlock(uint32_t flags, uintptr_t capture) {
	void *isa = dlsym(RTLD_DEFAULT, "_NSConcreteMallocBlock");
	if (isa == NULL) {
		return NULL;
	}
	struct sgBlock *b = (struct sgBlock *)calloc(1, sizeof *b);
	if (b == NULL) {
		return NULL;
	}
	b->isa = isa;
	b->flags = flags;
	b->reserved = 0;
	b->invoke = (void *)sgInvoke;
	b->descriptor = &sgDesc;
	b->capture = capture;
	return b;
}

static void sgFreeBlock(void *b) { free(b); }

static void *sgBlockCopy(void *b) { return _Block_copy(b); }
static void sgBlockRelease(void *b) { _Block_release(b); }

// sgCallInvoke enters the block through its own invoke slot, the way the
// runtime would, so that argument zero is supplied by the call and not by Go.
static int64_t sgCallInvoke(void *b, int64_t arg) {
	int64_t (*fn)(void *, int64_t);
	fn = (int64_t (*)(void *, int64_t))((struct sgBlock *)b)->invoke;
	return fn(b, arg);
}

// sgThreadWork carries a block across a pthread boundary and reports which
// thread the work ran on.
struct sgThreadWork {
	void *in;
	void *out;
	uintptr_t thread;
};

static void *sgThreadMain(void *p) {
	struct sgThreadWork *w = (struct sgThreadWork *)p;
	w->thread = (uintptr_t)pthread_self();
	w->out = _Block_copy(w->in);
	_Block_release(w->out);
	return NULL;
}

// sgCopyReleaseOnForeignThread runs a copy/release pair on a thread created by
// pthread_create, which the Go runtime has never seen, and returns that
// thread's identity.
static uintptr_t sgCopyReleaseOnForeignThread(void *b) {
	struct sgThreadWork w;
	pthread_t t;
	w.in = b;
	w.out = NULL;
	w.thread = 0;
	if (pthread_create(&t, NULL, sgThreadMain, &w) != 0) {
		return 0;
	}
	pthread_join(t, NULL);
	return w.thread;
}

static uintptr_t sgSelfThread(void) { return (uintptr_t)pthread_self(); }
*/
import "C"

import "unsafe"

// captureOffset is where a synthesised block's context word sits: immediately
// past the five-field header.
const captureOffset = 32

// synthNew allocates a block literal with the given flags and capture word,
// its isa resolved by dlsym and its descriptor holding the two helpers that
// re-enter Go. It returns nil if _NSConcreteMallocBlock does not resolve.
//
// The result is C memory. It is freed with synthFree, except when the runtime
// has taken ownership of a promoted copy, which synthRelease frees.
func synthNew(flags uint32, capture uintptr) unsafe.Pointer {
	return C.sgNewBlock(C.uint32_t(flags), C.uintptr_t(capture))
}

func synthFree(p unsafe.Pointer) { C.sgFreeBlock(p) }

func synthCopy(p unsafe.Pointer) unsafe.Pointer { return C.sgBlockCopy(p) }

func synthRelease(p unsafe.Pointer) { C.sgBlockRelease(p) }

// synthInvoke enters the block through its invoke slot.
func synthInvoke(p unsafe.Pointer, arg int64) int64 {
	return int64(C.sgCallInvoke(p, C.int64_t(arg)))
}

// synthMallocBlockISA is the address dlsym gives for _NSConcreteMallocBlock.
func synthMallocBlockISA() uintptr { return uintptr(C.sgMallocBlockISA()) }

// synthCopyReleaseOnForeignThread copies and releases the block on a fresh
// pthread and returns that thread's identity, or 0 if the thread could not be
// created.
func synthCopyReleaseOnForeignThread(p unsafe.Pointer) uintptr {
	return uintptr(C.sgCopyReleaseOnForeignThread(p))
}

// currentThread names the OS thread the caller is running on. Blocks are
// copied and released by whoever holds them, so this is how a measurement
// tells a helper that ran on the test's own thread from one that ran on a
// thread created by C and never registered with the Go runtime.
func currentThread() uintptr { return uintptr(C.sgSelfThread()) }
