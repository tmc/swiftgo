//go:build darwin && arm64 && swiftuioracle

package swiftui

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/swiftruntime"
)

// glassOracle is what compiled Swift says about this leaf.
type glassOracle struct {
	glassLayout  swiftruntime.Layout
	glassBytes   []byte
	shapeLayout  swiftruntime.Layout
	resultLayout swiftruntime.Layout
}

// Four distinct fabricated symbols, one per lookup tooth.
const (
	fabricatedGlassGetter   = "FabricatedGlassRegularGetter"
	fabricatedGlassShape    = "FabricatedDefaultGlassEffectShapeInit"
	fabricatedGlassConsumer = "FabricatedGlassEffectConsumer"
	fabricatedShapeProtocol = "FabricatedShapeProtocol"

	fabricatedGlassGetterSymbol   = "$s7SwiftUI5GlassV31FabricatedGlassRegularGetterACvgZ"
	fabricatedGlassShapeSymbol    = "$s7SwiftUI37FabricatedDefaultGlassEffectShapeInitVACycfC"
	fabricatedGlassConsumerSymbol = "$s7SwiftUI4ViewPAAE29FabricatedGlassEffectConsumerQrF"
	fabricatedShapeProtocolSymbol = "$s7SwiftUI23FabricatedShapeProtocolMp"
)

// glassResultType builds the opaque result metadata of glassEffect from a
// four-entry generic pack, with shapeMangled substituted into the shape slot.
//
// item 1's indirectLeafResultLayout hardcodes a two-entry pack and cannot serve
// the generic consumer. The descriptor path itself generalises — Hidden is an
// ordered array and OpaqueType takes a variable-length pack — but that helper
// does not, so this is a separate one rather than a reuse.
func glassResultType(a *App, shapeMangled string) (swiftruntime.Type, error) {
	view, err := a.rt.ProtocolBySymbol(s1ProtocolView)
	if err != nil {
		return swiftruntime.Type{}, err
	}
	any, err := a.rt.TypeByMangledName(s1TypeAnyView)
	if err != nil {
		return swiftruntime.Type{}, err
	}
	anyWitness, ok := any.Conformance(view)
	if !ok {
		return swiftruntime.Type{}, fmt.Errorf("AnyView does not conform to View")
	}
	shapeType, shapeWitness, err := a.shapeConformance(shapeMangled)
	if err != nil {
		return swiftruntime.Type{}, err
	}
	descriptor, err := a.rt.Symbol(s1ModifierGlassEffect.Descriptor)
	if err != nil {
		return swiftruntime.Type{}, err
	}
	// The call's hidden order (x3..x6) and the opaque pack order are the same
	// order, measured from the caller IR:
	//   { receiver metadata, shape metadata, receiver witness, shape witness }
	pack := []uintptr{any.Pointer(), shapeType.Pointer(), anyWitness, shapeWitness}
	return a.rt.OpaqueType(descriptor, pack, 0)
}

