//go:build darwin && arm64

package cgofreeprobe

import (
	"bytes"
	"os"
	"os/exec"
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
