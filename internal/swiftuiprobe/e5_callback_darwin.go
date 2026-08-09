//go:build darwin && arm64 && cgo

package swiftuiprobe

/*
#include <stdint.h>
static int64_t swiftgo_e5_callback(void) { return 4242; }
static uintptr_t swiftgo_e5_callback_address(void) {
	return (uintptr_t)swiftgo_e5_callback;
}
static int64_t swiftgo_e5_context_callback(const void *context) {
	return context == (const void *)0x1234 ? 7331 : -1;
}
static uintptr_t swiftgo_e5_context_callback_address(void) {
	return (uintptr_t)swiftgo_e5_context_callback;
}
__attribute__((naked)) static void swiftgo_e5_generic_callback(void) {
	__asm__ volatile(
		"mov x9, #4242\n"
		"str x9, [x8]\n"
		"ret\n"
	);
}
static uintptr_t swiftgo_e5_generic_callback_address(void) {
	return (uintptr_t)swiftgo_e5_generic_callback;
}
__attribute__((naked)) static void swiftgo_e5_bad_generic_callback(void) {
	__asm__ volatile(
		"mov x9, #7331\n"
		"str x9, [x8]\n"
		"ret\n"
	);
}
static uintptr_t swiftgo_e5_bad_generic_callback_address(void) {
	return (uintptr_t)swiftgo_e5_bad_generic_callback;
}
__attribute__((naked)) static void swiftgo_e5_anyview_callback(void) {
	__asm__ volatile(
		"ldr x9, [x20]\n"
		"str x9, [x8]\n"
		"ret\n"
	);
}
static uintptr_t swiftgo_e5_anyview_callback_address(void) {
	return (uintptr_t)swiftgo_e5_anyview_callback;
}
__attribute__((naked)) static void swiftgo_e5_bad_anyview_callback(void) {
	__asm__ volatile(
		"str xzr, [x8]\n"
		"ret\n"
	);
}
static uintptr_t swiftgo_e5_bad_anyview_callback_address(void) {
	return (uintptr_t)swiftgo_e5_bad_anyview_callback;
}
__attribute__((naked)) static void swiftgo_t1_tupleview_callback(void) {
	__asm__ volatile(
		"ldp x9, x10, [x20]\n"
		"stp x9, x10, [x8]\n"
		"ret\n"
	);
}
static uintptr_t swiftgo_t1_tupleview_callback_address(void) {
	return (uintptr_t)swiftgo_t1_tupleview_callback;
}
__attribute__((naked)) static void swiftgo_t1_swapped_tupleview_callback(void) {
	__asm__ volatile(
		"ldp x9, x10, [x20]\n"
		"stp x10, x9, [x8]\n"
		"ret\n"
	);
}
static uintptr_t swiftgo_t1_swapped_tupleview_callback_address(void) {
	return (uintptr_t)swiftgo_t1_swapped_tupleview_callback;
}
__attribute__((naked)) static void swiftgo_t1_three_tupleview_callback(void) {
	__asm__ volatile(
		"ldp x9, x10, [x20]\n"
		"stp x9, x10, [x8]\n"
		"ldr x9, [x20, #16]\n"
		"str x9, [x8, #16]\n"
		"ret\n"
	);
}
static uintptr_t swiftgo_t1_three_tupleview_callback_address(void) {
	return (uintptr_t)swiftgo_t1_three_tupleview_callback;
}
__attribute__((naked)) static void swiftgo_t1_ten_tupleview_callback(void) {
	__asm__ volatile(
		"mov x11, x20\n"
		"ldp x9, x10, [x11], #16\n" "stp x9, x10, [x8], #16\n"
		"ldp x9, x10, [x11], #16\n" "stp x9, x10, [x8], #16\n"
		"ldp x9, x10, [x11], #16\n" "stp x9, x10, [x8], #16\n"
		"ldp x9, x10, [x11], #16\n" "stp x9, x10, [x8], #16\n"
		"ldp x9, x10, [x11]\n" "stp x9, x10, [x8]\n"
		"ret\n"
	);
}
static uintptr_t swiftgo_t1_ten_tupleview_callback_address(void) {
	return (uintptr_t)swiftgo_t1_ten_tupleview_callback;
}
__attribute__((naked)) static void swiftgo_t7_conditional_callback(void) {
	__asm__ volatile(
		"ldr x9, [x20]\n"
		"str x9, [x8]\n"
		"ldrb w9, [x20, #8]\n"
		"strb w9, [x8, #8]\n"
		"ret\n"
	);
}
static uintptr_t swiftgo_t7_conditional_callback_address(void) {
	return (uintptr_t)swiftgo_t7_conditional_callback;
}
static uintptr_t swiftgo_t10_sentinel;
static void swiftgo_t10_button_callback(void) {
	swiftgo_t10_sentinel = 1;
}
static uintptr_t swiftgo_t10_button_callback_address(void) {
	return (uintptr_t)swiftgo_t10_button_callback;
}
static void swiftgo_t10_bad_button_callback(void) {
	swiftgo_t10_sentinel = 2;
}
static uintptr_t swiftgo_t10_bad_button_callback_address(void) {
	return (uintptr_t)swiftgo_t10_bad_button_callback;
}
static void swiftgo_t10_reset_sentinel(void) { swiftgo_t10_sentinel = 0; }
static uintptr_t swiftgo_t10_sentinel_value(void) { return swiftgo_t10_sentinel; }
static uintptr_t swiftgo_t17_first_sentinel;
static uintptr_t swiftgo_t17_second_sentinel;
static void swiftgo_t17_first_callback(void) { swiftgo_t17_first_sentinel = 1; }
static void swiftgo_t17_second_callback(void) { swiftgo_t17_second_sentinel = 2; }
static void swiftgo_t17_second_cross_callback(void) { swiftgo_t17_second_sentinel = 2; swiftgo_t17_first_sentinel = 99; }
static uintptr_t swiftgo_t17_first_callback_address(void) { return (uintptr_t)swiftgo_t17_first_callback; }
static uintptr_t swiftgo_t17_second_callback_address(void) { return (uintptr_t)swiftgo_t17_second_callback; }
static uintptr_t swiftgo_t17_second_cross_callback_address(void) { return (uintptr_t)swiftgo_t17_second_cross_callback; }
static void swiftgo_t17_reset_sentinels(void) { swiftgo_t17_first_sentinel = 0; swiftgo_t17_second_sentinel = 0; }
static uintptr_t swiftgo_t17_first_sentinel_value(void) { return swiftgo_t17_first_sentinel; }
static uintptr_t swiftgo_t17_second_sentinel_value(void) { return swiftgo_t17_second_sentinel; }
*/
import "C"

