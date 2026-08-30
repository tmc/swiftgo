//go:build darwin && arm64

package swiftgen

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// sdkInterfacePath is the arm64e macOS .swiftinterface of a shipping
// framework, in the SDK xcrun selects. A framework without one skips the test
// rather than failing it: the defect is about what is emitted for a String
// argument, not about which SDK is installed.
func sdkInterfacePath(t *testing.T, module string) string {
	t.Helper()
	out, err := exec.Command("xcrun", "--show-sdk-path").Output()
	if err != nil {
		t.Skipf("xcrun --show-sdk-path: %v", err)
	}
	sdk := strings.TrimSpace(string(out))
	for _, dir := range []string{"System/Library/Frameworks", "System/Library/SubFrameworks"} {
		glob := filepath.Join(sdk, dir, module+".framework", "Versions", "*", "Modules",
			module+".swiftmodule", "arm64e-apple-macos.swiftinterface")
		matches, err := filepath.Glob(glob)
		if err == nil && len(matches) > 0 {
			return matches[0]
		}
	}
	t.Skipf("%s has no arm64e macOS .swiftinterface in %s", module, sdk)
	return ""
}

// The ownership-convention explanation for the measured asymmetry is inferred:
// an initializer appears to consume its String parameter, while a method only
// borrows it. emitReceiverArgs emits the same release for both. For the
// initializer, that release leaves the wrapper's stored String dangling:
// reading it back returns freed memory or traps inside String.utf8CString.
//
// The asymmetry is the whole defect, so this test states both halves. The
// method half is the control: it must stay green through any fix, or the fix
// has traded one over-release for a leak.
//
// Measured against the shipping frameworks: with the release in place a
// Speech.SFCustomLanguageModelData.PhraseCount built from a Go string answers
// its own phrase getter with freed bytes and then faults; with the release
// removed it answers the phrase exactly.

// sdkGenerator builds a counting-relaxed generator for one shipping framework.
func sdkGenerator(t *testing.T, module string) Generator {
	t.Helper()
	iface := sdkInterfacePath(t, module)
	parsed, err := swiftinterface.ParseModuleFile(iface, module)
	if err != nil {
		t.Fatalf("parse %s: %v", iface, err)
	}
	for i := range parsed.Decls {
		parsed.Decls[i].Module = module
		swiftinterface.Classify(&parsed.Decls[i], 0)
	}
	require, err := RequirementsFor(module, "arm64e")
	if err != nil {
		t.Fatal(err)
	}
	library := "/System/Library/Frameworks/" + module + ".framework/" + module
	probe, err := ProbeImage(library)
	if err != nil {
		t.Fatalf("probe image %s: %v", library, err)
	}
	return Generator{
		Module: module, Library: library, Interface: iface,
		Header: parsed.Header, Require: &require, MinimumMacOS: "26.0",
		Decls: parsed.Decls, Protocols: parsed.Protocols,
		Typealiases: parsed.Typealiases, Probe: probe, skipSoleMetrics: true,
	}
}

// emittedFunc returns the body of the one emitted function whose declaration
// line contains marker. A marker matching nothing is a failure rather than an
// empty string: a test that passes because it found no code is not a test.
func emittedFunc(t *testing.T, g Generator, marker string) string {
	t.Helper()
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("generate %s: %v", g.Module, err)
	}
	for name, data := range res.Files {
		if !strings.HasSuffix(name, ".gen.go") {
			continue
		}
		src := string(data)
		i := strings.Index(src, marker)
		if i < 0 {
			continue
		}
		j := strings.Index(src[i:], "\n}\n")
		if j < 0 {
			t.Fatalf("%s: %q has no closing brace", name, marker)
		}
		return src[i : i+j]
	}
	t.Fatalf("%s: no emitted function matching %q; the binding this test is about was not generated", g.Module, marker)
	return ""
}

const goSideRelease = ".Release() }()"

// TestInitializerDoesNotReleaseItsOwnedStringArgument is the defect.
func TestInitializerDoesNotReleaseItsOwnedStringArgument(t *testing.T) {
	g := sdkGenerator(t, "Speech")
	body := emittedFunc(t, g, "func (lib *Handle) NewSFCustomLanguageModelDataPhraseCount(")
	if !strings.Contains(body, "swiftstring.FromUTF8(") {
		t.Fatalf("initializer does not build a Swift String; this test no longer covers what it names:\n%s", body)
	}
	if strings.Contains(body, goSideRelease) {
		t.Errorf("initializer releases its String argument; measured runtime behavior shows that release leaves initialized storage dangling:\n%s", body)
	}
}

