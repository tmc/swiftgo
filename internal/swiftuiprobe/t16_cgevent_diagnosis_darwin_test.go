//go:build darwin && arm64 && swiftuioracle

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
	onMain(t, func(t testT) {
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
	onMain(t, func(t testT) {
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
		runLoop := os.Getenv("SWIFTUI_T16_RUN_LOOP") == "1"
		if runLoop {
			t16NSEventControl(t, window)
			t10ResetSentinel()
			if result := t16CGEventRunLoop(window); result != 1 {
				if result == t10Unimplemented {
					t10ReportUnimplemented(t, "CGEvent run loop")
				}
				t.Fatalf("CGEvent run loop = %d, want 1", result)
			}
		} else {
			t10ResetSentinel()
			if result := t10CGEventPress(window); result != 1 {
				if result == t10Unimplemented {
					t10ReportUnimplemented(t, "CGEvent")
				}
				t.Fatalf("CGEvent press = %d, want 1", result)
			}
		}
		if got := t10Sentinel(); got != 0 {
			t.Fatalf("CGEvent Button sentinel = %d, want no dispatched action", got)
		}
		if !runLoop {
			t16NSEventControl(t, window)
		}
		fmt.Fprintln(os.Stderr, "swiftgo T16 cgevent positive control active")
		fmt.Fprintln(os.Stderr, "swiftgo T16 cgevent no-dispatch oracle active")
		os.Exit(0)
	})
}

func t16NSEventControl(t testT, window uintptr) {
	t.Helper()
	t10ResetSentinel()
	if result := t10NSEventPress(window); result != 1 {
		t.Fatalf("NSEvent control press = %d, want 1", result)
	}
	if got := t10Sentinel(); got != 1 {
		if os.Getenv("SWIFTUI_T16_BAD_SENTINEL") == "1" {
			fmt.Fprintf(os.Stderr, "swiftgo T16 cgevent control mutation active: got %d, want 1\n", got)
			os.Exit(1)
		}
		t.Fatalf("NSEvent control Button sentinel = %d, want 1", got)
	}
}

func TestT16CGEventPostDiagnosisOracle(t *testing.T) {
	t16CGEventPostDiagnosisChild(t, false)
}

func TestT16CGEventRunLoopOracle(t *testing.T) {
	t16CGEventPostDiagnosisChild(t, true)
}

func t16CGEventPostDiagnosisChild(t testT, runLoop bool) {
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
	before := "swiftgo T16 cgevent before down"
	if runLoop {
		before = "swiftgo T16 run-loop before down"
	}
	if !bytes.Contains(out, []byte(before)) {
		t.Fatalf("CGEvent diagnostic did not reach the post call: %s", out)
	}
	after := "swiftgo T16 cgevent after down"
	if runLoop {
		after = "swiftgo T16 run-loop after down"
	}
	if !bytes.Contains(out, []byte(after)) {
		t.Fatalf("CGEvent diagnostic did not return from the down post: %s", out)
	}
	if !bytes.Contains(out, []byte("swiftgo T16 cgevent no-dispatch oracle active")) {
		t.Fatalf("CGEvent diagnostic did not complete its no-dispatch assertion: %s", out)
	}
	if !bytes.Contains(out, []byte("swiftgo T16 cgevent positive control active")) {
		t.Fatalf("CGEvent diagnostic did not complete its same-window positive control: %s", out)
	}
}

func TestT16CGEventPostDiagnosisMutation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestT16CGEventPostDiagnosis$", "-test.timeout=30s")
	cmd.Env = append(os.Environ(), "SWIFTUI_T16_CGEVENT_CHILD=1", "SWIFTUI_T16_BAD_SENTINEL=1")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("CGEvent control mutation unexpectedly passed: %s", out)
	}
	if !bytes.Contains(out, []byte("swiftgo T16 cgevent control mutation active: got 2, want 1")) {
		t.Fatalf("CGEvent control mutation failed before its sentinel assertion: %s", out)
	}
	if ctx.Err() != nil {
		t.Fatalf("CGEvent control mutation timed out: %s", out)
	}
}

// TestT16CGEventPostReaches is the positive control for the whole T16 family.
//
// Every other test here concludes that a WindowServer-posted click does not
// dispatch to the Button. That conclusion is only worth anything if the post
// happened. A process without post authorisation, a wrong event tap or a
// CGEventCreate that quietly returns null would all produce the same silent
// non-dispatch and the same green suite.
//
// Posting a mouse move and reading the cursor position back witnesses that the
// WindowServer accepted the event. If this host cannot post at all, this test
// says so directly instead of letting the family record a delivery finding it
// did not measure.
func TestT16CGEventPostReaches(t *testing.T) {
	onMain(t, func(t testT) {
		access := t16CGEventAccess()
		if access&1 == 0 {
			t.Fatalf("this host cannot post events: CGPreflightPostEventAccess is false (access=%d); "+
				"the T16 no-dispatch findings are unmeasured until it is granted", access)
		}
		if !t16PostReaches() {
			t.Fatal("posted mouse move did not reach the WindowServer: the T16 no-dispatch " +
				"assertions cannot distinguish a click that was delivered and ignored from one never posted")
		}
	})
}
