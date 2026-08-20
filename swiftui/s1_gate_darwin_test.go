//go:build darwin && arm64

package swiftui

import (
	"os"
	"os/exec"
	"testing"
)

func TestS1ModifierSymbolsGate(t *testing.T) {
	runS1TaggedGate(t, "^(TestBoldOracle|TestItalicOracle)$")
}

func TestS1GenericOrderGate(t *testing.T) {
	runS1TaggedGate(t, "^TestForegroundOracle$")
}

func TestS1DestroyGate(t *testing.T) {
	runS1TaggedGate(t, "^TestS1DestroyOracle$")
}

func runS1TaggedGate(t *testing.T, pattern string) {
	t.Helper()
	cmd := exec.Command("go", "test", "-count=1", "-tags=swiftuioracle", "-run", pattern, ".")
	cmd.Env = append(os.Environ(), "SWIFTUI_S1_NESTED_GATE=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("tagged S1 gate: %v\n%s", err, out)
	}
}
