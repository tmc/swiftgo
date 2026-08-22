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
		"Color":         s1TypeColor,
		"Image":         s1TypeImage,
		"RGBColorSpace": s1TypeRGBColorSpace,
		"Rectangle":     s1TypeRectangle,
		"Spacer":        s1TypeSpacer,
		"Text":          s1TypeText,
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

func TestS1PlannedSymbolsAreGenerated(t *testing.T) {
	paths, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var source []byte
	for _, path := range paths {
		if path == "s1_callplans.gen.go" || strings.HasSuffix(path, "_test.go") {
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
