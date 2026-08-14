//go:build darwin && arm64

package swiftui

import (
	"runtime"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
)

func callWithX27()

// TestTrampolinePreservesX27 pins the register discipline every trampoline in
// swiftui_trampolines_darwin_arm64.s owes its caller.
//
// Swift follows AAPCS64, where R19 through R28 are callee-saved, and calls
// these trampolines directly. The Go assembler materialises the address of a
// Go global through R27, so a trampoline that tail jumps to its callback
// returns with R27 holding a Go address. That is not a local mistake: Swift
// keeps live values in R27 across the calls it makes -- _DictionaryStorage's
// deinit holds its bucket cursor there while running the destroy witness of
// each element -- so the clobber surfaces as a wild pointer walk inside the
// Swift runtime, arbitrarily far from swiftgo. It was found as a segfault in
// SwiftUI's accessibility teardown after a Host.Replace, with a Go heap
// address in R27.
//
// buttonActionTrampoline stands in for all of them: they share the CALLBACK
// macro, and it is the one safe to call outside a Run, where runningApp is
// nil and the callback returns without touching the action map. Calling it
// still proves the macro's save and restore, because the trampoline bumps the
// counter in its context before calling.
func TestTrampolinePreservesX27(t *testing.T) {
	const sentinel = 0x5EED_C0DE_5EED_C0DE

	shim := callWithX27
	shimAddr := **(**uintptr)(unsafe.Pointer(&shim))

	var context [4]uintptr
	got, _, _ := purego.SyscallN(shimAddr, buttonActionAddress(), uintptr(unsafe.Pointer(&context[0])), sentinel)
	runtime.KeepAlive(&context)

	if context[3] != 1 {
		t.Fatalf("trampoline did not run: context counter = %d, want 1", context[3])
	}
	if got != sentinel {
		t.Errorf("R27 after trampoline = %#x, want %#x (trampoline clobbered a callee-saved register)", got, sentinel)
	}
}
