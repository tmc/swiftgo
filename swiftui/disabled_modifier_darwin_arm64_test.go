//go:build darwin && arm64 && swiftuioracle

package swiftui

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftruntime"
)

// disabled has no PNG differential on a plain Text: disabling a non-control
// does not change rendering. The oracle therefore follows the ToolbarRole
// pattern: an independent swiftc program reports the modified-view result
// layout, the generated plan must reproduce it through the opaque descriptor,
// and the mutation tooth swaps in a fabricated consumer symbol.
func TestDisabledOracle(t *testing.T) {
	wantResult := disabledSwiftOracle(t)
	onMain(t, func(t testT) {
		if err := Run(func(a *App) error {
			if _, err := a.rt.TypeByMangledName("7SwiftUI27FabricatedDisabledV"); err == nil {
				t.Fatal("fabricated Disabled metadata resolved")
			}
			gotResult, err := modifierResultLayout(a, s1ModifierDisabled)
			if err != nil {
				return err
			}
			if gotResult.Size != wantResult.Size || gotResult.Stride != wantResult.Stride || gotResult.Alignment != wantResult.Alignment {
				return fmt.Errorf("disabled result layout = %+v, Swift oracle %+v", gotResult, wantResult)
			}
			view, err := a.EmptyView()
			if err != nil {
				return err
			}
			out, err := view.Disabled(true)
			if err != nil {
				return err
			}
			return out.Close()
		}); err != nil {
			t.Fatal(err)
		}
	})
}

func TestDisabledMutation(t *testing.T) {
	const marker = "FabricatedDisabledConsumer"
	onMain(t, func(t testT) {
		if err := Run(func(a *App) error {
			control, err := a.EmptyView()
			if err != nil {
				return err
			}
			out, err := control.Disabled(true)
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
			saved := s1ModifierDisabled
			s1ModifierDisabled.Plan.Symbol = "$s7SwiftUI31FabricatedDisabledConsumeryQrSbF"
			defer func() { s1ModifierDisabled = saved }()
			if !strings.Contains(s1ModifierDisabled.Plan.Symbol, marker) {
				t.Fatalf("marker %q is not part of fabricated symbol %q", marker, s1ModifierDisabled.Plan.Symbol)
			}
			if _, err := view.Disabled(true); err == nil {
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

func disabledSwiftOracle(t *testing.T) swiftruntime.Layout {
	t.Helper()
	if _, err := exec.LookPath("swiftc"); err != nil {
		t.Fatalf("swiftc is not installed: %v", err)
	}
	dir := t.TempDir()
	source := dir + "/main.swift"
	program := `import SwiftUI
let modified = AnyView(EmptyView()).disabled(true)
print("result \(MemoryLayout.size(ofValue: modified)) \(MemoryLayout.stride(ofValue: modified)) \(MemoryLayout.alignment(ofValue: modified))")
`
	if err := os.WriteFile(source, []byte(program), 0o644); err != nil {
		t.Fatal(err)
	}
	exe := dir + "/oracle"
	cmd := exec.Command("swiftc", "-Onone", "-target", "arm64-apple-macos26.0", source, "-o", exe)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile Swift oracle: %v: %s", err, out)
	}
	out, err := exec.Command(exe).CombinedOutput()
	if err != nil {
		t.Fatalf("run Swift oracle: %v: %s", err, out)
	}
	fields := strings.Fields(string(out))
	if len(fields) != 4 || fields[0] != "result" {
		t.Fatalf("parse Swift oracle: %q", out)
	}
	return swiftruntime.Layout{
		Size:      parseDisabledUint(t, fields[1]),
		Stride:    parseDisabledUint(t, fields[2]),
		Alignment: parseDisabledUint(t, fields[3]),
	}
}

// modifierResultLayout resolves the opaque result type of one generated
// modifier plan against an AnyView receiver and reports its layout.
func modifierResultLayout(a *App, spec s1CallSpec) (swiftruntime.Layout, error) {
	view, err := a.rt.ProtocolBySymbol(s1ProtocolView)
	if err != nil {
		return swiftruntime.Layout{}, err
	}
	any, err := a.rt.TypeByMangledName(s1TypeAnyView)
	if err != nil {
		return swiftruntime.Layout{}, err
	}
	witness, ok := any.Conformance(view)
	if !ok {
		return swiftruntime.Layout{}, fmt.Errorf("AnyView does not conform to View")
	}
	descriptor, err := a.rt.Symbol(spec.Descriptor)
	if err != nil {
		return swiftruntime.Layout{}, err
	}
	typ, err := a.rt.OpaqueType(descriptor, []uintptr{any.Pointer(), witness}, 0)
	if err != nil {
		return swiftruntime.Layout{}, err
	}
	return typ.Layout(), nil
}

func parseDisabledUint(t *testing.T, value string) uintptr {
	t.Helper()
	n, err := strconv.ParseUint(value, 10, 64)
	if err != nil {
		t.Fatalf("parse Swift oracle integer %q: %v", value, err)
	}
	return uintptr(n)
}
