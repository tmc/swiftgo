//go:build darwin && arm64 && swiftgoasmcgocall

package cgofreeprobe

import (
	"os"
	"os/exec"
	"testing"
)

// The runtime.asmcgocall carrier no longer links. Go 1.27's
// cmd/link/internal/loader.checkLinkname rejects a //go:linkname to a
// standard-library symbol defined in assembly, and runtime.asmcgocall is
// TEXT Â·asmcgocall(SB) in runtime/asm_arm64.s. Commit 8934228 removed the
// same reference from swiftcall, where it was already dead; here it is the
// thing under probe, so the carrier is parked behind a build tag rather than
// rewritten into something that no longer probes it.
//
// Build with -tags swiftgoasmcgocall on a toolchain that permits the linkname.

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
	cmd := exec.Command("go", "test", "-count=1", "-tags", "swiftgoasmcgocall", ".", "-run", "^TestRuntimeCarrier$")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "SWIFTGO_CGOFREE_RUNTIME_CHILD=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("runtime carrier under CGO_ENABLED=0: %v: %s", err, out)
	}
}
