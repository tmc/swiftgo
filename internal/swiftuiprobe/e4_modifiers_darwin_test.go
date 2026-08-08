//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftruntime"
)

type e4Call struct {
	args    []swiftcall.Arg
	cleanup func()
}

func e4Args(args ...swiftcall.Arg) func(t *testing.T, rt *swiftruntime.Runtime) e4Call {
	return func(t *testing.T, rt *swiftruntime.Runtime) e4Call {
		return e4Call{args: append([]swiftcall.Arg(nil), args...)}
	}
}

func testE4Modifier(t *testing.T, name, symbol, descriptor string, explicitFirst, mustChange bool, genericArgs func(t *testing.T, rt *swiftruntime.Runtime, textType swiftruntime.Type, textWitness uintptr) []uintptr, args func(t *testing.T, rt *swiftruntime.Runtime) e4Call, bridgeCall func(t *testing.T, b bridge, view uintptr) uintptr) {
	t.Helper()
	onMain(t, func(t *testing.T) {
		b, rt := openBridge(t), openSwiftUI(t)
		text, textType := directTextValue(t, rt, "x")
		defer text.Destroy()
		view, err := rt.ProtocolBySymbol("$s7SwiftUI4ViewMp")
		if err != nil {
			t.Fatal(err)
		}
		textWitness, ok := textType.Conformance(view)
		if !ok {
			t.Fatal("Text does not conform to View")
		}
		desc, err := rt.Symbol(descriptor)
		if err != nil {
			t.Fatalf("resolve %s descriptor: %v", name, err)
		}
		generic := []uintptr{textType.Pointer(), textWitness}
		if genericArgs != nil {
			generic = genericArgs(t, rt, textType, textWitness)
		}
		typ, err := rt.OpaqueType(desc, generic, 0)
		if err != nil {
			t.Fatalf("%s opaque metadata: %v", name, err)
		}
		witness, ok := typ.Conformance(view)
		if !ok {
			t.Fatalf("%s result does not conform to View", name)
		}
		value, err := swiftruntime.NewManagedValue(typ)
		if err != nil {
			t.Fatal(err)
		}
		moved := false
		defer func() {
			if !moved {
				_ = value.Destroy()
			}
		}()
		fn, err := rt.Symbol(symbol)
		if err != nil {
			t.Fatal(err)
		}
		call := args(t, rt)
		if call.cleanup != nil {
			defer call.cleanup()
		}
		trailing := make([]swiftcall.Arg, len(generic))
		for i, arg := range generic {
			trailing[i] = swiftcall.Int(arg)
		}
		if explicitFirst {
			call.args = append(call.args, trailing...)
		} else {
			call.args = append(trailing, call.args...)
		}
		if _, err := swiftcall.Invoke(fn, uintptr(text.Pointer()), uintptr(value.Pointer()), call.args); err != nil {
			t.Fatalf("View.%s: %v", name, err)
		}
		value.SetInitialized()
		anyType, err := rt.TypeByMangledName("7SwiftUI7AnyViewV")
		if err != nil {
			t.Fatal(err)
		}
		anyInit, err := rt.Symbol("$s7SwiftUI7AnyViewVyACxcAA0D0RzlufC")
		if err != nil {
			t.Fatal(err)
		}
		result, err := swiftcall.Invoke(anyInit, 0, 0, []swiftcall.Arg{swiftcall.Int(uintptr(value.Pointer())), swiftcall.Int(typ.Pointer()), swiftcall.Int(witness)})
		if err != nil || result.R1 == 0 {
			t.Fatalf("AnyView.init(%s result) = %#x, %v", name, result.R1, err)
		}
		moved = true
		value.Discard()
		any, err := swiftruntime.NewManagedValue(anyType)
		if err != nil {
			t.Fatal(err)
		}
		*(*uintptr)(any.Pointer()) = result.R1
		any.SetInitialized()
		defer any.Destroy()
		direct := b.boxAnyView(t, any)
		defer b.releaseView(t, direct)
		bridgeText := b.textView(t, "x")
		defer b.releaseView(t, bridgeText)
		bridge := bridgeCall(t, b, bridgeText)
		defer b.releaseView(t, bridge)
		plain := directTextAnyView(t, rt, "x")
		defer plain.Destroy()
		plainBox := b.boxAnyView(t, plain)
		defer b.releaseView(t, plainBox)
		blank := b.emptyView(t)
		defer b.releaseView(t, blank)
		home, err := os.UserHomeDir()
		if err != nil {
			t.Fatal(err)
		}
		dir, err := os.MkdirTemp(filepath.Join(home, "tmp", "claude-tmp"), "swiftui-e4-")
		if err != nil {
			t.Fatal(err)
		}
		defer os.RemoveAll(dir)
		directPNG := renderBytes(t, b, direct, dir, "direct.png")
		bridgePNG := renderBytes(t, b, bridge, dir, "bridge.png")
		plainPNG := renderBytes(t, b, plainBox, dir, "plain.png")
		blankPNG := renderBytes(t, b, blank, dir, "blank.png")
		if !bytes.Equal(directPNG, bridgePNG) {
			t.Fatalf("direct and bridge %s renders differ", name)
		}
		if mustChange && bytes.Equal(directPNG, plainPNG) {
			t.Fatalf("%s did not change rendering", name)
		}
		if bytes.Equal(directPNG, blankPNG) {
			t.Fatalf("%s rendered blank canvas", name)
		}
		t.Logf("%s direct/bridge %d bytes; plain %d; blank %d", name, len(directPNG), len(plainPNG), len(blankPNG))
	})
}

