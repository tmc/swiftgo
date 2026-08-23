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

// Blur has no PNG differential: SwiftUI's _BlurEffect composites through a
// layer filter that the bridge's cacheDisplay-based snapshot does not capture
// (verified empirically: bridge blur(4) and blur(8) renders are byte-identical
// to the unblurred control). The oracle therefore follows the ToolbarRole /
// Disabled pattern: an independent swiftc program reports the modified-view
// result layout, the generated plan must reproduce it through the opaque type
// descriptor derived from the plan's own symbol, and the mutation tooth swaps
// in a fabricated consumer symbol.
func TestBlurOracle(t *testing.T) {
	wantResult := blurSwiftOracle(t)
	onMain(t, func(t testT) {
		if err := Run(func(a *App) error {
			if _, err := a.rt.TypeByMangledName("7SwiftUI24FabricatedBlurEffectV"); err == nil {
				t.Fatal("fabricated Blur metadata resolved")
			}
			gotResult, err := modifierResultLayout(a, s1ModifierBlur)
			if err != nil {
				return err
			}
			if gotResult.Size != wantResult.Size || gotResult.Stride != wantResult.Stride || gotResult.Alignment != wantResult.Alignment {
				return fmt.Errorf("blur result layout = %+v, Swift oracle %+v", gotResult, wantResult)
			}
			view, err := a.EmptyView()
			if err != nil {
				return err
			}
			out, err := view.Blur(4)
			if err != nil {
				return err
			}
			return out.Close()
		}); err != nil {
			t.Fatal(err)
		}
	})
}

func TestBlurMutation(t *testing.T) {
	const marker = "FabricatedBlurConsumer"
	onMain(t, func(t testT) {
		if err := Run(func(a *App) error {
			control, err := a.EmptyView()
			if err != nil {
				return err
			}
			out, err := control.Blur(4)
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
			saved := s1ModifierBlur
			s1ModifierBlur.Plan.Symbol = "$s7SwiftUI29FabricatedBlurConsumeryQr12CoreGraphics7CGFloatV_SbtF"
			defer func() { s1ModifierBlur = saved }()
			if !strings.Contains(s1ModifierBlur.Plan.Symbol, marker) {
				t.Fatalf("marker %q is not part of fabricated symbol %q", marker, s1ModifierBlur.Plan.Symbol)
			}
			if _, err := view.Blur(4); err == nil {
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

func blurSwiftOracle(t *testing.T) swiftruntime.Layout {
	t.Helper()
	if _, err := exec.LookPath("swiftc"); err != nil {
		t.Fatalf("swiftc is not installed: %v", err)
	}
	dir := t.TempDir()
	source := dir + "/main.swift"
	program := `import SwiftUI
let modified = AnyView(EmptyView()).blur(radius: 4)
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
	parse := func(value string) uintptr {
		t.Helper()
		n, err := strconv.ParseUint(value, 10, 64)
		if err != nil {
			t.Fatalf("parse Swift oracle integer %q: %v", value, err)
		}
		return uintptr(n)
	}
	return swiftruntime.Layout{Size: parse(fields[1]), Stride: parse(fields[2]), Alignment: parse(fields[3])}
}
