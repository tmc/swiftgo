//go:build darwin && arm64 && swiftuioracle

package swiftui

import (
	"bytes"
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
)

func TestStackAlignmentOracle(t *testing.T) {
	tests := []struct {
		name       string
		horizontal bool
	}{
		{"VStack leading", true},
		{"HStack top", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stackAlignmentOracle(t, tt.horizontal)
		})
	}
}

func TestStackSpacingOracle(t *testing.T) {
	for _, horizontal := range []bool{true, false} {
		direct, swift := stackSpacingRender(t, horizontal)
		if !bytes.Equal(direct, swift) {
			t.Fatalf("direct spaced stack differs from Swift oracle; horizontal=%v", horizontal)
		}
	}
}

func TestStackSpacingMutation(t *testing.T) {
	routes := []struct {
		name       string
		horizontal bool
		getter     bool
		call       func(*App, *View) (*View, error)
	}{
		{"horizontal getter", true, true, func(a *App, v *View) (*View, error) { return a.VStackAlignedSpaced(HorizontalAlignmentLeading, 7.5, v) }},
		{"horizontal consumer", true, false, func(a *App, v *View) (*View, error) { return a.VStackAlignedSpaced(HorizontalAlignmentLeading, 7.5, v) }},
		{"vertical getter", false, true, func(a *App, v *View) (*View, error) { return a.HStackAlignedSpaced(VerticalAlignmentTop, 11.25, v) }},
		{"vertical consumer", false, false, func(a *App, v *View) (*View, error) { return a.HStackAlignedSpaced(VerticalAlignmentTop, 11.25, v) }},
	}
	for _, tt := range routes {
		t.Run(tt.name, func(t *testing.T) {
			stackAlignmentMutation(t, tt.horizontal, tt.getter, tt.call)
		})
	}
	t.Run("wrong payload", func(t *testing.T) {
		controlDirect, controlSwift := stackSpacingRender(t, true)
		if !bytes.Equal(controlDirect, controlSwift) {
			t.Fatal("null control differs from Swift oracle")
		}
		saved := stackSpacingPayload
		stackSpacingPayload = func(bits uint64) uint64 { return bits + 1<<50 }
		defer func() { stackSpacingPayload = saved }()
		direct, swift := stackSpacingRender(t, true)
		if bytes.Equal(direct, swift) {
			t.Fatal("wrong Optional<Double> payload survived the rendering oracle")
		}
	})
	t.Run("wrong tag", func(t *testing.T) {
		controlDirect, controlSwift := stackSpacingRender(t, false)
		if !bytes.Equal(controlDirect, controlSwift) {
			t.Fatal("null control differs from Swift oracle")
		}
		saved := stackSpacingTag
		stackSpacingTag = func(byte) byte { return 1 }
		defer func() { stackSpacingTag = saved }()
		direct, swift := stackSpacingRender(t, false)
		if bytes.Equal(direct, swift) {
			t.Fatal("wrong Optional<Double> tag survived the rendering oracle")
		}
	})
}

