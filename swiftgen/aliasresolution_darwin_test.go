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

func TestAliasResolution(t *testing.T) {
	parsed, err := swiftinterface.ParseModuleFile(foundationInterfacePath(t), "Foundation")
	if err != nil {
		t.Fatal(err)
	}
	var decls []swiftinterface.Decl
	for _, d := range parsed.Decls {
		d.Module = "Foundation"
		swiftinterface.Classify(&d, 0)
		if d.Kind == swiftinterface.KindStruct && d.Name == "URL" || d.ParentType == "URL" && (d.Kind == swiftinterface.KindVar && foundationURLProperties[d.Name] || d.Kind == swiftinterface.KindInit && ((len(d.Params) == 1 && d.Params[0].Label == "fileURLWithPath") || (len(d.Params) == 2 && d.Params[0].Label == "resolvingAliasFileAt"))) {
			decls = append(decls, d)
		}
	}
	probe, err := ProbeImage("/System/Library/Frameworks/Foundation.framework/Foundation")
	if err != nil {
		t.Fatal(err)
	}
	g := &Generator{Module: "Foundation", Header: parsed.Header, MinimumMacOS: "26.0", Library: "/System/Library/Frameworks/Foundation.framework/Foundation", Decls: decls, Typealiases: parsed.Typealiases, Probe: probe, ConformingReceivers: []string{"URL"}}
	req, err := RequirementsFor("Foundation", "arm64e")
	if err != nil {
		t.Fatal(err)
	}
	g.Require = &req
	result, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	name := ""
	for _, r := range result.Receivers {
		for _, in := range r.initializers() {
			if in.InitIdentity == aliasResolutionIdentity {
				name = in.GoName
				t.Logf("exact identity: %s symbol %s", in.InitIdentity, in.Symbol)
			}
		}
	}
	if name == "" {
		for _, r := range result.Refused {
			if strings.Contains(r.Identity, "resolvingAlias") {
				t.Logf("refused %+v", r)
			}
		}
		t.Fatal("alias initializer missing")
	}

	var original swiftinterface.Decl
	gr := &receiverGroup{name: "URL"}
	for i := range decls {
		d := &decls[i]
		if d.Kind == swiftinterface.KindInit {
			gr.inits = append(gr.inits, d)
			if aliasResolutionDecl(d) {
				original = *d
			}
		}
	}
	if _, _, _, ok := g.aliasResolutionInitializer(&original, gr); !ok {
		t.Fatal("positive specialization refused")
	}
	for _, arm := range []struct {
		name   string
		change func(*swiftinterface.Decl)
	}{
		{"private", func(d *swiftinterface.Decl) { d.IsPublic = false }},
		{"generic unread", func(d *swiftinterface.Decl) { d.GenericParamsUnread = true }},
		{"generic context unread", func(d *swiftinterface.Decl) { d.GenericContextUnread = true }},
		{"generic", func(d *swiftinterface.Decl) { d.GenericParams = []swiftinterface.GenericParam{{}} }},
		{"consuming URL", func(d *swiftinterface.Decl) { d.Params[0].Ownership = "consuming" }},
		{"unqualified borrow", func(d *swiftinterface.Decl) { d.Params[0].Ownership = "" }},
		{"optional input", func(d *swiftinterface.Decl) { d.Params[0].Type = "Foundation.URL?" }},
		{"wrong options", func(d *swiftinterface.Decl) { d.Params[1].Type = "Swift.UInt" }},
		{"failable", func(d *swiftinterface.Decl) { d.InitFailability = swiftinterface.FailableOptional }},
		{"nonthrowing", func(d *swiftinterface.Decl) { d.IsThrows = false }},
		{"async", func(d *swiftinterface.Decl) { d.IsAsync = true }},
		{"wrong label", func(d *swiftinterface.Decl) { d.Params[0].Label = "wrong" }},
	} {
		t.Run("admission/"+arm.name, func(t *testing.T) {
			d := original
			d.Params = append([]swiftinterface.Param(nil), original.Params...)
			arm.change(&d)
			if _, _, _, ok := g.aliasResolutionInitializer(&d, gr); ok {
				t.Fatal("unmeasured declaration admitted")
			}
		})
	}
	selected := *g
	selected.Selection = &Selection{Module: "Foundation"}
	if _, _, _, ok := selected.aliasResolutionInitializer(&original, gr); ok {
		t.Fatal("Selection admitted")
	}
	constructorExcluded := *g
	constructorExcluded.ReceiverInitializers = map[string][]string{"URL": {"string"}}
	if _, _, _, ok := constructorExcluded.aliasResolutionInitializer(&original, gr); ok {
		t.Fatal("file constructor omission admitted")
	}
	dir := writeTempPackage(t, result.Files)
	run := func(pattern string) (string, error) {
		cmd := exec.Command("go", "test", "-count=1", "-v", "-run", pattern, ".")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	out, err := run("^(TestAliasResolutionNative|TestDifferential|ExampleHandle_" + name + ")$")
	t.Log(out)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "foundation.gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	old := "swiftcall.Int(uintptr(url.value.Pointer()))"
	mutant := strings.Replace(string(data), old, "swiftcall.Int(uintptr(aliasWrongInput.value.Pointer()))", 1)
	if mutant == string(data) {
		t.Fatal("mutant missing")
	}
	if err := os.WriteFile(filepath.Join(dir, "foundation.gen.go"), []byte(mutant), 0600); err != nil {
		t.Fatal(err)
	}
	out, err = run("^TestAliasResolutionNative$")
	t.Log(out)
	if err == nil || !strings.Contains(out, "alias argument semantics:") || strings.Contains(out, "panic:") {
		t.Fatalf("valid wrong URL mutant did not fail semantically: %v", err)
	}

}

func TestAliasResolutionABI(t *testing.T) {
	source := filepath.Join(t.TempDir(), "alias.swift")
	if err := os.WriteFile(source, []byte(`import Foundation
@inline(never) public func resolve(_ u:URL,_ options:URL.BookmarkResolutionOptions) throws -> URL {try URL(resolvingAliasFileAt:u,options:options)}
`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, arm := range []struct{ flag, want string }{
		{"-emit-sil", "@convention(method) (@in_guaranteed URL, NSURL.BookmarkResolutionOptions, @thin URL.Type) -> (@out URL, @error any Error)"},
		{"-emit-ir", `declare swiftcc void @"` + aliasResolutionSymbol + `"(ptr noalias sret(%swift.opaque), ptr noalias, i64, ptr swiftself, ptr noalias swifterror`},
	} {
		out, err := exec.Command("swiftc", "-O", arm.flag, source).CombinedOutput()
		if err != nil || !strings.Contains(string(out), arm.want) {
			t.Fatalf("alias ABI %s: %v\n%s", arm.flag, err, out)
		}
	}
}
