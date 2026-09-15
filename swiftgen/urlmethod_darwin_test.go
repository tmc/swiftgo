//go:build darwin

package swiftgen

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

func TestURLPercentEncodedMethods(t *testing.T) {
	f, err := swiftinterface.ParseModuleFile(foundationInterfacePath(t), "Foundation")
	if err != nil {
		t.Fatal(err)
	}
	var ds []swiftinterface.Decl
	for _, d := range f.Decls {
		d.Module = "Foundation"
		swiftinterface.Classify(&d, 0)
		if d.ParentType == "URL" && (urlEncodedStringMethod(&d) || d.Kind == swiftinterface.KindInit && len(d.Params) == 1 && d.Params[0].Label == "string" || d.Kind == swiftinterface.KindVar && (d.Name == "path" || d.Name == "host" || d.Name == "user" || d.Name == "password" || d.Name == "query" || d.Name == "fragment")) || d.Kind == swiftinterface.KindStruct && d.Name == "URL" {
			ds = append(ds, d)
		}
	}
	g := Generator{Module: "Foundation", Header: testHeader("Foundation"), MinimumMacOS: "26.0", Library: "/System/Library/Frameworks/Foundation.framework/Foundation", Decls: ds, Probe: resolveAll, ConformingReceivers: []string{"URL"}, FailableInitializers: []string{"Foundation.URL.init?(string: Swift.String)"}, VerifySamples: &VerifySamples{Module: "Foundation", Bindings: []BindingSample{{Identity: "Foundation.URL.init?(string: Swift.String)", Source: "URL percent encoding some, empty, nil and Unicode controls", StringRows: [][]string{{"https://us%20er:pa%25ss@m%C3%BCnich.example/a%20caf%C3%A9?q=caf%C3%A9#frag%20ment"}, {"https://us%20er:pa%25ss@m%C3%BCnich.example/b%20caf%C3%A9?q=caf%C3%A9#frag%20ment"}, {"http://["}, {"https://example.com/?#"}, {"https://example.com/"}, {"https://example.com/?long=" + strings.Repeat("abcdef", 40) + "#%00"}}}}}}
	r, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Receivers) != 1 || len(r.Receivers[0].Methods) != 6 {
		t.Fatalf("receivers=%+v refused=%v", r.Receivers, r.Refused)
	}
	for _, m := range r.Receivers[0].Methods {
		if (m.Result != "OptionalString" && m.Result != "string") || m.Plan.Result.Count != 2 || !strings.HasSuffix(m.GoName, "PercentEncoded") {
			t.Fatalf("method %+v", m)
		}
	}
	dir := writeTempPackage(t, r.Files)
	cmd := exec.Command("go", "test", "-timeout=900s", "-count=1", "-v", "-run", "^TestDifferential$", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil || !strings.Contains(string(out), "--- PASS: TestDifferential") || strings.Contains(string(out), "--- SKIP:") {
		t.Fatalf("differential: %v\n%s", err, out)
	}
	for _, tc := range []struct{ name, old, new string }{
		{"encoded_argument", "if a0 {", "if !a0 {"},
		{"optional_result", "if result.R2 == 0 {", "if true {"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := make(map[string][]byte, len(r.Files))
			for name, data := range r.Files {
				files[name] = data
			}
			source := string(files["foundation.gen.go"])
			if !strings.Contains(source, tc.old) {
				t.Fatalf("missing mutation %q", tc.old)
			}
			files["foundation.gen.go"] = []byte(strings.ReplaceAll(source, tc.old, tc.new))
			cmd := exec.Command("go", "test", "-timeout=900s", "-count=1", "-v", "-run", "^TestDifferential$", ".")
			cmd.Dir = writeTempPackage(t, files)
			cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
			out, err := cmd.CombinedOutput()
			if tc.name == "encoded_argument" && !strings.Contains(string(out), "URL.path(percentEncoded:)") {
				t.Fatalf("path encoding is not observed: %v\n%s", err, out)
			}
			if err == nil || !strings.Contains(string(out), "Go =") || !strings.Contains(string(out), "--- FAIL: TestDifferential") {
				t.Fatalf("mutation was not a semantic failure: %v\n%s", err, out)
			}
		})
	}

}
