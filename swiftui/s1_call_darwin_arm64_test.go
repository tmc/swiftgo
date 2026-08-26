//go:build darwin && arm64

package swiftui

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftruntime"
)

func TestS1GeneratedPlansResolve(t *testing.T) {
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	if err := rt.Load(swiftUIPath); err != nil {
		t.Fatal(err)
	}
	for _, spec := range s1CallPlans {
		if _, err := rt.Symbol(spec.Plan.Symbol); err != nil {
			t.Errorf("%s: %v", spec.Identity, err)
		}
		if spec.Descriptor != "" {
			if _, err := rt.Symbol(spec.Descriptor); err != nil {
				t.Errorf("%s descriptor: %v", spec.Identity, err)
			}
		}
	}
	for name, mangled := range map[string]string{
		"AnyView":       s1TypeAnyView,
		"Button<Text>":  s1TypeButtonText,
		"Circle":        s1TypeCircle,
		"Color":         s1TypeColor,
		"Divider":       s1TypeDivider,
		"EmptyView":     s1TypeEmptyView,
		"Image":         s1TypeImage,
		"RGBColorSpace": s1TypeRGBColorSpace,
		"Rectangle":     s1TypeRectangle,
		"Spacer":        s1TypeSpacer,
		"Text":          s1TypeText,
		"ToolbarRole":   s1TypeToolbarRole,
		"Toggle<Text>":  s1TypeToggleText,
	} {
		if _, err := rt.TypeByMangledName(mangled); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, symbol := range map[string]string{
		"ShapeStyle": s1ProtocolShapeStyle,
		"View":       s1ProtocolView,
	} {
		if _, err := rt.ProtocolBySymbol(symbol); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestS1LookupOnlyLeaves(t *testing.T) {
	rt, err := swiftruntime.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	if err := rt.Load(swiftUIPath); err != nil {
		t.Fatal(err)
	}
	view, err := rt.ProtocolBySymbol(s1ProtocolView)
	if err != nil {
		t.Fatal(err)
	}
	for name, mangled := range map[string]string{
		"Circle":    s1TypeCircle,
		"EmptyView": s1TypeEmptyView,
	} {
		t.Run(name, func(t *testing.T) {
			typ, err := rt.TypeByMangledName(mangled)
			if err != nil {
				t.Fatal(err)
			}
			if got := typ.Layout().Size; got != 0 {
				t.Fatalf("value-witness size = %d, want 0", got)
			}
			if _, ok := typ.Conformance(view); !ok {
				t.Fatal("View conformance is absent")
			}
		})
	}
	if _, err := rt.TypeByMangledName("7SwiftUI24FabricatedPathfinderLeafV"); err == nil {
		t.Fatal("fabricated type resolved")
	}
}

func TestS1PlannedSymbolsAreGenerated(t *testing.T) {
	paths, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var source []byte
	for _, path := range paths {
		// s1_symbol_contract_pins.go is excluded because it is deliberately
		// hand-owned: a zero-size initializer writes, reads and returns
		// nothing, so no execution-based tooth can witness which symbol ran
		// and the pinned name is the only distinguishing property. Its
		// independence from the generation chain is the table's entire
		// value, so the symbols it pins are expected to appear there. This
		// exclusion is by exact filename: a plan symbol hand-written into
		// any other non-generated file still fails below.
		if path == "s1_callplans.gen.go" || path == "s1_symbol_contract_pins.go" || strings.HasSuffix(path, "_test.go") {
			continue
		}
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		source = append(source, b...)
	}
	for _, spec := range s1CallPlans {
		for _, symbol := range []string{spec.Plan.Symbol, spec.Descriptor} {
			if symbol != "" && bytes.Contains(source, []byte(symbol)) {
				t.Errorf("%s is hand-written outside s1_callplans.gen.go", symbol)
			}
		}
	}
}
