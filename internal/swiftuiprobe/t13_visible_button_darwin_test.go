//go:build darwin && arm64 && swiftuioracle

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
	onMain(t, func(t testT) {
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

func t13VisibleButtonChild(t testT, extra []string, marker string, wantFailure bool) {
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

// TestT13HostFillsWindow asserts the geometry every press in this package
// depends on: the hosting view still covers the window's content area after the
// run loop has laid it out, and the centre of that area hits the hosting view.
//
// The hosting view used to be the window's content view, and SwiftUI collapsed
// it to its fitting size -- 74x24 for one Button -- during the first real
// layout pass. Every press aimed at the 320x160 content area then landed on
// nothing. This test fails at the geometry rather than three layers up at a
// sentinel that stayed 0 for an unexplained reason.
func TestT13HostFillsWindow(t *testing.T) {
	onMain(t, func(t testT) {
		rt := openSwiftUI(t)
		root, _ := directT10ButtonAnyView(t, rt, t10ButtonCallbackAddress())
		window := t10HostWindow(t, rt, root)
		defer t10WindowOrderOut(window)
		cx, cy, cw, ch := t10WindowContentRect(window)
		if cw <= 0 || ch <= 0 {
			t.Fatalf("window content rect is empty: [%g %g %g %g]", cx, cy, cw, ch)
		}
		host := t10WindowHostView(window)
		if host == 0 {
			t.Fatal("no hosting view recorded for window")
		}
		hx, hy, hw, hh := probeMsgSendRect(host, probeSel("bounds"))
		if hw < cw || hh < ch {
			t.Fatalf("hosting view does not cover the content area: host=[%g %g %g %g] content=[%g %g %g %g]",
				hx, hy, hw, hh, cx, cy, cw, ch)
		}
		if hit := t10HitTest(window, cx+cw/2, cy+ch/2); hit == 0 {
			t.Fatalf("content centre (%g,%g) hits no view", cx+cw/2, cy+ch/2)
		}
	})
}

// TestT13HostAsContentViewMutation puts the hosting view back in as the
// window's content view and requires the geometry assertion to fail.
//
// Without this the check above could be one that cannot fail. It names the
// press-point diagnostic too, so a pass here means the loud failure path is the
// one that ran, not some other error on the way.
func TestT13HostAsContentViewMutation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestT13HostFillsWindow$", "-test.timeout=45s")
	cmd.Env = append(os.Environ(), "SWIFTUI_T10_HOST_AS_CONTENT=1")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("host-as-content-view mutation unexpectedly passed: %s", out)
	}
	if ctx.Err() != nil {
		t.Fatalf("host-as-content-view mutation timed out: %s", out)
	}
	if !bytes.Contains(out, []byte("hosting view does not cover the content area")) {
		t.Fatalf("host-as-content-view mutation failed for another reason: %s", out)
	}
}

// TestT13PressPointMutation requires the press site itself to refuse a press
// aimed at nothing, naming the geometry, rather than delivering it and
// reporting an unexplained sentinel of 0.
func TestT13PressPointMutation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestT13VisibleButton$", "-test.timeout=45s")
	cmd.Env = append(os.Environ(), "SWIFTUI_T13_VISIBLE_CHILD=1", "SWIFTUI_T10_HOST_AS_CONTENT=1")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("press-point mutation unexpectedly passed: %s", out)
	}
	if ctx.Err() != nil {
		t.Fatalf("press-point mutation timed out: %s", out)
	}
	if !bytes.Contains(out, []byte("hits no view")) {
		t.Fatalf("press-point mutation did not report the geometry: %s", out)
	}
}
