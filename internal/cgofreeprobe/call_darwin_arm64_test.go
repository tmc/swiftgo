//go:build darwin && arm64

package cgofreeprobe

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
)

func TestGetpid(t *testing.T) {
	if os.Getenv("SWIFTGO_CGOFREE_CHILD") != "1" {
		t.Skip("run by TestNoCgoCallRefusal")
	}
	got, err := Getpid()
	if err != nil {
		t.Fatal(err)
	}
	if got != os.Getpid() {
		t.Fatalf("no-cgo getpid = %d, want %d", got, os.Getpid())
	}
}

func TestNoCgoLoader(t *testing.T) {
	h, err := dl.Dlopen("/usr/lib/libSystem.B.dylib", dl.RTLD_NOW)
	if err != nil || h == 0 {
		t.Fatalf("no-cgo loader control: %#x, %v", h, err)
	}
	if _, err := dl.Dlsym(h, "getpid"); err != nil {
		t.Fatalf("no-cgo loader control: %v", err)
	}
}

func TestRuntimeCarrier(t *testing.T) {
	if os.Getenv("SWIFTGO_CGOFREE_RUNTIME_CHILD") != "1" {
		t.Skip("run by TestRuntimeCarrierNoCgo")
	}
	pid, err := GetpidRuntime()
	if err != nil {
		t.Fatal(err)
	}
	if pid != os.Getpid() {
		t.Fatalf("runtime carrier getpid = %d, want %d", pid, os.Getpid())
	}
	metadata, err := BindingIntMetadata()
	if err != nil {
		t.Fatal(err)
	}
	if metadata == 0 {
		t.Fatal("runtime carrier Binding<Int> metadata is nil")
	}
}

func TestRuntimeCarrierNoCgo(t *testing.T) {
	cmd := exec.Command("go", "test", "-count=1", ".", "-run", "^TestRuntimeCarrier$")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "SWIFTGO_CGOFREE_RUNTIME_CHILD=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("runtime carrier under CGO_ENABLED=0: %v: %s", err, out)
	}
}

// TestNoCgoCallbackRefusal records the second leg of T37. A cgo-free binary
// retains the call carrier but not runtime.cgocallback or cgo's generated
// crosscall adapter, so it has no supported foreign-to-Go reentry path.
func TestNoCgoCallbackRefusal(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "cgofreeprobe.test")
	build := exec.Command("go", "test", "-c", "-o", bin, ".")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build cgo-free callback audit: %v: %s", err, out)
	}
	nm := exec.Command("go", "tool", "nm", bin)
	out, err := nm.CombinedOutput()
	if err != nil {
		t.Fatalf("read cgo-free callback audit: %v: %s", err, out)
	}
	if bytes.Contains(out, []byte("runtime.cgocallback")) {
		t.Fatal("cgo-free callback refusal active: runtime.cgocallback unexpectedly linked")
	}
}

// TestNoCgoCallRefusal proves that the loader works under CGO_ENABLED=0 and
// that the first direct foreign branch fails at the Go runtime's return-PC
// accounting rather than at symbol resolution.
func TestNoCgoCallRefusal(t *testing.T) {
	cmd := exec.Command("go", "test", "-count=1", ".", "-run", "^TestGetpid$")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "SWIFTGO_CGOFREE_CHILD=1")
	out, err := cmd.CombinedOutput()
	if err == nil || !bytes.Contains(out, []byte("unexpected return pc")) {
		t.Fatalf("no-cgo foreign-call refusal: %v: %s", err, out)
	}
}
