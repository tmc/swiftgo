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

func TestTemplateArrayLiteralABI(t *testing.T) {
	p := filepath.Join(t.TempDir(), "probe.swift")
	if e := os.WriteFile(p, []byte(`import Foundation
@inline(never) public func literal(_ a:String,_ b:String)->URL.Template.Value { URL.Template.Value(arrayLiteral:a,b) }
@inline(never) public func zero()->URL.Template.Value { let value:URL.Template.Value=[];return value }
extension URL.Template.Value { @_silgen_name("$s10Foundation3URLV8TemplateV5ValueV12arrayLiteralAGSSd_tcfC") init(nativeArray elements:[String]) }
@inline(never) public func explicit(_ elements:[String])->URL.Template.Value{URL.Template.Value(nativeArray:elements)}
`), 0600); e != nil {
		t.Fatal(e)
	}
	for _, arm := range []struct{ flag, want string }{{"-emit-sil", "(@owned Array<String>, @thin URL.Template.Value.Type) -> @out URL.Template.Value"}, {"-emit-ir", `declare swiftcc void @"` + templateArrayLiteralSymbol + `"(ptr noalias sret(%swift.opaque), ptr)`}} {
		out, e := exec.Command("swiftc", "-O", arm.flag, p).CombinedOutput()
		if e != nil || !strings.Contains(string(out), arm.want) || !strings.Contains(string(out), templateArrayLiteralSymbol) {
			t.Fatalf("array owned ABI %s: %v %s", arm.flag, e, out)
		}
	}
}
func TestTemplateArrayLiteral(t *testing.T) {
	g, ok := blockerGenerator(foundationInterface(t), "Foundation")
	if !ok {
		t.Fatal("no Foundation generator")
	}
	var ds []swiftinterface.Decl
	var target *swiftinterface.Decl
	for _, d := range g.Decls {
		if declIdentity(&d) == templateArrayLiteralIdentity {
			copy := d
			target = &copy
			t.Logf("actual declaration: %+v", d)
		}
		if d.Kind == swiftinterface.KindStruct && (d.Name == "URL" || d.Name == "Template" || d.Name == "Value") || d.ParentType == "URL.Template.Value" || d.ExtensionNominal == "URL.Template.Value" {
			ds = append(ds, d)
		}
	}
	if target == nil || !templateArrayLiteralDecl(target) {
		t.Fatal("exact declaration absent or guard refused")
	}
	for _, arm := range []struct {
		name   string
		change func(*swiftinterface.Decl)
	}{
		{"private", func(d *swiftinterface.Decl) { d.IsPublic = false }}, {"wrong module", func(d *swiftinterface.Decl) { d.Module = "Other" }}, {"unread generic", func(d *swiftinterface.Decl) { d.GenericParamsUnread = true }}, {"unread context", func(d *swiftinterface.Decl) { d.GenericContextUnread = true }}, {"generic", func(d *swiftinterface.Decl) { d.GenericParams = []swiftinterface.GenericParam{{Name: "S"}} }}, {"throws", func(d *swiftinterface.Decl) { d.IsThrows = true }}, {"async", func(d *swiftinterface.Decl) { d.IsAsync = true }}, {"static", func(d *swiftinterface.Decl) { d.IsStatic = true }}, {"failable", func(d *swiftinterface.Decl) { d.InitFailability = swiftinterface.FailableOptional }}, {"wrong type", func(d *swiftinterface.Decl) { d.Params[0].Type = "Swift.Int..." }}, {"borrowed", func(d *swiftinterface.Decl) { d.Params[0].Ownership = "__shared" }}, {"inout", func(d *swiftinterface.Decl) { d.Params[0].InOut = true }}, {"other conformance", func(d *swiftinterface.Decl) {
			d.ExtensionRawTarget = "Foundation.URL.Template.Value : Swift.ExpressibleByDictionaryLiteral"
		}}, {"wrong nominal", func(d *swiftinterface.Decl) { d.ExtensionNominal = "Other" }},
	} {
		t.Run("admission/"+arm.name, func(t *testing.T) {
			d := *target
			d.Params = append([]swiftinterface.Param(nil), target.Params...)
			arm.change(&d)
			if templateArrayLiteralDecl(&d) {
				t.Fatal("unmeasured declaration admitted")
			}
		})
	}
	g.Decls = ds
	r, e := g.Generate()
	if e != nil {
		t.Fatal(e)
	}
	checkTemplateArrayConstructorSignatures(t, r.Files)
	for _, receiver := range r.Receivers {
		if receiver.TypeName != "URL.Template.Value" {
			continue
		}
		found := false
		for _, in := range receiver.Initializers {
			if in.InitIdentity != templateArrayLiteralIdentity {
				continue
			}
			found = true
			if !in.Plan.IndirectResult || in.Plan.Self != swiftcall.SelfNone || len(in.Plan.Args) != 1 || in.Plan.Args[0].Reg != 0 || in.CallerDestroys[0] {
				t.Fatal("owned array initializer plan changed")
			}
		}
		if !found {
			t.Fatal("constructor binding absent")
		}
		base := receiver
		base.Initializers = append([]InitializerBinding(nil), receiver.Initializers[:len(receiver.Initializers)-1]...)
		before := len(base.Initializers)
		selected := g
		selected.Selection = &Selection{}
		selected.addTemplateArrayLiteral(&base)
		if len(base.Initializers) != before {
			t.Fatal("selection expanded")
		}
	}

	credit := 0
	for _, a := range r.Accepted {
		if a.Identity == templateArrayLiteralIdentity {
			credit++
			if len(a.Symbols) != 1 || a.Symbols[0] != templateArrayLiteralSymbol {
				t.Fatal("symbol mismatch")
			}
		}
	}
	if credit != 1 {
		t.Fatalf("exact acceptance%d", credit)
	}
	source, e := os.ReadFile("template_array_literal_gate_test.go.txt")
	if e != nil {
		t.Fatal(e)
	}
	r.Files["template_array_literal_test.go"] = source
	for name, data := range r.Files {
		src := string(data)
		start := strings.Index(src, "func (lib *Handle) NewURLTemplateValueArrayLiteral(")
		if start >= 0 {
			end := start + strings.Index(src[start:], "\n}")
			src = src[:start] + strings.Replace(src[start:end], "swiftstring.FromUTF8(", "arrayLiteralFromUTF8(", 1) + src[end:]
			r.Files[name] = []byte(src)
		}
	}
	dir := writeTempPackage(t, r.Files)
	cmd := exec.Command("go", "test", "-count=1", "-v", "-run", "^(TestTemplateArrayLiteralOracle|TestDifferential|ExampleHandle_NewURLTemplateValueArrayLiteral)$", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	out, e := cmd.CombinedOutput()
	t.Log(string(out))
	if e != nil || !strings.Contains(string(out), "--- PASS: TestTemplateArrayLiteralOracle") || !strings.Contains(string(out), "--- PASS: TestDifferential") || strings.Count(string(out), "--- PASS: TestTemplateArrayLiteralOracle/") < 22 || strings.Contains(string(out), "--- SKIP:") {
		t.Fatalf("native control: %v", e)
	}
	data, e := os.ReadFile(filepath.Join(dir, "foundation.gen.go"))
	if e != nil {
		t.Fatal(e)
	}
	for _, arm := range []struct{ name, old, new, want, run string }{
		{"drop elements", "values := make([]swiftstring.String, len(elements))", `elements=nil; values := make([]swiftstring.String, len(elements))`, "argument semantics plain:", ""},
		{"reverse elements", "values := make([]swiftstring.String, len(elements))", `elements=append([]string(nil),elements...);for i,j:=0,len(elements)-1;i<j;i,j=i+1,j-1{elements[i],elements[j]=elements[j],elements[i]}; values := make([]swiftstring.String, len(elements))`, "argument semantics order:", ""},
		{"skip refusal release", "if !consumed {", "if false && !consumed {", "owned array refusal cleanup", "/ownership/refusal"},
		{"release consumed array", "consumed = true", "consumed = false", "owned array success before Close", "/ownership/success"},
		{"leak prebuild Strings", "for _, s := range values {", "for _, s := range values[:0] {", "pre-build String cleanup", "/ownership/conversion"},
	} {
		t.Run("mutant/"+arm.name, func(t *testing.T) {
			src := string(data)
			start := strings.Index(src, "func (lib *Handle) NewURLTemplateValueArrayLiteral(")
			if start < 0 {
				t.Fatal("constructor absent")
			}
			end := start + strings.Index(src[start:], "\n}")
			if strings.Count(src[start:end], arm.old) != 1 {
				t.Fatal("mutation site ambiguous")
			}
			src = src[:start] + strings.Replace(src[start:end], arm.old, arm.new, 1) + src[end:]
			if e = os.WriteFile(filepath.Join(dir, "foundation.gen.go"), []byte(src), 0600); e != nil {
				t.Fatal(e)
			}
			cmd := exec.Command("go", "test", "-count=1", "-v", "-run", "^TestTemplateArrayLiteralOracle"+arm.run+"$", ".")
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
			out, e := cmd.CombinedOutput()
			t.Log(string(out))
			if e == nil || !strings.Contains(string(out), arm.want) {
				t.Fatalf("mutant missing named RED: %v", e)
			}
		})
	}
}

func checkTemplateArrayConstructorSignatures(t *testing.T, files map[string][]byte) {
	t.Helper()
	signatures := func(data []byte) map[string]string {
		fs := token.NewFileSet()
		f, e := parser.ParseFile(fs, "constructors.go", data, 0)
		if e != nil {
			t.Fatal(e)
		}
		m := map[string]string{}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Name.Name != "NewURLTemplateValue" && fn.Name.Name != "NewURLTemplateValueArrayLiteral" {
				continue
			}
			fn.Body = nil
			fn.Doc = nil
			var b bytes.Buffer
			if e = printer.Fprint(&b, fs, fn); e != nil {
				t.Fatal(e)
			}
			m[fn.Name.Name] = b.String()
		}
		return m
	}
	want := signatures([]byte(`package foundation
func (lib *Handle) NewURLTemplateValue(a0 string) (*URLTemplateValue,error){}
func (lib *Handle) NewURLTemplateValueArrayLiteral(elements []string) (*URLTemplateValue,error){}
`))
	got := map[string]string{}
	for _, data := range files {
		if !bytes.Contains(data, []byte("package foundation")) {
			continue
		}
		for k, v := range signatures(data) {
			got[k] = v
		}
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("constructor signature %s: got%s want%s", k, got[k], v)
		}
	}
}
