//go:build darwin

// Package objcblock holds the measurement behind the block tier of the
// callbacks specification. swiftgo refuses block-shaped callbacks, and this
// package exists to establish what building one would require rather than to
// build one. Its non-test files hold only the scaffolding a measurement needs
// and cannot have in a test file: cgo is not permitted in _test.go, and the
// synthesised block in synth_darwin.go needs both a C literal and the
// //export entry points in helper_darwin.go.
//
// The layout of an Objective-C block is not in any header this SDK ships.
// Block.h declares only Block_copy and Block_release; Block_private.h, which
// holds struct Block_layout and the flag values, is not present. So the layout
// is measured here from blocks the compiler emitted, not read from a header
// and trusted.
package objcblock

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
)

// block is the layout under test. Every offset in it is an assertion, checked
// below against blocks clang produced.
type block struct {
	isa        uintptr
	flags      uint32
	reserved   uint32
	invoke     uintptr
	descriptor uintptr
}

// descriptor is the common prefix of a block descriptor. The fields past size
// depend on the flags: copy and dispose helpers appear only when
// blockHasCopyDispose is set, and the signature pointer follows whichever of
// those are present.
type descriptor struct {
	reserved uintptr
	size     uintptr
}

// Block flag bits. These are the values the runtime and clang agree on; the
// two this suite exercises are asserted below, and the two it does not are
// named here so that a later measurement has somewhere to land.
const (
	blockRefCountMask   = 0xffff  // the low half of flags is a retain count
	blockNeedsFree      = 1 << 24 // asserted by TestCapturingBlockLayout
	blockHasCopyDispose = 1 << 25 // asserted by TestCapturingBlockLayout
	blockIsGlobal       = 1 << 28 // asserted by TestGlobalBlockLayout
	blockHasSignature   = 1 << 30 // asserted by both
	blockHasStret       = 1 << 29 // not measured: see TestBlockFlagsNotMeasured
)

// blockSource exports two blocks as global variables so that reading them
// needs only dlsym, with no call into the library. The global block is a
// file-scope block literal, which clang emits as a constant. The malloc block
// is produced by copying a capturing stack block in a load-time constructor.
const blockSource = `
#include <stdlib.h>
extern void *_Block_copy(const void *);

void *swiftgoGlobalBlock = (void *)^{ };
void *swiftgoMallocBlock;

__attribute__((constructor))
static void init(void) {
	int captured = 42;
	void *obj = malloc(1);
	// The malloc'd pointer is captured as a __block-free object-shaped
	// value only if it is a block or an ObjC object, so capture another
	// block instead: that is what forces copy and dispose helpers.
	void (^inner)(void) = ^{ (void)captured; };
	void (^outer)(void) = ^{ inner(); (void)obj; };
	swiftgoMallocBlock = _Block_copy((const void *)outer);
}
`

// buildBlockDylib compiles blockSource and returns the loaded handle.
func buildBlockDylib(t *testing.T) uintptr {
	t.Helper()
	clang, err := exec.LookPath("clang")
	if err != nil {
		t.Skipf("clang unavailable: %v", err)
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "block.c")
	if err := os.WriteFile(src, []byte(blockSource), 0o644); err != nil {
		t.Fatal(err)
	}
	lib := filepath.Join(dir, "libblock.dylib")
	cmd := exec.Command(clang, "-dynamiclib", "-fblocks", "-O0", "-o", lib, src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("clang: %v\n%s", err, out)
	}
	h, err := dl.Dlopen(lib, dl.RTLD_NOW)
	if err != nil {
		t.Skipf("dlopen: %v", err)
	}
	t.Cleanup(func() { dl.Dlclose(h) })
	return h
}

// loadBlock reads the block pointer held in the named exported variable.
func loadBlock(t *testing.T, h uintptr, name string) *block {
	t.Helper()
	p, err := dl.Dlsym(h, name)
	if err != nil {
		t.Fatalf("dlsym %s: %v", name, err)
	}
	b := *(*uintptr)(unsafe.Add(nil, p))
	if b == 0 {
		t.Fatalf("%s is null", name)
	}
	return (*block)(unsafe.Add(nil, b))
}

// isa returns the address of one of the runtime's block class symbols.
func isa(t *testing.T, name string) uintptr {
	t.Helper()
	p, err := dl.Dlsym(dl.RTLD_DEFAULT, name)
	if err != nil {
		t.Fatalf("dlsym %s: %v", name, err)
	}
	return p
}

// TestBlockStructMatchesCompilerLayout is the load-bearing check: it pins the
// Go struct's field offsets against the ones clang used. Everything else in
// this file reads fields through that struct, so if it is wrong they are all
// reading the wrong words and would still agree with each other.
func TestBlockStructMatchesCompilerLayout(t *testing.T) {
	tests := []struct {
		field string
		got   uintptr
		want  uintptr
	}{
		{"isa", unsafe.Offsetof(block{}.isa), 0},
		{"flags", unsafe.Offsetof(block{}.flags), 8},
		{"reserved", unsafe.Offsetof(block{}.reserved), 12},
		{"invoke", unsafe.Offsetof(block{}.invoke), 16},
		{"descriptor", unsafe.Offsetof(block{}.descriptor), 24},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("offsetof(block.%s) = %d, want %d", tt.field, tt.got, tt.want)
		}
	}
	if got := unsafe.Sizeof(block{}); got != 32 {
		t.Errorf("sizeof(block) = %d, want 32", got)
	}
}

