//go:build darwin && arm64

package swiftgen

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

func TestAppendingComponent(t *testing.T) {
	p, e := swiftinterface.ParseModuleFile(foundationInterfacePath(t), "Foundation")
	if e != nil {
		t.Fatal(e)
	}
	var ds []swiftinterface.Decl
	for _, d := range p.Decls {

		d.Module = "Foundation"
		swiftinterface.Classify(&d, 0)
		if d.Kind == swiftinterface.KindStruct && (d.Name == "URL" || d.Name == "URLQueryItem") || strings.TrimPrefix(d.ParentType, "Foundation.") == "URLQueryItem" || strings.TrimPrefix(d.ParentType, "Foundation.") == "URL" && d.Kind == swiftinterface.KindFunc && d.Name == "appending" && len(d.Params) == 1 && d.Params[0].Label == "queryItems" || d.ParentType == "URL" && (d.Kind == swiftinterface.KindInit && (len(d.Params) == 1 && d.Params[0].Label == "fileURLWithPath" || len(d.Params) == 3 && d.Params[0].Label == "filePath") || d.Kind == swiftinterface.KindVar && d.Name == "path") || appendingComponentDecl(&d) || appendingPathDecl(&d) || d.Name == "DirectoryHint" || d.ParentType == "URL.DirectoryHint" {
			ds = append(ds, d)
		}
	}
	probe, e := ProbeImage("/System/Library/Frameworks/Foundation.framework/Foundation")
	if e != nil {
		t.Fatal(e)
	}
	g := &Generator{Module: "Foundation", Header: p.Header, MinimumMacOS: "26.0", Library: "/System/Library/Frameworks/Foundation.framework/Foundation", Decls: ds, Typealiases: p.Typealiases, Probe: probe, ConformingReceivers: []string{"URL"}}
	req, e := RequirementsFor("Foundation", "arm64e")
	if e != nil {
		t.Fatal(e)
	}
	g.Require = &req
	r, e := g.Generate()
	if e != nil {
		t.Fatal(e)
	}
	checkComponentMethodSignatures(t, r.Files)
	var found bool
	for _, rec := range r.Receivers {
		for _, m := range rec.Methods {
			if m.appendingComponent {
				found = true
				t.Logf("exact identity admitted %s symbol=%s", m.GoName, m.Symbol)
			}
		}
	}
	if !found {
		for _, d := range p.Decls {
			if d.Name == "appending" && len(d.Params) == 2 && d.Params[0].Label == "component" {
				t.Logf("declaration %+v", d)
			}
		}
		t.Fatal("appending component missing")
	}
	var original swiftinterface.Decl
	for _, d := range ds {
		if appendingComponentDecl(&d) {
			original = d
		}
	}
	for _, arm := range []struct {
		name   string
		change func(*swiftinterface.Decl)
	}{
		{"private", func(d *swiftinterface.Decl) { d.IsPublic = false }},
		{"generic unread", func(d *swiftinterface.Decl) { d.GenericParamsUnread = true }},
		{"context unread", func(d *swiftinterface.Decl) { d.GenericContextUnread = true }},
		{"wrong generic", func(d *swiftinterface.Decl) { d.GenericParams[0].Depth = 1 }},
		{"extra requirement", func(d *swiftinterface.Decl) {
			d.GenericRequirements = append(d.GenericRequirements, d.GenericRequirements[0])
		}},
		{"wrong protocol", func(d *swiftinterface.Decl) { d.GenericRequirements[0].Object = "Swift.Sequence" }},
		{"wrong hint", func(d *swiftinterface.Decl) { d.Params[1].Type = "Swift.Int" }},
		{"consuming component", func(d *swiftinterface.Decl) { d.Params[0].Ownership = "consuming" }},
		{"inout", func(d *swiftinterface.Decl) { d.Params[0].InOut = true }},
		{"mutating", func(d *swiftinterface.Decl) { d.IsMutating = true }},
		{"throwing", func(d *swiftinterface.Decl) { d.IsThrows = true }},
		{"async", func(d *swiftinterface.Decl) { d.IsAsync = true }},
		{"path sibling", func(d *swiftinterface.Decl) { d.Params[0].Label = "path" }},
		{"wrong result", func(d *swiftinterface.Decl) { d.Results = []string{"Swift.String"} }},
	} {
		t.Run("admission/"+arm.name, func(t *testing.T) {
			d := original
			d.Params = append([]swiftinterface.Param(nil), original.Params...)
			d.GenericParams = append([]swiftinterface.GenericParam(nil), original.GenericParams...)
			d.GenericRequirements = append([]swiftinterface.Requirement(nil), original.GenericRequirements...)
			arm.change(&d)
			if appendingComponentDecl(&d) {
				t.Fatal("unmeasured shape admitted")
			}
		})
	}
	var query, pathDecl swiftinterface.Decl
	for _, d := range p.Decls {
		if appendingPathDecl(&d) {
			pathDecl = d
		}
		if d.Name == "appending" && len(d.Params) == 1 && d.Params[0].Label == "queryItems" {
			query = d
		}
	}
	if query.Name == "" {
		t.Fatal("shipped query appending declaration missing")
	}
	names, refused := receiverMethodGoNames([]*swiftinterface.Decl{&original, &query, &pathDecl}, nil)
	if names[&original] != "AppendingComponent" || names[&query] != "Appending" || names[&pathDecl] != "AppendingPath" || len(refused) != 0 {
		t.Fatalf("shipped method names changed: %v %v", names, refused)
	}
	alone, _ := receiverMethodGoNames([]*swiftinterface.Decl{&original}, nil)
	if alone[&original] != "AppendingComponent" {
		t.Fatal("component name changes with policy")
	}

	gr := &receiverGroup{name: "URL"}
	for i := range ds {
		if ds[i].Kind == swiftinterface.KindInit && ds[i].ParentType == "URL" {
			gr.inits = append(gr.inits, &ds[i])
		}
	}
	copyG := *g
	copyG.Selection = &Selection{}
	if _, ok := copyG.appendingComponentBinding(&original, gr, "Append"); ok {
		t.Fatal("selection admitted")
	}
	if _, ok := g.appendingComponentBinding(&original, &receiverGroup{name: "URL"}, "Append"); ok {
		t.Fatal("missing constructor admitted")
	}

	dir := writeTempPackage(t, r.Files)
	cmd := exec.Command("go", "test", "-count=1", "-v", "-run", "^(TestAppendingComponentNative|ExampleURL_)", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	out, e := cmd.CombinedOutput()
	t.Log(string(out))
	if e != nil || !strings.Contains(string(out), "--- PASS: TestAppendingComponentNative") || strings.Contains(string(out), "--- SKIP:") || strings.Count(string(out), "--- PASS: TestAppendingComponentNative/") < 24 {
		t.Fatalf("component native control/case floor: %v", e)
	}
	data, e := os.ReadFile(filepath.Join(dir, "foundation.gen.go"))
	if e != nil {
		t.Fatal(e)
	}
	for _, arm := range []struct{ name, old, new, want string }{
		{"wrong path symbol", appendingComponentSymbol, appendingPathSymbol, "argument semantics HTTP/slash:"},
		{"drop component", "swiftstring.FromUTF8(component)", `swiftstring.FromUTF8("")`, "argument semantics file/unicode NFC:"},
		{"drop hint", "swiftcall.Int(uintptr(hint.value.Pointer()))", "swiftcall.Int(uintptr(componentWrongHint.value.Pointer()))", "argument semantics file/directory hint:"},
	} {
		t.Run("mutant/"+arm.name, func(t *testing.T) {
			src := string(data)
			if arm.name == "wrong path symbol" {
				src = strings.ReplaceAll(src, arm.old, arm.new)
			} else {
				start := strings.Index(src, "func (v *URL) AppendingComponent(")
				if start < 0 {
					t.Fatal("component method missing")
				}
				src = src[:start] + strings.Replace(src[start:], arm.old, arm.new, 1)
			}
			if src == string(data) {
				t.Fatal("mutation missing")
			}
			if e := os.WriteFile(filepath.Join(dir, "foundation.gen.go"), []byte(src), 0600); e != nil {
				t.Fatal(e)
			}
			cmd := exec.Command("go", "test", "-count=1", "-v", "-run", "^TestAppendingComponentNative$", ".")
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
			out, e := cmd.CombinedOutput()
			t.Log(string(out))
			if e == nil || !strings.Contains(string(out), arm.want) {
				t.Fatalf("mutant survived or wrong failure: %v", e)
			}
		})
	}

}

func TestAppendingComponentABI(t *testing.T) {
	source := filepath.Join(t.TempDir(), "Appending.swift")
	if err := os.WriteFile(source, []byte(`import Foundation
@inline(never) public func append(_ u:URL,_ p:String,_ h:URL.DirectoryHint)->URL {u.appending(component:p,directoryHint:h)}
`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, arm := range []struct{ flag, want string }{
		{"-emit-sil", "$@convention(method) <τ_0_0 where τ_0_0 : StringProtocol> (@in_guaranteed τ_0_0, @in_guaranteed URL.DirectoryHint, @in_guaranteed URL) -> @out URL"},
		{"-emit-ir", `declare swiftcc void @"` + appendingComponentSymbol + `"(ptr noalias sret(%swift.opaque), ptr noalias, ptr noalias, ptr, ptr, ptr noalias swiftself)`},
	} {
		out, err := exec.Command("swiftc", "-O", arm.flag, source).CombinedOutput()
		if err != nil || !strings.Contains(string(out), arm.want) {
			t.Fatalf("appending ABI %s: %v\n%s", arm.flag, err, out)
		}
		if arm.flag == "-emit-ir" && !strings.Contains(string(out), `@swift_getWitnessTable(ptr nonnull @"$sSSSysMc", ptr nonnull @"$sSSN", ptr undef)`) {
			t.Fatal("String witness construction changed")
		}
	}
}

// checkComponentMethodSignatures checks the emitted three-method compatibility
// surface, including parameter names, receiver and return types.
func checkComponentMethodSignatures(t *testing.T, files map[string][]byte) {
	t.Helper()
	wantSource := `package foundation
func (v *URL) Appending(a0 []*URLQueryItem) (*URL, error) {}
func (v *URL) AppendingPath(path string, hint *URLDirectoryHint) (*URL, error) {}
func (v *URL) AppendingComponent(component string, hint *URLDirectoryHint) (*URL, error) {}
`
	signatures := func(name string, data []byte) map[string]string {
		t.Helper()
		fs := token.NewFileSet()
		f, err := parser.ParseFile(fs, name, data, 0)
		if err != nil {
			t.Fatal(err)
		}
		out := make(map[string]string)
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || (fn.Name.Name != "Appending" && fn.Name.Name != "AppendingPath" && fn.Name.Name != "AppendingComponent") {
				continue
			}
			var b bytes.Buffer
			fn.Body = nil
			if err := printer.Fprint(&b, fs, fn); err != nil {
				t.Fatal(err)
			}
			if _, exists := out[fn.Name.Name]; exists {
				t.Fatalf("duplicate emitted method %s", fn.Name.Name)
			}
			out[fn.Name.Name] = b.String()
		}
		return out
	}
	want := signatures("want.go", []byte(wantSource))
	got := signatures("foundation.gen.go", files["foundation.gen.go"])
	for name, sig := range want {
		if got[name] != sig {
			t.Fatalf("emitted %s signature: got %q want %q", name, got[name], sig)
		}
	}
	t.Log("emitted query/path/component signatures preserved")
}
