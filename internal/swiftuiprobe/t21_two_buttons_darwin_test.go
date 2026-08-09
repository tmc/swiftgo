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

// TestT21TwoButtonsOneTree presses two Buttons that live in one folded
// VStack/TupleView tree inside one host window. T17 proved routing for two
// separate hosts; this is the open-boundary shape: one tree, one window, two
// distinct destinations selected by press location alone.
//
// The instrument is validated first: a known-good single Button in its own
// window must fire through the same press-at-point path before any negative
// is trusted.
func TestT21TwoButtonsOneTree(t *testing.T) {
	if os.Getenv("SWIFTUI_T21_CHILD") != "1" {
		t.Skip("run by TestT21TwoButtonsOneTreeOracle and its mutations")
	}
	onMain(t, func(t testT) {
		rt := openSwiftUI(t)

		// Positive control: the press-at-point instrument on a known-good
		// Button, pressed at the content-view center like T10/T13.
		control, controlContext := directT10ButtonAnyView(t, rt, t10ButtonCallbackAddress())
		defer rt.Release(controlContext)
		controlWindow := t10HostWindow(t, rt, control)
		cw, ch, _, ok := t21ContentSize(controlWindow)
		if !ok || cw <= 0 || ch <= 0 {
			t.Fatalf("control content size = %v %v %v", cw, ch, ok)
		}
		t10ResetSentinel()
		if got := t21PressAt(controlWindow, cw/2, ch/2); got != 1 || t10Sentinel() != 1 {
			t.Fatalf("press-at-point control = %d, sentinel = %d, want 1", got, t10Sentinel())
		}
		t10WindowOrderOut(controlWindow)

		firstCallback, secondCallback := t17FirstCallbackAddress(), t17SecondCallbackAddress()
		if os.Getenv("SWIFTUI_T21_CROSS_WRITE") == "1" {
			secondCallback = t17SecondCrossCallbackAddress()
		}
		if os.Getenv("SWIFTUI_T21_SWAP") == "1" {
			firstCallback, secondCallback = secondCallback, firstCallback
		}
		first, firstContext := directT10ButtonAnyView(t, rt, firstCallback)
		second, secondContext := directT10ButtonAnyView(t, rt, secondCallback)
		defer rt.Release(firstContext)
		defer rt.Release(secondContext)
		tree := t18Stack(t, rt, first, second)
		window := t10HostWindow(t, rt, tree)
		if window == 0 {
			t.Fatal("two-Button tree host window is nil")
		}
		w, h, flipped, ok := t21ContentSize(window)
		if !ok || w <= 0 || h <= 0 {
			t.Fatalf("tree content size = %v %v %v", w, h, ok)
		}
		runtime.GC()
		t17ResetSentinels()

		// The VStack centers both Buttons on the vertical midline; the first
		// child is visually on top. NSHostingView reports whether its
		// coordinates are flipped (y-down), so the visual top half is low y
		// when flipped and high y otherwise. Sweep each half toward the
		// midline until a sentinel fires; hitting the wrong destination is
		// caught immediately.
		if !t21Sweep(t, window, w, h, flipped, true) {
			t.Fatal("top-half sweep fired no Button")
		}
		if got := t17FirstSentinel(); got != 1 {
			t21Failure(t, "top", got, 1)
		}
		if got := t17SecondSentinel(); got != 0 {
			t21Failure(t, "top cross-route", got, 0)
		}
		if !t21Sweep(t, window, w, h, flipped, false) {
			t.Fatal("bottom-half sweep fired no Button")
		}
		if got := t17SecondSentinel(); got != 2 {
			t21Failure(t, "bottom", got, 2)
		}
		if got := t17FirstSentinel(); got != 1 {
			t21Failure(t, "bottom cross-route", got, 1)
		}
		fmt.Fprintln(os.Stderr, "swiftgo T21 two-buttons-one-tree oracle active")
		os.Exit(0)
	})
}

// t21Sweep presses along the vertical centerline of one half of the content
// view, starting at the outer edge and moving toward the midline. It stops at
// the first press after which either sentinel is nonzero.
func t21Sweep(t testT, window uintptr, w, h float64, flipped, top bool) bool {
	t.Helper()
	firstBefore, secondBefore := t17FirstSentinel(), t17SecondSentinel()
	const step = 6.0
	for off := 6.0; off < h/2; off += step {
		y := off
		if top != flipped {
			y = h - off
		}
		if got := t21PressAt(window, w/2, y); got != 1 {
			t.Fatalf("press at (%v, %v) = %d, want 1", w/2, y, got)
		}
		if t17FirstSentinel() != firstBefore || t17SecondSentinel() != secondBefore {
			return true
		}
	}
	return false
}

func t21Failure(t testT, press string, got, want uintptr) {
	if os.Getenv("SWIFTUI_T21_SWAP") == "1" {
		fmt.Fprintf(os.Stderr, "swiftgo T21 swapped-tree mutation active: %s got %d, want %d\n", press, got, want)
		os.Exit(1)
	}
	if os.Getenv("SWIFTUI_T21_CROSS_WRITE") == "1" {
		fmt.Fprintf(os.Stderr, "swiftgo T21 cross-route mutation active: %s got %d, want %d\n", press, got, want)
		os.Exit(1)
	}
	t.Fatalf("%s press sentinel = %d, want %d", press, got, want)
}

func TestT21TwoButtonsOneTreeOracle(t *testing.T) {
	t21Child(t, nil, "swiftgo T21 two-buttons-one-tree oracle active", false)
}

// TestT21SwappedTreeMutation swaps the two callbacks inside the fold. The
// top-half press then reaches the second destination, and the oracle must go
// RED at its own top assertion rather than anywhere earlier.
func TestT21SwappedTreeMutation(t *testing.T) {
	t21Child(t, []string{"SWIFTUI_T21_SWAP=1"}, "swiftgo T21 swapped-tree mutation active: top", true)
}

// TestT21CrossRouteMutation makes the bottom Button also write the first
// sentinel. The bottom cross-route assertion must catch it.
func TestT21CrossRouteMutation(t *testing.T) {
	t21Child(t, []string{"SWIFTUI_T21_CROSS_WRITE=1"}, "swiftgo T21 cross-route mutation active: bottom cross-route got 99, want 1", true)
}

func t21Child(t *testing.T, extra []string, marker string, wantFailure bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestT21TwoButtonsOneTree$", "-test.timeout=25s")
	cmd.Env = append(os.Environ(), "SWIFTUI_T21_CHILD=1")
	cmd.Env = append(cmd.Env, extra...)
	out, err := cmd.CombinedOutput()
	if (wantFailure && err == nil) || (!wantFailure && err != nil) || !bytes.Contains(out, []byte(marker)) || ctx.Err() != nil {
		t.Fatalf("two-buttons-one-tree child: %v: %s", err, out)
	}
}
