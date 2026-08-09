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

// TestT17CallbackRouting proves two independently constructed Button actions
// arrive at distinct destinations. It uses C sentinels to isolate Swift-side
// closure/context routing from the later Go callback transport question.
func TestT17CallbackRouting(t *testing.T) {
	if os.Getenv("SWIFTUI_T17_CHILD") != "1" {
		t.Skip("run by TestT17CallbackRoutingOracle and TestT17CallbackRoutingMutation")
	}
	onMain(t, func(t testT) {
		b := openBridge(t)
		b.setButtonCallback(t, t10ButtonCallbackAddress())
		control := b.buttonView(t, "bridge control", 1)
		controlWindow := t10WindowForHost(b.hostingView(t, control))
		t10ResetSentinel()
		if got := t10NSEventPress(controlWindow); got != 1 || t10Sentinel() != 1 {
			t.Fatalf("bridge NSEvent control = %d, sentinel = %d, want 1", got, t10Sentinel())
		}

		rt := openSwiftUI(t)
		firstCallback, secondCallback := t17FirstCallbackAddress(), t17SecondCallbackAddress()
		if os.Getenv("SWIFTUI_T17_CROSS_WRITE") == "1" {
			secondCallback = t17SecondCrossCallbackAddress()
		}
		if os.Getenv("SWIFTUI_T17_SWAP") == "1" {
			firstCallback, secondCallback = secondCallback, firstCallback
		}
		first, firstContext := directT10ButtonAnyView(t, rt, firstCallback)
		second, secondContext := directT10ButtonAnyView(t, rt, secondCallback)
		defer rt.Release(firstContext)
		defer rt.Release(secondContext)
		firstWindow := t10HostWindow(t, rt, first)
		secondWindow := t10HostWindow(t, rt, second)
		if firstWindow == 0 || secondWindow == 0 {
			t.Fatal("two-Button host window is nil")
		}
		runtime.GC()
		t17ResetSentinels()
		if got := t10NSEventPress(firstWindow); got != 1 {
			t.Fatalf("first Button NSEvent press = %d, want 1", got)
		}
		if got := t17FirstSentinel(); got != 1 {
			t17RoutingFailure(t, "first", got, 1)
		}
		if got := t17SecondSentinel(); got != 0 {
			t17RoutingFailure(t, "first cross-route", got, 0)
		}
		if got := t10NSEventPress(secondWindow); got != 1 {
			t.Fatalf("second Button NSEvent press = %d, want 1", got)
		}
		if got := t17SecondSentinel(); got != 2 {
			t17RoutingFailure(t, "second", got, 2)
		}
		if got := t17FirstSentinel(); got != 1 {
			t17RoutingFailure(t, "second cross-route", got, 1)
		}
		fmt.Fprintln(os.Stderr, "swiftgo T17 callback routing oracle active")
		os.Exit(0)
	})
}

func t17RoutingFailure(t testT, button string, got, want uintptr) {
	if os.Getenv("SWIFTUI_T17_SWAP") == "1" {
		fmt.Fprintf(os.Stderr, "swiftgo T17 swapped-routing mutation active: %s got %d, want %d\n", button, got, want)
		os.Exit(1)
	}
	if os.Getenv("SWIFTUI_T17_CROSS_WRITE") == "1" {
		fmt.Fprintf(os.Stderr, "swiftgo T17 cross-route mutation active: %s got %d, want %d\n", button, got, want)
		os.Exit(1)
	}
	t.Fatalf("%s callback sentinel = %d, want %d", button, got, want)
}

func TestT17CallbackRoutingOracle(t *testing.T) {
	t17RoutingChild(t, nil, "swiftgo T17 callback routing oracle active", false)
}

func TestT17CallbackRoutingMutation(t *testing.T) {
	t17RoutingChild(t, []string{"SWIFTUI_T17_SWAP=1"}, "swiftgo T17 swapped-routing mutation active: first got 0, want 1", true)
}