// TestMethodDoesReleaseItsGuaranteedStringArgument is the control. A method's
// String parameter is +0, so the storage stays this frame's and the release
// must remain. It is measured green today and must stay green.
func TestMethodDoesReleaseItsGuaranteedStringArgument(t *testing.T) {
	g := sdkGenerator(t, "RealityFoundation")
	body := emittedFunc(t, g, "func (v *BlendShapeWeightsSet) Contains(")
	if !strings.Contains(body, "swiftstring.FromUTF8(") {
		t.Fatalf("method does not build a Swift String; this test no longer covers what it names:\n%s", body)
	}
	if !strings.Contains(body, goSideRelease) {
		t.Errorf("method omits its Go-side String release; measured method loops require that release:\n%s", body)
	}
}

// TestInitializerStringRuntime exercises both runtime behavior and ownership
// balance against the shipping Speech framework. The leaking loop is the
// calibration: the balanced loop is evidence only when the same run observes
// the deliberately omitted Close growing the live-block count.
func TestInitializerStringRuntime(t *testing.T) {
	g := sdkGenerator(t, "Speech")
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("generate Speech: %v", err)
	}
	dir := writeStringRuntimePackage(t, res.Files)
	const names = "TestInitializerStringRoundTrip|TestInitializerStringBalance"
	cmd := exec.Command("go", "test", "-run", "^("+names+")$", "-count=1", "-timeout=20m", "-v", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("generated Speech runtime tests: %v\n%s", err, out)
	}
	text := string(out)
	if strings.Contains(text, "[no tests to run]") {
		t.Fatalf("generated Speech runtime tests matched nothing:\n%s", text)
	}
	for _, name := range strings.Split(names, "|") {
		if !strings.Contains(text, "=== RUN   "+name) || !strings.Contains(text, "--- PASS: "+name) {
			t.Fatalf("generated Speech runtime test %s did not run and pass:\n%s", name, text)
		}
	}
	t.Logf("generated Speech runtime ownership arms ran:\n%s", text)
}

func writeStringRuntimePackage(t *testing.T, files map[string][]byte) string {
	t.Helper()
	dir := t.TempDir()
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	mod := "module github.com/tmc/swiftgo/stringinitruntime\n\ngo 1.25\n\nrequire github.com/tmc/swiftgo v0.0.0\n\nreplace github.com/tmc/swiftgo => " + root + "\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(mod), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, data := range files {
		if filepath.Ext(name) != ".go" {
			continue
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const runtimeTest = `package speech

import (
	"testing"

	"github.com/tmc/swiftgo/swiftgen"
)

const probe = "swiftgo-nested-extension-probe-9137"

func TestInitializerStringRoundTrip(t *testing.T) {
	lib, err := Open("/System/Library/Frameworks/Speech.framework/Speech")
	if err != nil { t.Fatalf("open: %v", err) }
	defer lib.Close()
	for i := 0; i < 50; i++ {
		v, err := lib.NewSFCustomLanguageModelDataPhraseCount(probe, 7351)
		if err != nil { t.Fatalf("New iteration %d: %v", i, err) }
		got, err := v.Phrase()
		if err != nil { t.Fatalf("Phrase iteration %d: %v", i, err) }
		if got != probe { t.Fatalf("Phrase iteration %d = %q, want %q", i, got, probe) }
		if err := v.Close(); err != nil { t.Fatalf("Close iteration %d: %v", i, err) }
	}
}

func TestInitializerStringBalance(t *testing.T) {
	lib, err := Open("/System/Library/Frameworks/Speech.framework/Speech")
	if err != nil { t.Fatalf("open: %v", err) }
	defer lib.Close()
	balanced := func(n int) {
		for i := 0; i < n; i++ {
			v, err := lib.NewSFCustomLanguageModelDataPhraseCount(probe, 7351)
			if err != nil { t.Fatalf("balanced New iteration %d: %v", i, err) }
			if err := v.Close(); err != nil { t.Fatalf("balanced Close iteration %d: %v", i, err) }
		}
	}
	var leaked []*SFCustomLanguageModelDataPhraseCount
	leaking := func(n int) {
		for i := 0; i < n; i++ {
			v, err := lib.NewSFCustomLanguageModelDataPhraseCount(probe, 7351)
			if err != nil { t.Fatalf("leaking New iteration %d: %v", i, err) }
			leaked = append(leaked, v)
		}
	}
	swiftgen.Balance(t, 8000, balanced, leaking)
	if len(leaked) == 0 { t.Fatal("leak calibration constructed no values") }
}
`
	if err := os.WriteFile(filepath.Join(dir, "string_owned_init_runtime_test.go"), []byte(runtimeTest), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "mod", "tidy")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("prepare generated Speech runtime module: %v\n%s", err, out)
	}
	return dir
}
