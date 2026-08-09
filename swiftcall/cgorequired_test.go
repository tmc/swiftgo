package swiftcall

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// TestCgoRequiredGuard checks the source of cgorequired_darwin.go.
//
// It is a source check, not a behavior check: this test runs in a cgo build,
// where the //go:build !cgo file is excluded, so its init never executes.
//
// The subprocess test below executes a CGO_ENABLED=0 test binary and proves the
// runtime refusal. This source check additionally makes the intended mechanism
// easy to audit: deleting the guard, dropping the linkname, or softening the
// panic to a silent no-op fails here.
func TestCgoRequiredGuard(t *testing.T) {
	data, err := os.ReadFile("cgorequired_darwin.go")
	if err != nil {
		t.Fatalf("cgo=0 guard missing: %v", err)
	}
	src := string(data)

	for _, want := range []string{
		"//go:build !cgo && darwin",
		"//go:linkname isCgo runtime.iscgo",
		"if !isCgo {",
		"panic(",
		"swiftgo:",
		"CGO_ENABLED=1",
		"runtime.cgocall",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("cgorequired_darwin.go does not contain %q", want)
		}
	}
}

func TestCgoRequiredRefusal(t *testing.T) {
	cmd := exec.Command("go", "test", ".", "-run", "^$", "-count=1")
	cmd.Env = append(withoutEnv(os.Environ(), "CGO_ENABLED"), "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	if err == nil || !bytes.Contains(out, []byte("built with CGO_ENABLED=0")) || !bytes.Contains(out, []byte("runtime.cgocall")) {
		t.Fatalf("cgo-disabled refusal: %v: %s", err, out)
	}
}

func withoutEnv(env []string, name string) []string {
	prefix := name + "="
	var out []string
	for _, entry := range env {
		if !strings.HasPrefix(entry, prefix) {
			out = append(out, entry)
		}
	}
	return out
}
