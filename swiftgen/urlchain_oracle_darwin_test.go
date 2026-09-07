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

// TestFoundationURLValueChainSDKRoundTrip is the second measurement of the
// value chain, taken on a type the generator admits by shape and nobody
// named: Foundation.URL is a non-frozen, non-generic struct with members
// written in its own body, which is the whole admission rule of
// docs/specs/value-chain-by-shape-2026-09-02.md. The test generates
// Foundation from the SDK interface, links the generated package against
// the system Foundation image, and compares six values against a Swift
// oracle compiled with swiftc -O from the same paths:
//
//  1. deletingLastPathComponent().path, a non-mutating method answering
//     URL through the indirect-result register;
//  2. deletingPathExtension().path, the same shape;
//  3. path after two mutating deleteLastPathComponent() calls, which must
//     act on the receiver's own storage and accumulate;
//  4. path after standardize() on a path with . and .. segments, mutating;
//  5. resolvingSymlinksInPath().path on a real symlink, an indirect result
//     whose value comes from the filesystem and not from string surgery;
//  6. Locale.LanguageCode debugDescription on non-echo inputs ("EN",
//     "zh-Hans", "En-us"), an initializer of a nested resilient struct
//     whose debugDescription case-folds while identifier preserves input.
//
// Valid operand and omitted-call controls must fail ordinary comparisons after
// all work and cleanup. Invalid result placement and storage aliasing remain
// unscreened diagnostics. A full unchanged null arm must pass.
func TestFoundationURLValueChainSDKRoundTrip(t *testing.T) {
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
	if !g.valueChain("URL") {
		t.Fatal("Foundation.URL is not a value chain; the shape rule this test measures is not in force")
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("generator failed: %v", err)
	}

	tmpdir := t.TempDir()
	if dir := os.Getenv("SWIFTGO_URL_EVIDENCE_DIR"); dir != "" {
		tmpdir, err = os.MkdirTemp(dir, "url-methods-")
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("retained evidence: %s", tmpdir)
	}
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

	// The paths both sides compute from. base does not exist below
	// "real", so fileURLWithPath sees the same filesystem from Swift and
	// from Go; link is a real symlink for resolvingSymlinksInPath.
	base := filepath.Join(tmpdir, "fs")
	if err := os.MkdirAll(filepath.Join(base, "real"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "link")
	if err := os.Symlink("real", link); err != nil {
		t.Fatal(err)
	}
	want := urlChainOracle(t, tmpdir, base, link)
	if len(want) != 10 {
		t.Fatalf("swift oracle printed %d lines, want 10:\n%s", len(want), strings.Join(want, "\n"))
	}
	for i, line := range want {
		if line == "" {
			t.Fatalf("swift oracle printed an empty line %d", i)
		}
	}
	wantJSON, err := json.Marshal(struct {
		Base string   `json:"base"`
		Link string   `json:"link"`
		Want []string `json:"want"`
	}{base, link, want})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(genDir, "urlchain.json"), wantJSON, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(genDir, "urlchain_test.go"), []byte(urlChainChildTest+urlMethodOwnershipChild), 0o644); err != nil {
		t.Fatal(err)
	}

	runIndex := 0
	run := func(test string) ([]byte, error) {
		runIndex++
		caller, err := os.ReadFile(filepath.Join(genDir, "foundation.gen.go"))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(tmpdir, fmt.Sprintf("child-%02d.go", runIndex)), caller, 0o644); err != nil {
			t.Fatal(err)
		}
		child, err := os.ReadFile(filepath.Join(genDir, "urlchain_test.go"))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(tmpdir, fmt.Sprintf("child-%02d.source.txt", runIndex)), child, 0o644); err != nil {
			t.Fatal(err)
		}
		bin := filepath.Join(tmpdir, fmt.Sprintf("child-%02d.test", runIndex))
		build := exec.Command("go", "test", "-mod=mod", "-c", "-o", bin, ".")
		build.Dir = genDir
		build.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
		out, runErr := build.CombinedOutput()
		if runErr == nil {
			cmd := exec.Command("go", "tool", "test2json", "-t", "-p", "foundationgen", bin,
				"-test.v=test2json", "-test.count=1", "-test.timeout=2m", "-test.run=^"+test+"$")
			cmd.Dir = genDir
			out, runErr = cmd.CombinedOutput()
		}
		for suffix, data := range map[string][]byte{"jsonl": out, "exit": []byte(fmt.Sprintln(runErr))} {
			if err := os.WriteFile(filepath.Join(tmpdir, fmt.Sprintf("child-%02d.%s", runIndex, suffix)), data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return out, runErr
	}
	const work = "URL method work: comparisons=8 cleanup=9"
	if out, err := run("TestURLValueChain"); mutationChildOutcome(out, err, "TestURLValueChain", work) != "PASS" {
		t.Fatalf("fixed arm failed: %v\n%s", err, out)
	}
	t.Logf("GREEN arm passed: URL and Locale.LanguageCode values agree with the swift oracle (including two lifetime expectations):\n%s", strings.Join(want, "\n"))

	genGoPath := filepath.Join(genDir, "foundation.gen.go")
	original, err := os.ReadFile(genGoPath)
	if err != nil {
		t.Fatal(err)
	}
	orig := string(original)
	arms := []struct {
		name    string
		want    string
		mutated string
	}{
		{
			"A: the mutating call is skipped", "SEMANTIC-FAIL",
			mutateGenFunc(t, orig, "func (v *URL) DeleteLastPathComponent() error {",
				"\t_, err := planURLDeleteLastPathComponent.Execute(v.lib.symURLDeleteLastPathComponent, uintptr(v.value.Pointer()), 0, args)\n",
				"\tvar err error\n\t_ = args\n"),
		},
		{
			"B: the value result is the receiver's own storage", "UNSCREENED",
			mutateGenFunc(t, orig, "func (v *URL) DeletingLastPathComponent() (*URL, error) {",
				"return &URL{lib: v.lib, gen: v.lib.gen, value: result}, nil",
				"return &URL{lib: v.lib, gen: v.lib.gen, value: v.value}, nil"),
		},
		{
			"C: the indirect-result register is not given the result's storage", "UNSCREENED",
			mutateGenFunc(t, orig, "func (v *URL) DeletingLastPathComponent() (*URL, error) {",
				"uintptr(v.value.Pointer()), uintptr(result.Pointer()), args)",
				"uintptr(v.value.Pointer()), 0, args)"),
		},
		{
			"D: the nested initializer receives a string the caller did not pass", "SEMANTIC-FAIL",
			mutateGenFunc(t, orig, "func (lib *Handle) NewLocaleLanguageCodeWithArg0(a0 string) (*LocaleLanguageCode, error) {",
				"swiftstring.FromUTF8(a0)",
				"swiftstring.FromUTF8(a0 + \"x\")"),
		},
		{"Standardize call omitted", "SEMANTIC-FAIL", mutateGenFunc(t, orig, "func (v *URL) Standardize() error {",
			"\t_, err := planURLStandardize.Execute(v.lib.symURLStandardize, uintptr(v.value.Pointer()), 0, args)\n",
			"\tvar err error\n\t_ = args\n")},
		{"build failure", "UNSCREENED", orig + "\ninvalid Go syntax\n"},
		{"init panic", "UNSCREENED", orig + "\nfunc init() { panic(\"method control\") }\n"},
		{"null", "PASS", orig},
	}
	for _, arm := range arms {
		if err := os.WriteFile(genGoPath, []byte(arm.mutated), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := run("TestURLValueChain")
		got := mutationChildOutcome(out, err, "TestURLValueChain", work)
		if got != arm.want {
			t.Fatalf("arm %s: got %s, want %s: %v\n%s", arm.name, got, arm.want, err, out)
		}
		t.Logf("arm %s: %s", arm.name, got)
	}
	if err := os.WriteFile(genGoPath, original, 0o644); err != nil {
		t.Fatal(err)
	}
	testURLMethodOwnership(t, orig, genGoPath, genDir, run)
}

// urlChainOracle compiles and runs the Swift side of the differential
// against the system Foundation and returns the lines it printed. The
// program is optimized so that nothing here can be attributed to a debug
// build computing a path differently from the image the Go side calls.
func urlChainOracle(t *testing.T, dir, base, link string) []string {
	t.Helper()
	const src = `import Foundation

let base = CommandLine.arguments[1]
let link = CommandLine.arguments[2]
var u = URL(fileURLWithPath: base + "/a/b/c.txt")
print(u.deletingLastPathComponent().path)
print(u.deletingPathExtension().path)
u.deleteLastPathComponent()
u.deleteLastPathComponent()
print(u.path)
var s = URL(fileURLWithPath: base + "/a/../a/./b")
s.standardize()
print(s.path)
print(URL(fileURLWithPath: link).resolvingSymlinksInPath().path)
print(Locale.LanguageCode("EN").debugDescription)
print(Locale.LanguageCode("zh-Hans").debugDescription)
print(Locale.LanguageCode("En-us").debugDescription)
print(URL(fileURLWithPath: base + "/a/b/c.txt").path)
print(URL(fileURLWithPath: link).path)
`
	srcPath := filepath.Join(dir, "urlchain_oracle.swift")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "urlchain_oracle")
	build := exec.Command("swiftc", "-O", "-o", bin, srcPath)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("swiftc oracle: %v\n%s", err, out)
	}
	out, err := exec.Command(bin, base, link).CombinedOutput()
	if err != nil {
		t.Fatalf("oracle: %v\n%s", err, out)
	}
	return strings.Split(strings.TrimRight(string(out), "\n"), "\n")
}

