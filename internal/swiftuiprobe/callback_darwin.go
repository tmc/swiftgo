//go:build darwin && arm64

package swiftuiprobe

import (
	"unsafe"

	"github.com/ebitengine/purego"
)

var (
	nullaryCb    uintptr
	contextCb    uintptr
	genericCb    uintptr
	badGenericCb uintptr
	anyViewCb    uintptr
	badAnyViewCb uintptr
	t1TupleCb    uintptr
	t1SwapCb     uintptr
	t1ThreeCb    uintptr
	t1TenCb      uintptr
	t7CondCb     uintptr
	buttonCb     uintptr
	badButtonCb  uintptr
	t17FirstCb   uintptr
	t17SecondCb  uintptr
	t17CrossCb   uintptr

	buttonSentinelVal    uintptr
	t17FirstSentinelVal  uintptr
	t17SecondSentinelVal uintptr
)

func initCallbacks() {
	if nullaryCb != 0 {
		return
	}
	nullaryCb = purego.NewCallback(func() int64 { return 4242 })
	contextCb = purego.NewCallback(func(ctx uintptr) int64 {
		if ctx == 0x1234 {
			return 7331
		}
		return -1
	})
	genericCb = purego.NewCallback(func(dst uintptr) {
		*(*int64)(unsafe.Pointer(dst)) = 4242
	})
	badGenericCb = purego.NewCallback(func(dst uintptr) {
		*(*int64)(unsafe.Pointer(dst)) = 7331
	})
	anyViewCb = purego.NewCallback(func(dst, context uintptr) {
		*(*uintptr)(unsafe.Pointer(dst)) = *(*uintptr)(unsafe.Pointer(context))
	})
	badAnyViewCb = purego.NewCallback(func(dst uintptr) {
		*(*uintptr)(unsafe.Pointer(dst)) = 0
	})
	t1TupleCb = purego.NewCallback(func(dst, context uintptr) {
		*(*[2]uintptr)(unsafe.Pointer(dst)) = *(*[2]uintptr)(unsafe.Pointer(context))
	})
	t1SwapCb = purego.NewCallback(func(dst, context uintptr) {
		src := *(*[2]uintptr)(unsafe.Pointer(context))
		*(*[2]uintptr)(unsafe.Pointer(dst)) = [2]uintptr{src[1], src[0]}
	})
	t1ThreeCb = purego.NewCallback(func(dst, context uintptr) {
		*(*[3]uintptr)(unsafe.Pointer(dst)) = *(*[3]uintptr)(unsafe.Pointer(context))
	})
	t1TenCb = purego.NewCallback(func(dst, context uintptr) {
		*(*[10]uintptr)(unsafe.Pointer(dst)) = *(*[10]uintptr)(unsafe.Pointer(context))
	})
	t7CondCb = purego.NewCallback(func(dst, context uintptr) {
		*(*[2]uintptr)(unsafe.Pointer(dst)) = *(*[2]uintptr)(unsafe.Pointer(context))
	})
	buttonCb = purego.NewCallback(func() {
		buttonSentinelVal = 1
	})
	badButtonCb = purego.NewCallback(func() {
		buttonSentinelVal = 2
	})
	t17FirstCb = purego.NewCallback(func() {
		t17FirstSentinelVal = 1
	})
	t17SecondCb = purego.NewCallback(func() {
		t17SecondSentinelVal = 2
	})
	t17CrossCb = purego.NewCallback(func() {
		t17SecondSentinelVal = 2
		t17FirstSentinelVal = 99
	})
	fnGen := genericTrampoline
	genericTrampolineAddr = **(**uintptr)(unsafe.Pointer(&fnGen))
	fnBadGen := badGenericTrampoline
	badGenericTrampolineAddr = **(**uintptr)(unsafe.Pointer(&fnBadGen))
	fnAny := anyViewTrampoline
	anyViewTrampolineAddr = **(**uintptr)(unsafe.Pointer(&fnAny))
	fnBadAny := badAnyViewTrampoline
	badAnyViewTrampolineAddr = **(**uintptr)(unsafe.Pointer(&fnBadAny))
	fnTuple := t1TupleTrampoline
	t1TupleTrampolineAddr = **(**uintptr)(unsafe.Pointer(&fnTuple))
	fnSwap := t1SwapTrampoline
	t1SwapTrampolineAddr = **(**uintptr)(unsafe.Pointer(&fnSwap))
	fnThree := t1ThreeTrampoline
	t1ThreeTrampolineAddr = **(**uintptr)(unsafe.Pointer(&fnThree))
	fnTen := t1TenTrampoline
	t1TenTrampolineAddr = **(**uintptr)(unsafe.Pointer(&fnTen))
	fnCond := t7CondTrampoline
	t7CondTrampolineAddr = **(**uintptr)(unsafe.Pointer(&fnCond))
}

func genericTrampoline()
func badGenericTrampoline()
func anyViewTrampoline()
func badAnyViewTrampoline()
func t1TupleTrampoline()
func t1SwapTrampoline()
func t1ThreeTrampoline()
func t1TenTrampoline()
func t7CondTrampoline()

var (
	genericTrampolineAddr    uintptr
	badGenericTrampolineAddr uintptr
	anyViewTrampolineAddr    uintptr
	badAnyViewTrampolineAddr uintptr
	t1TupleTrampolineAddr    uintptr
	t1SwapTrampolineAddr     uintptr
	t1ThreeTrampolineAddr    uintptr
	t1TenTrampolineAddr      uintptr
	t7CondTrampolineAddr     uintptr
)

func nullaryCallbackAddress() uintptr            { initCallbacks(); return nullaryCb }
func contextCallbackAddress() uintptr            { initCallbacks(); return contextCb }
func genericCallbackAddress() uintptr            { initCallbacks(); return genericTrampolineAddr }
func badGenericCallbackAddress() uintptr         { initCallbacks(); return badGenericTrampolineAddr }
func anyViewCallbackAddress() uintptr            { initCallbacks(); return anyViewTrampolineAddr }
func badAnyViewCallbackAddress() uintptr         { initCallbacks(); return badAnyViewTrampolineAddr }
func t1TupleViewCallbackAddress() uintptr        { initCallbacks(); return t1TupleTrampolineAddr }
func t1SwappedTupleViewCallbackAddress() uintptr { initCallbacks(); return t1SwapTrampolineAddr }
func t1ThreeTupleViewCallbackAddress() uintptr   { initCallbacks(); return t1ThreeTrampolineAddr }
func t1TenTupleViewCallbackAddress() uintptr     { initCallbacks(); return t1TenTrampolineAddr }
func t7ConditionalCallbackAddress() uintptr      { initCallbacks(); return t7CondTrampolineAddr }
func buttonCallbackAddress() uintptr             { initCallbacks(); return buttonCb }
func badButtonCallbackAddress() uintptr          { initCallbacks(); return badButtonCb }
func resetButtonSentinel()                       { buttonSentinelVal = 0 }
func buttonSentinel() uintptr                    { return buttonSentinelVal }
func t17FirstCallbackAddress() uintptr           { initCallbacks(); return t17FirstCb }
func t17SecondCallbackAddress() uintptr          { initCallbacks(); return t17SecondCb }
func t17SecondCrossCallbackAddress() uintptr     { initCallbacks(); return t17CrossCb }
func t17ResetSentinels()                         { t17FirstSentinelVal = 0; t17SecondSentinelVal = 0 }
func t17FirstSentinel() uintptr                  { return t17FirstSentinelVal }
func t17SecondSentinel() uintptr                 { return t17SecondSentinelVal }
