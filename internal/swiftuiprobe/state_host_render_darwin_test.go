//go:build darwin && arm64 && cgo && swiftuioracle

package swiftuiprobe

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/tmc/swiftgo/swiftcall"
)

const t10HostingViewSetRoot = "$s7SwiftUI13NSHostingViewC04rootD0xvsTj"

// TestStateHostRender proves that public AppKit can observe two distinct
// renders from one persistent direct NSHostingView. It proves immediate-mode
// root replacement only; it does not claim State invalidation.
func TestStateHostRender(t *testing.T) {
	onMain(t, func(t *testing.T) {
		rt := openSwiftUI(t)
		before := directTextAnyView(t, rt, "state-before")
		after := directTextAnyView(t, rt, "state-after")
		window := t10HostWindow(t, rt, before)
		host := t10WindowContentView(window)
		if host == 0 {
			t.Fatal("NSHostingView content view is nil")
		}
		dir := t.TempDir()
		firstPath := filepath.Join(dir, "before.png")
		renderStateHost(t, host, firstPath)
		setRoot, err := rt.Symbol(t10HostingViewSetRoot)
		if err != nil {
			t.Fatal(err)
		}
		root := after
		if os.Getenv("SWIFTUI_STATE_KEEP_ROOT") == "1" {
			root = directTextAnyView(t, rt, "state-before")
		}
		if _, err := swiftcall.Invoke(setRoot, host, 0, []swiftcall.Arg{swiftcall.Int(uintptr(root.Pointer()))}); err != nil {
			t.Fatalf("NSHostingView.rootView: %v", err)
		}
		root.Discard()
		secondPath := filepath.Join(dir, "after.png")
		renderStateHost(t, host, secondPath)
		first, err := os.ReadFile(firstPath)
		if err != nil {
			t.Fatal(err)
		}
		second, err := os.ReadFile(secondPath)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Equal(first, second) {
			if os.Getenv("SWIFTUI_STATE_KEEP_ROOT") == "1" {
				fmt.Fprintln(os.Stderr, "swiftgo state root-replacement mutation active")
				os.Exit(1)
			}
			t.Fatalf("persistent host renders did not change: %d bytes", len(first))
		}
		t.Logf("persistent host renders differ: %d and %d bytes", len(first), len(second))
	})
}

func renderStateHost(t *testing.T, host uintptr, path string) {
	t.Helper()
	switch os.Getenv("SWIFTUI_STATE_RENDERER") {
	case "layer":
		if result := t10RenderLayer(host, path); result != 1 {
			t.Fatalf("CALayer render: %d", result)
		}
	default:
		if result := t10RenderView(host, path); result != 1 {
			t.Fatalf("NSView bitmap cache render: %d", result)
		}
	}
}

func TestStateHostRenderMutation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestStateHostRender$", "-test.timeout=15s")
	cmd.Env = append(os.Environ(), "SWIFTUI_STATE_KEEP_ROOT=1")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("root-replacement mutation unexpectedly passed: %s", out)
	}
	if !bytes.Contains(out, []byte("swiftgo state root-replacement mutation active")) {
		t.Fatalf("root-replacement mutation failed for the wrong reason: %s", out)
	}
	if ctx.Err() != nil {
		t.Fatalf("root-replacement mutation timed out: %s", out)
	}
}
