//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestE6RootLifetime proves the bridge box owns a copied AnyView after the Go
// value is destroyed. It is the root ownership half of the composition test.
func TestE6RootLifetime(t *testing.T) {
	onMain(t, func(t testT) {
		b := openBridge(t)
		rt := openSwiftUI(t)
		value := directTextAnyView(t, rt, "lifetime")
		box := b.boxAnyView(t, value)
		if err := value.Destroy(); err != nil {
			t.Fatal(err)
		}
		for range 3 {
			runtime.GC()
		}
		home, err := os.UserHomeDir()
		if err != nil {
			t.Fatal(err)
		}
		dir, err := os.MkdirTemp(filepath.Join(home, "tmp", "claude-tmp"), "swiftui-e6-")
		if err != nil {
			t.Fatal(err)
		}
		defer os.RemoveAll(dir)
		defer b.releaseView(t, box)
		b.renderPNG(t, box, filepath.Join(dir, "root.png"))
		if os.Getenv("SWIFTUI_E6_NO_RETAIN") == "1" {
			t.Fatal("no-retain mutation survived render")
		}
	})
}

func TestE6RootLifetimeMutation(t *testing.T) {
	// This child had the tightest bound of any in the suite and the least
	// visible one: a 10s outer context and no -test.timeout at all, so on a
	// loaded host it was killed outright with nothing to read.
	out, err := runChild(t, "TestE6RootLifetime", []string{"SWIFTUI_E6_NO_RETAIN=1"},
		"-test.run=^TestE6RootLifetime$")
	if err == nil {
		t.Fatal("no-retain child unexpectedly passed")
	}
	if !bytes.Contains(out, []byte("swiftgo E6 no-retain mutation active")) {
		t.Fatalf("no-retain child failed for the wrong reason:\n%s", out)
	}
	if bytes.Contains(out, []byte("no-retain mutation survived render")) {
		t.Fatalf("no-retain child rendered successfully:\n%s", out)
	}
}

func TestE6DerivedChainLifetime(t *testing.T) {
	onMain(t, func(t testT) {
		b := openBridge(t)
		rt := openSwiftUI(t)
		value := directTextAnyView(t, rt, "chain")
		root := b.boxAnyView(t, value)
		if err := value.Destroy(); err != nil {
			t.Fatal(err)
		}
		padded := b.paddedView(t, root, 2)
		final := b.opacityView(t, padded, 0.5)
		b.releaseView(t, root)
		b.releaseView(t, padded)
		for range 3 {
			runtime.GC()
		}
		home, err := os.UserHomeDir()
		if err != nil {
			t.Fatal(err)
		}
		dir, err := os.MkdirTemp(filepath.Join(home, "tmp", "claude-tmp"), "swiftui-e6-chain-")
		if err != nil {
			t.Fatal(err)
		}
		defer os.RemoveAll(dir)
		defer b.releaseView(t, final)
		b.renderPNG(t, final, filepath.Join(dir, "chain.png"))
	})
}
