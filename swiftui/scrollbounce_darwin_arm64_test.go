//go:build darwin && arm64 && swiftuioracle

package swiftui

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/swiftruntime"
)

// scrollBounceOracle is what compiled Swift says about this leaf. Every
// assertion below compares against one of these fields rather than against a
// constant written by hand, so a value the framework changes cannot be
// satisfied by an expectation that changed with it.
type scrollBounceOracle struct {
	axisHorizontal uint8
	axisVertical   uint8
	axisBoth       uint8
	behaviorLayout swiftruntime.Layout
	behaviorBytes  []byte
	resultLayout   swiftruntime.Layout
}

// Four distinct fabricated symbols, one per lookup tooth.
const (
	fabricatedScrollBounceGetter   = "FabricatedScrollBounceBehaviorGetter"
	fabricatedScrollBounceConsumer = "FabricatedScrollBounceBehaviorConsumer"
	fabricatedAxisHorizontal       = "FabricatedAxisSetHorizontalGetter"
	fabricatedAxisVertical         = "FabricatedAxisSetVerticalGetter"

	fabricatedScrollBounceGetterSymbol   = "$s7SwiftUI36FabricatedScrollBounceBehaviorGetterACvgZ"
	fabricatedScrollBounceConsumerSymbol = "$s7SwiftUI38FabricatedScrollBounceBehaviorConsumeryQrF"
	fabricatedAxisHorizontalSymbol       = "$s7SwiftUI33FabricatedAxisSetHorizontalGetterAEvgZ"
	fabricatedAxisVerticalSymbol         = "$s7SwiftUI31FabricatedAxisSetVerticalGetterAEvgZ"
)

func TestScrollBounceBehaviorOracle(t *testing.T) {
	want := scrollBounceSwiftOracle(t)
	onMain(t, func(t testT) {
		if err := Run(func(a *App) error {
			if _, err := a.rt.TypeByMangledName("7SwiftUI29FabricatedScrollBounceBehaviorV"); err == nil {
				t.Fatal("fabricated ScrollBounceBehavior metadata resolved")
			}

			// The owned injection. Each member is read through its own call
			// plan and the set is composed here; Swift builds it from an
			// array literal and exports no symbol for the composed value.
			horizontal, err := a.axisSet(s1AxisSetHorizontal)
			if err != nil {
				return err
			}
			vertical, err := a.axisSet(s1AxisSetVertical)
			if err != nil {
				return err
			}
			both, err := a.axisSet(s1AxisSetHorizontal, s1AxisSetVertical)
			if err != nil {
				return err
			}
			if horizontal != want.axisHorizontal {
				t.Fatalf("Axis.Set.horizontal = %d, Swift oracle %d", horizontal, want.axisHorizontal)
			}
			if vertical != want.axisVertical {
				t.Fatalf("Axis.Set.vertical = %d, Swift oracle %d", vertical, want.axisVertical)
			}
			// Asserted against the oracle's composed value specifically, not
			// against zero. horizontal alone and vertical alone are both
			// nonzero, so a != 0 check would pass for a leaf that never
			// composed anything.
			if both != want.axisBoth {
				t.Fatalf("composed Axis.Set = %d, Swift oracle %d", both, want.axisBoth)
			}
			if both == horizontal || both == vertical {
				t.Fatalf("composed Axis.Set %d equals a single member (h=%d v=%d); nothing was composed",
					both, horizontal, vertical)
			}

			behavior, err := a.staticIndirectValue("ScrollBounceBehavior", s1TypeScrollBounceBehavior, s1ScrollBounceBehaviorAlways)
			if err != nil {
				return err
			}
			defer behavior.Destroy()
			if got := behavior.Type().Layout(); !sameLeafDimensions(got, want.behaviorLayout) {
				t.Fatalf("ScrollBounceBehavior layout = %+v, Swift oracle %+v", got, want.behaviorLayout)
			}
			gotBytes := unsafe.Slice((*byte)(behavior.Pointer()), want.behaviorLayout.Size)
			if !bytes.Equal(gotBytes, want.behaviorBytes) {
				t.Fatalf("ScrollBounceBehavior.always bytes = %x, Swift oracle %x", gotBytes, want.behaviorBytes)
			}

			// The sret assertion, which a symbol lookup cannot satisfy.
			gotResult, err := indirectLeafResultLayout(a, s1ModifierScrollBounceBehavior)
			if err != nil {
				return err
			}
			if !sameLeafDimensions(gotResult, want.resultLayout) {
				t.Fatalf("scrollBounceBehavior result layout = %+v, Swift oracle %+v", gotResult, want.resultLayout)
			}

			view, err := a.EmptyView()
			if err != nil {
				return err
			}
			out, err := view.ScrollBounceBehaviorAlways()
			if err != nil {
				return err
			}
			return out.Close()
		}); err != nil {
			t.Fatal(err)
		}
	})
}

