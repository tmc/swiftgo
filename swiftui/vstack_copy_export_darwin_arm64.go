//go:build darwin && arm64 && cgo

package swiftui

/*
#include <stdint.h>

void *swiftgo_vstack_copy_pointer(uintptr_t p);
*/
import "C"

import "unsafe"

//export goSwiftUIVStackCopy
func goSwiftUIVStackCopy(dst, context C.uintptr_t) {
	vstackCopy(uintptr(context), unsafe.Pointer(C.swiftgo_vstack_copy_pointer(dst)))
}
