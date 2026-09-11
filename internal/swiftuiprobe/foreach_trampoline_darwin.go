//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"os"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/swiftcall"
)

var (
	foreachRetainFn  uintptr
	foreachDeallocFn uintptr

	foreachTable [4]uintptr

	foreachDestroyCb   uintptr
	foreachContextMeta swiftgoForEachMetadata
	foreachContentCb   uintptr

	foreachContentTrampAddr uintptr
)

// foreachContentTrampoline shuffles Swift's indirect-result register x8 and
// context register x20 into the argument registers a purego callback can see.
// See foreach_trampoline_darwin_arm64.s.
func foreachContentTrampoline()

type swiftgoForEachMetadata struct {
	destroy      uintptr
	pad          uint64
	kind         uint64
	firstCapture uint32
	pad2         uint32
	reflection   uintptr
}

func initForEach() {
	if foreachDestroyCb != 0 {
		return
	}
	foreachDestroyCb = purego.NewCallback(func(context uintptr) {
		if foreachDeallocFn != 0 {
			_, _, _, _, _ = swiftcall.Call(foreachDeallocFn, 0, &[7]uintptr{context, 24, 7}, 3)
		}
	})
	foreachContextMeta = swiftgoForEachMetadata{
		destroy:      foreachDestroyCb,
		pad:          0,
		kind:         0x400,
		firstCapture: 16,
		pad2:         0,
		reflection:   0,
	}

	foreachContentCb = purego.NewCallback(func(index int64, dst, context uintptr) {
		tablePtr := *(*uintptr)(unsafe.Pointer(context + 16))
		table := (*[4]uintptr)(unsafe.Pointer(tablePtr))
		if index < 0 || index >= 4 {
			panic("foreach index out of bounds")
		}
		view := table[index]
		*(*uintptr)(unsafe.Pointer(dst)) = view
		if foreachRetainFn != 0 {
			_, _, _, _, _ = swiftcall.Call(foreachRetainFn, 0, &[7]uintptr{view}, 1)
		}
	})
	f := foreachContentTrampoline
	foreachContentTrampAddr = **(**uintptr)(unsafe.Pointer(&f))
}

func foreachPump(seconds float64) {
	mainRunLoop := probeMsgSend(probeGetClass("NSRunLoop"), probeSel("mainRunLoop"))
	date := probeMsgSend(probeGetClass("NSDate"), probeSel("dateWithTimeIntervalSinceNow:"), seconds)
	probeMsgSend(mainRunLoop, probeSel("runUntilDate:"), date)
}

func foreachSetTable(i int64, view uintptr) {
	foreachTable[i] = view
}

func foreachTableAddress() uintptr {
	return uintptr(unsafe.Pointer(&foreachTable[0]))
}

func foreachSetRetain(fn uintptr) {
	foreachRetainFn = fn
}

func foreachSetDealloc(fn uintptr) {
	foreachDeallocFn = fn
}

func foreachContextIsa() uintptr {
	initForEach()
	return uintptr(unsafe.Pointer(&foreachContextMeta.kind))
}

func foreachContextFill(object, table uintptr) {
	words := (*[3]uintptr)(unsafe.Pointer(object))
	words[2] = table
}

// foreachContentAddress returns the entry point handed to ForEach as its content
// closure.
//
// SWIFTUI_T23_RAW_CONTENT=1 hands over the purego callback directly, which is
// what this probe did before the trampoline existed: it then reads x1 as the
// result pointer and x2 as the context instead of x8 and x20. Measured, that
// faulted deterministically over 10 of 10 runs.
func foreachContentAddress() uintptr {
	initForEach()
	if os.Getenv("SWIFTUI_T23_RAW_CONTENT") == "1" {
		return foreachContentCb
	}
	return foreachContentTrampAddr
}
