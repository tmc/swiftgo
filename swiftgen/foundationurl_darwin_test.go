//go:build darwin

package swiftgen

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// V1's Foundation.URL gate.
//
// Both CoreAI model-construction routes take a Foundation.URL as their first
// argument, and every prior slice treated URL as something to be reached
// through CoreAI. It is not: URL is a Foundation type, Foundation is present on
// DEV, and a URL built from a path is therefore a DEV-measurable question that
// needs no macOS 27 and no CoreAI at all.
//
// This file answers it end to end, with swiftgo's own parser, mangler,
// classifier and generator, against the real Foundation interface and the real
// Foundation image:
//
//   - the parser reads URL's declarations out of the SDK's own
//     .swiftinterface;
//   - the generator builds a receiver wrapper for URL and emits Go for
//     init(fileURLWithPath:) and six String properties;
//   - the generated package is compiled and run, and its own differential
//     compares every one of them against the same expression compiled by
//     SWIFT, on six rows of paths;
//   - the gate carried beside it destroys the value and requires the
//     ownership to balance in both directions, as a block count.
//
// Three defects had to be fixed before any of that named anything, and each is
// gated where it lives:
//
//  1. The initializer's String is spelled __shared, and the parser threw the
//     modifier away. The symbol carries h after the parameter's own type; the
//     h-less spelling is well formed, demangles to a plausible declaration and
//     resolves to nothing. See TestV1OwnershipMarkerAgainstTheCompiler.
//  2. URL conforms to Equatable, Sendable and Hashable, and a conforming
//     struct was refused as a receiver parent by a blanket rule that was
//     conservative rather than measured. See Generator.ConformingReceivers.
//  3. URL declares seven initializers, and a type with more than one was
//     refused as ambiguous. See Generator.ReceiverInitializers.

// foundationURLGate is carried beside the generated package rather than emitted with
// it, for the reason the close-order gate is: what it measures is a property
// of this receiver, and swiftgen cannot know it for an arbitrary module.
//
//go:embed testdata/v1url/zz_v1url_test.go
var foundationURLGate []byte

// foundationInterfacePath is the SDK's own Foundation interface. It is read
// rather than copied into the repository: what the test is about is the
// Foundation on this host.
func foundationInterfacePath(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("xcrun", "--show-sdk-path").Output()
	if err != nil {
		t.Skipf("xcrun --show-sdk-path: %v", err)
	}
	sdk := strings.TrimSpace(string(out))
	// The interface is per-target and the macos one is the only one this
	// host can load. arm64e is the file the SDK ships; the mangling in it
	// is architecture-independent, and nothing here is arm64e-specific.
	return filepath.Join(sdk, "System/Library/Frameworks/Foundation.framework/Modules/Foundation.swiftmodule/arm64e-apple-macos.swiftinterface")
}

// foundationURLProperties are the members this gate binds, by name.
//
// hashValue is deliberately NOT among them, and the reason is measured rather
// than assumed. It binds, and it answers: run with SWIFT_DETERMINISTIC_HASHING=1
// set for both processes, the generated Go and the Swift expectation agree on
// every row. Without it they disagree on every row, because Swift's Hasher is
// seeded per process and the two sides are two processes. So the disagreement
// is a property of Hashable and not of the binding, and a differential row for
// it would be red for a reason that has nothing to do with the ABI.
var foundationURLProperties = map[string]bool{
	"path":              true,
	"absoluteString":    true,
	"relativeString":    true,
	"relativePath":      true,
	"lastPathComponent": true,
	"pathExtension":     true,
	"isFileURL":         true,
	"hasDirectoryPath":  true,
}

