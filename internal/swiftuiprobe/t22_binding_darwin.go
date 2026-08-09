//go:build darwin && arm64 && cgo && swiftuioracle

package swiftuiprobe

/*
#include <stdint.h>

// A Binding closure context is a Swift heap object with the @isolated(any)
// layout measured from the T22 compiler fixture: a 16-byte object header,
// the erased isolation at +16..+31 (nil for a nonisolated closure), and
// captures from +32. The object's isa points 16 bytes into this metadata,
// so the destroyer sits at isa-16 and the kind (0x400, heap local) at isa+0.
// swiftgo_t22_dealloc_fn is set to swift_deallocObject before any context
// exists; the destroyer receives the object in x20 like any heap destroyer.
uintptr_t swiftgo_t22_dealloc_fn;

void swiftgo_t22_context_destroy_impl(void *object) {
	((void (*)(void *, uintptr_t, uintptr_t))swiftgo_t22_dealloc_fn)(object, 48, 7);
}

__attribute__((naked)) void swiftgo_t22_context_destroy(void) {
	__asm__ volatile(
		"mov x0, x20\n"
		"b _swiftgo_t22_context_destroy_impl\n"
	);
}

struct swiftgo_t22_metadata {
	void (*destroy)(void);
	uint64_t pad;
	uint64_t kind;
	uint32_t firstCapture;
	uint32_t pad2;
	const void *reflection;
};

static struct swiftgo_t22_metadata swiftgo_t22_context_metadata = {
	swiftgo_t22_context_destroy, 0, 0x400, 32, 0, 0,
};

static uintptr_t swiftgo_t22_context_isa(void) {
	return (uintptr_t)&swiftgo_t22_context_metadata.kind;
}

static void swiftgo_t22_set_dealloc(uintptr_t fn) { swiftgo_t22_dealloc_fn = fn; }

// swiftgo_t22_context_fill writes the @isolated(any) layout into a freshly
// allocated context: nil isolation at +16..+31, the single capture at +32.
static void swiftgo_t22_context_fill(uintptr_t object, uintptr_t payload) {
	uintptr_t *words = (uintptr_t *)object;
	words[2] = 0;
	words[3] = 0;
	words[4] = payload;
}

static int64_t swiftgo_t22_cell;
static int64_t swiftgo_t22_wrong_cell;
static void swiftgo_t22_store_cell(int64_t v) { swiftgo_t22_cell = v; }
static int64_t swiftgo_t22_cell_value(void) { return swiftgo_t22_cell; }
static int64_t swiftgo_t22_wrong_cell_value(void) { return swiftgo_t22_wrong_cell; }
static uintptr_t swiftgo_t22_cell_address(void) { return (uintptr_t)&swiftgo_t22_cell; }
static uintptr_t swiftgo_t22_wrong_cell_address(void) { return (uintptr_t)&swiftgo_t22_wrong_cell; }

// get: @isolated(any) @callee_guaranteed @substituted <T> () -> @out T.
// x20 holds the context; the cell address is its first capture at +32; the
// result is stored through x8 because the substituted generic value travels
// indirectly.
__attribute__((naked)) static void swiftgo_t22_get(void) {
	__asm__ volatile(
		"ldr x9, [x20, #32]\n"
		"ldr x9, [x9]\n"
		"str x9, [x8]\n"
		"ret\n"
	);
}

// swiftgo_t22_direct_get answers with the old, direct-convention reading of
// the closure: return the value in x0 and never touch x8. If the substituted
// generic value actually traveled directly, this callback would satisfy the
// oracle; under the measured indirect convention it must not.
__attribute__((naked)) static void swiftgo_t22_direct_get(void) {
	__asm__ volatile(
		"mov x0, #4242\n"
		"ret\n"
	);
}

// set: @isolated(any) @callee_guaranteed @substituted <T> (@in_guaranteed T)
// -> (). x0 points at the incoming value, x20 holds the context.
__attribute__((naked)) static void swiftgo_t22_set(void) {
	__asm__ volatile(
		"ldr x9, [x0]\n"
		"ldr x10, [x20, #32]\n"
		"str x9, [x10]\n"
		"ret\n"
	);
}

static uintptr_t swiftgo_t22_get_address(void) { return (uintptr_t)swiftgo_t22_get; }
static uintptr_t swiftgo_t22_direct_get_address(void) { return (uintptr_t)swiftgo_t22_direct_get; }
static uintptr_t swiftgo_t22_set_address(void) { return (uintptr_t)swiftgo_t22_set; }
*/
import "C"

func t22ContextIsa() uintptr        { return uintptr(C.swiftgo_t22_context_isa()) }
func t22ContextFill(object, payload uintptr) {
	C.swiftgo_t22_context_fill(C.uintptr_t(object), C.uintptr_t(payload))
}
func t22SetDealloc(fn uintptr)      { C.swiftgo_t22_set_dealloc(C.uintptr_t(fn)) }
func t22StoreCell(v int64)          { C.swiftgo_t22_store_cell(C.int64_t(v)) }
func t22Cell() int64                { return int64(C.swiftgo_t22_cell_value()) }
func t22WrongCell() int64           { return int64(C.swiftgo_t22_wrong_cell_value()) }
func t22CellAddress() uintptr       { return uintptr(C.swiftgo_t22_cell_address()) }
func t22WrongCellAddress() uintptr  { return uintptr(C.swiftgo_t22_wrong_cell_address()) }
func t22GetAddress() uintptr        { return uintptr(C.swiftgo_t22_get_address()) }
func t22DirectGetAddress() uintptr  { return uintptr(C.swiftgo_t22_direct_get_address()) }
func t22SetAddress() uintptr        { return uintptr(C.swiftgo_t22_set_address()) }
