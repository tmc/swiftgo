//go:build darwin

package dl

import (
	"os"
	"testing"
)

// TestDlsymGetpid is the loader's positive control: it resolves getpid with
// Dlsym, calls it through the same libc trampoline the loader itself uses,
// and requires agreement with os.Getpid. This proves the resolved address is
// callable, not merely nonzero, in both cgo and cgo-free builds.
func TestDlsymGetpid(t *testing.T) {
	h, err := Dlopen("/usr/lib/libSystem.B.dylib", RTLD_NOW)
	if err != nil {
		t.Fatalf("Dlopen libSystem: %v", err)
	}
	fn, err := Dlsym(h, "getpid")
	if err != nil {
		t.Fatalf("Dlsym getpid: %v", err)
	}
	pid, _, _ := syscall_syscall6(fn, 0, 0, 0, 0, 0, 0)
	if got, want := int(pid), os.Getpid(); got != want {
		t.Fatalf("dlsym getpid() = %d, want %d", got, want)
	}
}

func TestDlsymMissing(t *testing.T) {
	h, err := Dlopen("/usr/lib/libSystem.B.dylib", RTLD_NOW)
	if err != nil {
		t.Fatalf("Dlopen libSystem: %v", err)
	}
	fn, err := Dlsym(h, "swiftgo_no_such_symbol")
	if err == nil {
		t.Fatalf("Dlsym of missing symbol = %#x, want error", fn)
	}
}

func TestDlopenFrameworks(t *testing.T) {
	for _, path := range []string{
		"/System/Library/Frameworks/SwiftUI.framework/SwiftUI",
		"/System/Library/Frameworks/AppKit.framework/AppKit",
	} {
		h, err := Dlopen(path, RTLD_NOW)
		if err != nil {
			t.Fatalf("Dlopen %s: %v", path, err)
		}
		if h == 0 {
			t.Fatalf("Dlopen %s returned 0 handle", path)
		}
	}
}
