//go:build darwin && arm64 && cgo

package swiftui

/*
#include <stdint.h>
__attribute__((naked)) static void swiftgo_swiftui_anyview_callback(void) {
	__asm__ volatile("ldr x9, [x20]\nstr x9, [x8]\nret\n");
}
static uintptr_t swiftgo_swiftui_anyview_callback_address(void) {
	return (uintptr_t)swiftgo_swiftui_anyview_callback;
}
*/
import "C"

func anyViewCallback() uintptr { return uintptr(C.swiftgo_swiftui_anyview_callback_address()) }
