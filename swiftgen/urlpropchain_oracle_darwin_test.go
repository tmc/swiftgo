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
// The sibling-symbol arm must fail by a semantic assertion after all seven
// comparisons and cleanup. Invalid result placement and storage aliasing are
// diagnostics, not ABI-faithful semantic controls. A crash is unscreened.
// An unchanged full-work null arm must pass. Build and panic controls must
// remain unscreened even though go test exits nonzero.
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
		Selection: &Selection{Module: "Foundation", Receivers: []ReceiverSelection{{
			Kind: swiftinterface.KindStruct, Name: "URL",
			Initializers: []Signature{{Labels: []string{"fileURLWithPath"}, Params: []string{"Swift.String"}}},
			Members: []MemberSelection{
				{Kind: swiftinterface.KindVar, Name: "absoluteString"},
				{Kind: swiftinterface.KindVar, Name: "absoluteURL"},
				{Kind: swiftinterface.KindVar, Name: "path"},
				{Kind: swiftinterface.KindVar, Name: "relativePath"},
				{Kind: swiftinterface.KindVar, Name: "relativeString"},
				{Kind: swiftinterface.KindVar, Name: "standardized"},
				{Kind: swiftinterface.KindVar, Name: "standardizedFileURL"},
			},
		}}},
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("generator failed: %v", err)
	}

	// The selected properties must be bound before anything below is read as
	// a measurement: if the slice regressed to refusing one, the child test
	// would not compile and that would look like a build error rather than a
	// lost binding.
	wantTypes := map[string]string{
		"absoluteString":      "string",
		"absoluteURL":         "*URL",
		"path":                "string",
		"relativePath":        "string",
		"relativeString":      "string",
		"standardized":        "*URL",
		"standardizedFileURL": "*URL",
	}
	typeName, initializers, properties := "", 0, 0
	if len(res.Receivers) == 1 {
		typeName = res.Receivers[0].TypeName
		initializers = len(res.Receivers[0].Initializers)
		properties = len(res.Receivers[0].Properties)
	}
	if len(res.Receivers) != 1 || typeName != "URL" || initializers != 1 || properties != len(wantTypes) {
		t.Fatalf("selected URL route: receivers=%d type=%q initializers=%d properties=%d, want one URL receiver with one initializer and %d selected properties",
			len(res.Receivers), typeName, initializers, properties, len(wantTypes))
	}
	// The three URL-valued properties must be bound as owned values before anything
	// below is read as a measurement: if the slice regressed to refusing
	// them, the child test would not compile and that would look like a
	// build error rather than a lost binding.
	want := map[string]bool{"absoluteURL": false, "standardized": false, "standardizedFileURL": false}
	seenTypes := make(map[string]string)
	for _, r := range res.Receivers {
		if r.TypeName != "URL" {
			continue
		}
		for _, p := range r.Properties {
			seenTypes[p.Name] = p.Type
			if _, ok := want[p.Name]; ok && p.ValueResult == "URL" && p.Type == "*URL" {
				want[p.Name] = true
			}
		}
	}
	for name, wantType := range wantTypes {
		if got := seenTypes[name]; got != wantType {
			t.Fatalf("Foundation.URL.%s Go type=%q, want %q", name, got, wantType)
		}
	}
	for name, ok := range want {
		if !ok {
			t.Fatalf("Foundation.URL.%s is not bound as an owned-value property, so this test measures nothing", name)
		}
	}

	tmpdir := t.TempDir()
	// Retain generated callers, the oracle and full child logs when requested.
	if dir := os.Getenv("SWIFTGO_URL_EVIDENCE_DIR"); dir != "" {
		tmpdir, err = os.MkdirTemp(dir, "url-properties-")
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

	runIndex := 0
	run := func(test string) ([]byte, error) {
		runIndex++
		for name, suffix := range map[string]string{"foundation.gen.go": "go", "urlpropchain_test.go": "source.txt"} {
			data, err := os.ReadFile(filepath.Join(genDir, name))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(tmpdir, fmt.Sprintf("child-%02d.%s", runIndex, suffix)), data, 0o644); err != nil {
				t.Fatal(err)
			}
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
		if err := os.WriteFile(filepath.Join(tmpdir, fmt.Sprintf("child-%02d.jsonl", runIndex)), out, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(tmpdir, fmt.Sprintf("child-%02d.exit", runIndex)), []byte(fmt.Sprintln(runErr)), 0o644); err != nil {
			t.Fatal(err)
		}
		return out, runErr
	}
	const work = "URL work: comparisons=7 cleanup=7"
	if out, err := run("TestURLOwnedProperties"); mutationChildOutcome(out, err, "TestURLOwnedProperties", work) != "PASS" {
		t.Fatalf("fixed arm did not complete its work: %v\n%s", err, out)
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
		want    string
		mutated string
	}{
		{
			"A: the property's plan declares no indirect result", "UNSCREENED",
			mutateGenSpan(t, orig,
				"var planURLAbsoluteURLGetter = swiftcall.Plan{\n\tSymbol:         \"$s10Foundation3URLV08absoluteB0ACvg\",\n\tSelf:           swiftcall.SelfPointer,\n\tIndirectResult: true,",
				"var planURLAbsoluteURLGetter = swiftcall.Plan{\n\tSymbol:         \"$s10Foundation3URLV08absoluteB0ACvg\",\n\tSelf:           swiftcall.SelfPointer,\n\tIndirectResult: false,"),
		},
		{
			"B: the accessor symbol is the sibling property's", "SEMANTIC-FAIL",
			mutateGenSpan(t, orig,
				"{\"$s10Foundation3URLV08absoluteB0ACvg\", &lib.symURLAbsoluteURLGetter},",
				"{\"$s10Foundation3URLV016standardizedFileB0ACvg\", &lib.symURLAbsoluteURLGetter},"),
		},
		{
			"C: receiver storage alias (ownership-invalid diagnostic)", "SEMANTIC-FAIL",
			mutateGenFunc(t, orig, "func (v *URL) StandardizedFileURL() (*URL, error) {",
				"return &URL{lib: v.lib, gen: v.lib.gen, value: result}, nil",
				"return &URL{lib: v.lib, gen: v.lib.gen, value: v.value}, nil"),
		},
		{
			"D (measurement, must PASS): the same aliasing on absoluteURL, whose answer equals the receiver", "PASS",
			mutateGenFunc(t, orig, "func (v *URL) AbsoluteURL() (*URL, error) {",
				"return &URL{lib: v.lib, gen: v.lib.gen, value: result}, nil",
				"return &URL{lib: v.lib, gen: v.lib.gen, value: v.value}, nil"),
		},
	}
	// A file URL's absoluteURL has the receiver's value, so arm D's alias
	// remains invisible to string comparisons. ManagedValue.Destroy is
	// idempotent; this does not prove independent ownership or absence of leaks.
	// The null control changes no call or observation. Unlike the alias arm,
	// it cannot alter ownership while accidentally preserving string values.
	arms = append(arms,
		struct{ name, want, mutated string }{"null: unchanged full work", "PASS", orig},
		struct{ name, want, mutated string }{"control: build failure", "UNSCREENED", orig + "\nthis is invalid Go\n"},
		struct{ name, want, mutated string }{"control: panic", "UNSCREENED", orig + "\nfunc init() { panic(\"harness failure control\") }\n"},
	)
	for _, arm := range arms {
		if err := os.WriteFile(genGoPath, []byte(arm.mutated), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := run("TestURLOwnedProperties")
		got := mutationChildOutcome(out, err, "TestURLOwnedProperties", work)
		if got != arm.want {
			t.Fatalf("%s: outcome %s, want %s: %v\n%s", arm.name, got, arm.want, err, out)
		}
		t.Logf("%s: %s", arm.name, got)
	}
	lifetimeArms := []struct {
		name, want, work, source string
	}{
		{"lifetime fixed", "PASS", "URL lifetime work: orders=6 survivor_reads=6 cleanup=12", orig},
		{"lifetime null", "PASS", "URL lifetime work: orders=6 survivor_reads=6 cleanup=12", orig},
		{"lifetime sibling", "SEMANTIC-FAIL", "URL lifetime work: orders=6 survivor_reads=6 cleanup=12", arms[1].mutated},
		{"lifetime alias (ownership-invalid diagnostic)", "SEMANTIC-FAIL", "URL lifetime work: orders=6 survivor_reads=4 cleanup=12",
			mutateGenFunc(t, orig, "func (v *URL) AbsoluteURL() (*URL, error) {",
				"return &URL{lib: v.lib, gen: v.lib.gen, value: result}, nil",
				"if err := result.Destroy(); err != nil { return nil, err }; return &URL{lib: v.lib, gen: v.lib.gen, value: v.value}, nil")},
	}
	for _, arm := range lifetimeArms {
		if err := os.WriteFile(genGoPath, []byte(arm.source), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := run("TestURLReturnedValueLifetime")
		got := mutationChildOutcome(out, err, "TestURLReturnedValueLifetime", arm.work)
		if got != arm.want {
			t.Fatalf("%s: outcome %s, want %s: %v\n%s", arm.name, got, arm.want, err, out)
		}
		t.Logf("%s: %s; %s", arm.name, got, arm.work)
	}
	releaseMutation := mutateGenFunc(t, orig, "func (v *URL) Close() error {",
		"err := v.value.Destroy()", "retainedURLValues = append(retainedURLValues, v.value); var err error") +
		"\nvar retainedURLValues []*swiftruntime.ManagedValue\n"
	for _, arm := range []struct{ name, want, source string }{
		{"release fixed", "PASS", orig},
		{"release null", "PASS", orig},
		{"release omitted destroy", "SEMANTIC-FAIL", releaseMutation},
	} {
		if err := os.WriteFile(genGoPath, []byte(arm.source), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := run("TestURLReturnedValueReleaseBalance")
		const work = "URL release work: balanced_pairs=1728 held_results=1536 closed_results=1536"
		got := mutationChildOutcome(out, err, "TestURLReturnedValueReleaseBalance", work)
		if got != arm.want {
			t.Fatalf("%s: outcome %s, want %s: %v\n%s", arm.name, got, arm.want, err, out)
		}
		t.Logf("%s: %s", arm.name, got)
	}
	if err := os.WriteFile(genGoPath, original, 0o644); err != nil {
		t.Fatal(err)
	}
	// A passing child that skipped the balanced workload must not qualify.
	zeroWork := mutateGenSpan(t, urlPropChainChildTest,
		"for i := 0; i < balancedCycles; i++ {",
		"for i := 0; i < 0; i++ {")
	childPath := filepath.Join(genDir, "urlpropchain_test.go")
	if err := os.WriteFile(childPath, []byte(zeroWork), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := run("TestURLReturnedValueReleaseBalance")
	if got := mutationChildOutcome(out, err, "TestURLReturnedValueReleaseBalance",
		"URL release work: balanced_pairs=1728 held_results=1536 closed_results=1536"); got != "UNSCREENED" {
		t.Fatalf("omitted balanced work: outcome %s, want UNSCREENED: %v\n%s", got, err, out)
	}
	t.Log("release omitted balanced work: UNSCREENED")
	if err := os.WriteFile(childPath, []byte(urlPropChainChildTest), 0o644); err != nil {
		t.Fatal(err)
	}
	// Qualify each remaining property's semantic discriminator independently.
	// The current compiler, not equal register counts alone, establishes the
	// guaranteed receiver and owned indirect result convention for these swaps.
	caller := `import Foundation
@inline(never) public func absolute(_ u: URL) -> URL { u.absoluteURL }
@inline(never) public func standard(_ u: URL) -> URL { u.standardized }
@inline(never) public func file(_ u: URL) -> URL { u.standardizedFileURL }
`
	probePath, irPath := filepath.Join(tmpdir, "property-caller.swift"), filepath.Join(tmpdir, "property-caller.ll")
	if err := os.WriteFile(probePath, []byte(caller), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("swiftc", "-Onone", "-emit-ir", probePath, "-o", irPath).CombinedOutput(); err != nil {
		t.Fatalf("property ABI probe: %v\n%s", err, out)
	}
	ir, err := os.ReadFile(irPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, symbol := range []string{"$s10Foundation3URLV08absoluteB0ACvg", "$s10Foundation3URLV12standardizedACvg", "$s10Foundation3URLV016standardizedFileB0ACvg"} {
		decl := "declare swiftcc void @\"" + symbol + "\"(ptr noalias sret(%swift.opaque), ptr noalias swiftself)"
		if !strings.Contains(string(ir), decl) {
			t.Fatalf("unqualified property convention: missing %s", decl)
		}
	}
	for _, property := range []struct {
		name, symbol string
		observation  int
	}{
		{"Standardized", "$s10Foundation3URLV12standardizedACvg", 1},
		{"StandardizedFileURL", "$s10Foundation3URLV016standardizedFileB0ACvg", 2},
	} {
		if oracle[property.observation] == oracle[0] {
			t.Fatalf("%s oracle does not discriminate absoluteURL", property.name)
		}
		mutant := mutateGenSpan(t, orig,
			"{\""+property.symbol+"\", &lib.symURL"+property.name+"Getter},",
			"{\"$s10Foundation3URLV08absoluteB0ACvg\", &lib.symURL"+property.name+"Getter},")
		if err := os.WriteFile(genGoPath, []byte(mutant), 0o644); err != nil {
			t.Fatal(err)
		}
		for _, check := range []struct{ name, work string }{
			{"TestURLOwnedProperties", work},
			{"TestURLReturnedValueLifetime", "URL lifetime work: orders=6 survivor_reads=6 cleanup=12"},
		} {
			out, err := run(check.name)
			if got := mutationChildOutcome(out, err, check.name, check.work); got != "SEMANTIC-FAIL" {
				t.Fatalf("%s sibling %s: %s: %v\n%s", property.name, check.name, got, err, out)
			}
		}
		t.Logf("%s sibling: SEMANTIC-FAIL with full value and lifetime work", property.name)
	}
	if err := os.WriteFile(genGoPath, original, 0o644); err != nil {
		t.Fatal(err)
	}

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

// urlPropChainChildTest completes all comparisons and closes all wrappers
// before a semantic failure receives credit. A later ownership crash cannot
// be hidden by an earlier value mismatch.
const urlPropChainChildTest = `package foundation

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/tmc/swiftgo/swiftgen"
)

func TestURLOwnedProperties(t *testing.T) {
	requireImage(t)
	data, err := os.ReadFile("urlpropchain.json")
	if err != nil {
		t.Fatal(err)
	}
	var w struct {
		Base string   ` + "`" + `json:"base"` + "`" + `
		Want []string ` + "`" + `json:"want"` + "`" + `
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
	comparisons := 0
	check := func(i int, name, got string) {
		t.Helper()
		comparisons++
		if got != w.Want[i] {
			t.Errorf("semantic mismatch: %s = %q, swift oracle printed %q", name, got, w.Want[i])
		}
	}

	u, err := lib.NewURL(w.Base + "/a/../a/./b/c.txt")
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
	relU, err := lib.NewURL(relIn)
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
	trailU, err := lib.NewURL(trailIn)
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

	closed := 0
	for _, v := range []interface{ Close() error }{u, a, d, f, relU, relAbs, trailU} {
		if err := v.Close(); err != nil {
			t.Fatal(err)
		}
		closed++
	}
	t.Logf("URL work: comparisons=%d cleanup=%d", comparisons, closed)
}

var urlOwnedProperties = []struct {
	name string
	get  func(*URL) (*URL, error)
	want int
}{
	{"absoluteURL", (*URL).AbsoluteURL, 0},
	{"standardized", (*URL).Standardized, 1},
	{"standardizedFileURL", (*URL).StandardizedFileURL, 2},
}

// TestURLReturnedValueLifetime reads the survivor after closing each side of
// a receiver/result pair. An invalid ownership control is diagnosed before
// it can pass destroyed storage to Swift.
func TestURLReturnedValueLifetime(t *testing.T) {
	requireImage(t)
	data, err := os.ReadFile("urlpropchain.json")
	if err != nil {
		t.Fatal(err)
	}
	var w struct {
		Base string
		Want []string
	}
	if err := json.Unmarshal(data, &w); err != nil {
		t.Fatal(err)
	}
	if len(w.Want) != 7 {
		t.Fatalf("oracle observations = %d, want 7", len(w.Want))
	}
	orders, reads, closed := 0, 0, 0
	for _, operation := range urlOwnedProperties {
		for _, receiverFirst := range []bool{true, false} {
			u, err := lib.NewURL(w.Base + "/a/../a/./b/c.txt")
			if err != nil {
				t.Fatal(err)
			}
			a, err := operation.get(u)
			if err != nil {
				t.Fatal(err)
			}
			// Save pointers while both wrappers are live. Close clears value.
			up, ap := u.value.Pointer(), a.value.Pointer()
			if up == nil || ap == nil {
				t.Fatal("construction returned empty storage")
			}
			if up == ap {
				t.Errorf("ownership mismatch: receiver and result alias")
			}
			first, survivor := u, a
			if !receiverFirst {
				first, survivor = a, u
			}
			if err := first.Close(); err != nil {
				t.Fatal(err)
			}
			closed++
			orders++
			if survivor.value == nil || survivor.value.Pointer() == nil {
				t.Errorf("semantic mismatch: receiverFirst=%v closing one wrapper invalidated its survivor", receiverFirst)
			} else {
				got, err := survivor.AbsoluteString()
				if err != nil {
					t.Fatal(err)
				}
				reads++
				want := w.Want[0]
				if receiverFirst {
					want = w.Want[operation.want]
				}
				if got != want {
					t.Errorf("semantic mismatch: receiverFirst=%v survivor = %q, swift oracle printed %q", receiverFirst, got, want)
				}
			}
			if err := survivor.Close(); err != nil {
				t.Fatal(err)
			}
			closed++
		}
	}
	t.Logf("URL lifetime work: orders=%d survivor_reads=%d cleanup=%d", orders, reads, closed)
}

// TestURLReturnedValueReleaseBalance measures the native malloc-zone signal
// from holding returned URLs after receiver Close, then releasing them.
func TestURLReturnedValueReleaseBalance(t *testing.T) {
	requireImage(t)
	data, err := os.ReadFile("urlpropchain.json")
	if err != nil {
		t.Fatal(err)
	}
	var w struct {
		Base string
		Want []string
	}
	if err := json.Unmarshal(data, &w); err != nil {
		t.Fatal(err)
	}
	if len(w.Want) != 7 {
		t.Fatal("missing oracle observations")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	blocks := func() int { t.Helper(); n, err := swiftgen.LiveBlocks(); must(err); return n }
	balancedPairs, heldResults, closedResults := 0, 0, 0
	for _, operation := range urlOwnedProperties {
		pair := func() (*URL, *URL) {
			t.Helper()
			u, err := lib.NewURL(w.Base + "/a/../a/./b/c.txt")
			must(err)
			a, err := operation.get(u)
			must(err)
			return u, a
		}
		read := func(a *URL) {
			t.Helper()
			got, err := a.AbsoluteString()
			must(err)
			if got != w.Want[operation.want] {
				t.Errorf("semantic mismatch: survivor = %q, want %q", got, w.Want[operation.want])
			}
		}
		for i := 0; i < 32; i++ {
			u, a := pair()
			must(u.Close())
			read(a)
			must(a.Close())
		}
		// The balanced and recovered phases are judged on the floor over
		// eight windows of n/8 pairs. One window against a fixed bound
		// measures the allocator's own chunked growth as often as it
		// measures a leak; a leak is paid for in every window. n is what
		// the windows need, not what the loop needs to exercise.
		const n = 512
		failed := t.Failed()
		balancedFloor, balancedWindows := swiftgen.Footprint(t, n, func(balancedCycles int) {
			for i := 0; i < balancedCycles; i++ {
				u, a := pair()
				must(u.Close())
				read(a)
				must(a.Close())
				balancedPairs++
			}
		})
		held := make([]*URL, 0, n)
		leakBefore := blocks()
		for i := 0; i < n; i++ {
			u, a := pair()
			must(u.Close())
			read(a)
			held = append(held, a)
			heldResults++
		}
		leaked := blocks()
		if leaked-leakBefore < n {
			t.Errorf("semantic mismatch: holding %d results moved native blocks by only %d; observer lacks required reach", n, leaked-leakBefore)
		}
		for _, a := range held {
			must(a.Close())
			closedResults++
		}
		// Recovery is a cycle too: hold a window of results past their
		// receivers' Close, then close them. Its floor is zero.
		recoveredFloor, recoveredWindows := swiftgen.Footprint(t, n, func(cycles int) {
			held := make([]*URL, 0, cycles)
			for i := 0; i < cycles; i++ {
				u, a := pair()
				must(u.Close())
				read(a)
				held = append(held, a)
			}
			for _, a := range held {
				must(a.Close())
			}
		})
		// Footprint reports in its own words; the release arms score a
		// caught mutant by this marker.
		if !failed && t.Failed() {
			t.Errorf("semantic mismatch: %s footprint balanced_floor=%d recovered_floor=%d", operation.name, balancedFloor, recoveredFloor)
		}
		t.Logf("%s native blocks: balanced_floor=%d balanced_windows=%v held=%d recovered_floor=%d recovered_windows=%v", operation.name, balancedFloor, balancedWindows, leaked-leakBefore, recoveredFloor, recoveredWindows)
	}
	t.Logf("URL release work: balanced_pairs=%d held_results=%d closed_results=%d", balancedPairs, heldResults, closedResults)
}
`
