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
	"github.com/tmc/swiftgo/swiftruntime"
)

const (
	t14IdentityNew      = "SUIIdentityNew"
	t14IdentityBreakNew = "SUIIdentityBreakNew"
)

// TestT14AnyViewIdentity observes a stateful concrete leaf through AnyView.
// Replacing the root with the same erased tree must preserve that leaf's
// State. A fresh host and a different concrete leaf establish that the image
// oracle can observe a reset before the continuity result is accepted.
func TestT14AnyViewIdentity(t *testing.T) {
	onMain(t, func(t *testing.T) {
		b := openBridge(t)
		rt := openSwiftUI(t)
		first := t14IdentityView(t, rt, b.identityNew, t14IdentityNew)
		window := t10HostWindow(t, rt, first)
		host := t10WindowContentView(window)
		if host == 0 {
			t.Fatal("identity host content view is nil")
		}
		before := t14Render(t, host, "before")

		replacement := b.identityNew
		replacementName := t14IdentityNew
		if os.Getenv("SWIFTUI_T14_BREAK_IDENTITY") == "1" {
			replacement = b.identityBreakNew
			replacementName = t14IdentityBreakNew
		}
		t14SetRoot(t, rt, host, t14IdentityView(t, rt, replacement, replacementName))
		after := t14Render(t, host, "after")

		fresh := t10HostWindow(t, rt, t14IdentityView(t, rt, b.identityNew, t14IdentityNew))
		freshImage := t14Render(t, t10WindowContentView(fresh), "fresh")
		if bytes.Equal(before, freshImage) {
			t.Fatalf("identity discriminator is blind: persistent and fresh host both rendered %d bytes", len(before))
		}
		if os.Getenv("SWIFTUI_T14_BREAK_IDENTITY") == "1" {
			if bytes.Equal(before, after) {
				t.Fatalf("identity-break mutation did not reset the stateful leaf")
			}
			fmt.Fprintln(os.Stderr, "swiftgo T14 identity-break mutation active")
			os.Exit(1)
		}
		if !bytes.Equal(before, after) {
			t.Fatalf("same AnyView root replacement reset state: %d and %d bytes", len(before), len(after))
		}
		t.Logf("AnyView replacement preserved state: %d bytes; fresh host: %d bytes", len(after), len(freshImage))
	})
}

func t14IdentityView(t *testing.T, rt *swiftruntime.Runtime, init uintptr, name string) *swiftruntime.ManagedValue {
	t.Helper()
	typ, err := rt.TypeByMangledName("7SwiftUI7AnyViewV")
	if err != nil {
		t.Fatal(err)
	}
	value, err := swiftruntime.NewManagedValue(typ)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := swiftcall.Invoke(init, 0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(value.Pointer()))}); err != nil {
		_ = value.Destroy()
		t.Fatalf("%s: %v", name, err)
	}
	value.SetInitialized()
	return value
}

func t14SetRoot(t *testing.T, rt *swiftruntime.Runtime, host uintptr, root *swiftruntime.ManagedValue) {
	t.Helper()
	setRoot, err := rt.Symbol(t10HostingViewSetRoot)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := swiftcall.Invoke(setRoot, host, 0, []swiftcall.Arg{swiftcall.Int(uintptr(root.Pointer()))}); err != nil {
		t.Fatalf("NSHostingView.rootView: %v", err)
	}
	root.Discard()
}

func t14Render(t *testing.T, view uintptr, name string) []byte {
	t.Helper()
	if view == 0 {
		t.Fatal("identity render view is nil")
	}
	path := filepath.Join(t.TempDir(), name+".png")
	renderStateHost(t, view, path)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestT14AnyViewIdentityMutation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestT14AnyViewIdentity$", "-test.timeout=15s")
	cmd.Env = append(os.Environ(), "SWIFTUI_T14_BREAK_IDENTITY=1")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("identity-break mutation unexpectedly passed: %s", out)
	}
	if !bytes.Contains(out, []byte("swiftgo T14 identity-break mutation active")) {
		t.Fatalf("identity-break mutation failed before its assertion: %s", out)
	}
	if ctx.Err() != nil {
		t.Fatalf("identity-break mutation timed out: %s", out)
	}
}
