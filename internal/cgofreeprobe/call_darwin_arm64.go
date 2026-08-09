//go:build darwin && arm64

// Package cgofreeprobe tests the smallest no-cgo foreign-call boundary.
package cgofreeprobe

import (
	"fmt"

	"github.com/tmc/swiftgo/internal/dl"
)

// Call0 invokes a no-argument C-ABI function through the assembly trampoline.
func Call0(fn uintptr) uintptr

// Getpid resolves and invokes libSystem getpid without cgo.
func Getpid() (int, error) {
	h, err := dl.Dlopen("/usr/lib/libSystem.B.dylib", dl.RTLD_NOW)
	if err != nil {
		return 0, err
	}
	fn, err := dl.Dlsym(h, "getpid")
	if err != nil {
		return 0, err
	}
	pid := Call0(fn)
	if pid == 0 {
		return 0, fmt.Errorf("getpid returned zero")
	}
	return int(pid), nil
}
