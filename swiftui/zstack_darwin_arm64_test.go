//go:build darwin && arm64 && swiftuioracle

package swiftui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
	"unsafe"
)

// fabricatedZStackDescriptor is not a real mangled name; the runtime symbol
// lookup must refuse it, and the tooth asserts that refusal by name.
const fabricatedZStackDescriptor = "$s7SwiftUI24FabricatedZStackDescriptorVMn"

func TestZStackComposition(t *testing.T) {
	if os.Getenv("SWIFTUI_S2_ZSTACK_CHILD") != "1" {
		t.Skip("run by TestZStackCompositionOracle and TestZStackCompositionMutation")
	}
	wrongDescriptor := os.Getenv("SWIFTUI_S2_ZSTACK_DESCRIPTOR_WRONG") == "1"
	errBlank := errors.New("ZStack of two texts renders identically to a single-child ZStack")
	errAxis := errors.New("ZStack of the same children renders identically to an HStack")
	onMain(t, func(t testT) {
		o := openTextOracle(t)
		dir := t.TempDir()
		err := Run(func(a *App) error {
			newText := func(s string) *View {
				v, err := a.Text(s)
				if err != nil {
					t.Fatalf("text %s: %v", s, err)
				}
				return v
			}
			// Bridge fixture inputs: bridge-produced children (the proven
			// leaves-test pattern), array pinned for the duration of the
			// bridge call.
			b1 := s1OracleString(t, o.text, "Z00", o)
			defer o.releaseView(t, b1)
			b2 := s1OracleString(t, o.text, "Z01", o)
			defer o.releaseView(t, b2)
			kids := []uintptr{b1, b2}
			var kidsPin runtime.Pinner
			kidsPin.Pin(&kids[0])
			bridge := o.call(t, o.zstack, uintptr(unsafe.Pointer(&kids[0])), uintptr(len(kids)))
			kidsPin.Unpin()
			runtime.KeepAlive(kids)
			defer o.releaseView(t, bridge)
			// NOTE: bridge outputs are already Box<AnyView>; rendering them
			// directly is correct. Re-boxing hands SUIRenderPNG a Box where
			// it expects an AnyView value and crashes (found by probe).

			// Direct construction. Views are single-use: every arrangement
			// gets its own leaves.
			build := func(ds string, children ...*View) (*View, error) {
				return a.zstackWith(ds, children)
			}
			descriptor := zstackDescriptor
			if wrongDescriptor {
				descriptor = fabricatedZStackDescriptor
			}
			stacked, err := build(descriptor, newText("Z00"), newText("Z01"))
			if err != nil {
				if !wrongDescriptor {
					return err
				}
				return errDescriptorRefused{err}
			}
			if wrongDescriptor {
				t.Fatal("fabricated ZStack descriptor was accepted")
			}

			stackedBox := o.call(t, o.box, uintptr(stacked.pointer()))
			defer o.releaseView(t, stackedBox)

			pngStacked := o.pngSize(t, stackedBox, filepath.Join(dir, "stacked.png"), 256)
			row, err := a.HStack(newText("Z00"), newText("Z01"))
			if err != nil {
				return err
			}
			single, err := a.zstackWith(zstackDescriptor, []*View{newText("Z00")})
			if err != nil {
				return err
			}
			rowBox := o.call(t, o.box, uintptr(row.pointer()))
			defer o.releaseView(t, rowBox)
			singleBox := o.call(t, o.box, uintptr(single.pointer()))
			defer o.releaseView(t, singleBox)
			if !bytes.Equal(pngStacked, o.pngSize(t, bridge, filepath.Join(dir, "bridge.png"), 256)) {
				return errors.New("direct and bridge ZStack differ")
			}
			if bytes.Equal(pngStacked, o.pngSize(t, singleBox, filepath.Join(dir, "single.png"), 256)) {
				return errBlank
			}
			if bytes.Equal(pngStacked, o.pngSize(t, rowBox, filepath.Join(dir, "row.png"), 256)) {
				return errAxis
			}
			return nil
		})
		marker := "swiftgo s2 ZStack composition oracle active"
		if wrongDescriptor {
			marker = "swiftgo s2 ZStack fabricated-descriptor mutation refused as expected"
		}
		if err != nil {
			if wrongDescriptor {
				var refused errDescriptorRefused
				if errors.As(err, &refused) && bytes.Contains([]byte(refused.Error()), []byte("FabricatedZStackDescriptor")) {
					fmt.Fprintln(os.Stderr, marker)
					os.Exit(1)
				}
				t.Fatalf("descriptor mutation failed for the wrong reason: %v", err)
			}
			t.Fatalf("ZStack child: %v", err)
		}
		fmt.Fprintln(os.Stderr, marker)
	})
}

// errDescriptorRefused wraps a construction failure caused by a bad container
// descriptor so the mutation tooth can assert it by type and by text.
type errDescriptorRefused struct{ err error }

func (e errDescriptorRefused) Error() string { return e.err.Error() }
func (e errDescriptorRefused) Unwrap() error { return e.err }

func TestZStackCompositionOracle(t *testing.T) {
	zstackChild(t, nil, "swiftgo s2 ZStack composition oracle active")
}

func TestZStackCompositionMutation(t *testing.T) {
	zstackChild(t, []string{"SWIFTUI_S2_ZSTACK_DESCRIPTOR_WRONG=1"}, "swiftgo s2 ZStack fabricated-descriptor mutation refused as expected")
}

func zstackChild(t *testing.T, extra []string, marker string) {
	oracleBridge(t)
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestZStackComposition$", "-test.timeout=25s")
	cmd.Env = append(os.Environ(), "SWIFTUI_S2_ZSTACK_CHILD=1")
	cmd.Env = append(cmd.Env, extra...)
	out, err := cmd.CombinedOutput()
	failed := err != nil
	if len(extra) > 0 {
		// Mutation must fail AND print the named refusal marker.
		if !failed || !bytes.Contains(out, []byte(marker)) || ctx.Err() != nil {
			t.Fatalf("ZStack mutation child: %v: %s", err, out)
		}
		return
	}
	if failed || !bytes.Contains(out, []byte(marker)) || ctx.Err() != nil {
		t.Fatalf("ZStack oracle child: %v: %s", err, out)
	}
}
