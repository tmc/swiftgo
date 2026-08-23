//go:build darwin && arm64 && swiftuioracle

package swiftui

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unsafe"

	"github.com/tmc/swiftgo/swiftruntime"
)

func TestToolbarRoleOracle(t *testing.T) {
	wantRole, wantResult := toolbarRoleSwiftOracle(t)
	onMain(t, func(t testT) {
		if err := Run(func(a *App) error {
			if _, err := a.rt.TypeByMangledName("7SwiftUI27FabricatedToolbarRoleV"); err == nil {
				t.Fatal("fabricated ToolbarRole metadata resolved")
			}
			role, err := a.toolbarRoleValue(s1ToolbarRoleEditor)
			if err != nil {
				return err
			}
			defer role.Destroy()
			if got := role.Type().Layout(); !sameToolbarRoleDimensions(got, wantRole.layout) {
				t.Fatalf("ToolbarRole layout = %+v, Swift oracle %+v", got, wantRole.layout)
			}
			gotBytes := unsafe.Slice((*byte)(role.Pointer()), wantRole.layout.Size)
			if !bytes.Equal(gotBytes, wantRole.bytes) {
				t.Fatalf("ToolbarRole.editor bytes = %x, Swift oracle %x", gotBytes, wantRole.bytes)
			}

			view, err := a.EmptyView()
			if err != nil {
				return err
			}
			gotResult, err := toolbarRoleResultLayout(a)
			if err != nil {
				return err
			}
			if !sameToolbarRoleDimensions(gotResult, wantResult) {
				t.Fatalf("toolbarRole result layout = %+v, Swift oracle %+v", gotResult, wantResult)
			}
			out, err := view.ToolbarRoleEditor()
			if err != nil {
				return err
			}
			return out.Close()
		}); err != nil {
			t.Fatal(err)
		}
	})
}

func sameToolbarRoleDimensions(got, want swiftruntime.Layout) bool {
	return got.Size == want.Size && got.Stride == want.Stride && got.Alignment == want.Alignment
}

func TestToolbarRoleMutation(t *testing.T) {
	t.Run("getter", func(t *testing.T) {
		toolbarRoleMutation(t, true)
	})
	t.Run("consumer", func(t *testing.T) {
		toolbarRoleMutation(t, false)
	})
}

func toolbarRoleMutation(t *testing.T, getter bool) {
	t.Helper()
	onMain(t, func(t testT) {
		if err := Run(func(a *App) error {
			control, err := a.EmptyView()
			if err != nil {
				return err
			}
			out, err := control.toolbarRole(s1ToolbarRoleEditor, s1ModifierToolbarRole)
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
			marker := "FabricatedToolbarRoleConsumer"
			if getter {
				marker = "FabricatedToolbarRoleGetter"
				saved := s1ToolbarRoleEditor
				s1ToolbarRoleEditor.Plan.Symbol = "$s7SwiftUI27FabricatedToolbarRoleGetterACvgZ"
				defer func() { s1ToolbarRoleEditor = saved }()
			} else {
				saved := s1ModifierToolbarRole
				s1ModifierToolbarRole.Plan.Symbol = "$s7SwiftUI29FabricatedToolbarRoleConsumeryQrF"
				defer func() { s1ModifierToolbarRole = saved }()
			}
			_, err = view.ToolbarRoleEditor()
			if err == nil {
				t.Fatalf("%s mutation unexpectedly passed", marker)
			}
			if !strings.Contains(err.Error(), marker) {
				t.Fatalf("mutation failed before its assertion: %v", err)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	})
}

type toolbarRoleOracleValue struct {
	layout swiftruntime.Layout
	bytes  []byte
}

func toolbarRoleSwiftOracle(t *testing.T) (toolbarRoleOracleValue, swiftruntime.Layout) {
	t.Helper()
	if _, err := exec.LookPath("swiftc"); err != nil {
		t.Fatalf("swiftc is not installed: %v", err)
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "main.swift")
	program := `import SwiftUI
let role = ToolbarRole.editor
let bytes = withUnsafeBytes(of: role) { raw in
    raw.map { String(format: "%02x", $0) }.joined()
}
let modified = AnyView(EmptyView()).toolbarRole(role)
print("role \(MemoryLayout<ToolbarRole>.size) \(MemoryLayout<ToolbarRole>.stride) \(MemoryLayout<ToolbarRole>.alignment) \(bytes)")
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
	lines := strings.Fields(string(out))
	if len(lines) != 9 || lines[0] != "role" || lines[5] != "result" {
		t.Fatalf("parse Swift oracle: %q", out)
	}
	role := toolbarRoleOracleValue{
		layout: swiftruntime.Layout{Size: parseToolbarRoleUint(t, lines[1]), Stride: parseToolbarRoleUint(t, lines[2]), Alignment: parseToolbarRoleUint(t, lines[3])},
	}
	role.bytes = make([]byte, len(lines[4])/2)
	for i := range role.bytes {
		value, err := strconv.ParseUint(lines[4][2*i:2*i+2], 16, 8)
		if err != nil {
			t.Fatalf("parse Swift role byte: %v", err)
		}
		role.bytes[i] = byte(value)
	}
	result := swiftruntime.Layout{Size: parseToolbarRoleUint(t, lines[6]), Stride: parseToolbarRoleUint(t, lines[7]), Alignment: parseToolbarRoleUint(t, lines[8])}
	return role, result
}

func parseToolbarRoleUint(t *testing.T, value string) uintptr {
	t.Helper()
	n, err := strconv.ParseUint(value, 10, 64)
	if err != nil {
		t.Fatalf("parse Swift oracle integer %q: %v", value, err)
	}
	return uintptr(n)
}

func toolbarRoleResultLayout(a *App) (swiftruntime.Layout, error) {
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
	descriptor, err := a.rt.Symbol(s1ModifierToolbarRole.Descriptor)
	if err != nil {
		return swiftruntime.Layout{}, err
	}
	typ, err := a.rt.OpaqueType(descriptor, []uintptr{any.Pointer(), witness}, 0)
	if err != nil {
		return swiftruntime.Layout{}, err
	}
	return typ.Layout(), nil
}
