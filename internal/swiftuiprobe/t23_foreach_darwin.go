//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"os"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/swiftcall"
)

var (
	t23RetainFn  uintptr
	t23DeallocFn uintptr

	t23Table [4]uintptr

	t23DestroyCb uintptr
	t23Meta      swiftgoT23Metadata
	t23ContentCb uintptr

	t23ContentTrampAddr uintptr
)

// t23ContentTrampoline shuffles Swift's indirect-result register x8 and
// context register x20 into the argument registers a purego callback can see.
// See t23_foreach_darwin_arm64.s.
func t23ContentTrampoline()

type swiftgoT23Metadata struct {
	destroy      uintptr
	pad          uint64
	kind         uint64
	firstCapture uint32
	pad2         uint32
	reflection   uintptr
}

func initT23() {
	if t23DestroyCb != 0 {
		return
	}
	t23DestroyCb = purego.NewCallback(func(context uintptr) {
		if t23DeallocFn != 0 {
			_, _, _, _, _ = swiftcall.Call(t23DeallocFn, 0, &[7]uintptr{context, 24, 7}, 3)
		}
	})
	t23Meta = swiftgoT23Metadata{
		destroy:      t23DestroyCb,
		pad:          0,
		kind:         0x400,
		firstCapture: 16,
		pad2:         0,
		reflection:   0,
	}

	t23ContentCb = purego.NewCallback(func(index int64, dst, context uintptr) {
		tablePtr := *(*uintptr)(unsafe.Pointer(context + 16))
		table := (*[4]uintptr)(unsafe.Pointer(tablePtr))
		if index < 0 || index >= 4 {
			panic("t23 index out of bounds")
		}
		view := table[index]
		*(*uintptr)(unsafe.Pointer(dst)) = view
		if t23RetainFn != 0 {
			_, _, _, _, _ = swiftcall.Call(t23RetainFn, 0, &[7]uintptr{view}, 1)
		}
	})
	f := t23ContentTrampoline
	t23ContentTrampAddr = **(**uintptr)(unsafe.Pointer(&f))
}

func t23Pump(seconds float64) {
	mainRunLoop := probeMsgSend(probeGetClass("NSRunLoop"), probeSel("mainRunLoop"))
	date := probeMsgSend(probeGetClass("NSDate"), probeSel("dateWithTimeIntervalSinceNow:"), seconds)
	probeMsgSend(mainRunLoop, probeSel("runUntilDate:"), date)
}

func t23SetTable(i int64, view uintptr) {
	t23Table[i] = view
}

func t23TableAddress() uintptr {
	return uintptr(unsafe.Pointer(&t23Table[0]))
}

func t23SetRetain(fn uintptr) {
	t23RetainFn = fn
}

func t23SetDealloc(fn uintptr) {
	t23DeallocFn = fn
}

func t23ContextIsa() uintptr {
	initT23()
	return uintptr(unsafe.Pointer(&t23Meta.kind))
}

func t23ContextFill(object, table uintptr) {
	words := (*[3]uintptr)(unsafe.Pointer(object))
	words[2] = table
}

// t23ContentAddress returns the entry point handed to ForEach as its content
// closure.
//
// SWIFTUI_T23_RAW_CONTENT=1 hands over the purego callback directly, which is
// what this probe did before the trampoline existed: it then reads x1 as the
// result pointer and x2 as the context instead of x8 and x20. Measured, that
// faulted deterministically over 10 of 10 runs.
func t23ContentAddress() uintptr {
	initT23()
	if os.Getenv("SWIFTUI_T23_RAW_CONTENT") == "1" {
		return t23ContentCb
	}
	return t23ContentTrampAddr
}