// TestGlobalBlockLayout reads a captureless block literal. The descriptor's
// size field is the independent check on the struct layout: the compiler wrote
// the size of the literal it emitted, so a size of 32 is the compiler
// agreeing that a captureless block is exactly the five-field header.
func TestGlobalBlockLayout(t *testing.T) {
	h := buildBlockDylib(t)
	b := loadBlock(t, h, "swiftgoGlobalBlock")

	if want := isa(t, "_NSConcreteGlobalBlock"); b.isa != want {
		t.Errorf("isa = %#x, want _NSConcreteGlobalBlock at %#x", b.isa, want)
	}
	// The whole word is asserted, not the bits of interest one at a time.
	// A mask check passes for any flag value that happens to share a bit
	// with the name being tested, which is how a wrong bit number survives:
	// BLOCK_NEEDS_FREE sits one bit below BLOCK_HAS_COPY_DISPOSE and is set
	// on every heap block, so a check for the latter alone cannot tell the
	// two apart. Naming the exact value the compiler emitted can.
	//
	// A global block is statically allocated, so it holds no retain count
	// and needs no free; it captures nothing, so it needs no copy or
	// dispose helper. What remains is that it is global and that clang
	// appended a type signature.
	if want := uint32(blockIsGlobal | blockHasSignature); b.flags != want {
		t.Errorf("flags = %#08x, want exactly %#08x (BLOCK_IS_GLOBAL|BLOCK_HAS_SIGNATURE)", b.flags, want)
	}
	if b.reserved != 0 {
		t.Errorf("reserved = %#x, want 0", b.reserved)
	}
	if b.invoke == 0 {
		t.Error("invoke is null")
	}

	d := (*descriptor)(unsafe.Add(nil, b.descriptor))
	if d.reserved != 0 {
		t.Errorf("descriptor.reserved = %d, want 0", d.reserved)
	}
	if d.size != unsafe.Sizeof(block{}) {
		t.Errorf("descriptor.size = %d, want %d, the size of the header a captureless block is",
			d.size, unsafe.Sizeof(block{}))
	}
}

// TestCapturingBlockLayout is what settles the flag a captureless block cannot
// reach. A block that captures another block holds a reference the runtime has
// to retain and release, so the compiler must emit copy and dispose helpers
// and set the bit that says the descriptor holds them.
func TestCapturingBlockLayout(t *testing.T) {
	h := buildBlockDylib(t)
	b := loadBlock(t, h, "swiftgoMallocBlock")

	if want := isa(t, "_NSConcreteMallocBlock"); b.isa != want {
		t.Errorf("isa = %#x, want _NSConcreteMallocBlock at %#x", b.isa, want)
	}
	// As above, the exact word rather than a mask. The low half is a retain
	// count, which _Block_copy set and which is not a layout fact, so it is
	// checked separately from the flags above it.
	if want := uint32(blockNeedsFree | blockHasCopyDispose | blockHasSignature); b.flags&^blockRefCountMask != want {
		t.Fatalf("flags = %#08x, want exactly %#08x above the retain count (BLOCK_NEEDS_FREE|BLOCK_HAS_COPY_DISPOSE|BLOCK_HAS_SIGNATURE)",
			b.flags, want)
	}
	if b.flags&blockRefCountMask == 0 {
		t.Errorf("flags = %#08x, want a non-zero retain count after _Block_copy", b.flags)
	}

	d := (*descriptor)(unsafe.Add(nil, b.descriptor))
	// Captures live past the header, so the size exceeds it.
	if d.size <= unsafe.Sizeof(block{}) {
		t.Errorf("descriptor.size = %d, want more than the %d-byte header, since this block captures",
			d.size, unsafe.Sizeof(block{}))
	}
	// With the flag set, the two words after size are the helpers. This is
	// the layout claim a Go-built block depends on: a synthesised block
	// carrying a Go handle needs exactly these two slots filled.
	words := unsafe.Slice((*uintptr)(unsafe.Add(nil, b.descriptor)), 4)
	if words[2] == 0 || words[3] == 0 {
		t.Errorf("copy helper = %#x, dispose helper = %#x, want both non-null when BLOCK_HAS_COPY_DISPOSE is set",
			words[2], words[3])
	}
}

// TestBlockFlagsNotMeasured states what this file does not establish, so that
// the constant above is not mistaken for a measured one. BLOCK_HAS_STRET
// concerns indirect struct return, which arm64 handles through the indirect
// result register rather than a separate convention, so no block this suite
// can write sets it. It is recorded, not asserted.
func TestBlockFlagsNotMeasured(t *testing.T) {
	if blockHasStret != 1<<29 {
		t.Fatalf("blockHasStret = %#x, want 1<<29", uint32(blockHasStret))
	}
	t.Log("BLOCK_HAS_STRET is recorded from documentation, not measured here")
}
