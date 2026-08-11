package swiftcall

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestCgoFreeSwiftCall(t *testing.T) {
	cmd := exec.Command("go", "test", ".", "-run", "^TestCall$", "-count=1")
	cmd.Env = append(withoutEnv(os.Environ(), "CGO_ENABLED"), "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	if err != nil || (!bytes.Contains(out, []byte("PASS")) && !bytes.Contains(out, []byte("ok"))) {
		t.Fatalf("swiftcall under CGO_ENABLED=0 failed: %v\nOutput:\n%s", err, out)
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
