//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/swiftcall"
)

// TestT37RenderDiagnose discriminates two hypotheses for the blank render that
// TestQ2RenderReadbackControl witnesses.
//
// H1 (calling convention): probeMsgSend appends every argument to one integer
// register sequence and hands the lot to purego.SyscallN, converting a float64
// to its bit pattern in an INTEGER slot
// (internal/swiftuiprobe/t21_appkit_darwin.go:66-67). The arm64 ObjC ABI
// passes an NSRect's four doubles in v0-v3, so cacheDisplayInRect:
// toBitmapImageRep: receives a garbage rect and finds the rep two registers
// past where it looks. Under H1 the rect is nonsense and nothing is drawn.
//
// H2 (rep geometry): the caller-allocated NSBitmapImageRep is malformed or
// mismatched, and AppKit declines to draw into it.
//
// The two are separated by calling the SAME selector on the SAME view and rep
// twice, once through each path, and asking whether the output is blank. A
// blank/non-blank split isolates the convention; both blank implicates the rep.
func TestT37RenderDiagnose(t *testing.T) {
	onMain(t, func(t testT) {
		rt := openSwiftUI(t)
		view := directTextAnyView(t, rt, "diagnose")
		window := t10HostWindow(t, rt, view)
		defer t10WindowOrderOut(window)
		host := t10WindowContentView(window)
		if host == 0 {
			t.Fatal("NSHostingView content view is nil")
		}
		dir := t.TempDir()

		integerPath := filepath.Join(dir, "integer.png")
		if result := t37RenderViewIntegerABI(host, integerPath); result != 1 {
			t.Fatalf("integer-register render: %d", result)
		}
		floatPath := filepath.Join(dir, "float.png")
		if result := t37RenderViewFloatABI(host, floatPath); result != 1 {
			t.Fatalf("float-register render: %d", result)
		}

		integerInk := t37Ink(t, integerPath)
		floatInk := t37Ink(t, floatPath)
		t.Logf("H1 discriminator: integer-register path ink=%d, float-register path ink=%d", integerInk, floatInk)
		if floatInk == 0 {
			t.Fatalf("the corrected float-register path drew nothing (ink=0); H1 is not the whole story "+
				"and the rep or the view is also at fault (integer path ink=%d)", integerInk)
		}
		if integerInk != 0 {
			t.Fatalf("the integer-register path drew ink=%d; it is supposed to be incapable of drawing, "+
				"so this control no longer proves the register file matters", integerInk)
		}
	})
}

// t37RenderViewIntegerABI reproduces the defect deliberately: it passes the
// NSRect's doubles as bit patterns in the INTEGER register sequence, which is
// what probeMsgSend does for every float64 argument
// (internal/swiftuiprobe/t21_appkit_darwin.go:66-67). It exists so the
// discriminator above keeps a broken control of its own and does not silently
// become a comparison of the repaired path against itself. It must draw
// nothing; if it ever draws, the test says so.
func t37RenderViewIntegerABI(view uintptr, path string) int {
	if view == 0 {
		return 0
	}
	rep := t37RepForCaching(view, 0, 0, 320, 160)
	if rep == 0 {
		return 0
	}
	probeMsgSend(view, probeSel("cacheDisplayInRect:toBitmapImageRep:"),
		float64(0), float64(0), float64(320), float64(160), rep)
	return t37WriteRep(rep, path)
}

// t37RenderViewFloatABI calls -[NSView cacheDisplayInRect:toBitmapImageRep:]
// with the NSRect in v0-v3, which is where the arm64 ObjC ABI puts it. The rep
// comes from -bitmapImageRepForCachingDisplayInRect: so its geometry, scale
// and colour space are the ones AppKit chose for this view rather than ones
// this test guessed.
func t37RenderViewFloatABI(view uintptr, path string) int {
	if view == 0 {
		return 0
	}
	rep := t37RepForCaching(view, 0, 0, 320, 160)
	if rep == 0 {
		return 0
	}
	// swiftcall places its self argument in x20, the Swift convention.
	// objc_msgSend wants the receiver in x0, so it is passed as the first
	// integer argument: x0=self, x1=_cmd, x2=rep, v0-v3=NSRect.
	sel := probeSel("cacheDisplayInRect:toBitmapImageRep:")
	if _, err := swiftcall.Invoke(objcMsgSendProbeFn, 0, 0, []swiftcall.Arg{
		swiftcall.Int(view),
		swiftcall.Int(sel),
		swiftcall.Int(rep),
		swiftcall.Float(math.Float64bits(0)),
		swiftcall.Float(math.Float64bits(0)),
		swiftcall.Float(math.Float64bits(320)),
		swiftcall.Float(math.Float64bits(160)),
	}); err != nil {
		return 0
	}
	return t37WriteRep(rep, path)
}

// t37RepForCaching asks the view for a rep matching its own backing geometry.
func t37RepForCaching(view uintptr, x, y, w, h float64) uintptr {
	sel := probeSel("bitmapImageRepForCachingDisplayInRect:")
	r, err := swiftcall.Invoke(objcMsgSendProbeFn, 0, 0, []swiftcall.Arg{
		swiftcall.Int(view),
		swiftcall.Int(sel),
		swiftcall.Float(math.Float64bits(x)),
		swiftcall.Float(math.Float64bits(y)),
		swiftcall.Float(math.Float64bits(w)),
		swiftcall.Float(math.Float64bits(h)),
	})
	if err != nil {
		return 0
	}
	return r.R1
}

func t37WriteRep(rep uintptr, path string) int {
	data := probeMsgSend(rep, probeSel("representationUsingType:properties:"), uintptr(4), uintptr(0))
	if data == 0 {
		return 0
	}
	length := int(probeMsgSend(data, probeSel("length")))
	bytesPtr := probeMsgSend(data, probeSel("bytes"))
	if length == 0 || bytesPtr == 0 {
		return 0
	}
	if err := os.WriteFile(path, unsafe.Slice((*byte)(unsafe.Pointer(bytesPtr)), length), 0644); err != nil {
		return -1
	}
	return 1
}

// t37Ink counts non-background pixels by decoding the PNG. Comparing byte
// lengths is not enough: two PNGs can differ in bytes for reasons unrelated to
// content, and a blank image must be recognised as blank rather than as "some
// bytes were written".
func t37Ink(t testT, path string) int {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return t37InkFromPNG(t, data)
}

// t37InkFromPNG decodes the image and counts pixels that are neither fully
// transparent nor the uniform background. A render that "wrote some bytes" but
// drew nothing has ink 0.
func t37InkFromPNG(t testT, data []byte) int {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode render PNG: %v", err)
	}
	bounds := img.Bounds()
	if bounds.Empty() {
		return 0
	}
	// The background is whatever the corner pixel is; ink is anything else.
	bgR, bgG, bgB, bgA := img.At(bounds.Min.X, bounds.Min.Y).RGBA()
	ink := 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, a := img.At(x, y).RGBA()
			if r != bgR || g != bgG || b != bgB || a != bgA {
				ink++
			}
		}
	}
	return ink
}