// TestV1FoundationURLFromGo builds a Foundation.URL from Go, reads properties
// back, compares them against Swift's own answer for the same paths in the
// same run, destroys it, and requires the ownership to balance both ways.
func TestV1FoundationURLFromGo(t *testing.T) {
	res, dir := generateFoundationURLPackage(t)
	r := res.Receivers[0]
	t.Logf("URL metadata accessor %s", r.Metadata)
	t.Logf("URL initializer       %s", r.Initializer)
	const wantInit = "$s10Foundation3URLV15fileURLWithPathACSSh_tcfC"
	if r.Initializer != wantInit {
		t.Fatalf("initializer symbol %s, want %s; the h is the __shared modifier and the h-less spelling resolves to nothing", r.Initializer, wantInit)
	}
	if len(r.InitParams) != 1 || r.InitParams[0] != "string" {
		t.Fatalf("initializer parameters %v, want one string", r.InitParams)
	}
	var got []string
	for _, p := range r.Properties {
		got = append(got, p.Name+":"+p.Type)
	}
	t.Logf("URL properties bound: %v", got)
	if err := checkFoundationURLProperties(r.Properties); err != nil {
		t.Fatal(err)
	}
	ok, text := runFoundationURLPackage(t, dir)
	t.Logf("%s", text)
	if why := foundationURLRunNotAResult(text); why != "" {
		t.Fatalf("the generated package did not run its tests: %s", why)
	}
	for _, gate := range foundationURLGates {
		if !strings.Contains(text, "=== RUN   "+gate) {
			t.Errorf("%s never ran", gate)
		}
		if strings.Contains(text, "--- SKIP: "+gate) {
			t.Errorf("%s skipped, and a skip is not a pass", gate)
		}
	}
	if !ok {
		t.Fatal("the generated package's own tests failed")
	}
}

// checkFoundationURLProperties requires every requested property exactly once.
// Checking only emitted properties lets omissions silently reduce coverage.
func checkFoundationURLProperties(properties []PropertyBinding) error {
	want := map[string]string{
		"path":              "string",
		"absoluteString":    "string",
		"relativeString":    "string",
		"relativePath":      "string",
		"lastPathComponent": "string",
		"pathExtension":     "string",
		"isFileURL":         "bool",
		"hasDirectoryPath":  "bool",
	}
	seen := make(map[string]bool)
	for _, p := range properties {
		typ, ok := want[p.Name]
		if !ok {
			return fmt.Errorf("unexpected URL property %q", p.Name)
		}
		if seen[p.Name] {
			return fmt.Errorf("duplicate URL property %q", p.Name)
		}
		if p.Type != typ {
			return fmt.Errorf("URL property %s has Go type %q, want %q", p.Name, p.Type, typ)
		}
		seen[p.Name] = true
	}
	if len(seen) != len(want) {
		return fmt.Errorf("URL has %d properties, want %d", len(seen), len(want))
	}
	return nil
}

func TestFoundationURLPropertyCoverage(t *testing.T) {
	properties := []PropertyBinding{
		{Name: "path", Type: "string"},
		{Name: "absoluteString", Type: "string"},
		{Name: "relativeString", Type: "string"},
		{Name: "relativePath", Type: "string"},
		{Name: "lastPathComponent", Type: "string"},
		{Name: "pathExtension", Type: "string"},
		{Name: "isFileURL", Type: "bool"},
		{Name: "hasDirectoryPath", Type: "bool"},
	}
	if err := checkFoundationURLProperties(properties); err != nil {
		t.Fatalf("complete properties: %v", err)
	}
	for i, p := range properties {
		t.Run("missing/"+p.Name, func(t *testing.T) {
			got := append([]PropertyBinding(nil), properties[:i]...)
			got = append(got, properties[i+1:]...)
			if err := checkFoundationURLProperties(got); err == nil {
				t.Fatal("accepted missing property")
			}
		})
	}
	for _, tt := range []struct {
		name  string
		input []PropertyBinding
		want  string
	}{
		{"empty", nil, "URL has 0 properties, want 8"},
		{"duplicate", append(append([]PropertyBinding(nil), properties...), properties[0]), "duplicate URL property"},
		{"unexpected", append(append([]PropertyBinding(nil), properties...), PropertyBinding{Name: "unknown", Type: "string"}), "unexpected URL property"},
		{"wrong type", append([]PropertyBinding{{Name: "path", Type: "bool"}}, properties[1:]...), "has Go type"},
		{"duplicate replaces missing", append([]PropertyBinding{properties[1]}, properties[1:]...), "duplicate URL property"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if err := checkFoundationURLProperties(tt.input); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("checkFoundationURLProperties = %v, want %q", err, tt.want)
			}
		})
	}
}