func stackSpacingRender(t *testing.T, horizontal bool) ([]byte, []byte) {
	t.Helper()
	var directPNG, swiftPNG []byte
	onMain(t, func(t testT) {
		o := openTextOracle(t)
		dir := t.TempDir()
		if err := Run(func(a *App) error {
			widths := [2]float64{40, 100}
			heights := [2]float64{20, 80}
			directChildren := make([]*View, 2)
			bridgeChildren := make([]uintptr, 2)
			for i := range directChildren {
				text := fmt.Sprintf("S%d", i)
				v, err := a.Text(text)
				if err != nil {
					return err
				}
				directChildren[i], err = v.Frame(widths[i], heights[i])
				if err != nil {
					return err
				}
				input := append([]byte(text), 0)
				var pin runtime.Pinner
				pin.Pin(unsafe.SliceData(input))
				plain := o.call(t, o.text, uintptr(unsafe.Pointer(unsafe.SliceData(input))))
				pin.Unpin()
				runtime.KeepAlive(input)
				defer o.releaseView(t, plain)
				bridgeChildren[i] = o.framedView(t, plain, widths[i], heights[i])
				defer o.releaseView(t, bridgeChildren[i])
			}
			spacing := 7.5
			var direct *View
			var err error
			bridgeFn := o.vstackAlignedSpaced
			if horizontal {
				direct, err = a.VStackAlignedSpaced(HorizontalAlignmentLeading, spacing, directChildren...)
			} else {
				spacing = 11.25
				direct, err = a.HStackAlignedSpaced(VerticalAlignmentTop, spacing, directChildren...)
				bridgeFn = o.hstackAlignedSpaced
			}
			if err != nil {
				return err
			}
			directBox := o.call(t, o.box, uintptr(direct.pointer()))
			defer o.releaseView(t, directBox)
			var pin runtime.Pinner
			pin.Pin(&bridgeChildren[0])
			bridge := o.view(t, "spaced stack", bridgeFn,
				swiftcall.Int(uintptr(unsafe.Pointer(&bridgeChildren[0]))),
				swiftcall.Int(2), swiftcall.Int(0), swiftcall.Float(math.Float64bits(spacing)))
			pin.Unpin()
			defer o.releaseView(t, bridge)
			directPNG = o.pngSize(t, directBox, filepath.Join(dir, "direct.png"), 256)
			swiftPNG = o.pngSize(t, bridge, filepath.Join(dir, "swift.png"), 256)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	})
	return directPNG, swiftPNG
}

func stackAlignmentOracle(t *testing.T, horizontal bool) {
	t.Helper()
	onMain(t, func(t testT) {
		o := openTextOracle(t)
		dir := t.TempDir()
		if err := Run(func(a *App) error {
			widths := [2]float64{40, 100}
			heights := [2]float64{20, 80}
			directChildren := make([]*View, 2)
			bridgeChildren := make([]uintptr, 2)
			for i := range directChildren {
				text := fmt.Sprintf("A%d", i)
				v, err := a.Text(text)
				if err != nil {
					return err
				}
				directChildren[i], err = v.Frame(widths[i], heights[i])
				if err != nil {
					return err
				}

				input := append([]byte(text), 0)
				var pin runtime.Pinner
				pin.Pin(unsafe.SliceData(input))
				plain := o.call(t, o.text, uintptr(unsafe.Pointer(unsafe.SliceData(input))))
				pin.Unpin()
				runtime.KeepAlive(input)
				defer o.releaseView(t, plain)
				bridgeChildren[i] = o.framedView(t, plain, widths[i], heights[i])
				defer o.releaseView(t, bridgeChildren[i])
			}

			var direct *View
			var err error
			if horizontal {
				direct, err = a.VStackAligned(HorizontalAlignmentLeading, directChildren...)
			} else {
				direct, err = a.HStackAligned(VerticalAlignmentTop, directChildren...)
			}
			if err != nil {
				return err
			}
			directBox := o.call(t, o.box, uintptr(direct.pointer()))
			defer o.releaseView(t, directBox)

			var pin runtime.Pinner
			pin.Pin(&bridgeChildren[0])
			alignedFn, defaultFn := o.vstackAligned, o.vstack
			if !horizontal {
				alignedFn, defaultFn = o.hstackAligned, o.hstack
			}
			aligned := o.call(t, alignedFn, uintptr(unsafe.Pointer(&bridgeChildren[0])), 2, 0)
			defaultStack := o.call(t, defaultFn, uintptr(unsafe.Pointer(&bridgeChildren[0])), 2)
			pin.Unpin()
			defer o.releaseView(t, aligned)
			defer o.releaseView(t, defaultStack)

			directPNG := o.pngSize(t, directBox, filepath.Join(dir, "direct.png"), 256)
			alignedPNG := o.pngSize(t, aligned, filepath.Join(dir, "aligned.png"), 256)
			defaultPNG := o.pngSize(t, defaultStack, filepath.Join(dir, "default.png"), 256)
			if bytes.Equal(alignedPNG, defaultPNG) {
				t.Fatalf("Swift oracle cannot distinguish requested alignment from center")
			}
			if !bytes.Equal(directPNG, alignedPNG) {
				t.Fatalf("direct aligned stack differs from Swift oracle")
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	})
}
