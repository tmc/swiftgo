//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/swiftcall"
)

var (
	t29RetainFn        uintptr
	t29ContentCallsVal int64
	t29Tables          [4][2]uintptr

	t29ContentCb uintptr
)

func initT29() {
	if t29ContentCb != 0 {
		return
	}
	t29ContentCb = purego.NewCallback(func(elemPtr, dst, context uintptr) {
		t29ContentCallsVal++
		elem := *(*int64)(unsafe.Pointer(elemPtr))
		tablePtr := *(*uintptr)(unsafe.Pointer(context + 16))
		table := (*[2]uintptr)(unsafe.Pointer(tablePtr))
		view := table[elem]
		*(*uintptr)(unsafe.Pointer(dst)) = view
		if t29RetainFn != 0 {
			_, _, _, _, _ = swiftcall.Call(t29RetainFn, 0, &[7]uintptr{view}, 1)
		}
	})
}

func t29SetRetain(fn uintptr)                    { t29RetainFn = fn }
func t29ContentAddress() uintptr                 { initT29(); return t29ContentCb }
func t29ResetContentCalls()                      { t29ContentCallsVal = 0 }
func t29ContentCalls() int64                     { return t29ContentCallsVal }
func t29TableAddress(which int) uintptr          { return uintptr(unsafe.Pointer(&t29Tables[which][0])) }
func t29SetTable(which, index int, view uintptr) { t29Tables[which][index] = view }
func t29SelfKeyPathPattern() uintptr {
	buf := make([]byte, 64)
	b := unsafe.Add(unsafe.Pointer(&buf[0]), 32)
	*(*int32)(unsafe.Pointer(uintptr(b) + 0)) = -32
	*(*int32)(unsafe.Pointer(uintptr(b) + 8)) = -31
	*(*int32)(unsafe.Pointer(uintptr(b) + 12)) = -35
	*(*int32)(unsafe.Pointer(uintptr(b) + 16)) = -32
	*(*uint32)(unsafe.Pointer(uintptr(b) + 20)) = 0x80000000
	p := (*[64]byte)(unsafe.Pointer(&buf[0]))
	p[8] = 'S'
	p[9] = 'i'
	p[16] = 's'
	p[17] = 'e'
	p[18] = 'l'
	p[19] = 'f'
	return uintptr(b)
}