// foundationURLGates are the tests the generated URL package must be seen to RUN.
var foundationURLGates = []string{
	"TestDifferential",
	"TestV1URLIsNotPOD",
	"TestV1URLOwnershipBalances",
	"TestV1URLDestroyedExactlyOnce",
	"TestV1URLPathAgainstSwift",
}

// foundationURLRunNotAResult reports why a child run produced no result at all, or ""
// when it ran. A build failure is not a caught mutation and a skip is not a
// pass.
func foundationURLRunNotAResult(out string) string {
	for _, marker := range []string{"[build failed]", "[setup failed]", "typecheck", "build constraints exclude"} {
		if strings.Contains(out, marker) {
			return marker
		}
	}
	if !strings.Contains(out, "=== RUN   TestDifferential") {
		return "the differential never ran"
	}
	return ""
}

// runFoundationURLPackage runs the generated package's own tests.
func runFoundationURLPackage(t *testing.T, dir string) (bool, string) {
	t.Helper()
	cmd := exec.Command("go", "test", "-timeout=900s", "-count=1", "-v", ".")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return err == nil, string(out)
}

// generateFoundationURLPackage parses the SDK's Foundation interface, generates the
// URL receiver package with swiftgo's own generator, writes it beside the
// V1 gate into a throwaway directory, and returns both.
func generateFoundationURLPackage(t *testing.T) (*Result, string) {
	t.Helper()
	path := foundationInterfacePath(t)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("no Foundation interface at %s: %v", path, err)
	}
	sum := sha256.Sum256(data)
	t.Logf("interface %s sha256=%s", path, hex.EncodeToString(sum[:]))

	parsed, err := swiftinterface.ParseModuleFile(path, "Foundation")
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	all := parsed.Decls
	for i := range all {
		all[i].Module = "Foundation"
		swiftinterface.Classify(&all[i], 0)
	}
	t.Logf("Foundation declares %d declarations", len(all))

	// The declarations handed to the generator: URL's own body members,
	// selected by name. Selecting is what keeps this gate about URL rather
	// than about Foundation, and it is how every member below is one this
	// slice measured rather than one it happened to reach.
	var decls []swiftinterface.Decl
	sawInit := false
	for i := range all {
		d := &all[i]
		if d.Name == "URL" && d.Kind == swiftinterface.KindStruct {
			decls = append(decls, *d)
			continue
		}
		if d.ParentType != "URL" {
			continue
		}
		switch {
		case d.Kind == swiftinterface.KindInit && len(d.Params) == 1 && d.Params[0].Label == "fileURLWithPath":
			if d.Params[0].Ownership != "__shared" {
				t.Fatalf("init(fileURLWithPath:) parameter ownership = %q, want __shared; "+
					"the h this whole gate rests on comes from that modifier", d.Params[0].Ownership)
			}
			sawInit = true
			decls = append(decls, *d)
		case d.Kind == swiftinterface.KindVar && foundationURLProperties[d.Name]:
			decls = append(decls, *d)
		}
	}
	if !sawInit {
		t.Fatal("Foundation's interface declares no URL.init(fileURLWithPath:) with one parameter; the interface this host ships is not the one this gate was written against")
	}

	g := &Generator{
		Module:       "Foundation",
		Header:       testHeader("Foundation"),
		MinimumMacOS: "26.0",
		// The image every symbol is resolved against and the generated
		// package opens. On macOS 26 the path is a symlink whose target
		// does not exist on disk — the binary lives only in the dyld
		// shared cache — and dlopen resolves it from there.
		Library:              "/System/Library/Frameworks/Foundation.framework/Foundation",
		Decls:                decls,
		Probe:                resolveAll,
		ConformingReceivers:  []string{"URL"},
		ReceiverInitializers: map[string][]string{"URL": {"fileURLWithPath"}},
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(res.Receivers) != 1 || res.Receivers[0].TypeName != "URL" {
		t.Fatalf("generated %d receivers, want exactly URL", len(res.Receivers))
	}
	if err := os.MkdirAll("testdata", 0o755); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp("testdata", "v1urlgen")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	for name, content := range res.Files {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "zz_v1url_test.go"), foundationURLGate, 0o644); err != nil {
		t.Fatal(err)
	}
	return res, dir
}