func TestE4OpacityEraseFirst(t *testing.T) {
	testE4Modifier(t, "opacity", "$s7SwiftUI4ViewPAAE7opacityyQrSdF", "$s7SwiftUI4ViewPAAE7opacityyQrSdFQOMQ", false, true, nil, e4Args(swiftcall.Float(math.Float64bits(0.5))), func(t *testing.T, b bridge, view uintptr) uintptr { return b.opacityView(t, view, 0.5) })
}

func TestE4OffsetEraseFirst(t *testing.T) {
	testE4Modifier(t, "offset", "$s7SwiftUI4ViewPAAE6offset1x1yQr12CoreGraphics7CGFloatV_AItF", "$s7SwiftUI4ViewPAAE6offset1x1yQr12CoreGraphics7CGFloatV_AItFQOMQ", false, true, nil, e4Args(swiftcall.Float(math.Float64bits(2)), swiftcall.Float(0)), func(t *testing.T, b bridge, view uintptr) uintptr { return b.offsetView(t, view, 2, 0) })
}

// TestE4DisabledABISmoke checks only the measured parameter order. Its image
// is intentionally not a semantic oracle: disabled Text renders identically
// to plain Text in this fixed renderer.
func TestE4DisabledABISmoke(t *testing.T) {
	testE4Modifier(t, "disabled", "$s7SwiftUI4ViewPAAE8disabledyQrSbF", "$s7SwiftUI4ViewPAAE8disabledyQrSbFQOMQ", true, false, nil, e4Args(swiftcall.Int(1)), func(t *testing.T, b bridge, view uintptr) uintptr { return b.disabledView(t, view) })
}

func TestE4BoldEraseFirst(t *testing.T) {
	testE4Modifier(t, "bold", "$s7SwiftUI4ViewPAAE4boldyQrSbF", "$s7SwiftUI4ViewPAAE4boldyQrSbFQOMQ", true, true, nil, e4Args(swiftcall.Int(1)), func(t *testing.T, b bridge, view uintptr) uintptr { return b.boldView(t, view) })
}

func TestE4ItalicEraseFirst(t *testing.T) {
	testE4Modifier(t, "italic", "$s7SwiftUI4ViewPAAE6italicyQrSbF", "$s7SwiftUI4ViewPAAE6italicyQrSbFQOMQ", true, true, nil, e4Args(swiftcall.Int(1)), func(t *testing.T, b bridge, view uintptr) uintptr { return b.italicView(t, view) })
}

