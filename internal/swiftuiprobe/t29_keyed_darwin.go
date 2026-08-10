//go:build darwin && arm64 && cgo && swiftuioracle

package swiftuiprobe

/*
#include <stdint.h>
#include <stdlib.h>

uintptr_t swiftgo_t29_retain_fn;
int64_t swiftgo_t29_content_calls;
static void *swiftgo_t29_tables[4][2];

void swiftgo_t29_content_impl(const int64_t *element, void **out, void *context) {
	swiftgo_t29_content_calls++;
	void **table = (void **)((uintptr_t *)context)[2];
	void *view = table[*element];
	*out = view;
	((void (*)(void *))swiftgo_t29_retain_fn)(view);
}

__attribute__((naked)) void swiftgo_t29_content(void) {
	__asm__ volatile("mov x1, x8\nmov x2, x20\nb _swiftgo_t29_content_impl\n");
}

static void t29_set_retain(uintptr_t fn) { swiftgo_t29_retain_fn = fn; }
static uintptr_t t29_content_address(void) { return (uintptr_t)swiftgo_t29_content; }
static void t29_reset_content_calls(void) { swiftgo_t29_content_calls = 0; }
static int64_t t29_content_calls(void) { return swiftgo_t29_content_calls; }
static uintptr_t t29_table_address(int which) { return (uintptr_t)swiftgo_t29_tables[which]; }
static void t29_set_table(int which, int index, uintptr_t view) { swiftgo_t29_tables[which][index] = (void *)view; }
static uintptr_t t29_self_keypath_pattern(void) {
	char *base = calloc(1, 64);
	if (base == 0) return 0;
	*(int32_t *)(base + 32) = -32;
	*(int32_t *)(base + 40) = -31;
	*(int32_t *)(base + 44) = -35;
	*(int32_t *)(base + 48) = -32;
	*(uint32_t *)(base + 52) = 0x80000000;
	base[8] = 'S'; base[9] = 'i';
	base[16] = 's'; base[17] = 'e'; base[18] = 'l'; base[19] = 'f';
	return (uintptr_t)(base + 32);
}
*/
import "C"

func t29SetRetain(fn uintptr)           { C.t29_set_retain(C.uintptr_t(fn)) }
func t29ContentAddress() uintptr        { return uintptr(C.t29_content_address()) }
func t29ResetContentCalls()             { C.t29_reset_content_calls() }
func t29ContentCalls() int64            { return int64(C.t29_content_calls()) }
func t29TableAddress(which int) uintptr { return uintptr(C.t29_table_address(C.int(which))) }
func t29SetTable(which, index int, view uintptr) {
	C.t29_set_table(C.int(which), C.int(index), C.uintptr_t(view))
}
func t29SelfKeyPathPattern() uintptr { return uintptr(C.t29_self_keypath_pattern()) }
