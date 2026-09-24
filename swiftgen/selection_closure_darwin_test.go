//go:build darwin && arm64

package swiftgen

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// TestSelectedFoundationPackageCompiles generates Foundation under a
// receiver selection and compiles the package with its tests.
//
// A selection narrows the receivers the package declares; it does not narrow
// the declarations the generator walks. Static methods, operators and the
// bookmark calls are still admitted from the whole module, and each asks
// which receiver wrappers exist. Answered from the whole module, the package
// bound URLComponents.==, URLQueryItem.== and the URL bookmark calls against
// Data, URLComponents, URLQueryItem and OptionalString, which the selection
// never declared, and verified URL.== through NewURLWithFileURLWithPath,
// which the selected URL does not have. The two tagged URL gates that
// generate under a selection could not build their child from 9f05cfb5 on.
//
// The selection is the failable string constructor with its four
// verify-sample rows, so the operator that stays bound, URL.==, is sampled
// from a table shorter than the generic six rows.
func TestSelectedFoundationPackageCompiles(t *testing.T) {
	path := foundationInterfacePath(t)
	if _, err := os.Stat(path); err != nil {
		t.Skipf("no Foundation interface at %s: %v", path, err)
	}
	parsed, err := swiftinterface.ParseModuleFile(path, "Foundation")
	if err != nil {
		t.Fatal(err)
	}
	for i := range parsed.Decls {
		parsed.Decls[i].Module = "Foundation"
		swiftinterface.Classify(&parsed.Decls[i], 0)
	}
	dylib := "/System/Library/Frameworks/Foundation.framework/Foundation"
	probe, err := ProbeImage(dylib)
	if err != nil {
		t.Fatal(err)
	}
	req, _ := RequirementsFor("Foundation", "arm64e")
	const identity = "Foundation.URL.init?(string: Swift.String)"
	g := Generator{
		Module: "Foundation", Library: dylib, Interface: path,
		Header: parsed.Header, MinimumMacOS: "26.0",
		Decls: parsed.Decls, Protocols: parsed.Protocols, Typealiases: parsed.Typealiases,
		Probe: probe, Require: &req,
		FailableInitializers: []string{identity},
		VerifySamples: &VerifySamples{Module: "Foundation", Bindings: []BindingSample{{
			Identity:   identity,
			Source:     "TestSelectedFoundationPackageCompiles",
			StringRows: [][]string{{"https://example.com"}, {"sub/dir/file.txt"}, {"https://example.com/café"}, {"http://["}},
		}}},
		Selection: &Selection{Module: "Foundation", Receivers: []ReceiverSelection{{
			Kind: swiftinterface.KindStruct, Name: "URL",
			Initializers: []Signature{{Labels: []string{"string"}, Params: []string{"Swift.String"}}},
			Members: []MemberSelection{
				{Kind: swiftinterface.KindVar, Name: "absoluteString"},
				{Kind: swiftinterface.KindVar, Name: "absoluteURL"},
				{Kind: swiftinterface.KindVar, Name: "path"},
			},
		}}},
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(res.Receivers) != 1 || res.Receivers[0].TypeName != "URL" {
		t.Fatalf("generated %d receivers, want exactly the selected URL", len(res.Receivers))
	}
	// The operator on the selected type is the one binding here that names
	// a receiver by construction; if it stopped being bound, the compile
	// below would pass without having asked the question.
	equality := false
	for _, b := range res.Bound {
		if b.equalityReceiver != nil {
			if b.equalityReceiver.TypeName != "URL" {
				t.Errorf("%s is bound against receiver %s, which the selection does not declare", b.GoName, b.equalityReceiver.TypeName)
			}
			equality = equality || b.GoName == "URLEquals"
		}
	}
	if !equality {
		t.Fatal("URL.== is not bound against the selected URL, so this test no longer reaches an operator")
	}

	dir := writeTempPackage(t, res.Files)
	cmd := exec.Command("go", "test", "-c", "-o", os.DevNull, "./"+dir)
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("the selected package does not compile: %v\n%s", err, strings.TrimSpace(string(out)))
	}
}