func TestE4MonospacedDigitEraseFirst(t *testing.T) {
	testE4Modifier(t, "monospacedDigit", "$s7SwiftUI4ViewPAAE15monospacedDigitQryF", "$s7SwiftUI4ViewPAAE15monospacedDigitQryFQOMQ", false, false, nil, e4Args(), func(t *testing.T, b bridge, view uintptr) uintptr { return b.monospacedDigitView(t, view) })
}

// TestE4BlurABISmoke uses a renderer configuration in which this Text blur is
// pixel-identical to plain Text. It proves the call shape, not blur semantics.
func TestE4BlurABISmoke(t *testing.T) {
	testE4Modifier(t, "blur", "$s7SwiftUI4ViewPAAE4blur6radius6opaqueQr12CoreGraphics7CGFloatV_SbtF", "$s7SwiftUI4ViewPAAE4blur6radius6opaqueQr12CoreGraphics7CGFloatV_SbtFQOMQ", true, false, nil, e4Args(swiftcall.Int(0), swiftcall.Float(math.Float64bits(4))), func(t *testing.T, b bridge, view uintptr) uintptr { return b.blurredView(t, view, 4) })
}

func TestE4ScaleEraseFirst(t *testing.T) {
	testE4Modifier(t, "scaleEffect", "$s7SwiftUI4ViewPAAE11scaleEffect_6anchorQr12CoreGraphics7CGFloatV_AA9UnitPointVtF", "$s7SwiftUI4ViewPAAE11scaleEffect_6anchorQr12CoreGraphics7CGFloatV_AA9UnitPointVtFQOMQ", false, true, nil, func(t *testing.T, rt *swiftruntime.Runtime) e4Call {
		center, err := rt.Symbol("$s7SwiftUI9UnitPointV6centerACvgZ")
		if err != nil {
			t.Fatal(err)
		}
		result, err := swiftcall.Invoke(center, 0, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		return e4Call{args: []swiftcall.Arg{
			swiftcall.Float(math.Float64bits(1.5)),
			swiftcall.Float(uint64(result.F[0][0])),
			swiftcall.Float(uint64(result.F[1][0])),
		}}
	}, func(t *testing.T, b bridge, view uintptr) uintptr { return b.scaledView(t, view, 1.5) })
}

func TestE4RotationEraseFirst(t *testing.T) {
	testE4Modifier(t, "rotationEffect", "$s7SwiftUI4ViewPAAE14rotationEffect_6anchorQrAA5AngleV_AA9UnitPointVtF", "$s7SwiftUI4ViewPAAE14rotationEffect_6anchorQrAA5AngleV_AA9UnitPointVtFQOMQ", false, true, nil, func(t *testing.T, rt *swiftruntime.Runtime) e4Call {
		degrees, err := rt.Symbol("$s7SwiftUI5AngleV7degreesyACSdFZ")
		if err != nil {
			t.Fatal(err)
		}
		angle, err := swiftcall.Invoke(degrees, 0, 0, []swiftcall.Arg{swiftcall.Float(math.Float64bits(45))})
		if err != nil {
			t.Fatal(err)
		}
		center, err := rt.Symbol("$s7SwiftUI9UnitPointV6centerACvgZ")
		if err != nil {
			t.Fatal(err)
		}
		point, err := swiftcall.Invoke(center, 0, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		return e4Call{args: []swiftcall.Arg{
			swiftcall.Float(uint64(angle.F[0][0])),
			swiftcall.Float(uint64(point.F[0][0])),
			swiftcall.Float(uint64(point.F[1][0])),
		}}
	}, func(t *testing.T, b bridge, view uintptr) uintptr { return b.rotatedView(t, view, 45) })
}

func TestE4FrameEraseFirst(t *testing.T) {
	testE4Modifier(t, "frame", "$s7SwiftUI4ViewPAAE5frame5width6height9alignmentQr12CoreGraphics7CGFloatVSg_AkA9AlignmentVtF", "$s7SwiftUI4ViewPAAE5frame5width6height9alignmentQr12CoreGraphics7CGFloatVSg_AkA9AlignmentVtFQOMQ", true, true, nil, func(t *testing.T, rt *swiftruntime.Runtime) e4Call {
		center, err := rt.Symbol("$s7SwiftUI9AlignmentV6centerACvgZ")
		if err != nil {
			t.Fatal(err)
		}
		alignment, err := swiftcall.Invoke(center, 0, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		return e4Call{args: []swiftcall.Arg{
			swiftcall.Int(uintptr(math.Float64bits(24))),
			swiftcall.Int(0),
			swiftcall.Int(uintptr(math.Float64bits(24))),
			swiftcall.Int(0),
			swiftcall.Int(alignment.R1),
			swiftcall.Int(alignment.R2),
		}}
	}, func(t *testing.T, b bridge, view uintptr) uintptr { return b.framedView(t, view, 24, 24) })
}

func TestE4PaddingEdgeEraseFirst(t *testing.T) {
	testE4Modifier(t, "paddingEdge", "$s7SwiftUI4ViewPAAE7paddingyQrAA4EdgeO3SetV_12CoreGraphics7CGFloatVSgtF", "$s7SwiftUI4ViewPAAE7paddingyQrAA4EdgeO3SetV_12CoreGraphics7CGFloatVSgtFQOMQ", true, true, nil, func(t *testing.T, rt *swiftruntime.Runtime) e4Call {
		rawValue, err := rt.Symbol("$s7SwiftUI4EdgeO3SetV8rawValueAEs4Int8V_tcfC")
		if err != nil {
			t.Fatal(err)
		}
		edges, err := swiftcall.Invoke(rawValue, 0, 0, []swiftcall.Arg{swiftcall.Int(15)})
		if err != nil {
			t.Fatal(err)
		}
		return e4Call{args: []swiftcall.Arg{
			swiftcall.Int(edges.R1),
			swiftcall.Int(uintptr(math.Float64bits(4))),
			swiftcall.Int(0),
		}}
	}, func(t *testing.T, b bridge, view uintptr) uintptr { return b.paddedEdgeView(t, view, 15, 4) })
}

// TestE4AspectRatioABISmoke confirms optional CGFloat and ContentMode lowering.
// A bare Text does not make this renderer's aspect-ratio change observable.
func TestE4AspectRatioABISmoke(t *testing.T) {
	testE4Modifier(t, "aspectRatio", "$s7SwiftUI4ViewPAAE11aspectRatio_11contentModeQr12CoreGraphics7CGFloatVSg_AA07ContentG0OtF", "$s7SwiftUI4ViewPAAE11aspectRatio_11contentModeQr12CoreGraphics7CGFloatVSg_AA07ContentG0OtFQOMQ", true, false, nil, e4Args(
		swiftcall.Int(uintptr(math.Float64bits(2))),
		swiftcall.Int(0),
		swiftcall.Int(0),
	), func(t *testing.T, b bridge, view uintptr) uintptr { return b.aspectRatioView(t, view, 2, 0) })
}

func TestE4ShadowEraseFirst(t *testing.T) {
	testE4Modifier(t, "shadow", "$s7SwiftUI4ViewPAAE6shadow5color6radius1x1yQrAA5ColorV_12CoreGraphics7CGFloatVA2MtF", "$s7SwiftUI4ViewPAAE6shadow5color6radius1x1yQrAA5ColorV_12CoreGraphics7CGFloatVA2MtFQOMQ", true, true, nil, func(t *testing.T, rt *swiftruntime.Runtime) e4Call {
		spaceType, err := rt.TypeByMangledName("7SwiftUI5ColorV13RGBColorSpaceO")
		if err != nil {
			t.Fatal(err)
		}
		space, err := swiftruntime.NewManagedValue(spaceType)
		if err != nil {
			t.Fatal(err)
		}
		defer space.Destroy()
		// Color's default RGB color space is the frozen sRGB case (tag zero).
		// The compiler's default-argument generator is client-emitted and not
		// exported, so initialize the measured trivial enum buffer directly.
		space.SetInitialized()
		init, err := rt.Symbol("$s7SwiftUI5ColorV_3red5green4blue7opacityA2C13RGBColorSpaceO_S4dtcfC")
		if err != nil {
			t.Fatal(err)
		}
		color, err := swiftcall.Invoke(init, 0, 0, []swiftcall.Arg{
			swiftcall.Int(uintptr(space.Pointer())),
			swiftcall.Float(math.Float64bits(1)),
			swiftcall.Float(0),
			swiftcall.Float(0),
			swiftcall.Float(math.Float64bits(1)),
		})
		if err != nil {
			t.Fatal(err)
		}
		return e4Call{args: []swiftcall.Arg{
			swiftcall.Int(color.R1),
			swiftcall.Float(math.Float64bits(3)),
			swiftcall.Float(math.Float64bits(1)),
			swiftcall.Float(math.Float64bits(1)),
		}}
	}, func(t *testing.T, b bridge, view uintptr) uintptr { return b.shadowView(t, view) })
}

func TestE4ForegroundStyleEraseFirst(t *testing.T) {
	colorArgs := func(t *testing.T, rt *swiftruntime.Runtime) (*swiftruntime.ManagedValue, uintptr) {
		t.Helper()
		spaceType, err := rt.TypeByMangledName("7SwiftUI5ColorV13RGBColorSpaceO")
		if err != nil {
			t.Fatal(err)
		}
		space, err := swiftruntime.NewManagedValue(spaceType)
		if err != nil {
			t.Fatal(err)
		}
		space.SetInitialized() // Frozen sRGB enum, tag zero.
		defer space.Destroy()
		init, err := rt.Symbol("$s7SwiftUI5ColorV_3red5green4blue7opacityA2C13RGBColorSpaceO_S4dtcfC")
		if err != nil {
			t.Fatal(err)
		}
		result, err := swiftcall.Invoke(init, 0, 0, []swiftcall.Arg{
			swiftcall.Int(uintptr(space.Pointer())),
			swiftcall.Float(math.Float64bits(1)),
			swiftcall.Float(0),
			swiftcall.Float(0),
			swiftcall.Float(math.Float64bits(1)),
		})
		if err != nil || result.R1 == 0 {
			t.Fatalf("Color.init = %#x, %v", result.R1, err)
		}
		colorType, err := rt.TypeByMangledName("7SwiftUI5ColorV")
		if err != nil {
			t.Fatal(err)
		}
		color, err := swiftruntime.NewManagedValue(colorType)
		if err != nil {
			t.Fatal(err)
		}
		*(*uintptr)(color.Pointer()) = result.R1
		color.SetInitialized()
		shapeStyle, err := rt.ProtocolBySymbol("$s7SwiftUI10ShapeStyleMp")
		if err != nil {
			_ = color.Destroy()
			t.Fatal(err)
		}
		witness, ok := colorType.Conformance(shapeStyle)
		if !ok {
			_ = color.Destroy()
			t.Fatal("Color does not conform to ShapeStyle")
		}
		return color, witness
	}
	testE4Modifier(t, "foregroundStyle", "$s7SwiftUI4ViewPAAE15foregroundStyleyQrqd__AA05ShapeE0Rd__lF", "$s7SwiftUI4ViewPAAE15foregroundStyleyQrqd__AA05ShapeE0Rd__lFQOMQ", true, true,
		func(t *testing.T, rt *swiftruntime.Runtime, textType swiftruntime.Type, textWitness uintptr) []uintptr {
			colorType, err := rt.TypeByMangledName("7SwiftUI5ColorV")
			if err != nil {
				t.Fatal(err)
			}
			shapeStyle, err := rt.ProtocolBySymbol("$s7SwiftUI10ShapeStyleMp")
			if err != nil {
				t.Fatal(err)
			}
			colorWitness, ok := colorType.Conformance(shapeStyle)
			if !ok {
				t.Fatal("Color does not conform to ShapeStyle")
			}
			return []uintptr{textType.Pointer(), colorType.Pointer(), textWitness, colorWitness}
		},
		func(t *testing.T, rt *swiftruntime.Runtime) e4Call {
			color, _ := colorArgs(t, rt)
			return e4Call{
				args:    []swiftcall.Arg{swiftcall.Int(uintptr(color.Pointer()))},
				cleanup: func() { _ = color.Destroy() },
			}
		},
		func(t *testing.T, b bridge, view uintptr) uintptr { return b.foregroundView(t, view) },
	)
}
