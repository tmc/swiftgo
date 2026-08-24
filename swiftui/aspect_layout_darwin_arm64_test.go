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

// AspectRatio has no PNG differential on the fixed 32x32 text harness:
// aspectRatio(2, .fit) renders byte-identical to the unmodified control
// (measured; a one-glyph text never violates the ratio, so layout does not
// move). Its oracle is therefore LAYOUT-CLASS, NOT pixel-diff, exactly like
// Blur's: an independent swiftc program reports the modified-view result
// layout, the generated plan must reproduce it through the opaque type
// descriptor derived from the plan's own symbol, and TestAspectMutation
// corrupts the plan symbol directly.
func TestAspectOracle(t *testing.T) {
	wantResult := aspectSwiftOracle(t)
	onMain(t, func(t testT) {
		if err := Run(func(a *App) error {
			if _, err := a.rt.TypeByMangledName("7SwiftUI28FabricatedAspectRatioV"); err == nil {
				t.Fatal("fabricated AspectRatio metadata resolved")
			}
			gotResult, err := modifierResultLayout(a, s1ModifierAspect)
			if err != nil {
				return err
			}
			if gotResult.Size != wantResult.Size || gotResult.Stride != wantResult.Stride || gotResult.Alignment != wantResult.Alignment {
				return fmt.Errorf("aspectRatio result layout = %+v, Swift oracle %+v", gotResult, wantResult)
			}
			view, err := a.EmptyView()
			if err != nil {
				return err
			}
			out, err := view.AspectRatio(2, false)
			if err != nil {
				return err
			}
			return out.Close()
		}); err != nil {
			t.Fatal(err)
		}
	})
}

func aspectSwiftOracle(t *testing.T) swiftruntime.Layout {
	t.Helper()
	if _, err := exec.LookPath("swiftc"); err != nil {
		t.Fatalf("swiftc is not installed: %v", err)
	}
	dir := t.TempDir()
	source := dir + "/main.swift"
	program := `import SwiftUI
let modified = AnyView(EmptyView()).aspectRatio(2, contentMode: .fit)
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