func TestGlassEffectOracle(t *testing.T) {
	want := glassSwiftOracle(t)
	onMain(t, func(t testT) {
		if err := Run(func(a *App) error {
			if _, err := a.rt.TypeByMangledName("7SwiftUI14FabricatedGlassV"); err == nil {
				t.Fatal("fabricated Glass metadata resolved")
			}

			glass, err := a.staticIndirectValue("Glass", s1TypeGlass, s1GlassRegular)
			if err != nil {
				return err
			}
			defer glass.Destroy()
			if got := glass.Type().Layout(); !sameLeafDimensions(got, want.glassLayout) {
				t.Fatalf("Glass layout = %+v, Swift oracle %+v", got, want.glassLayout)
			}
			gotBytes := unsafe.Slice((*byte)(glass.Pointer()), want.glassLayout.Size)
			if !bytes.Equal(gotBytes, want.glassBytes) {
				t.Fatalf("Glass.regular bytes = %x, Swift oracle %x", gotBytes, want.glassBytes)
			}

			shape, err := a.staticIndirectValue("DefaultGlassEffectShape", s1TypeDefaultGlassEffectShape, s1DefaultGlassEffectShapeInit)
			if err != nil {
				return err
			}
			defer shape.Destroy()
			if got := shape.Type().Layout(); !sameLeafDimensions(got, want.shapeLayout) {
				t.Fatalf("DefaultGlassEffectShape layout = %+v, Swift oracle %+v", got, want.shapeLayout)
			}

			// The Shape conformance, resolved from the protocol descriptor
			// rather than from a conformance descriptor symbol.
			if _, _, err := a.shapeConformance(s1TypeDefaultGlassEffectShape); err != nil {
				return fmt.Errorf("DefaultGlassEffectShape Shape conformance: %w", err)
			}

			// The sret assertion, which a symbol lookup cannot satisfy.
			typ, err := glassResultType(a, s1TypeDefaultGlassEffectShape)
			if err != nil {
				return err
			}
			if got := typ.Layout(); !sameLeafDimensions(got, want.resultLayout) {
				t.Fatalf("glassEffect result layout = %+v, Swift oracle %+v", got, want.resultLayout)
			}

			view, err := a.EmptyView()
			if err != nil {
				return err
			}
			out, err := view.GlassEffect()
			if err != nil {
				return err
			}
			return out.Close()
		}); err != nil {
			t.Fatal(err)
		}
	})
}

func TestGlassEffectMutation(t *testing.T) {
	t.Run("glass_getter", func(t *testing.T) {
		glassLookupMutation(t, &s1GlassRegular, fabricatedGlassGetterSymbol, fabricatedGlassGetter)
	})
	t.Run("shape_init", func(t *testing.T) {
		glassLookupMutation(t, &s1DefaultGlassEffectShapeInit, fabricatedGlassShapeSymbol, fabricatedGlassShape)
	})
	t.Run("consumer", func(t *testing.T) {
		glassLookupMutation(t, &s1ModifierGlassEffect, fabricatedGlassConsumerSymbol, fabricatedGlassConsumer)
	})
	t.Run("shape_protocol", func(t *testing.T) {
		glassProtocolMutation(t)
	})
	t.Run("shape_pack_is_required", func(t *testing.T) {
		glassShapePackRequired(t)
	})
	t.Run("shape_conformance_discriminates", func(t *testing.T) {
		glassShapeConformanceDiscriminates(t)
	})
	t.Run("shape_argument_does_not_reach_result_metadata", func(t *testing.T) {
		glassShapeDoesNotReachResult(t)
	})
}

