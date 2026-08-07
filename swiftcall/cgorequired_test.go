package swiftcall

import (
	"os"
	"strings"
	"testing"
)

// TestCgoRequiredGuard checks the source of cgorequired_darwin.go.
//
// It is a source check, not a behavior check: this test runs in a cgo build,
// where the //go:build !cgo file is excluded, so its init never executes and
// cannot be observed. Building the guard in a subprocess would not help either,
// since the failure it guards happens at run time in a CGO_ENABLED=0 binary,
// which the test binary is not.
//
// So this proves only that the guard file is present, links runtime.iscgo, and
// panics with an actionable message. It does not prove the panic fires. What it
// does buy is that deleting the file, dropping the linkname, or softening the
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
