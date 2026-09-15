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

// TestCoreVideoCVImageSizeSDKRoundTripWithPolarityProof generates bindings directly for
// CoreVideo from the system macOS SDK, links against the real /System/Library/Frameworks/CoreVideo.framework,
// and tests:
// 1. GREEN arm: lib.NewCVImageSize(1920, 1080) round-trips Width() == 1920 and Height() == 1080.
// 2. RED arm 1 (Polarity Proof - Parameter Swapping): Mutating constructor argument placement (swapping width and height) causes TestDifferential to fail.
// 3. RED arm 2 (Polarity Proof - Getter Result): Mutating the getter return value causes TestDifferential to detect and fail.
// 4. RED arm 3 (Polarity Proof - Buffer Under-allocation): Mutating the receiver managed value buffer size causes TestDifferential to fail.
func TestCoreVideoCVImageSizeSDKRoundTripWithPolarityProof(t *testing.T) {
	sdkOut, err := exec.Command("xcrun", "--show-sdk-path").Output()
	if err != nil {
		t.Fatal(err)
	}
	sdk := strings.TrimSpace(string(sdkOut))
	iface := filepath.Join(sdk, "System/Library/Frameworks/CoreVideo.framework/Modules/CoreVideo.swiftmodule/arm64e-apple-macos.swiftinterface")
	dylib := "/System/Library/Frameworks/CoreVideo.framework/CoreVideo"

	parsed, err := swiftinterface.ParseModuleFile(iface, "CoreVideo")
	if err != nil {
		t.Fatal(err)
	}
	for i := range parsed.Decls {
		parsed.Decls[i].Module = "CoreVideo"
		swiftinterface.Classify(&parsed.Decls[i], 0)
	}
	probe, err := ProbeImage(dylib)
	if err != nil {
		t.Fatal(err)
	}

	req, _ := RequirementsFor("CoreVideo", "arm64e")
	g := Generator{
		Module: "CoreVideo", Library: dylib, Interface: iface,
		Header: parsed.Header, MinimumMacOS: "26.0",
		Decls: parsed.Decls, Protocols: parsed.Protocols, Typealiases: parsed.Typealiases,
		Probe: probe, Require: &req,
		SwiftFlags: []string{"-framework", "CoreVideo"},
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("generator failed: %v", err)
	}

	tmpdir := t.TempDir()
	genDir := filepath.Join(tmpdir, "corevideogen")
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
	goMod := fmt.Sprintf("module corevideogen\n\ngo 1.25.0\n\nrequire (\n\tgithub.com/ebitengine/purego v0.10.2 // indirect\n\tgithub.com/tmc/swiftgo v0.0.0\n)\n\nreplace github.com/tmc/swiftgo => %s\n", root)

	if err := os.WriteFile(filepath.Join(genDir, "go.mod"), []byte(goMod), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(genDir, "go.sum"), []byte("github.com/ebitengine/purego v0.10.2 h1:W809HbnvzAxgdm+aOvlSekrM16wGCdT/e76+9tS7gzE=\ngithub.com/ebitengine/purego v0.10.2/go.mod h1:iIjxzd6CiRiOG0UyXP+V1+jWqUXVjPKLAI0mRfJZTmQ=\n"), 0644); err != nil {
		t.Fatal(err)
	}

	// 1. Run GREEN arm: TestDifferential runs against real System CoreVideo framework
	testCmd := exec.Command("go", "test", "-timeout=900s", "-v", "-run", "^TestDifferential$", ".")
	testCmd.Dir = genDir
	testCmd.Env = append(os.Environ(), "GOWORK=off")
	if out, err := testCmd.CombinedOutput(); err != nil {
		t.Fatalf("GREEN arm failed: %v\n%s", err, string(out))
	}
	t.Logf("GREEN arm passed: TestDifferential verified against live CoreVideo system framework")

	// 2. Run RED arm 1 (Polarity Proof - Parameter Swapping Mutation):
	genGoPath := filepath.Join(genDir, "corevideo.gen.go")
	originalContent, err := os.ReadFile(genGoPath)
	if err != nil {
		t.Fatal(err)
	}

	origStr := string(originalContent)
	targetAppend := `func (lib *Handle) NewCVImageSize(a0 int, a1 int) (*CVImageSize, error) {
	if err := lib.check(); err != nil {
		return nil, err
	}
	meta, err := planCVImageSizeMetadata.Execute(lib.symCVImageSizeMetadata, 0, 0, nil)
	if err != nil {
		return nil, err
	}
	args := make([]swiftcall.Arg, 0, 2)
	args = append(args, swiftcall.Int(uintptr(a0)))
	args = append(args, swiftcall.Int(uintptr(a1)))`
	swappedAppend := `func (lib *Handle) NewCVImageSize(a0 int, a1 int) (*CVImageSize, error) {
	if err := lib.check(); err != nil {
		return nil, err
	}
	meta, err := planCVImageSizeMetadata.Execute(lib.symCVImageSizeMetadata, 0, 0, nil)
	if err != nil {
		return nil, err
	}
	args := make([]swiftcall.Arg, 0, 2)
	args = append(args, swiftcall.Int(uintptr(a1)))
	args = append(args, swiftcall.Int(uintptr(a0)))`

	mutatedContent := strings.Replace(origStr, targetAppend, swappedAppend, 1)
	if mutatedContent == origStr {
		t.Fatalf("failed to apply argument swap mutation: anchor not found in NewCVImageSize")
	}
	if !strings.Contains(mutatedContent, swappedAppend) {
		t.Fatalf("swapped arguments not found in mutated NewCVImageSize")
	}
	if err := os.WriteFile(genGoPath, []byte(mutatedContent), 0644); err != nil {
		t.Fatal(err)
	}

	mutTestCmd := exec.Command("go", "test", "-timeout=900s", "-run", "^TestDifferential$", ".")
	mutTestCmd.Dir = genDir
	mutTestCmd.Env = append(os.Environ(), "GOWORK=off")
	if out, err := mutTestCmd.CombinedOutput(); err == nil {
		t.Fatalf("RED arm 1 (parameter swap polarity proof) failed to detect mutation! Output:\n%s", string(out))
	} else {
		t.Logf("RED arm 1 (parameter swap polarity proof) succeeded: mutation was detected and rejected by TestDifferential: %v", err)
	}

	// Restore original content
	if err := os.WriteFile(genGoPath, originalContent, 0644); err != nil {
		t.Fatal(err)
	}

	// 3. Run RED arm 2 (Polarity Proof - Getter Result Mutation):
	targetGetter := `func (v *CVImageSize) Width() (int, error) {
	if err := v.check(nil); err != nil {
		return 0, err
	}
	result, err := planCVImageSizeWidthGetter.Execute(v.lib.symCVImageSizeWidthGetter, uintptr(v.value.Pointer()), 0, nil)
	runtime.KeepAlive(v)
	if err != nil {
		return 0, err
	}
	return int(result.R1), nil
}`
	mutatedGetter := `func (v *CVImageSize) Width() (int, error) {
	if err := v.check(nil); err != nil {
		return 0, err
	}
	result, err := planCVImageSizeWidthGetter.Execute(v.lib.symCVImageSizeWidthGetter, uintptr(v.value.Pointer()), 0, nil)
	runtime.KeepAlive(v)
	if err != nil {
		return 0, err
	}
	return int(result.R1) ^ 0xFF, nil
}`
	mutatedGetterContent := strings.Replace(origStr, targetGetter, mutatedGetter, 1)
	if mutatedGetterContent == origStr {
		t.Fatalf("failed to apply getter result mutation: anchor not found in CVImageSize.Width")
	}
	if !strings.Contains(mutatedGetterContent, "return int(result.R1) ^ 0xFF, nil") {
		t.Fatalf("getter result mutation not found in mutated CVImageSize.Width")
	}
	if err := os.WriteFile(genGoPath, []byte(mutatedGetterContent), 0644); err != nil {
		t.Fatal(err)
	}

	mutGetterTestCmd := exec.Command("go", "test", "-timeout=900s", "-run", "^TestDifferential$", ".")
	mutGetterTestCmd.Dir = genDir
	mutGetterTestCmd.Env = append(os.Environ(), "GOWORK=off")
	if out, err := mutGetterTestCmd.CombinedOutput(); err == nil {
		t.Fatalf("RED arm 2 (getter result polarity proof) failed to detect mutation! Output:\n%s", string(out))
	} else {
		t.Logf("RED arm 2 (getter result polarity proof) succeeded: mutation was detected and rejected by TestDifferential: %v", err)
	}

	// Restore original content
	if err := os.WriteFile(genGoPath, originalContent, 0644); err != nil {
		t.Fatal(err)
	}

	// 4. Run RED arm 3 (Polarity Proof - Buffer Under-allocation Mutation):
	targetAlloc := `func (lib *Handle) NewCVImageSize(a0 int, a1 int) (*CVImageSize, error) {
	if err := lib.check(); err != nil {
		return nil, err
	}
	meta, err := planCVImageSizeMetadata.Execute(lib.symCVImageSizeMetadata, 0, 0, nil)
	if err != nil {
		return nil, err
	}
	args := make([]swiftcall.Arg, 0, 2)
	args = append(args, swiftcall.Int(uintptr(a0)))
	args = append(args, swiftcall.Int(uintptr(a1)))
	typ, err := lib.runtime.TypeFromPointer(meta.R1)
	if err != nil {
		return nil, err
	}
	value, err := swiftruntime.NewManagedValue(typ)`
	mutatedAlloc := `func (lib *Handle) NewCVImageSize(a0 int, a1 int) (*CVImageSize, error) {
	if err := lib.check(); err != nil {
		return nil, err
	}
	meta, err := planCVImageSizeMetadata.Execute(lib.symCVImageSizeMetadata, 0, 0, nil)
	if err != nil {
		return nil, err
	}
	args := make([]swiftcall.Arg, 0, 2)
	args = append(args, swiftcall.Int(uintptr(a0)))
	args = append(args, swiftcall.Int(uintptr(a1)))
	typ, err := lib.runtime.TypeFromPointer(meta.R1)
	if err != nil {
		return nil, err
	}
	value, err := swiftruntime.NewManagedValue(typ); value.Discard()`
	mutatedAllocContent := strings.Replace(origStr, targetAlloc, mutatedAlloc, 1)
	if mutatedAllocContent == origStr {
		t.Fatalf("failed to apply allocation mutation: anchor not found in NewCVImageSize")
	}
	if !strings.Contains(mutatedAllocContent, "value.Discard()") {
		t.Fatalf("allocation mutation not found in mutated NewCVImageSize")
	}
	if err := os.WriteFile(genGoPath, []byte(mutatedAllocContent), 0644); err != nil {
		t.Fatal(err)
	}

	mutAllocTestCmd := exec.Command("go", "test", "-timeout=900s", "-run", "^TestDifferential$", ".")
	mutAllocTestCmd.Dir = genDir
	mutAllocTestCmd.Env = append(os.Environ(), "GOWORK=off")
	if out, err := mutAllocTestCmd.CombinedOutput(); err == nil {
		t.Fatalf("RED arm 3 (allocation mutation polarity proof) failed to detect mutation! Output:\n%s", string(out))
	} else {
		t.Logf("RED arm 3 (allocation mutation polarity proof) succeeded: mutation was detected and rejected by TestDifferential: %v", err)
	}

	// Restore original content
	if err := os.WriteFile(genGoPath, originalContent, 0644); err != nil {
		t.Fatal(err)
	}
}
