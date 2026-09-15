//go:build darwin && arm64 && swiftgenmutation

package swiftgen

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// TestSwiftUICoreUnitPointSDKRoundTripWithPolarityProof generates bindings for
// SwiftUICore from the system macOS SDK, links against the real /System/Library/Frameworks/SwiftUICore.framework,
// and tests:
//  1. GREEN arm: UnitPoint static getters (zero, center, leading, trailing, top, bottom, etc.)
//     evaluate to their exact geometry coordinates against live SwiftUICore framework.
//  2. RED arm 1 (Polarity Proof - Asymmetric coordinate transposition):
//     Transposing X and Y float registers for UnitPoint results fails TestDifferential because
//     asymmetric constants (e.g. leading=(0, 0.5) vs top=(0.5, 0)) detect the axis flip.
//  3. RED arm 2 (Polarity Proof - Mutated constant return value):
//     Adding an offset to result.F[0][0] causes TestDifferential to detect the mismatch and fail.
func TestSwiftUICoreUnitPointSDKRoundTripWithPolarityProof(t *testing.T) {
	sdkOut, err := exec.Command("xcrun", "--show-sdk-path").Output()
	if err != nil {
		t.Fatal(err)
	}
	sdk := strings.TrimSpace(string(sdkOut))
	iface := filepath.Join(sdk, "System/Library/Frameworks/SwiftUICore.framework/Modules/SwiftUICore.swiftmodule/arm64e-apple-macos.swiftinterface")
	dylib := "/System/Library/Frameworks/SwiftUICore.framework/SwiftUICore"

	parsed, err := swiftinterface.ParseModuleFile(iface, "SwiftUICore")
	if err != nil {
		t.Fatal(err)
	}
	for i := range parsed.Decls {
		parsed.Decls[i].Module = "SwiftUICore"
		swiftinterface.Classify(&parsed.Decls[i], 0)
	}
	probe, err := ProbeImage(dylib)
	if err != nil {
		t.Fatal(err)
	}

	req, _ := RequirementsFor("SwiftUICore", "arm64e")
	g := Generator{
		Module: "SwiftUICore", Library: dylib, Interface: iface,
		Header: parsed.Header, MinimumMacOS: "26.0",
		Decls: parsed.Decls, Protocols: parsed.Protocols, Typealiases: parsed.Typealiases,
		Probe: probe, Require: &req,
		SwiftImports: []string{"SwiftUI"},
		SwiftFlags:   []string{"-framework", "SwiftUI"},
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("generator failed: %v", err)
	}

	tmpdir := t.TempDir()
	genDir := filepath.Join(tmpdir, "swiftuicoregen")
	if err := os.MkdirAll(genDir, 0755); err != nil {
		t.Fatal(err)
	}
	for name, content := range res.Files {
		if err := os.WriteFile(filepath.Join(genDir, name), content, 0644); err != nil {
			t.Fatal(err)
		}
	}

	cwd, _ := os.Getwd()
	root := filepath.Clean(filepath.Join(cwd, ".."))
	goMod := fmt.Sprintf("module swiftuicoregen\n\ngo 1.25.0\n\nrequire (\n\tgithub.com/ebitengine/purego v0.10.2 // indirect\n\tgithub.com/tmc/swiftgo v0.0.0\n)\n\nreplace github.com/tmc/swiftgo => %s\n", root)

	if err := os.WriteFile(filepath.Join(genDir, "go.mod"), []byte(goMod), 0644); err != nil {
		t.Fatal(err)
	}
	goSumPath := filepath.Join(root, "go.sum")
	if sumBytes, err := os.ReadFile(goSumPath); err == nil {
		if err := os.WriteFile(filepath.Join(genDir, "go.sum"), sumBytes, 0644); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Run GREEN arm: TestDifferential runs against real System SwiftUICore framework
	testCmd := exec.Command("go", "test", "-timeout=900s", "-v", "-run", "^TestDifferential$", ".")
	testCmd.Dir = genDir
	testCmd.Env = append(os.Environ(), "GOWORK=off")
	if out, err := testCmd.CombinedOutput(); err != nil {
		t.Fatalf("GREEN arm failed: %v\n%s", err, string(out))
	}
	t.Logf("GREEN arm passed: TestDifferential verified against live SwiftUICore system framework")

	// 2. Run RED arm 1 (Polarity Proof - Transpose X and Y in UnitPoint float registers):
	genGoPath := filepath.Join(genDir, "swiftuicore.gen.go")
	originalContent, err := os.ReadFile(genGoPath)
	if err != nil {
		t.Fatal(err)
	}

	origStr := string(originalContent)
	targetUnpack := "X: math.Float64frombits(uint64(result.F[0][0])), Y: math.Float64frombits(uint64(result.F[1][0]))"
	swappedUnpack := "X: math.Float64frombits(uint64(result.F[1][0])), Y: math.Float64frombits(uint64(result.F[0][0]))"

	if !strings.Contains(origStr, targetUnpack) {
		t.Fatalf("target unpack pattern not found in generated code")
	}

	mutatedContent := strings.Replace(origStr, targetUnpack, swappedUnpack, -1)
	if err := os.WriteFile(genGoPath, []byte(mutatedContent), 0644); err != nil {
		t.Fatal(err)
	}

	redCmd := exec.Command("go", "test", "-timeout=900s", "-v", "-run", "^TestDifferential$", ".")
	redCmd.Dir = genDir
	redCmd.Env = append(os.Environ(), "GOWORK=off")
	out, err := redCmd.CombinedOutput()
	if err == nil {
		t.Fatalf("RED arm 1 failed: mutation (X/Y transposition) was not detected by TestDifferential!\n%s", string(out))
	}
	t.Logf("RED arm 1 (X/Y register transposition polarity proof) succeeded: mutation was detected and rejected by TestDifferential: %v\nOutput:\n%s", err, string(out))

	// 3. Run RED arm 2 (Polarity Proof - Coordinate value corruption):
	corruptedUnpack := "X: math.Float64frombits(uint64(result.F[0][0])) + 0.125, Y: math.Float64frombits(uint64(result.F[1][0]))"
	mutatedContent2 := strings.Replace(origStr, targetUnpack, corruptedUnpack, -1)
	if err := os.WriteFile(genGoPath, []byte(mutatedContent2), 0644); err != nil {
		t.Fatal(err)
	}

	redCmd2 := exec.Command("go", "test", "-timeout=900s", "-v", "-run", "^TestDifferential$", ".")
	redCmd2.Dir = genDir
	redCmd2.Env = append(os.Environ(), "GOWORK=off")
	out2, err2 := redCmd2.CombinedOutput()
	if err2 == nil {
		t.Fatalf("RED arm 2 failed: mutation (X coordinate corruption) was not detected by TestDifferential!\n%s", string(out2))
	}
	t.Logf("RED arm 2 (Coordinate corruption polarity proof) succeeded: mutation was detected and rejected by TestDifferential: %v\nOutput:\n%s", err2, string(out2))
}