// mutateGenFunc rewrites one occurrence of old inside the generated
// function declared by header, and fails if the header or the text is not
// found exactly once there, so an arm that stopped matching the generator's
// output is reported as such rather than as a passing mutation.
func mutateGenFunc(t *testing.T, src, header, old, new string) string {
	t.Helper()
	start := strings.Index(src, header)
	if start < 0 || strings.Contains(src[start+len(header):], header) {
		t.Fatalf("generated code does not declare %q exactly once", header)
	}
	end := len(src)
	if rel := strings.Index(src[start+len(header):], "\nfunc "); rel >= 0 {
		end = start + len(header) + rel
	}
	body := src[start:end]
	if n := strings.Count(body, old); n != 1 {
		t.Fatalf("%s: %q appears %d times, want 1", header, old, n)
	}
	return src[:start] + strings.Replace(body, old, new, 1) + src[end:]
}

// urlChainChildTest is the Go side of the differential. It runs inside the
// generated package so it can use the handle that package's TestMain opens,
// and completes comparisons and cleanup for valid semantic controls. The
// alias diagnostic stops before reading or destroying shared storage.
const urlChainChildTest = `package foundation

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/tmc/swiftgo/swiftgen"
)

func TestURLValueChain(t *testing.T) {
	requireImage(t)
	data, err := os.ReadFile("urlchain.json")
	if err != nil {
		t.Fatal(err)
	}
	var w struct {
		Base string   ` + "`json:\"base\"`" + `
		Link string   ` + "`json:\"link\"`" + `
		Want []string ` + "`json:\"want\"`" + `
	}
	if err := json.Unmarshal(data, &w); err != nil {
		t.Fatal(err)
	}
	if len(w.Want) != 10 {
		t.Fatalf("oracle printed %d lines, want 10", len(w.Want))
	}
	comparisons, cleanup := 0, 0
	check := func(i int, name, got string) {
		comparisons++
		t.Helper()
		if got != w.Want[i] {
			t.Errorf("semantic mismatch: %s = %q, swift oracle printed %q", name, got, w.Want[i])
		}
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	u, err := lib.NewURLWithFileURLWithPath(w.Base + "/a/b/c.txt")
	must(err)
	d, err := u.DeletingLastPathComponent()
	must(err)
	if d.value == u.value {
		t.Fatal("ownership diagnostic: derived result aliases receiver")
	}
	p, err := d.Path()
	must(err)
	check(0, "deletingLastPathComponent().path", p)

	e, err := u.DeletingPathExtension()
	must(err)
	p, err = e.Path()
	must(err)
	check(1, "deletingPathExtension().path", p)

	must(u.DeleteLastPathComponent())
	must(u.DeleteLastPathComponent())
	p, err = u.Path()
	must(err)
	check(2, "path after two deleteLastPathComponent()", p)

	s, err := lib.NewURLWithFileURLWithPath(w.Base + "/a/../a/./b")
	must(err)
	must(s.Standardize())
	p, err = s.Path()
	must(err)
	check(3, "path after standardize()", p)

	l, err := lib.NewURLWithFileURLWithPath(w.Link)
	must(err)
	r, err := l.ResolvingSymlinksInPath()
	must(err)
	p, err = r.Path()
	must(err)
	check(4, "resolvingSymlinksInPath().path", p)

	langCases := []struct {
		input string
		idx   int
	}{
		{"EN", 5},
		{"zh-Hans", 6},
		{"En-us", 7},
	}
	var langHandles []interface{ Close() error }
	for _, tc := range langCases {
		c, err := lib.NewLocaleLanguageCodeWithArg0(tc.input)
		must(err)
		langHandles = append(langHandles, c)
		dd, err := c.DebugDescription()
		must(err)
		if dd == tc.input {
			t.Errorf("semantic mismatch: Locale.LanguageCode(%q).debugDescription echoed input %q verbatim", tc.input, dd)
		}
		check(tc.idx, "Locale.LanguageCode("+tc.input+").debugDescription", dd)
	}

	for _, v := range append([]interface{ Close() error }{u, d, e, s, l, r}, langHandles...) {
		if err := v.Close(); err != nil {
			t.Error(err)
		} else {
			cleanup++
		}
	}
	t.Logf("URL method work: comparisons=%d cleanup=%d", comparisons, cleanup)
}
`
