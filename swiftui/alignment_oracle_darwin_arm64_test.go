//go:build darwin && arm64 && swiftuioracle

package swiftui

import (
	"bytes"
	"fmt"
	"path/filepath"
	"runtime"
	"testing"
	"unsafe"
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
