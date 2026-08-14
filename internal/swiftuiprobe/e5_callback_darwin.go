//go:build darwin && arm64

package swiftuiprobe

import (
	"unsafe"

	"github.com/ebitengine/purego"
)

var (
	e5Cb        uintptr
	e5CtxCb     uintptr
	e5GenCb     uintptr
	e5BadGenCb  uintptr
	e5AnyCb     uintptr
	e5BadAnyCb  uintptr
	t1TupleCb   uintptr
	t1SwapCb    uintptr
	t1ThreeCb   uintptr
	t1TenCb     uintptr
	t7CondCb    uintptr
	t10BtnCb    uintptr
	t10BadBtnCb uintptr
	t17FirstCb  uintptr
	t17SecondCb uintptr
	t17CrossCb  uintptr

	t10SentinelVal       uintptr
	t17FirstSentinelVal  uintptr
	t17SecondSentinelVal uintptr
)

func initE5Callbacks() {
	if e5Cb != 0 {
		return
	}
	e5Cb = purego.NewCallback(func() int64 { return 4242 })
	e5CtxCb = purego.NewCallback(func(ctx uintptr) int64 {
		if ctx == 0x1234 {
			return 7331
		}
		return -1
	})
	e5GenCb = purego.NewCallback(func(dst uintptr) {
		*(*int64)(unsafe.Pointer(dst)) = 4242
	})
	e5BadGenCb = purego.NewCallback(func(dst uintptr) {
		*(*int64)(unsafe.Pointer(dst)) = 7331
	})
	e5AnyCb = purego.NewCallback(func(dst, context uintptr) {
		*(*uintptr)(unsafe.Pointer(dst)) = *(*uintptr)(unsafe.Pointer(context))
	})
	e5BadAnyCb = purego.NewCallback(func(dst uintptr) {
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
	t10BtnCb = purego.NewCallback(func() {
		t10SentinelVal = 1
	})
	t10BadBtnCb = purego.NewCallback(func() {
		t10SentinelVal = 2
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
	fnGen := e5GenTrampoline
	e5GenTrampolineAddr = **(**uintptr)(unsafe.Pointer(&fnGen))
	fnBadGen := e5BadGenTrampoline
	e5BadGenTrampolineAddr = **(**uintptr)(unsafe.Pointer(&fnBadGen))
	fnAny := e5AnyTrampoline
	e5AnyTrampolineAddr = **(**uintptr)(unsafe.Pointer(&fnAny))
	fnBadAny := e5BadAnyTrampoline
	e5BadAnyTrampolineAddr = **(**uintptr)(unsafe.Pointer(&fnBadAny))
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

func e5GenTrampoline()
func e5BadGenTrampoline()
func e5AnyTrampoline()
func e5BadAnyTrampoline()
func t1TupleTrampoline()
func t1SwapTrampoline()
func t1ThreeTrampoline()
func t1TenTrampoline()
func t7CondTrampoline()

var (
	e5GenTrampolineAddr    uintptr
	e5BadGenTrampolineAddr uintptr
	e5AnyTrampolineAddr    uintptr
	e5BadAnyTrampolineAddr uintptr
	t1TupleTrampolineAddr  uintptr
	t1SwapTrampolineAddr   uintptr
	t1ThreeTrampolineAddr  uintptr
	t1TenTrampolineAddr    uintptr
	t7CondTrampolineAddr   uintptr
)

func e5CallbackAddress() uintptr                 { initE5Callbacks(); return e5Cb }
func e5ContextCallbackAddress() uintptr          { initE5Callbacks(); return e5CtxCb }
func e5GenericCallbackAddress() uintptr          { initE5Callbacks(); return e5GenTrampolineAddr }
func e5BadGenericCallbackAddress() uintptr       { initE5Callbacks(); return e5BadGenTrampolineAddr }
func e5AnyViewCallbackAddress() uintptr          { initE5Callbacks(); return e5AnyTrampolineAddr }
func e5BadAnyViewCallbackAddress() uintptr       { initE5Callbacks(); return e5BadAnyTrampolineAddr }
func t1TupleViewCallbackAddress() uintptr        { initE5Callbacks(); return t1TupleTrampolineAddr }
func t1SwappedTupleViewCallbackAddress() uintptr { initE5Callbacks(); return t1SwapTrampolineAddr }
func t1ThreeTupleViewCallbackAddress() uintptr   { initE5Callbacks(); return t1ThreeTrampolineAddr }
func t1TenTupleViewCallbackAddress() uintptr     { initE5Callbacks(); return t1TenTrampolineAddr }
func t7ConditionalCallbackAddress() uintptr      { initE5Callbacks(); return t7CondTrampolineAddr }
func t10ButtonCallbackAddress() uintptr          { initE5Callbacks(); return t10BtnCb }
func t10BadButtonCallbackAddress() uintptr       { initE5Callbacks(); return t10BadBtnCb }
func t10ResetSentinel()                          { t10SentinelVal = 0 }
func t10Sentinel() uintptr                       { return t10SentinelVal }
func t17FirstCallbackAddress() uintptr           { initE5Callbacks(); return t17FirstCb }
func t17SecondCallbackAddress() uintptr          { initE5Callbacks(); return t17SecondCb }
func t17SecondCrossCallbackAddress() uintptr     { initE5Callbacks(); return t17CrossCb }
func t17ResetSentinels()                         { t17FirstSentinelVal = 0; t17SecondSentinelVal = 0 }
func t17FirstSentinel() uintptr                  { return t17FirstSentinelVal }
func t17SecondSentinel() uintptr                 { return t17SecondSentinelVal }
