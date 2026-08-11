//go:build darwin && arm64

package swiftui

import (
	"unsafe"

	"github.com/ebitengine/purego"
)

var (
	anyViewCallbackFn             uintptr
	anyViewCallbackTrampolineAddr uintptr
)

func anyViewCallbackTrampoline()

func init() {
	anyViewCallbackFn = purego.NewCallback(func(dst, context uintptr) {
		*(*uintptr)(unsafe.Pointer(dst)) = *(*uintptr)(unsafe.Pointer(context))
	})
	fn := anyViewCallbackTrampoline
	anyViewCallbackTrampolineAddr = **(**uintptr)(unsafe.Pointer(&fn))
}

func anyViewCallback() uintptr {
	return anyViewCallbackTrampolineAddr
}
