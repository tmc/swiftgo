//go:build darwin && arm64 && cgo && swiftuioracle

package swiftuiprobe

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"
)

// TestT16CGEventPreflight records the public, non-prompting accessibility and
// input-monitoring state before attempting a WindowServer-delivered event.
func TestT16CGEventPreflight(t *testing.T) {
	onMain(t, func(t *testing.T) {
		access := t16CGEventAccess()
		fmt.Fprintf(os.Stderr, "swiftgo T16 cgevent preflight post=%t listen=%t\n", access&1 != 0, access&2 != 0)
	})
}

// TestT16CGEventPostDiagnosis tests WindowServer input delivery after the
// public preflight check. It remains a bounded child process so a change in
// input policy cannot hang the test process.
func TestT16CGEventPostDiagnosis(t *testing.T) {
	if os.Getenv("SWIFTUI_T16_CGEVENT_CHILD") != "1" {
		t.Skip("run by TestT16CGEventPostDiagnosisOracle")
	}
	onMain(t, func(t *testing.T) {
		rt := openSwiftUI(t)
		callback := t10ButtonCallbackAddress()
		if os.Getenv("SWIFTUI_T16_BAD_SENTINEL") == "1" {
			callback = t10BadButtonCallbackAddress()
		}
		root, context := directT10ButtonAnyView(t, rt, callback)
		defer rt.Release(context)
		window := t10HostWindow(t, rt, root)
		if window == 0 {
			t.Fatal("CGEvent diagnostic window is nil")
		}
		fmt.Fprintln(os.Stderr, "swiftgo T16 cgevent child ready")
		t10ResetSentinel()
		result := t10CGEventPress(window)
		if os.Getenv("SWIFTUI_T16_RUN_LOOP") == "1" {
			result = t16CGEventRunLoop(window)
		}
		if result != 1 {
			t.Fatalf("CGEvent press = %d, want 1", result)
		}
		if got := t10Sentinel(); got != 0 {
			t.Fatalf("CGEvent Button sentinel = %d, want no dispatched action", got)
		}
		fmt.Fprintln(os.Stderr, "swiftgo T16 cgevent no-dispatch oracle active")
		os.Exit(0)
	})
}

func TestT16CGEventPostDiagnosisOracle(t *testing.T) {
	t16CGEventPostDiagnosisChild(t, false)
}

func TestT16CGEventRunLoopOracle(t *testing.T) {
	t16CGEventPostDiagnosisChild(t, true)
}

func t16CGEventPostDiagnosisChild(t *testing.T, runLoop bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestT16CGEventPostDiagnosis$", "-test.timeout=30s")
	cmd.Env = append(os.Environ(), "SWIFTUI_T16_CGEVENT_CHILD=1")
	if runLoop {
		cmd.Env = append(cmd.Env, "SWIFTUI_T16_RUN_LOOP=1")
	}
	out, err := cmd.CombinedOutput()
	if err != nil || ctx.Err() != nil {
		t.Fatalf("CGEvent post: %v: %s", err, out)
	}
	if !bytes.Contains(out, []byte("swiftgo T16 cgevent before down")) {
		t.Fatalf("CGEvent diagnostic did not reach the post call: %s", out)
	}
	if !bytes.Contains(out, []byte("swiftgo T16 cgevent after down")) {
		t.Fatalf("CGEvent diagnostic did not return from the down post: %s", out)
	}
	if !bytes.Contains(out, []byte("swiftgo T16 cgevent no-dispatch oracle active")) {
		t.Fatalf("CGEvent diagnostic did not complete its no-dispatch assertion: %s", out)
	}
}