func TestT17CallbackCrossRouteMutation(t *testing.T) {
	t17RoutingChild(t, []string{"SWIFTUI_T17_CROSS_WRITE=1"}, "swiftgo T17 cross-route mutation active: second cross-route got 99, want 1", true)
}

func TestT17CallbackRetirement(t *testing.T) {
	if os.Getenv("SWIFTUI_T17_RETIRE_CHILD") != "1" {
		t.Skip("run by TestT17CallbackRetirementOracle and TestT17CallbackRetirementMutation")
	}
	onMain(t, func(t testT) {
		rt := openSwiftUI(t)
		root, callbackContext := directT10ButtonAnyView(t, rt, t17FirstCallbackAddress())
		defer rt.Release(callbackContext)
		window := t10HostWindow(t, rt, root)
		host := t10WindowContentView(window)
		if host == 0 {
			t.Fatal("Button host content view is nil")
		}
		before := t14Render(t, host, "live")
		t17ResetSentinels()
		if got := t10NSEventPress(window); got != 1 || t17FirstSentinel() != 1 {
			t.Fatalf("live Button control = %d, sentinel = %d, want 1", got, t17FirstSentinel())
		}
		t17ResetSentinels()
		keepRoot := os.Getenv("SWIFTUI_T17_KEEP_ROOT") == "1"
		if keepRoot {
			if after := t14Render(t, host, "unchanged"); !bytes.Equal(before, after) {
				t.Fatal("root-replacement mutation unexpectedly changed the host")
			}
		} else {
			t14SetRoot(t, rt, host, directTextAnyView(t, rt, "retired"))
			if after := t14Render(t, host, "retired"); bytes.Equal(before, after) {
				t.Fatal("root replacement discriminator is blind")
			}
		}
		runtime.GC()
		got := t10NSEventPress(window)
		if got != 1 {
			t.Fatalf("retirement NSEvent press = %d, want 1", got)
		}
		if keepRoot {
			if t17FirstSentinel() != 1 {
				t.Fatalf("retirement mutation callback sentinel = %d, want 1", t17FirstSentinel())
			}
			fmt.Fprintln(os.Stderr, "swiftgo T17 root-replacement retirement mutation active")
			os.Exit(1)
		}
		if t17FirstSentinel() != 0 {
			t.Fatalf("retired Button callback sentinel = %d, want 0", t17FirstSentinel())
		}
		fmt.Fprintln(os.Stderr, "swiftgo T17 callback retirement oracle active")
		os.Exit(0)
	})
}

func TestT17CallbackRetirementOracle(t *testing.T) {
	t17RetirementChild(t, nil, "swiftgo T17 callback retirement oracle active", false)
}

func TestT17CallbackRetirementMutation(t *testing.T) {
	t17RetirementChild(t, []string{"SWIFTUI_T17_KEEP_ROOT=1"}, "swiftgo T17 root-replacement retirement mutation active", true)
}

func t17RetirementChild(t testT, extra []string, marker string, wantFailure bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestT17CallbackRetirement$", "-test.timeout=10s")
	cmd.Env = append(os.Environ(), "SWIFTUI_T17_RETIRE_CHILD=1")
	cmd.Env = append(cmd.Env, extra...)
	out, err := cmd.CombinedOutput()
	if (wantFailure && err == nil) || (!wantFailure && err != nil) || !bytes.Contains(out, []byte(marker)) || ctx.Err() != nil {
		t.Fatalf("callback retirement child: %v: %s", err, out)
	}
}

func t17RoutingChild(t testT, extra []string, marker string, wantFailure bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestT17CallbackRouting$", "-test.timeout=10s")
	cmd.Env = append(os.Environ(), "SWIFTUI_T17_CHILD=1")
	cmd.Env = append(cmd.Env, extra...)
	out, err := cmd.CombinedOutput()
	if (wantFailure && err == nil) || (!wantFailure && err != nil) || !bytes.Contains(out, []byte(marker)) || ctx.Err() != nil {
		t.Fatalf("callback routing child: %v: %s", err, out)
	}
}
