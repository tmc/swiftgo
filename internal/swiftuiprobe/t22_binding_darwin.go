//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"os"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/swiftcall"
)

var (
	t22DeallocFn    uintptr
	t22CellVal      int64
	t22WrongCellVal int64

	t22DestroyCb uintptr
	t22Meta      swiftgoT22Metadata

	t22GetCb       uintptr
	t22DirectGetCb uintptr
	t22SetCb       uintptr

	t22GetTrampAddr uintptr
	t22SetTrampAddr uintptr
)

// t22GetTrampoline shuffles Swift's indirect-result register x8 and context
// register x20 into the argument registers a purego callback can see. See
// t22_binding_darwin_arm64.s.
func t22GetTrampoline()

// t22SetTrampoline shuffles Swift's context register x20 into the argument
// register a purego callback can see. See t22_binding_darwin_arm64.s.
func t22SetTrampoline()

type swiftgoT22Metadata struct {
	destroy      uintptr
	pad          uint64
	kind         uint64
	firstCapture uint32
	pad2         uint32
	reflection   uintptr
}

func initT22() {
	if t22DestroyCb != 0 {
		return
	}
	t22DestroyCb = purego.NewCallback(func(context uintptr) {
		if t22DeallocFn != 0 {
			_, _, _, _, _ = swiftcall.Call(t22DeallocFn, 0, &[7]uintptr{context, 48, 7}, 3)
		}
	})
	t22Meta = swiftgoT22Metadata{
		destroy:      t22DestroyCb,
		pad:          0,
		kind:         0x400,
		firstCapture: 32,
		pad2:         0,
		reflection:   0,
	}

	t22GetCb = purego.NewCallback(func(dst, context uintptr) {
		cell := *(*uintptr)(unsafe.Pointer(context + 32))
		*(*int64)(unsafe.Pointer(dst)) = *(*int64)(unsafe.Pointer(cell))
	})
	t22DirectGetCb = purego.NewCallback(func() int64 {
		return 4242
	})
	t22SetCb = purego.NewCallback(func(valPtr, context uintptr) {
		cell := *(*uintptr)(unsafe.Pointer(context + 32))
		*(*int64)(unsafe.Pointer(cell)) = *(*int64)(unsafe.Pointer(valPtr))
	})
	f := t22GetTrampoline
	t22GetTrampAddr = **(**uintptr)(unsafe.Pointer(&f))
	g := t22SetTrampoline
	t22SetTrampAddr = **(**uintptr)(unsafe.Pointer(&g))
}

func t22ContextIsa() uintptr {
	initT22()
	return uintptr(unsafe.Pointer(&t22Meta.kind))
}

func t22ContextFill(object, payload uintptr) {
	words := (*[6]uintptr)(unsafe.Pointer(object))
	words[2] = 0
	words[3] = 0
	words[4] = payload
}

func t22SetDealloc(fn uintptr)     { t22DeallocFn = fn }
func t22StoreCell(v int64)         { t22CellVal = v }
func t22Cell() int64               { return t22CellVal }
func t22WrongCell() int64          { return t22WrongCellVal }
func t22CellAddress() uintptr      { return uintptr(unsafe.Pointer(&t22CellVal)) }
func t22WrongCellAddress() uintptr { return uintptr(unsafe.Pointer(&t22WrongCellVal)) }

// t22GetAddress returns the entry point handed to Binding as its get closure.
//
// SWIFTUI_T22_RAW_GET=1 hands over the purego callback directly, which is what
// this probe did before the trampoline existed: it then reads x0 as the result
// pointer and x1 as the context instead of x8 and x20. Measured, x1 held 3, so
// it dereferenced 3+32 and faulted at 0x23, deterministically over 10 of 10
// runs.
func t22GetAddress() uintptr {
	initT22()
	if os.Getenv("SWIFTUI_T22_RAW_GET") == "1" {
		return t22GetCb
	}
	return t22GetTrampAddr
}
func t22DirectGetAddress() uintptr { initT22(); return t22DirectGetCb }

// t22SetAddress returns the entry point handed to Binding as its set closure.
//
// SWIFTUI_T22_RAW_SET=1 hands over the purego callback directly, which is what
// this probe did before the trampoline existed: it then reads x1 as the context
// instead of x20. Measured, x1 held 0, so it dereferenced 0+32 and faulted at
// 0x20.
func t22SetAddress() uintptr {
	initT22()
	if os.Getenv("SWIFTUI_T22_RAW_SET") == "1" {
		return t22SetCb
	}
	return t22SetTrampAddr
}
