//go:build darwin && arm64

package swiftgen

import (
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

// The interface distinguishes the two cases: Speech's initializer parameter
// is plain, while Foundation.URL's is __shared. Runtime tests show that Go must
// not release the former and must release the latter. That the modifiers imply
// callee-consumed and caller-owned conventions is inferred, not established by
// the retained disassembly. For the plain initializer, a second release leaves
// the wrapper's stored String dangling:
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

// TestSharedInitializerDoesReleaseItsStringArgument is the counterexample
// that prevents widening the consuming rule to all initializers. Foundation
// URL's __shared parameter leaves destruction to the caller.
func TestSharedInitializerDoesReleaseItsStringArgument(t *testing.T) {
	g := sdkGenerator(t, "Foundation")
	g.ConformingReceivers = []string{"URL"}
	g.ReceiverInitializers = map[string][]string{"URL": {"fileURLWithPath"}}
	body := emittedFunc(t, g, "func (lib *Handle) NewURL(")
	if !strings.Contains(body, "swiftstring.FromUTF8(") {
		t.Fatalf("URL initializer does not build a Swift String; this test no longer covers what it names:\n%s", body)
	}
	if !strings.Contains(body, goSideRelease) {
		t.Errorf("__shared URL initializer omits its Go-side String release; measured balance requires that release:\n%s", body)
	}
}
