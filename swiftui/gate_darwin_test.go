//go:build darwin && arm64

package swiftui

import (
	"bytes"
	"os"
	"os/exec"
	"testing"
)

func TestS1ModifierSymbolsGate(t *testing.T) {
	runTaggedGate(t, "^(TestBoldOracle|TestItalicOracle)$")
}

func TestS1GenericOrderGate(t *testing.T) {
	runTaggedGate(t, "^TestForegroundOracle$")
}

func TestS1DestroyGate(t *testing.T) {
	runTaggedGate(t, "^TestS1DestroyOracle$")
}

func runTaggedGate(t *testing.T, pattern string) {
	t.Helper()
	// The nested run needs the render oracle, which lives in a separate
	// repository. Decide that here: without the checkout this gate skips,
	// naming what is missing. With it, SWIFTUI_ORACLE_REQUIRED=1 forbids the
	// nested run from skipping, so a nested exit 0 means the pattern ran.
	oracleBridge(t)
	cmd := exec.Command("go", "test", "-timeout=900s", "-count=1", "-tags=swiftuioracle", "-run", pattern, ".")
	cmd.Env = append(os.Environ(), "SWIFTUI_S1_NESTED_GATE=1", "SWIFTUI_ORACLE_REQUIRED=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("tagged S1 gate: %v\n%s", err, out)
	}
	// A nested run that matched nothing exits 0 with "no tests to run".
	// Reject it: this gate exists to run those tests, not to observe their
	// absence.
	if bytes.Contains(out, []byte("no tests to run")) || bytes.Contains(out, []byte("[no test files]")) {
		t.Fatalf("tagged S1 gate %s matched no tests:\n%s", pattern, out)
	}
}
