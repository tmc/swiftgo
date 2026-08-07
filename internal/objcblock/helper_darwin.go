//go:build darwin && cgo

package objcblock

// helper_darwin.go holds the Go side of the transition the block tier depends
// on: the entry points the Objective-C runtime reaches when it copies,
// disposes or invokes a block that was synthesised in synth_darwin.go.
//
// They are reached through cgo's //export mechanism rather than a hand-written
// crosscall2 call. crosscall2 takes four arguments on arm64 and expects a
// context word; more importantly, the copy and dispose helpers run on whatever
// thread the runtime happens to hold, including threads Go has never seen, and
// the generated cgo wrapper is what performs the needm/dropm attachment for
// those. A hand-rolled branch into Go cannot.
//
// cgo forbids C definitions in the preamble of a file that uses //export, so
// this file's preamble is empty and all C lives in synth_darwin.go.

import "C"

import (
	"sync"
	"unsafe"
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
)

func recordHelper(c helperCall) {
	helperMu.Lock()
	helperCalls = append(helperCalls, c)
	helperMu.Unlock()
}

// resetHelpers clears the log and returns a function yielding what accumulated
// since. Tests in this package run sequentially, so one global log suffices.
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

// countKind reports how many of the logged calls were of the given kind.
func countKind(calls []helperCall, kind string) int {
	n := 0
	for _, c := range calls {
		if c.kind == kind {
			n++
		}
	}
	return n
}

//export goBlockCopyHelper
func goBlockCopyHelper(dst, src unsafe.Pointer) {
	recordHelper(helperCall{kind: "copy", a: uintptr(dst), b: uintptr(src), thread: currentThread()})
}

//export goBlockDisposeHelper
func goBlockDisposeHelper(blk unsafe.Pointer) {
	recordHelper(helperCall{kind: "dispose", a: uintptr(blk), thread: currentThread()})
}

// goBlockInvoke is what a synthesised block's invoke slot points at. The block
// itself arrives as argument zero, which is the whole reason this tier has a
// context word the bare C-convention tier lacks.
//
//export goBlockInvoke
func goBlockInvoke(blk unsafe.Pointer, arg int64) int64 {
	recordHelper(helperCall{kind: "invoke", a: uintptr(blk), b: uintptr(arg), thread: currentThread()})
	// Read the capture word through the block pointer the runtime supplied,
	// not through one Go already held, so the return value witnesses that
	// argument zero really is the block.
	capture := *(*uintptr)(unsafe.Add(blk, captureOffset))
	return int64(capture) + arg
}
