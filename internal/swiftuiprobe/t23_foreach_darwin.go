//go:build darwin && arm64 && cgo && swiftuioracle

package swiftuiprobe

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>
#include <stdint.h>

// swiftgo_t23_pump runs the main run loop briefly so a deferred SwiftUI
// structure update (a ForEach child-count change) lands before a render.
static void swiftgo_t23_pump(double seconds) {
	[[NSRunLoop mainRunLoop] runUntilDate:[NSDate dateWithTimeIntervalSinceNow:seconds]];
}

// The ForEach<Range<Int>, Int, AnyView> content closure lowers to
// @callee_guaranteed (Int) -> @out AnyView: the index arrives directly in
// x0, the context in x20, and the erased result is stored through x8 as an
// owned value, so the callback retains what it returns. The compiled fixture
// gives its ordinary (not @isolated(any)) closure one capture at offset 16.
uintptr_t swiftgo_t23_retain_fn;
uintptr_t swiftgo_t23_dealloc_fn;

void swiftgo_t23_content_impl(int64_t index, void **out, void *context) {
	void **table = (void **)((uintptr_t *)context)[2];
	void *view = table[index];
	*out = view;
	((void (*)(void *))swiftgo_t23_retain_fn)(view);
}

__attribute__((naked)) void swiftgo_t23_content(void) {
	__asm__ volatile(
		"mov x1, x8\n"
		"mov x2, x20\n"
		"b _swiftgo_t23_content_impl\n"
	);
}

static void *swiftgo_t23_table[4];

void swiftgo_t23_context_destroy_impl(void *object) {
	((void (*)(void *, uintptr_t, uintptr_t))swiftgo_t23_dealloc_fn)(object, 24, 7);
}

__attribute__((naked)) void swiftgo_t23_context_destroy(void) {
	__asm__ volatile(
		"mov x0, x20\n"
		"b _swiftgo_t23_context_destroy_impl\n"
	);
}

struct swiftgo_t23_metadata {
	void (*destroy)(void);
	uint64_t pad;
	uint64_t kind;
	uint32_t firstCapture;
	uint32_t pad2;
	const void *reflection;
};

static struct swiftgo_t23_metadata swiftgo_t23_context_metadata = {
	swiftgo_t23_context_destroy, 0, 0x400, 16, 0, 0,
};

static uintptr_t swiftgo_t23_context_isa(void) {
	return (uintptr_t)&swiftgo_t23_context_metadata.kind;
}

static void swiftgo_t23_set_table(int64_t i, uintptr_t view) {
	swiftgo_t23_table[i] = (void *)view;
}
static uintptr_t swiftgo_t23_table_address(void) { return (uintptr_t)swiftgo_t23_table; }
static void swiftgo_t23_set_retain(uintptr_t fn) { swiftgo_t23_retain_fn = fn; }
static void swiftgo_t23_set_dealloc(uintptr_t fn) { swiftgo_t23_dealloc_fn = fn; }
static void swiftgo_t23_context_fill(uintptr_t object, uintptr_t table) {
	((uintptr_t *)object)[2] = table;
}
static uintptr_t swiftgo_t23_content_address(void) { return (uintptr_t)swiftgo_t23_content; }
*/
import "C"

func t23Pump(seconds float64)           { C.swiftgo_t23_pump(C.double(seconds)) }
func t23SetTable(i int64, view uintptr) { C.swiftgo_t23_set_table(C.int64_t(i), C.uintptr_t(view)) }
func t23TableAddress() uintptr          { return uintptr(C.swiftgo_t23_table_address()) }
func t23SetRetain(fn uintptr)           { C.swiftgo_t23_set_retain(C.uintptr_t(fn)) }
func t23SetDealloc(fn uintptr)          { C.swiftgo_t23_set_dealloc(C.uintptr_t(fn)) }
func t23ContextIsa() uintptr            { return uintptr(C.swiftgo_t23_context_isa()) }
func t23ContextFill(object, table uintptr) {
	C.swiftgo_t23_context_fill(C.uintptr_t(object), C.uintptr_t(table))
}
func t23ContentAddress() uintptr { return uintptr(C.swiftgo_t23_content_address()) }