func e5CallbackAddress() uintptr { return uintptr(C.swiftgo_e5_callback_address()) }

func e5ContextCallbackAddress() uintptr {
	return uintptr(C.swiftgo_e5_context_callback_address())
}

func e5GenericCallbackAddress() uintptr {
	return uintptr(C.swiftgo_e5_generic_callback_address())
}

func e5BadGenericCallbackAddress() uintptr {
	return uintptr(C.swiftgo_e5_bad_generic_callback_address())
}

func e5AnyViewCallbackAddress() uintptr {
	return uintptr(C.swiftgo_e5_anyview_callback_address())
}

func e5BadAnyViewCallbackAddress() uintptr {
	return uintptr(C.swiftgo_e5_bad_anyview_callback_address())
}

func t1TupleViewCallbackAddress() uintptr {
	return uintptr(C.swiftgo_t1_tupleview_callback_address())
}

func t1SwappedTupleViewCallbackAddress() uintptr {
	return uintptr(C.swiftgo_t1_swapped_tupleview_callback_address())
}

func t1ThreeTupleViewCallbackAddress() uintptr {
	return uintptr(C.swiftgo_t1_three_tupleview_callback_address())
}

func t1TenTupleViewCallbackAddress() uintptr {
	return uintptr(C.swiftgo_t1_ten_tupleview_callback_address())
}

func t7ConditionalCallbackAddress() uintptr {
	return uintptr(C.swiftgo_t7_conditional_callback_address())
}

func t10ButtonCallbackAddress() uintptr {
	return uintptr(C.swiftgo_t10_button_callback_address())
}

func t10BadButtonCallbackAddress() uintptr {
	return uintptr(C.swiftgo_t10_bad_button_callback_address())
}

func t10ResetSentinel() { C.swiftgo_t10_reset_sentinel() }

func t10Sentinel() uintptr { return uintptr(C.swiftgo_t10_sentinel_value()) }

func t17FirstCallbackAddress() uintptr { return uintptr(C.swiftgo_t17_first_callback_address()) }

func t17SecondCallbackAddress() uintptr { return uintptr(C.swiftgo_t17_second_callback_address()) }

func t17SecondCrossCallbackAddress() uintptr {
	return uintptr(C.swiftgo_t17_second_cross_callback_address())
}

func t17ResetSentinels() { C.swiftgo_t17_reset_sentinels() }

func t17FirstSentinel() uintptr { return uintptr(C.swiftgo_t17_first_sentinel_value()) }

func t17SecondSentinel() uintptr { return uintptr(C.swiftgo_t17_second_sentinel_value()) }
