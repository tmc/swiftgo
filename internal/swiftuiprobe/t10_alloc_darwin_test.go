//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"bytes"
	"os"
	"os/exec"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/internal/dl"
	"github.com/tmc/swiftgo/swiftcall"
)

const swiftFoundationPath = "/usr/lib/swift/libswiftFoundation.dylib"

// TestT10BorrowSwiftClass proves that a stock Swift class can serve as a
// Swift-owned, refcounted context object. JSONDecoder has an exported
// no-argument allocating initializer and has no externally visible work when
// created or destroyed.
func TestT10BorrowSwiftClass(t *testing.T) {
	if os.Getenv("SWIFTUI_T10_SWIFT_CLASS_CHILD") != "1" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestT10BorrowSwiftClass$")
		cmd.Env = append(os.Environ(), "SWIFTUI_T10_SWIFT_CLASS_CHILD=1")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("borrowed Swift class child failed: %v\n%s", err, out)
		}
		return
	}
	rt := openSwiftUI(t)
	if err := rt.Load(swiftFoundationPath); err != nil {
		t.Fatal(err)
	}
	init, err := rt.Symbol("$s10Foundation11JSONDecoderCACycfC")
	if err != nil {
		t.Fatal(err)
	}
	metadata, err := rt.TypeByMangledName("10Foundation11JSONDecoderC")
	if err != nil {
		t.Fatal(err)
	}
	result, err := swiftcall.Invoke(init, metadata.Pointer(), 0, nil)
	if err != nil || result.R1 == 0 {
		t.Fatalf("Foundation.JSONDecoder.init: %#x, %v", result.R1, err)
	}
	if _, err := rt.Retain(result.R1); err != nil {
		t.Fatal(err)
	}
	rt.Release(result.R1)
	rt.Release(result.R1)
}

func TestT10AllocBorrowedMetadata(t *testing.T) {
	if os.Getenv("SWIFTUI_T10_ALLOC_CHILD") != "1" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestT10AllocBorrowedMetadata$")
		cmd.Env = append(os.Environ(), "SWIFTUI_T10_ALLOC_CHILD=1")
		out, err := cmd.CombinedOutput()
		if err == nil || !bytes.Contains(out, []byte("Runtime).Release")) {
			t.Fatalf("borrowed NSObject metadata did not fail at expected release: %s", out)
		}
		return
	}
	rt := openSwiftUI(t)
	getClass, err := dl.Dlsym(dl.RTLD_DEFAULT, "objc_getClass")
	if err != nil {
		t.Fatal(err)
	}
	name := append([]byte("NSObject"), 0)
	class, _, _, _, err := swiftcall.Call(getClass, 0, &[7]uintptr{uintptr(unsafe.Pointer(&name[0]))}, 1)
	if err != nil || class == 0 {
		t.Fatalf("objc_getClass(NSObject): %v", err)
	}
	metadata, err := rt.TypeForObjCClass(class)
	if err != nil {
		t.Fatal(err)
	}
	alloc, err := rt.Symbol("swift_allocObject")
	if err != nil {
		t.Fatal(err)
	}
	result, err := swiftcall.Invoke(alloc, 0, 0, []swiftcall.Arg{swiftcall.Int(metadata.Pointer()), swiftcall.Int(32), swiftcall.Int(7)})
	if err != nil || result.R1 == 0 {
		t.Fatalf("swift_allocObject: %#x, %v", result.R1, err)
	}
	if _, err := rt.Retain(result.R1); err != nil {
		t.Fatal(err)
	}
	rt.Release(result.R1)
	rt.Release(result.R1)
}
