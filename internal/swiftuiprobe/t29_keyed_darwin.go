//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"os"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/swiftcall"
)

var (
	t29RetainFn        uintptr
	t29ContentCallsVal int64
	t29Tables          [4][2]uintptr

	t29ContentCb        uintptr
	t29ContentTrampAddr uintptr
)

// t29ContentTrampoline shuffles Swift's indirect-result register x8 and
// context register x20 into the argument registers a purego callback can see.
// See t29_keyed_darwin_arm64.s.
func t29ContentTrampoline()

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
	f := t29ContentTrampoline
	t29ContentTrampAddr = **(**uintptr)(unsafe.Pointer(&f))
}

func t29SetRetain(fn uintptr) { t29RetainFn = fn }

// t29ContentAddress returns the entry point handed to ForEach as its content
// closure.
//
// SWIFTUI_T29_RAW_CALLBACK=1 hands over the purego callback directly, which is
// what this probe did before the trampoline existed. purego delivers only
// x0-x7, so the callback then reads x1 as the indirect result pointer and x2
// as the closure context instead of x8 and x20. Those registers hold whatever
// SwiftUI's caller left in them: measured 12 of 12 standalone runs faulted in
// the callback above, dereferencing context+16, with context = 0x60. The knob
// exists so a test can prove the trampoline is what makes T29 land, rather
// than the repair being argued about.
func t29ContentAddress() uintptr {
	initT29()
	if os.Getenv("SWIFTUI_T29_RAW_CALLBACK") == "1" {
		return t29ContentCb
	}
	return t29ContentTrampAddr
}

func t29ResetContentCalls()                      { t29ContentCallsVal = 0 }
func t29ContentCalls() int64                     { return t29ContentCallsVal }
func t29TableAddress(which int) uintptr          { return uintptr(unsafe.Pointer(&t29Tables[which][0])) }
func t29SetTable(which, index int, view uintptr) { t29Tables[which][index] = view }

// t29SelfKeyPathBuf backs the hand-built \.self key-path pattern. It is a
// package-level array rather than a make([]byte, 64) inside the function
// below: that returned a uintptr into a heap allocation with no live Go
// reference, so the collector was free to reclaim it before swift_getKeyPath
// read it. The address of a package-level array is stable for the process.
var t29SelfKeyPathBuf [64]byte

func t29SelfKeyPathPattern() uintptr {
	buf := t29SelfKeyPathBuf[:]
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
