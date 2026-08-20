//go:build darwin

package objcblock

import (
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// helperCall is one observed entry into Go from the block runtime.
type helperCall struct {
	kind   string  // "copy", "dispose" or "invoke"
	a, b   uintptr // copy: dst, src. dispose: block. invoke: block, argument.
	thread uintptr
}

var (
	helperMu    sync.Mutex
	helperCalls []helperCall

	cbCopy    uintptr
	cbDispose uintptr
	cbInvoke  uintptr
)

func init() {
	cbCopy = purego.NewCallback(func(dst, src uintptr) {
		recordHelper(helperCall{kind: "copy", a: dst, b: src, thread: currentThread()})
	})
	cbDispose = purego.NewCallback(func(blk uintptr) {
		recordHelper(helperCall{kind: "dispose", a: blk, thread: currentThread()})
	})
	cbInvoke = purego.NewCallback(func(blk, arg uintptr) uintptr {
		recordHelper(helperCall{kind: "invoke", a: blk, b: arg, thread: currentThread()})
		capture := *(*uintptr)(unsafe.Pointer(blk + captureOffset))
		return capture + arg
	})
}

func recordHelper(c helperCall) {
	helperMu.Lock()
	helperCalls = append(helperCalls, c)
	helperMu.Unlock()
}

func resetHelpers() func() []helperCall {
	helperMu.Lock()
	helperCalls = nil
	helperMu.Unlock()
	return func() []helperCall {
		helperMu.Lock()
		defer helperMu.Unlock()
		return append([]helperCall(nil), helperCalls...)
	}
}

func countKind(calls []helperCall, kind string) int {
	n := 0
	for _, c := range calls {
		if c.kind == kind {
			n++
		}
	}
	return n
}
