//go:build darwin && arm64 && swiftgenmutation

package swiftgen

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// TestFoundationStaticSDKRoundTrip measures the static surface of
// docs/specs/static-surface-by-metadata-2026-09-02.md on Foundation, the
// oracle module: a static method of a struct or an enum, bound with no
// self register because the compiler's own caller passes none. The test
// generates Foundation from the SDK interface, links the generated
// package against the system image, and compares five values against a
// Swift oracle compiled with swiftc -O:
//
//  1. Locale.canonicalIdentifier(from: "en_us"), a String result of a
//     struct's static method with a String parameter;
//  2. Locale.canonicalLanguageIdentifier(from: "en_us"), the sibling
//     symbol, whose answer differs in one byte from the first;
//  3. InflectionRule.canInflect(language: "en"), a Bool result of an
//     enum's static method;
//  4. URL.currentDirectory().path, a static factory answering the struct
//     itself through the indirect-result register.
//  5. Locale.windowsLocaleCode(fromIdentifier: "en_US"), an Optional<Int>
//     result of a struct's static method: a tag-word optional, whose
//     payload and .some/.none tag travel in two registers the way
//     Optional<Int> already does as a parameter and a property result,
//     but that this vehicle had not exercised as a *static method's*
//     result before.
//
// Five RED arms rewrite the generated file and require the same child
// test to fail:
//
//	A. the indirect-result register is not given the factory's storage;
//	B. the static method receives a string the caller did not pass;
//	C. the Bool result is read inverted;
//	D. the wrapper calls the sibling symbol;
//	E. the Optional<Int> result's payload and tag registers are swapped.
//
// One CONTROL arm then replaces the metadata word the wrapper passes in
// x20 with zero and requires the child test to keep passing. The prompt
// for this slice named the falsifier "a static call that returns the
// wrong value when x20 carries a value pointer instead of metadata must go
// RED"; the measurement refutes that falsifier for this class. A struct's
// or an enum's static method has a thin metatype, the compiler passes no
// self register, and the callee never reads x20, so the arm cannot fire.
// The control is kept so that a future generator that starts depending on
// x20 for this class is noticed: it would turn the control RED.
func TestFoundationStaticSDKRoundTrip(t *testing.T) {
	sdkOut, err := exec.Command("xcrun", "--show-sdk-path").Output()
	if err != nil {
		t.Fatal(err)
	}
	sdk := strings.TrimSpace(string(sdkOut))
	iface := filepath.Join(sdk, "System/Library/Frameworks/Foundation.framework/Modules/Foundation.swiftmodule/arm64e-apple-macos.swiftinterface")
	dylib := "/System/Library/Frameworks/Foundation.framework/Foundation"

	parsed, err := swiftinterface.ParseModuleFile(iface, "Foundation")
	if err != nil {
		t.Fatal(err)
	}
	for i := range parsed.Decls {
		parsed.Decls[i].Module = "Foundation"
		swiftinterface.Classify(&parsed.Decls[i], 0)
	}
	probe, err := ProbeImage(dylib)
	if err != nil {
		t.Fatal(err)
	}
	req, _ := RequirementsFor("Foundation", "arm64e")
	g := Generator{
		Module: "Foundation", Library: dylib, Interface: iface,
		Header: parsed.Header, MinimumMacOS: "26.0",
		Decls: parsed.Decls, Protocols: parsed.Protocols, Typealiases: parsed.Typealiases,
		Probe: probe, Require: &req,
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("generator failed: %v", err)
	}
	for _, sym := range []string{
		"$s10Foundation6LocaleV19canonicalIdentifier4fromS2S_tFZ",
		"$s10Foundation6LocaleV27canonicalLanguageIdentifier4fromS2S_tFZ",
		"$s10Foundation14InflectionRuleO10canInflect8languageSbSS_tFZ",
		"$s10Foundation3URLV16currentDirectoryACyFZ",
		"$s10Foundation6LocaleV07windowsB4Code14fromIdentifierSiSgSS_tFZ",
	} {
		found := false
		for _, a := range res.Accepted {
			for _, s := range a.Symbols {
				if s == sym {
					found = true
				}
			}
		}
		if !found {
			t.Fatalf("static method %s is not accepted; the shape this test measures is not bound", sym)
		}
	}

	tmpdir := t.TempDir()
	genDir := filepath.Join(tmpdir, "foundationgen")
	if err := os.MkdirAll(genDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range res.Files {
		if err := os.WriteFile(filepath.Join(genDir, name), content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cwd, _ := os.Getwd()
	root := filepath.Clean(filepath.Join(cwd, ".."))
	goMod := fmt.Sprintf("module foundationgen\n\ngo 1.25.0\n\nrequire (\n\tgithub.com/ebitengine/purego v0.10.2 // indirect\n\tgithub.com/tmc/swiftgo v0.0.0\n)\n\nreplace github.com/tmc/swiftgo => %s\n", root)
	if err := os.WriteFile(filepath.Join(genDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	if sum, err := os.ReadFile(filepath.Join(root, "go.sum")); err == nil {
		if err := os.WriteFile(filepath.Join(genDir, "go.sum"), sum, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Both sides run with the same working directory so that
	// URL.currentDirectory() answers the same path.
	workDir := filepath.Join(tmpdir, "cwd")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatal(err)
	}
	want := staticOracle(t, tmpdir, workDir)
	if len(want) != 5 {
		t.Fatalf("swift oracle printed %d lines, want 5:\n%s", len(want), strings.Join(want, "\n"))
	}
	for i, line := range want {
		if line == "" {
			t.Fatalf("swift oracle printed an empty line %d", i)
		}
	}
	if want[4] == "nil" {
		t.Fatalf("Locale.windowsLocaleCode(fromIdentifier: \"en_US\") = nil; arm E needs a .some result, whose payload and tag registers it swaps, to have anything to detect")
	}
	if want[0] == want[1] {
		t.Fatalf("the two Locale identifiers agree (%q); arm D would have nothing to detect", want[0])
	}
	wantJSON, err := json.Marshal(struct {
		Want []string `json:"want"`
	}{want})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(genDir, "static.json"), wantJSON, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(genDir, "static_test.go"), []byte(staticChildTest), 0o644); err != nil {
		t.Fatal(err)
	}

	run := func() ([]byte, error) {
		cmd := exec.Command("go", "test", "-timeout=900s", "-count=1", "-v", "-run", "^TestStaticSurface$", ".")
		cmd.Dir = genDir
		cmd.Env = append(os.Environ(), "GOWORK=off", "SWIFTGO_STATIC_CWD="+workDir)
		return cmd.CombinedOutput()
	}
	if out, err := run(); err != nil {
		t.Fatalf("GREEN arm failed: %v\n%s", err, out)
	}
	t.Logf("GREEN arm passed: five static values agree with the swift oracle:\n%s", strings.Join(want, "\n"))

	genGoPath := filepath.Join(genDir, "foundation.gen.go")
	original, err := os.ReadFile(genGoPath)
	if err != nil {
		t.Fatal(err)
	}
	orig := string(original)
	arms := []struct {
		name    string
		mutated string
	}{
		{
			"A: the indirect-result register is not given the factory's storage",
			mutateGenFunc(t, orig, "func (lib *Handle) URLCurrentDirectory() (*URL, error) {",
				"m0.R1, uintptr(value.Pointer()), args)",
				"m0.R1, 0, args)"),
		},
		{
			"B: the static method receives a string the caller did not pass",
			mutateGenFunc(t, orig, "func (lib *Handle) LocaleCanonicalIdentifier(a string) (string, error) {",
				"swiftstring.FromUTF8(a)",
				"swiftstring.FromUTF8(a + \"x\")"),
		},
		{
			"C: the Bool result is read inverted",
			mutateGenFunc(t, orig, "func (lib *Handle) InflectionRuleCanInflect(a string) (bool, error) {",
				"return result.R1&1 != 0, nil",
				"return result.R1&1 == 0, nil"),
		},
		{
			"D: the wrapper calls the sibling symbol",
			mutateGenFunc(t, orig, "func (lib *Handle) LocaleCanonicalIdentifier(a string) (string, error) {",
				"planLocaleCanonicalIdentifier.Execute(lib.symLocaleCanonicalIdentifier,",
				"planLocaleCanonicalLanguageIdentifier.Execute(lib.symLocaleCanonicalLanguageIdentifier,"),
		},
		{
			"E: the Optional<Int> result's payload and tag registers are swapped",
			mutateGenFunc(t, orig, "func (lib *Handle) LocaleWindowsLocaleCode(a string) (OptionalInt, error) {",
				"return OptionalIntFromTag(result.R1, result.R2), nil",
				"return OptionalIntFromTag(result.R2, result.R1), nil"),
		},
	}
	for _, arm := range arms {
		if err := os.WriteFile(genGoPath, []byte(arm.mutated), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := run()
		if err == nil {
			t.Fatalf("RED arm %s: the child test passed under the mutation\n%s", arm.name, out)
		}
		t.Logf("RED arm %s: detected: %v", arm.name, err)
	}

	// CONTROL: x20 carries zero instead of the metatype for every one of
	// the five calls. The measured ABI says the callee never reads it.
	control := orig
	for _, header := range []string{
		"func (lib *Handle) LocaleCanonicalIdentifier(a string) (string, error) {",
		"func (lib *Handle) LocaleCanonicalLanguageIdentifier(a string) (string, error) {",
		"func (lib *Handle) InflectionRuleCanInflect(a string) (bool, error) {",
		"func (lib *Handle) URLCurrentDirectory() (*URL, error) {",
		"func (lib *Handle) LocaleWindowsLocaleCode(a string) (OptionalInt, error) {",
	} {
		control = mutateGenFunc(t, control, header, ", m0.R1, ", ", 0*m0.R1, ")
	}
	if err := os.WriteFile(genGoPath, []byte(control), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := run(); err != nil {
		t.Fatalf("CONTROL arm (x20 = 0): the child test failed, so a struct's or an enum's static method now reads x20 and the thin-metatype measurement of the spec no longer holds: %v\n%s", err, out)
	}
	t.Logf("CONTROL arm (x20 = 0): passed; the callee does not read the self register, as the compiler's own caller predicts")
	if err := os.WriteFile(genGoPath, original, 0o644); err != nil {
		t.Fatal(err)
	}
}

// staticOracle compiles and runs the Swift side of the differential
// against the system Foundation and returns the lines it printed.
func staticOracle(t *testing.T, dir, workDir string) []string {
	t.Helper()
	const src = `import Foundation

print(Locale.canonicalIdentifier(from: "en_us"))
print(Locale.canonicalLanguageIdentifier(from: "en_us"))
print(InflectionRule.canInflect(language: "en"))
print(URL.currentDirectory().path)
print(Locale.windowsLocaleCode(fromIdentifier: "en_US") as Any)
`
	srcPath := filepath.Join(dir, "static_oracle.swift")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "static_oracle")
	build := exec.Command("swiftc", "-O", "-o", bin, srcPath)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("swiftc oracle: %v\n%s", err, out)
	}
	cmd := exec.Command(bin)
	cmd.Dir = workDir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("oracle: %v\n%s", err, out)
	}
	return strings.Split(strings.TrimRight(string(out), "\n"), "\n")
}

// staticChildTest is the Go side of the differential. It runs inside the
// generated package, changes into the oracle's working directory before
// the factory call, and stops at the first disagreement.
const staticChildTest = `package foundation

import (
	"encoding/json"
	"os"
	"strconv"
	"testing"
)

func TestStaticSurface(t *testing.T) {
	requireImage(t)
	data, err := os.ReadFile("static.json")
	if err != nil {
		t.Fatal(err)
	}
	var w struct {
		Want []string ` + "`json:\"want\"`" + `
	}
	if err := json.Unmarshal(data, &w); err != nil {
		t.Fatal(err)
	}
	if len(w.Want) != 5 {
		t.Fatalf("oracle printed %d lines, want 5", len(w.Want))
	}
	check := func(i int, name, got string) {
		t.Helper()
		if got != w.Want[i] {
			t.Fatalf("%s = %q, swift oracle printed %q", name, got, w.Want[i])
		}
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	s, err := lib.LocaleCanonicalIdentifier("en_us")
	must(err)
	check(0, "Locale.canonicalIdentifier(from:)", s)

	s, err = lib.LocaleCanonicalLanguageIdentifier("en_us")
	must(err)
	check(1, "Locale.canonicalLanguageIdentifier(from:)", s)

	b, err := lib.InflectionRuleCanInflect("en")
	must(err)
	check(2, "InflectionRule.canInflect(language:)", strconv.FormatBool(b))

	cwd, err := os.Getwd()
	must(err)
	must(os.Chdir(os.Getenv("SWIFTGO_STATIC_CWD")))
	u, err := lib.URLCurrentDirectory()
	must(os.Chdir(cwd))
	must(err)
	p, err := u.Path()
	must(err)
	check(3, "URL.currentDirectory().path", p)
	if err := u.Close(); err != nil {
		t.Error(err)
	}

	oi, err := lib.LocaleWindowsLocaleCode("en_US")
	must(err)
	check(4, "Locale.windowsLocaleCode(fromIdentifier:)", oi.String())
}
`
