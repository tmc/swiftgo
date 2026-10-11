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

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
)

func TestAppendScalar(t *testing.T) {
	p, e := swiftinterface.ParseModuleFile(foundationInterfacePath(t), "Foundation")
	if e != nil {
		t.Fatal(e)
	}
	var ds []swiftinterface.Decl
	for _, d := range p.Decls {

		d.Module = "Foundation"
		swiftinterface.Classify(&d, 0)
		if d.Kind == swiftinterface.KindStruct && (d.Name == "URL" || d.Name == "URLQueryItem") || strings.TrimPrefix(d.ParentType, "Foundation.") == "URLQueryItem" || strings.TrimPrefix(d.ParentType, "Foundation.") == "URL" && d.Kind == swiftinterface.KindFunc && (d.Name == "appending" || d.Name == "append") && len(d.Params) == 1 && d.Params[0].Label == "queryItems" || d.ParentType == "URL" && (d.Kind == swiftinterface.KindInit && (len(d.Params) == 1 && d.Params[0].Label == "fileURLWithPath" || len(d.Params) == 3 && d.Params[0].Label == "filePath") || d.Kind == swiftinterface.KindVar && d.Name == "path") || appendScalarDecl(&d) || appendingComponentDecl(&d) || appendingPathDecl(&d) || d.Name == "DirectoryHint" || d.ParentType == "URL.DirectoryHint" {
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
	checkScalarMethodSignatures(t, r.Files)
	var originals []swiftinterface.Decl
	for _, d := range ds {
		if appendScalarDecl(&d) {
			originals = append(originals, d)
		}
	}
	if len(originals) != 2 {
		t.Fatalf("exact scalar declaration floor: %d", len(originals))
	}
	bound := map[string]string{}
	for _, rec := range r.Receivers {
		for _, m := range rec.Methods {
			if m.appendScalar {
				if !m.Mutating || m.Plan.IndirectResult || m.Plan.Result.Kind != swiftcall.ResultNone || m.Result != "" || m.ValueResult != "" {
					t.Fatalf("mutation allocated result: %+v", m)
				}
				bound[m.Labels[0]] = m.Symbol
				t.Logf("exact scalar identity admitted %s symbol=%s", m.GoName, m.Symbol)
			}
		}
	}
	if bound["path"] != appendPathSymbol || bound["component"] != appendComponentSymbol || len(bound) != 2 {
		t.Fatalf("exact bindings: %v", bound)
	}
	for _, original := range originals {
		t.Run("admission/"+original.Params[0].Label, func(t *testing.T) {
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
				{"consuming text", func(d *swiftinterface.Decl) { d.Params[0].Ownership = "consuming" }},
				{"inout text", func(d *swiftinterface.Decl) { d.Params[0].InOut = true }},
				{"escaping text", func(d *swiftinterface.Decl) { d.Params[0].Escaping = true }},
				{"nonmutating", func(d *swiftinterface.Decl) { d.IsMutating = false }},
				{"static", func(d *swiftinterface.Decl) { d.IsStatic = true }},
				{"throwing", func(d *swiftinterface.Decl) { d.IsThrows = true }},
				{"async", func(d *swiftinterface.Decl) { d.IsAsync = true }},
				{"variadic components", func(d *swiftinterface.Decl) { d.Params[0].Label = "components"; d.Params[0].Type = "S..." }},
				{"wrong result", func(d *swiftinterface.Decl) { d.Results = []string{"Foundation.URL"} }},
			} {
				t.Run(arm.name, func(t *testing.T) {
					d := original
					d.Params = append([]swiftinterface.Param(nil), original.Params...)
					d.GenericParams = append([]swiftinterface.GenericParam(nil), original.GenericParams...)
					d.GenericRequirements = append([]swiftinterface.Requirement(nil), original.GenericRequirements...)
					arm.change(&d)
					if appendScalarDecl(&d) {
						t.Fatal("unmeasured shape admitted")
					}
				})
			}
			gr := &receiverGroup{name: "URL"}
			for i := range ds {
				if ds[i].Kind == swiftinterface.KindInit && ds[i].ParentType == "URL" {
					gr.inits = append(gr.inits, &ds[i])
				}
			}
			copyG := *g
			copyG.Selection = &Selection{}
			if _, ok := copyG.appendScalarBinding(&original, gr, "Append"); ok {
				t.Fatal("selection admitted")
			}
			if _, ok := g.appendScalarBinding(&original, &receiverGroup{name: "URL"}, "Append"); ok {
				t.Fatal("missing constructor admitted")
			}
		})
	}

	dir := writeTempPackage(t, r.Files)
	cmd := exec.Command("go", "test", "-count=1", "-v", "-run", "^(TestAppendScalarNative|ExampleURL_)", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	out, e := cmd.CombinedOutput()
	t.Log(string(out))
	if e != nil || !strings.Contains(string(out), "--- PASS: TestAppendScalarNative") || strings.Contains(string(out), "--- SKIP:") || strings.Count(string(out), "--- PASS: TestAppendScalarNative/") < 48 {
		t.Fatalf("scalar native control/case floor: %v", e)
	}
	data, e := os.ReadFile(filepath.Join(dir, "foundation.gen.go"))
	if e != nil {
		t.Fatal(e)
	}
	for _, api := range []struct{ name, label, symbol, swap string }{{"AppendPath", "path", appendPathSymbol, appendComponentSymbol}, {"AppendComponent", "component", appendComponentSymbol, appendPathSymbol}} {
		for _, arm := range []struct{ name, old, new, want string }{
			{"swapped symbol", api.symbol, api.swap, "argument semantics " + api.name + " HTTP/slash repeat0:"},
			{"drop text", "swiftstring.FromUTF8(" + api.label + ")", `swiftstring.FromUTF8("")`, "argument semantics " + api.name + " file/unicode NFC repeat0:"},
			{"drop hint", "swiftcall.Int(uintptr(hint.value.Pointer()))", "swiftcall.Int(uintptr(scalarWrongHint.value.Pointer()))", "argument semantics " + api.name + " file/directory hint repeat0:"},
		} {
			t.Run("mutant/"+api.name+"/"+arm.name, func(t *testing.T) {
				src := string(data)
				if arm.name == "swapped symbol" {
					src = strings.ReplaceAll(src, arm.old, arm.new)
				} else {
					start := strings.Index(src, "func (v *URL) "+api.name+"(")
					if start < 0 {
						t.Fatal("mutation method missing")
					}
					src = src[:start] + strings.Replace(src[start:], arm.old, arm.new, 1)
				}
				if src == string(data) {
					t.Fatal("mutation missing")
				}
				if err := os.WriteFile(filepath.Join(dir, "foundation.gen.go"), []byte(src), 0600); err != nil {
					t.Fatal(err)
				}
				cmd := exec.Command("go", "test", "-count=1", "-v", "-run", "^TestAppendScalarNative/"+api.name+"$", ".")
				cmd.Dir = dir
				cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
				out, err := cmd.CombinedOutput()
				t.Log(string(out))
				if err == nil || !strings.Contains(string(out), arm.want) {
					t.Fatalf("mutant survived or wrong failure: %v", err)
				}
			})
		}
	}
}

func TestAppendScalarABI(t *testing.T) {
	source := filepath.Join(t.TempDir(), "Append.swift")
	if err := os.WriteFile(source, []byte(`import Foundation
@inline(never) public func path(_ u:inout URL,_ s:String,_ h:URL.DirectoryHint){u.append(path:s,directoryHint:h)}
@inline(never) public func component(_ u:inout URL,_ s:String,_ h:URL.DirectoryHint){u.append(component:s,directoryHint:h)}
`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, flag := range []string{"-emit-sil", "-emit-ir"} {
		out, err := exec.Command("swiftc", "-O", flag, source).CombinedOutput()
		if err != nil {
			t.Fatalf("append ABI %s: %v %s", flag, err, out)
		}
		for _, symbol := range []string{appendPathSymbol, appendComponentSymbol} {
			want := `declare swiftcc void @"` + symbol + `"(ptr noalias, ptr noalias, ptr, ptr, ptr swiftself)`
			if flag == "-emit-sil" {
				want = "@$" + strings.TrimPrefix(symbol, "$") + " : $@convention(method) <τ_0_0 where τ_0_0 : StringProtocol> (@in_guaranteed τ_0_0, @in_guaranteed URL.DirectoryHint, @inout URL) -> ()"
			}
			if !strings.Contains(string(out), want) {
				t.Fatalf("append ABI %s missing %s\n%s", flag, want, out)
			}
		}
		if flag == "-emit-ir" && !strings.Contains(string(out), `@swift_getWitnessTable(ptr nonnull @"$sSSSysMc", ptr nonnull @"$sSSN", ptr undef)`) {
			t.Fatal("String witness construction changed")
		}
	}
}

// checkScalarMethodSignatures checks the emitted six-method compatibility
// surface, including parameter names, receiver and return types.
func checkScalarMethodSignatures(t *testing.T, files map[string][]byte) {
	t.Helper()
	wantSource := `package foundation
func (v *URL) Append(a0 []*URLQueryItem) error {}
func (v *URL) AppendPath(path string, hint *URLDirectoryHint) error {}
func (v *URL) AppendComponent(component string, hint *URLDirectoryHint) error {}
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
			if !ok || fn.Recv == nil || (fn.Name.Name != "Append" && fn.Name.Name != "AppendPath" && fn.Name.Name != "AppendComponent" && fn.Name.Name != "Appending" && fn.Name.Name != "AppendingPath" && fn.Name.Name != "AppendingComponent") {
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
	t.Log("emitted six append/appending signatures preserved")
}
