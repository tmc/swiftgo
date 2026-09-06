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

// TestFoundationURLOwnedPropertySDKRoundTrip is the SDK measurement of the
// owned-value property getter: a getter-only property whose type is a
// same-module resilient struct, answered through the indirect-result
// register into storage the caller sizes from the answer's own value
// witness table.
//
// TestFoundationURLValueChainSDKRoundTrip measured that convention on
// non-mutating METHODS of Foundation.URL. This one measures it on the
// three URL-typed properties the generator admits by shape --
// absoluteURL, standardized and standardizedFileURL -- and reads each
// answer's absoluteString back through the generated binding, comparing
// with a Swift oracle compiled with swiftc -O against the same image.
//
// The input path carries ".." and "." segments, so the three values are
// not the same string: absoluteURL keeps the path as written and the two
// standardizing properties remove the segments. That is what makes the
// sibling-symbol arm below a disagreement rather than a coincidence.
//
// Three RED arms then rewrite the generated file and require the same
// child test to fail:
//
//	A. the property's plan no longer declares an indirect result, so the
//	   callee is called with no x8 and writes its answer nowhere the
//	   wrapper can read;
//	B. absoluteURL's symbol is resolved from standardizedFileURL's
//	   mangled name, so the binding reads the sibling property;
//	C. standardizedFileURL's wrapper is handed the RECEIVER's storage
//	   instead of the storage the call filled, so a derived value reports
//	   the receiver's own string.
//
// A fourth arm is a measurement rather than a tooth and must still PASS.
// Arm C was first written against absoluteURL and the child test passed
// under it. That is not a hole in the gate; it is a fact about the value:
// URL(fileURLWithPath:) is already absolute, so absoluteURL answers a copy
// of the receiver and aliasing the two is invisible to any comparison of
// strings. The prediction is kept here, refuted, rather than deleted,
// because a later reader would otherwise plant it again.
func TestFoundationURLOwnedPropertySDKRoundTrip(t *testing.T) {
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

	// The three properties must be bound as owned values before anything
	// below is read as a measurement: if the slice regressed to refusing
	// them, the child test would not compile and that would look like a
	// build error rather than a lost binding.
	want := map[string]bool{"absoluteURL": false, "standardized": false, "standardizedFileURL": false}
	for _, r := range res.Receivers {
		if r.TypeName != "URL" {
			continue
		}
		for _, p := range r.Properties {
			if _, ok := want[p.Name]; ok && p.ValueResult == "URL" && p.Type == "*URL" {
				want[p.Name] = true
			}
		}
	}
	for name, ok := range want {
		if !ok {
			t.Fatalf("Foundation.URL.%s is not bound as an owned-value property, so this test measures nothing", name)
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

	base := filepath.Join(tmpdir, "fs")
	if err := os.MkdirAll(filepath.Join(base, "a", "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	oracle := urlPropChainOracle(t, tmpdir, genDir, base)
	if len(oracle) != 7 {
		t.Fatalf("swift oracle printed %d lines, want 7:\n%s", len(oracle), strings.Join(oracle, "\n"))
	}
	for i, line := range oracle {
		if line == "" {
			t.Fatalf("swift oracle printed an empty line %d", i)
		}
	}
	// The differential is only a differential if the three values differ:
	// arm B swaps one property's symbol for another's, and three equal
	// strings would absorb that swap.
	if oracle[0] == oracle[2] {
		t.Fatalf("the oracle's absoluteURL and standardizedFileURL agree (%q), so the sibling-symbol arm below "+
			"would be absorbed and this test would credit a binding that read the wrong property", oracle[0])
	}
	wantJSON, err := json.Marshal(struct {
		Base string   `json:"base"`
		Want []string `json:"want"`
	}{base, oracle})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(genDir, "urlpropchain.json"), wantJSON, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(genDir, "urlpropchain_test.go"), []byte(urlPropChainChildTest), 0o644); err != nil {
		t.Fatal(err)
	}

	run := func() ([]byte, error) {
		cmd := exec.Command("go", "test", "-count=1", "-v", "-run", "^TestURLOwnedProperties$", ".")
		cmd.Dir = genDir
		cmd.Env = append(os.Environ(), "GOWORK=off")
		return cmd.CombinedOutput()
	}
	if out, err := run(); err != nil {
		t.Fatalf("GREEN arm failed: %v\n%s", err, out)
	}
	t.Logf("GREEN arm passed: seven URL-typed property values agree with the swift oracle:\n%s", strings.Join(oracle, "\n"))

	genGoPath := filepath.Join(genDir, "foundation.gen.go")
	original, err := os.ReadFile(genGoPath)
	if err != nil {
		t.Fatal(err)
	}
	orig := string(original)
	arms := []struct {
		name    string
		red     bool
		mutated string
	}{
		{
			"A: the property's plan declares no indirect result", true,
			mutateGenSpan(t, orig,
				"var planURLAbsoluteURLGetter = swiftcall.Plan{\n\tSymbol:         \"$s10Foundation3URLV08absoluteB0ACvg\",\n\tSelf:           swiftcall.SelfPointer,\n\tIndirectResult: true,",
				"var planURLAbsoluteURLGetter = swiftcall.Plan{\n\tSymbol:         \"$s10Foundation3URLV08absoluteB0ACvg\",\n\tSelf:           swiftcall.SelfPointer,\n\tIndirectResult: false,"),
		},
		{
			"B: the accessor symbol is the sibling property's", true,
			mutateGenSpan(t, orig,
				"{\"$s10Foundation3URLV08absoluteB0ACvg\", &lib.symURLAbsoluteURLGetter},",
				"{\"$s10Foundation3URLV016standardizedFileB0ACvg\", &lib.symURLAbsoluteURLGetter},"),
		},
		{
			"C: the answer's wrapper is given the receiver's storage", true,
			mutateGenFunc(t, orig, "func (v *URL) StandardizedFileURL() (*URL, error) {",
				"return &URL{lib: v.lib, gen: v.lib.gen, value: result}, nil",
				"return &URL{lib: v.lib, gen: v.lib.gen, value: v.value}, nil"),
		},
		{
			"D (measurement, must PASS): the same aliasing on absoluteURL, whose answer equals the receiver", false,
			mutateGenFunc(t, orig, "func (v *URL) AbsoluteURL() (*URL, error) {",
				"return &URL{lib: v.lib, gen: v.lib.gen, value: result}, nil",
				"return &URL{lib: v.lib, gen: v.lib.gen, value: v.value}, nil"),
		},
	}
	for _, arm := range arms {
		if err := os.WriteFile(genGoPath, []byte(arm.mutated), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := run()
		if arm.red {
			if err == nil {
				t.Fatalf("RED arm %s: the child test passed under the mutation\n%s", arm.name, out)
			}
			t.Logf("RED arm %s: detected: %v\n%s", arm.name, err, urlPropChainEvidence(string(out)))
			continue
		}
		if err != nil {
			t.Fatalf("arm %s was measured GREEN and is now red, so the reason recorded for it no longer "+
				"holds: %v\n%s", arm.name, err, urlPropChainEvidence(string(out)))
		}
		t.Logf("arm %s stayed GREEN, as measured: an absolute file URL's absoluteURL is its own value, "+
			"so no comparison of strings can see the alias", arm.name)
	}
	if err := os.WriteFile(genGoPath, original, 0o644); err != nil {
		t.Fatal(err)
	}
}

// urlPropChainEvidence is the part of a failing child run that says what
// went wrong: the assertion line, or the first line of a fault. The whole
// output of a faulted run is thousands of lines of goroutine dump.
func urlPropChainEvidence(out string) string {
	var keep []string
	for _, line := range strings.Split(out, "\n") {
		switch {
		case strings.Contains(line, "urlpropchain_test.go:"),
			strings.HasPrefix(line, "SIGSEGV"),
			strings.HasPrefix(line, "--- FAIL"),
			strings.Contains(line, "signal arrived during cgo execution"),
			strings.HasPrefix(line, "fatal error:"):
			keep = append(keep, line)
		}
		if len(keep) >= 6 {
			break
		}
	}
	return strings.Join(keep, "\n")
}

// mutateGenSpan rewrites one occurrence of old anywhere in the generated
// file, and fails if it is not there exactly once. mutateGenFunc scopes its
// rewrite to one function body, which cannot reach a package-level plan or
// the handle's symbol table; both are what arms A and B are about.
func mutateGenSpan(t *testing.T, src, old, new string) string {
	t.Helper()
	if n := strings.Count(src, old); n != 1 {
		t.Fatalf("the generated package contains %q %d times, want exactly 1: an arm whose span is not unique "+
			"rewrites something it does not name", old, n)
	}
	return strings.Replace(src, old, new, 1)
}

// urlPropChainOracle compiles and runs the Swift side of the differential
// against the system Foundation and returns the lines it printed. The
// program is optimized so that nothing here can be attributed to a debug
// build standardizing a path differently from the image the Go side calls.
func urlPropChainOracle(t *testing.T, dir, genDir, base string) []string {
	t.Helper()
	const src = `import Foundation

let base = CommandLine.arguments[1]
let u = URL(fileURLWithPath: base + "/a/../a/./b/c.txt")
print(u.absoluteURL.absoluteString)
print(u.standardized.absoluteString)
print(u.standardizedFileURL.absoluteString)
let relU = URL(fileURLWithPath: "../up.txt")
print(relU.absoluteURL.absoluteString)
print(relU.absoluteURL.path)
let trailU = URL(fileURLWithPath: "foo/bar/")
print(trailU.relativePath)
print(trailU.relativeString)
`
	srcPath := filepath.Join(dir, "urlpropchain_oracle.swift")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "urlpropchain_oracle")
	build := exec.Command("swiftc", "-O", "-o", bin, srcPath)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("swiftc oracle: %v\n%s", err, out)
	}
	cmd := exec.Command(bin, base)
	cmd.Dir = genDir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("oracle: %v\n%s", err, out)
	}
	return strings.Split(strings.TrimRight(string(out), "\n"), "\n")
}

// urlPropChainChildTest is the Go side of the differential. It runs inside
// the generated package so it can use the handle that package's TestMain
// opens, and it stops at the first disagreement before closing anything, so
// an arm that aliases the answer to the receiver fails on the comparison and
// not on a double destroy.
const urlPropChainChildTest = `package foundation

import (
	"encoding/json"
	"os"
	"testing"
)

func TestURLOwnedProperties(t *testing.T) {
	requireImage(t)
	data, err := os.ReadFile("urlpropchain.json")
	if err != nil {
		t.Fatal(err)
	}
	var w struct {
		Base string   ` + "`json:\"base\"`" + `
		Want []string ` + "`json:\"want\"`" + `
	}
	if err := json.Unmarshal(data, &w); err != nil {
		t.Fatal(err)
	}
	if len(w.Want) != 7 {
		t.Fatalf("oracle printed %d lines, want 7", len(w.Want))
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check := func(i int, name, got string) {
		t.Helper()
		if got != w.Want[i] {
			t.Fatalf("%s = %q, swift oracle printed %q", name, got, w.Want[i])
		}
	}

	u, err := lib.NewURLWithFileURLWithPath(w.Base + "/a/../a/./b/c.txt")
	must(err)

	a, err := u.AbsoluteURL()
	must(err)
	aStr, err := a.AbsoluteString()
	must(err)
	check(0, "absoluteURL.absoluteString", aStr)

	d, err := u.Standardized()
	must(err)
	dStr, err := d.AbsoluteString()
	must(err)
	check(1, "standardized.absoluteString", dStr)

	f, err := u.StandardizedFileURL()
	must(err)
	fStr, err := f.AbsoluteString()
	must(err)
	check(2, "standardizedFileURL.absoluteString", fStr)

	// Non-trivial base URL witness for URL.absoluteURL:
	// "../up.txt" relative to the temporary base directory resolves outside
	// the fixture root, changing both the path and the scheme representation.
	relIn := "../up.txt"
	relU, err := lib.NewURLWithFileURLWithPath(relIn)
	must(err)
	relAbs, err := relU.AbsoluteURL()
	must(err)
	relAbsStr, err := relAbs.AbsoluteString()
	must(err)
	check(3, "relU.absoluteURL.absoluteString", relAbsStr)
	relAbsPath, err := relAbs.Path()
	must(err)
	check(4, "relU.absoluteURL.path", relAbsPath)

	// Teeth: fail if observed value equals the supplied input (echoed input)
	if relAbsPath == relIn {
		t.Fatalf("relU.absoluteURL.path echoed input %q verbatim", relIn)
	}
	relUPath, err := relU.RelativePath()
	must(err)
	if relAbsPath == relUPath {
		t.Fatalf("relU.absoluteURL.path echoed receiver relativePath %q", relUPath)
	}

	// Non-echo relative URL witness for URL.relativePath and URL.relativeString:
	// "foo/bar/" strips trailing slashes on relativePath ("foo/bar"), so the observed
	// value is neither the constructor argument verbatim (no echo) nor the absolute path.
	// Furthermore, relativeString retains "foo/bar/" which differs completely from
	// absoluteString ("file://.../foo/bar/"), separating them without currentDirectory collision.
	trailIn := "foo/bar/"
	trailU, err := lib.NewURLWithFileURLWithPath(trailIn)
	must(err)
	trailRelPath, err := trailU.RelativePath()
	must(err)
	check(5, "trailU.relativePath", trailRelPath)

	trailRelStr, err := trailU.RelativeString()
	must(err)
	check(6, "trailU.relativeString", trailRelStr)

	trailAbsStr, err := trailU.AbsoluteString()
	must(err)
	if trailRelStr == trailAbsStr {
		t.Fatalf("trailU.relativeString collided with absoluteString %q", trailAbsStr)
	}

	// Teeth: fail if relativePath echoed the input verbatim
	if trailRelPath == trailIn {
		t.Fatalf("trailU.relativePath echoed input %q verbatim", trailIn)
	}
	trailPath, err := trailU.Path()
	must(err)
	if trailRelPath == trailPath {
		t.Fatalf("trailU.relativePath echoed absolute path %q", trailPath)
	}

	for _, v := range []interface{ Close() error }{u, a, d, f, relU, relAbs, trailU} {
		if err := v.Close(); err != nil {
			t.Error(err)
		}
	}
}
`
