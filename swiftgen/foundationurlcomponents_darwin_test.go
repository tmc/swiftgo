//go:build darwin

package swiftgen

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

func TestFoundationURLComponentsDescriptions(t *testing.T) {
	f, err := swiftinterface.ParseModuleFile(foundationInterfacePath(t), "Foundation")
	if err != nil {
		t.Fatal(err)
	}
	var ds []swiftinterface.Decl
	for _, d := range f.Decls {
		d.Module = "Foundation"
		swiftinterface.Classify(&d, 0)
		if d.ParentType == "URLComponents" && d.Name == "string" || d.Kind == swiftinterface.KindStruct && d.Name == "URLComponents" || d.ParentType == "URLComponents" && d.Kind == swiftinterface.KindInit && len(d.Params) == 1 && d.Params[0].Label == "string" || d.Scope == swiftinterface.ScopeExtension && d.ExtensionNominal == "URLComponents" && (d.Name == "description" || d.Name == "debugDescription") {
			ds = append(ds, d)
		}
	}
	g := Generator{Module: "Foundation", Header: testHeader("Foundation"), MinimumMacOS: "26.0", Library: "/System/Library/Frameworks/Foundation.framework/Foundation", Decls: ds, Probe: resolveAll, ConformingReceivers: []string{"URLComponents"}, FailableInitializers: []string{"Foundation.URLComponents.init?(string: Swift.String)"}}
	r, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Receivers) != 1 || len(r.Receivers[0].Properties) != 3 {
		t.Fatalf("missing description getters: %+v, refused=%v", r.Receivers, r.Refused)
	}
	seen := map[string]bool{}
	for _, p := range r.Receivers[0].Properties {
		if (p.Type != "string" && p.Name != "string") || p.HasSetter {
			t.Fatalf("unexpected property %+v", p)
		}
		seen[p.Name] = true
	}
	if !seen["description"] || !seen["debugDescription"] {
		t.Fatalf("properties=%v", seen)
	}
	for _, name := range []string{"description", "debugDescription"} {
		if !strings.Contains(string(r.Files["foundation.gen_test.go"]), "URLComponents."+name) {
			t.Fatalf("no differential rows for %s", name)
		}
	}
	dir := writeTempPackage(t, r.Files)
	cmd := exec.Command("go", "test", "-timeout=900s", "-count=1", "-v", "-run", "^TestDifferential$", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil || !strings.Contains(string(out), "--- PASS: TestDifferential") || strings.Contains(string(out), "--- SKIP:") {
		t.Fatalf("description differential: %v\n%s", err, out)
	}
}
