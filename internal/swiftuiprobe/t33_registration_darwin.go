//go:build darwin && arm64 && cgo

package swiftuiprobe

/*
#include <stdlib.h>

static void *swiftgo_t33_malloc(size_t n) { return malloc(n); }
*/
import "C"

func t33Malloc(n uintptr) uintptr { return uintptr(C.swiftgo_t33_malloc(C.size_t(n))) }
