//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"os"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/swiftcall"
)

var (
	keyedRetainFn        uintptr
	keyedContentCallsVal int64
	keyedTables          [4][2]uintptr

	keyedContentCb        uintptr
	keyedContentTrampAddr uintptr
)

// keyedContentTrampoline shuffles Swift's indirect-result register x8 and
// context register x20 into the argument registers a purego callback can see.
// See foreach_keyed_trampoline_darwin_arm64.s.
func keyedContentTrampoline()

func initKeyed() {
	if keyedContentCb != 0 {
		return
	}
	keyedContentCb = purego.NewCallback(func(elemPtr, dst, context uintptr) {
		keyedContentCallsVal++
		elem := *(*int64)(unsafe.Pointer(elemPtr))
		tablePtr := *(*uintptr)(unsafe.Pointer(context + 16))
		table := (*[2]uintptr)(unsafe.Pointer(tablePtr))
		view := table[elem]
		*(*uintptr)(unsafe.Pointer(dst)) = view
		if keyedRetainFn != 0 {
			_, _, _, _, _ = swiftcall.Call(keyedRetainFn, 0, &[7]uintptr{view}, 1)
		}
	})
	f := keyedContentTrampoline
	keyedContentTrampAddr = **(**uintptr)(unsafe.Pointer(&f))
}

func keyedSetRetain(fn uintptr) { keyedRetainFn = fn }

// keyedContentAddress returns the entry point handed to ForEach as its content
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
func keyedContentAddress() uintptr {
	initKeyed()
	if os.Getenv("SWIFTUI_T29_RAW_CALLBACK") == "1" {
		return keyedContentCb
	}
	return keyedContentTrampAddr
}

func keyedResetContentCalls()                      { keyedContentCallsVal = 0 }
func keyedContentCalls() int64                     { return keyedContentCallsVal }
func keyedTableAddress(which int) uintptr          { return uintptr(unsafe.Pointer(&keyedTables[which][0])) }
func keyedSetTable(which, index int, view uintptr) { keyedTables[which][index] = view }

// keyedSelfKeyPathBuf backs the hand-built \.self key-path pattern. It is a
// package-level array rather than a make([]byte, 64) inside the function
// below: that returned a uintptr into a heap allocation with no live Go
// reference, so the collector was free to reclaim it before swift_getKeyPath
// read it. The address of a package-level array is stable for the process.
var keyedSelfKeyPathBuf [64]byte

func keyedSelfKeyPathPattern() uintptr {
	buf := keyedSelfKeyPathBuf[:]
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
