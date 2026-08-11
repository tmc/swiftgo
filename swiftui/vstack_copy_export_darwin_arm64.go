//go:build darwin && arm64

package swiftui

import (
	"unsafe"

	"github.com/ebitengine/purego"
)

var vstackCopyCallback uintptr

func init() {
	vstackCopyCallback = purego.NewCallback(func(dst, context uintptr) {
		vstackCopy(context, unsafe.Add(unsafe.Pointer(nil), dst))
	})
}
