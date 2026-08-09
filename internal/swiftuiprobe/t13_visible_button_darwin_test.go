//go:build darwin && arm64 && cgo && swiftuioracle

package swiftuiprobe

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"testing"
	"time"
)

func TestT13VisibleButton(t *testing.T) {
	if os.Getenv("SWIFTUI_T13_VISIBLE_CHILD") != "1" {
		t.Skip("run by TestT13VisibleButtonOracle and TestT13VisibleButtonMutation")
	}
	onMain(t, func(t *testing.T) {
		rt := openSwiftUI(t)
		callback := t10ButtonCallbackAddress()
		if os.Getenv("SWIFTUI_T13_BAD_SENTINEL") == "1" {
			callback = t10BadButtonCallbackAddress()
		}
		root, context := directT10ButtonAnyView(t, rt, callback)
		defer rt.Release(context)
		window := t10HostWindow(t, rt, root)
		if window == 0 {
			t.Fatal("visible Button window is nil")
		}
		if os.Getenv("SWIFTUI_T13_ORDER_OUT") == "1" {
			t10WindowOrderOut(window)
		}
		if visible := t10WindowOnScreen(window); visible != 1 {
			if os.Getenv("SWIFTUI_T13_ORDER_OUT") == "1" {
				fmt.Fprintln(os.Stderr, "swiftgo T13 visible-window mutation active")
				os.Exit(1)
			}
			fmt.Fprintf(os.Stderr, "swiftgo T13 visible Button failure: window visibility = %d, want 1\n", visible)
			os.Exit(1)
		}
		runtime.GC()
		t10ResetSentinel()
		if result := t10NSEventPress(window); result != 1 {
			t.Fatalf("NSEvent Button press = %d, want 1", result)
		}
		if got := t10Sentinel(); got != 1 {
			if os.Getenv("SWIFTUI_T13_BAD_SENTINEL") == "1" {
				fmt.Fprintf(os.Stderr, "swiftgo T13 wrong-sentinel mutation active: got %d, want 1\n", got)
				os.Exit(1)
			}
			t.Fatalf("NSEvent Button sentinel = %d, want 1", got)
		}
		fmt.Fprintln(os.Stderr, "swiftgo T13 visible Button oracle active")
	})
}

func TestT13VisibleButtonOracle(t *testing.T) {
	t13VisibleButtonChild(t, nil, "swiftgo T13 visible Button oracle active", false)
}

func TestT13VisibleButtonMutation(t *testing.T) {
	t13VisibleButtonChild(t, []string{"SWIFTUI_T13_ORDER_OUT=1"}, "swiftgo T13 visible-window mutation active", true)
}

func TestT13VisibleButtonActionMutation(t *testing.T) {
	t13VisibleButtonChild(t, []string{"SWIFTUI_T13_BAD_SENTINEL=1"}, "swiftgo T13 wrong-sentinel mutation active: got 2, want 1", true)
}

func t13VisibleButtonChild(t *testing.T, extra []string, marker string, wantFailure bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestT13VisibleButton$", "-test.timeout=10s")
	cmd.Env = append(os.Environ(), "SWIFTUI_T13_VISIBLE_CHILD=1")
	cmd.Env = append(cmd.Env, extra...)
	out, err := cmd.CombinedOutput()
	if (wantFailure && err == nil) || (!wantFailure && err != nil) || !bytes.Contains(out, []byte(marker)) || ctx.Err() != nil {
		t.Fatalf("visible Button child: %v: %s", err, out)
	}
}
