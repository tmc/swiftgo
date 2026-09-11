//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"os"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/tmc/swiftgo/swiftcall"
)

var (
	bindingDeallocFn    uintptr
	bindingCellVal      int64
	bindingWrongCellVal int64

	bindingDestroyCb   uintptr
	bindingContextMeta swiftgoBindingMetadata

	bindingGetCb       uintptr
	bindingDirectGetCb uintptr
	bindingSetCb       uintptr

	bindingGetTrampAddr uintptr
	bindingSetTrampAddr uintptr
)

// bindingGetTrampoline shuffles Swift's indirect-result register x8 and context
// register x20 into the argument registers a purego callback can see. See
// binding_trampoline_darwin_arm64.s.
func bindingGetTrampoline()

// bindingSetTrampoline shuffles Swift's context register x20 into the argument
// register a purego callback can see. See binding_trampoline_darwin_arm64.s.
func bindingSetTrampoline()

type swiftgoBindingMetadata struct {
	destroy      uintptr
	pad          uint64
	kind         uint64
	firstCapture uint32
	pad2         uint32
	reflection   uintptr
}

func initBinding() {
	if bindingDestroyCb != 0 {
		return
	}
	bindingDestroyCb = purego.NewCallback(func(context uintptr) {
		if bindingDeallocFn != 0 {
			_, _, _, _, _ = swiftcall.Call(bindingDeallocFn, 0, &[7]uintptr{context, 48, 7}, 3)
		}
	})
	bindingContextMeta = swiftgoBindingMetadata{
		destroy:      bindingDestroyCb,
		pad:          0,
		kind:         0x400,
		firstCapture: 32,
		pad2:         0,
		reflection:   0,
	}

	bindingGetCb = purego.NewCallback(func(dst, context uintptr) {
		cell := *(*uintptr)(unsafe.Pointer(context + 32))
		*(*int64)(unsafe.Pointer(dst)) = *(*int64)(unsafe.Pointer(cell))
	})
	bindingDirectGetCb = purego.NewCallback(func() int64 {
		return 4242
	})
	bindingSetCb = purego.NewCallback(func(valPtr, context uintptr) {
		cell := *(*uintptr)(unsafe.Pointer(context + 32))
		*(*int64)(unsafe.Pointer(cell)) = *(*int64)(unsafe.Pointer(valPtr))
	})
	f := bindingGetTrampoline
	bindingGetTrampAddr = **(**uintptr)(unsafe.Pointer(&f))
	g := bindingSetTrampoline
	bindingSetTrampAddr = **(**uintptr)(unsafe.Pointer(&g))
}

func bindingContextIsa() uintptr {
	initBinding()
	return uintptr(unsafe.Pointer(&bindingContextMeta.kind))
}

func bindingContextFill(object, payload uintptr) {
	words := (*[6]uintptr)(unsafe.Pointer(object))
	words[2] = 0
	words[3] = 0
	words[4] = payload
}

func bindingSetDealloc(fn uintptr)     { bindingDeallocFn = fn }
func bindingStoreCell(v int64)         { bindingCellVal = v }
func bindingCell() int64               { return bindingCellVal }
func bindingWrongCell() int64          { return bindingWrongCellVal }
func bindingCellAddress() uintptr      { return uintptr(unsafe.Pointer(&bindingCellVal)) }
func bindingWrongCellAddress() uintptr { return uintptr(unsafe.Pointer(&bindingWrongCellVal)) }

// bindingGetAddress returns the entry point handed to Binding as its get closure.
//
// SWIFTUI_T22_RAW_GET=1 hands over the purego callback directly, which is what
// this probe did before the trampoline existed: it then reads x0 as the result
// pointer and x1 as the context instead of x8 and x20. Measured, x1 held 3, so
// it dereferenced 3+32 and faulted at 0x23, deterministically over 10 of 10
// runs.
func bindingGetAddress() uintptr {
	initBinding()
	if os.Getenv("SWIFTUI_T22_RAW_GET") == "1" {
		return bindingGetCb
	}
	return bindingGetTrampAddr
}
func bindingDirectGetAddress() uintptr { initBinding(); return bindingDirectGetCb }

// bindingSetAddress returns the entry point handed to Binding as its set closure.
//
// SWIFTUI_T22_RAW_SET=1 hands over the purego callback directly, which is what
// this probe did before the trampoline existed: it then reads x1 as the context
// instead of x20. Measured, x1 held 0, so it dereferenced 0+32 and faulted at
// 0x20.
func bindingSetAddress() uintptr {
	initBinding()
	if os.Getenv("SWIFTUI_T22_RAW_SET") == "1" {
		return bindingSetCb
	}
	return bindingSetTrampAddr
}