// glassLookupMutation fabricates one call's symbol and requires the leaf to
// fail naming that symbol. Each tooth carries its own marker, so no tooth can
// be satisfied by another's failure.
func glassLookupMutation(t *testing.T, spec *s1CallSpec, symbol, marker string) {
	t.Helper()
	if !strings.Contains(symbol, marker) {
		t.Fatalf("marker %q is not part of fabricated symbol %q", marker, symbol)
	}
	onMain(t, func(t testT) {
		if err := Run(func(a *App) error {
			control, err := a.EmptyView()
			if err != nil {
				return err
			}
			out, err := control.GlassEffect()
			if err != nil {
				t.Fatalf("null control: %v", err)
			}
			if err := out.Close(); err != nil {
				return err
			}

			view, err := a.EmptyView()
			if err != nil {
				return err
			}
			saved := *spec
			spec.Plan.Symbol = symbol
			defer func() { *spec = saved }()

			if _, err := view.GlassEffect(); err == nil {
				t.Fatalf("%s mutation unexpectedly passed", marker)
			} else if !strings.Contains(err.Error(), marker) {
				t.Fatalf("mutation failed before its assertion: %v", err)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	})
}

// glassProtocolMutation fabricates the Shape protocol descriptor. It is the
// tooth for the route this slice chose: the witness comes from the protocol
// descriptor plus the shape's metadata, so breaking the protocol lookup must
// break the leaf.
func glassProtocolMutation(t *testing.T) {
	t.Helper()
	onMain(t, func(t testT) {
		if err := Run(func(a *App) error {
			control, err := a.EmptyView()
			if err != nil {
				return err
			}
			out, err := control.GlassEffect()
			if err != nil {
				t.Fatalf("null control: %v", err)
			}
			if err := out.Close(); err != nil {
				return err
			}

			view, err := a.EmptyView()
			if err != nil {
				return err
			}
			saved := shapeProtocolSymbol
			shapeProtocolSymbol = fabricatedShapeProtocolSymbol
			defer func() { shapeProtocolSymbol = saved }()

			if _, err := view.GlassEffect(); err == nil {
				t.Fatalf("%s mutation unexpectedly passed", fabricatedShapeProtocol)
			} else if !strings.Contains(err.Error(), fabricatedShapeProtocol) {
				t.Fatalf("mutation failed before its assertion: %v", err)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	})
}

// glassShapePackRequired proves the two shape entries are load-bearing in the
// plan rather than decorative. It changes no symbol: it asks the plan to build
// its hidden pack from a map that supplies only the receiver's two entries,
// which is what the pack would look like if someone reduced this consumer to
// the non-generic shape item 1 used.
func glassShapePackRequired(t *testing.T) {
	t.Helper()
	receiverOnly := map[string]uintptr{
		"receiver-metadata": 1,
		"receiver-witness":  2,
	}
	if _, err := hiddenArgs(s1ModifierGlassEffect, receiverOnly); err == nil {
		t.Fatal("glassEffect built a hidden pack without shape-metadata or shape-witness")
	} else if !strings.Contains(err.Error(), "shape-metadata") {
		t.Fatalf("hidden pack rejected for the wrong reason: %v", err)
	}
	full := map[string]uintptr{
		"receiver-metadata": 1,
		"shape-metadata":    2,
		"receiver-witness":  3,
		"shape-witness":     4,
	}
	pack, err := hiddenArgs(s1ModifierGlassEffect, full)
	if err != nil {
		t.Fatalf("null control: %v", err)
	}
	// The order is the measured ABI order, not the map's.
	if want := []uintptr{1, 2, 3, 4}; len(pack) != 4 || pack[0] != want[0] || pack[1] != want[1] || pack[2] != want[2] || pack[3] != want[3] {
		t.Fatalf("hidden pack = %v, want %v in measured ABI order", pack, want)
	}
}

// glassShapeConformanceDiscriminates proves the Shape witness this slice
// passes is a real conformance answer and not whatever the runtime hands back.
//
// It changes no symbol. If Conformance returned a table for anything, the
// AnyView case below would still produce a witness, this tooth would redden,
// and every glassEffect call would be passing a fabricated witness table into
// a generic Swift function.
func glassShapeConformanceDiscriminates(t *testing.T) {
	t.Helper()
	onMain(t, func(t testT) {
		if err := Run(func(a *App) error {
			for _, mangled := range []string{s1TypeDefaultGlassEffectShape, s1TypeRectangle} {
				if _, witness, err := a.shapeConformance(mangled); err != nil {
					t.Fatalf("null control %s: %v", mangled, err)
				} else if witness == 0 {
					t.Fatalf("%s conformance returned a null witness", mangled)
				}
			}
			if _, _, err := a.shapeConformance(s1TypeAnyView); err == nil {
				t.Fatal("AnyView reported a SwiftUI.Shape conformance; the witness is not discriminating")
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	})
}

// glassShapeDoesNotReachResult records a prediction of this slice's
// preregistration that measurement REFUTED, and keeps it falsifiable.
//
// The preregistered wrong_shape tooth was to substitute a different Shape
// conformer into the shape slot of the four-entry pack and require the opaque
// result type to MOVE. It does not move. Compiled Swift says type(of:) is
// equal for glassEffect(in: DefaultGlassEffectShape()) and (in: Rectangle()),
// both 80/80/8, and the runtime agrees: swift_getOpaqueTypeMetadata returns
// the IDENTICAL metadata pointer for both packs. glassEffect's opaque result
// does not depend on its shape type parameter.
//
// So that tooth could never have failed, and it is not kept as one. What is
// kept is the measured fact, asserted rather than described, with a named
// falsifier: if a future SDK makes the result type shape-dependent, this
// reddens, and the two teeth above are then no longer the only evidence that
// the shape pack is real.
func glassShapeDoesNotReachResult(t *testing.T) {
	t.Helper()
	onMain(t, func(t testT) {
		if err := Run(func(a *App) error {
			def, err := glassResultType(a, s1TypeDefaultGlassEffectShape)
			if err != nil {
				return err
			}
			rect, err := glassResultType(a, s1TypeRectangle)
			if err != nil {
				return err
			}
			if def.Pointer() != rect.Pointer() {
				t.Fatalf("glassEffect result metadata now depends on the shape: %#x vs %#x. "+
					"The preregistered wrong_shape tooth was refuted on the measurement that "+
					"these are equal; that measurement no longer holds and the tooth should be "+
					"reinstated as a real mutation.", def.Pointer(), rect.Pointer())
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	})
}

func glassSwiftOracle(t *testing.T) glassOracle {
	t.Helper()
	if _, err := exec.LookPath("swiftc"); err != nil {
		t.Fatalf("swiftc is not installed: %v", err)
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "main.swift")
	program := `import SwiftUI
let glass = Glass.regular
let shape = DefaultGlassEffectShape()
let bytes = withUnsafeBytes(of: glass) { raw in
    raw.map { String(format: "%02x", $0) }.joined()
}
let modified = AnyView(EmptyView()).glassEffect(glass, in: shape)
print("glass \(MemoryLayout<Glass>.size) \(MemoryLayout<Glass>.stride) \(MemoryLayout<Glass>.alignment) \(bytes)")
print("shape \(MemoryLayout<DefaultGlassEffectShape>.size) \(MemoryLayout<DefaultGlassEffectShape>.stride) \(MemoryLayout<DefaultGlassEffectShape>.alignment)")
print("result \(MemoryLayout.size(ofValue: modified)) \(MemoryLayout.stride(ofValue: modified)) \(MemoryLayout.alignment(ofValue: modified))")
`
	if err := os.WriteFile(source, []byte(program), 0o644); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "oracle")
	cmd := exec.Command("swiftc", "-Onone", "-target", "arm64-apple-macos26.0", source, "-o", exe)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile Swift oracle: %v: %s", err, out)
	}
	out, err := exec.Command(exe).CombinedOutput()
	if err != nil {
		t.Fatalf("run Swift oracle: %v: %s", err, out)
	}
	f := strings.Fields(string(out))
	if len(f) != 13 || f[0] != "glass" || f[5] != "shape" || f[9] != "result" {
		t.Fatalf("parse Swift oracle: %q", out)
	}
	got := glassOracle{
		glassLayout: swiftruntime.Layout{
			Size:      parseIndirectLeafUint(t, f[1]),
			Stride:    parseIndirectLeafUint(t, f[2]),
			Alignment: parseIndirectLeafUint(t, f[3]),
		},
		shapeLayout: swiftruntime.Layout{
			Size:      parseIndirectLeafUint(t, f[6]),
			Stride:    parseIndirectLeafUint(t, f[7]),
			Alignment: parseIndirectLeafUint(t, f[8]),
		},
		resultLayout: swiftruntime.Layout{
			Size:      parseIndirectLeafUint(t, f[10]),
			Stride:    parseIndirectLeafUint(t, f[11]),
			Alignment: parseIndirectLeafUint(t, f[12]),
		},
	}
	got.glassBytes = make([]byte, len(f[4])/2)
	for i := range got.glassBytes {
		var b uint
		if _, err := fmt.Sscanf(f[4][2*i:2*i+2], "%02x", &b); err != nil {
			t.Fatalf("parse Swift oracle byte: %v", err)
		}
		got.glassBytes[i] = byte(b)
	}
	return got
}