func TestScrollBounceBehaviorMutation(t *testing.T) {
	t.Run("behavior_getter", func(t *testing.T) {
		scrollBounceLookupMutation(t, &s1ScrollBounceBehaviorAlways, fabricatedScrollBounceGetterSymbol, fabricatedScrollBounceGetter)
	})
	t.Run("axis_horizontal", func(t *testing.T) {
		scrollBounceLookupMutation(t, &s1AxisSetHorizontal, fabricatedAxisHorizontalSymbol, fabricatedAxisHorizontal)
	})
	t.Run("axis_vertical", func(t *testing.T) {
		scrollBounceLookupMutation(t, &s1AxisSetVertical, fabricatedAxisVerticalSymbol, fabricatedAxisVertical)
	})
	t.Run("consumer", func(t *testing.T) {
		scrollBounceLookupMutation(t, &s1ModifierScrollBounceBehavior, fabricatedScrollBounceConsumerSymbol, fabricatedScrollBounceConsumer)
	})
	t.Run("composition", func(t *testing.T) {
		scrollBounceCompositionMutation(t)
	})
}

// scrollBounceLookupMutation fabricates one call's symbol and requires the
// leaf to fail naming that symbol. Each tooth carries its own marker, so no
// tooth can be satisfied by another's failure.
func scrollBounceLookupMutation(t *testing.T, spec *s1CallSpec, symbol, marker string) {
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
			out, err := control.ScrollBounceBehaviorAlways()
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

			if _, err := view.ScrollBounceBehaviorAlways(); err == nil {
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

// scrollBounceCompositionMutation is the owned-injection tooth, and it is not
// a symbol lookup tooth.
//
// The four teeth above all fail with "not found in loaded images", which can
// see neither a value nor a result convention. Dropping a member from the
// composition changes no symbol at all: every call still resolves and the
// leaf still succeeds. Only the composed VALUE moves. So this is the tooth
// that proves the option set is genuinely composed rather than picked.
func scrollBounceCompositionMutation(t *testing.T) {
	t.Helper()
	want := scrollBounceSwiftOracle(t)
	onMain(t, func(t testT) {
		if err := Run(func(a *App) error {
			both, err := a.axisSet(s1AxisSetHorizontal, s1AxisSetVertical)
			if err != nil {
				t.Fatalf("null control: %v", err)
			}
			if both != want.axisBoth {
				t.Fatalf("null control composed %d, Swift oracle %d", both, want.axisBoth)
			}

			for _, drop := range []struct {
				name string
				spec s1CallSpec
			}{
				{"horizontal", s1AxisSetVertical},
				{"vertical", s1AxisSetHorizontal},
			} {
				got, err := a.axisSet(drop.spec)
				if err != nil {
					return err
				}
				if got == want.axisBoth {
					t.Fatalf("dropping %s still composed %d, the full set; the OR is not real",
						drop.name, got)
				}
				if got == 0 {
					t.Fatalf("dropping %s composed 0; the remaining member did not contribute", drop.name)
				}
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	})
}

func scrollBounceSwiftOracle(t *testing.T) scrollBounceOracle {
	t.Helper()
	if _, err := exec.LookPath("swiftc"); err != nil {
		t.Fatalf("swiftc is not installed: %v", err)
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "main.swift")
	program := `import SwiftUI
let both: Axis.Set = [.horizontal, .vertical]
let behavior = ScrollBounceBehavior.always
let bytes = withUnsafeBytes(of: behavior) { raw in
    raw.map { String(format: "%02x", $0) }.joined()
}
let modified = AnyView(EmptyView()).scrollBounceBehavior(behavior, axes: both)
print("axes \(Axis.Set.horizontal.rawValue) \(Axis.Set.vertical.rawValue) \(both.rawValue)")
print("behavior \(MemoryLayout<ScrollBounceBehavior>.size) \(MemoryLayout<ScrollBounceBehavior>.stride) \(MemoryLayout<ScrollBounceBehavior>.alignment) \(bytes)")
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
	if len(f) != 13 || f[0] != "axes" || f[4] != "behavior" || f[9] != "result" {
		t.Fatalf("parse Swift oracle: %q", out)
	}
	got := scrollBounceOracle{
		axisHorizontal: uint8(parseIndirectLeafUint(t, f[1])),
		axisVertical:   uint8(parseIndirectLeafUint(t, f[2])),
		axisBoth:       uint8(parseIndirectLeafUint(t, f[3])),
		behaviorLayout: swiftruntime.Layout{
			Size:      parseIndirectLeafUint(t, f[5]),
			Stride:    parseIndirectLeafUint(t, f[6]),
			Alignment: parseIndirectLeafUint(t, f[7]),
		},
		resultLayout: swiftruntime.Layout{
			Size:      parseIndirectLeafUint(t, f[10]),
			Stride:    parseIndirectLeafUint(t, f[11]),
			Alignment: parseIndirectLeafUint(t, f[12]),
		},
	}
	got.behaviorBytes = make([]byte, len(f[8])/2)
	for i := range got.behaviorBytes {
		b, err := strconv.ParseUint(f[8][2*i:2*i+2], 16, 8)
		if err != nil {
			t.Fatalf("parse Swift oracle byte: %v", err)
		}
		got.behaviorBytes[i] = byte(b)
	}
	return got
}
