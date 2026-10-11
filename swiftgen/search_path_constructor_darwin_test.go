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

func TestSearchPath(t *testing.T) {
	g, ok := blockerGenerator(foundationInterface(t), "Foundation")
	if !ok {
		t.Fatal("no generator")
	}
	var ds []swiftinterface.Decl
	found := false
	for _, d := range g.Decls {
		if declIdentity(&d) == searchPathIdentity {
			t.Logf("actual declaration %+v", d)
			if !searchPathDecl(&d) {
				t.Fatal("exact declaration guard refused")
			}
			for _, arm := range []struct {
				name   string
				change func(*swiftinterface.Decl)
			}{
				{"private", func(d *swiftinterface.Decl) { d.IsPublic = false }}, {"nonthrowing", func(d *swiftinterface.Decl) { d.IsThrows = false }}, {"borrowed optional", func(d *swiftinterface.Decl) { d.Params[2].Ownership = "__shared" }}, {"directory type", func(d *swiftinterface.Decl) { d.Params[0].Type = "Swift.UInt" }}, {"domain type", func(d *swiftinterface.Decl) { d.Params[1].Type = "Swift.UInt" }}, {"generic", func(d *swiftinterface.Decl) { d.GenericParams = []swiftinterface.GenericParam{{Name: "S"}} }}, {"unread generic", func(d *swiftinterface.Decl) { d.GenericParamsUnread = true }}, {"unread context", func(d *swiftinterface.Decl) { d.GenericContextUnread = true }}, {"failable", func(d *swiftinterface.Decl) { d.InitFailability = swiftinterface.FailableOptional }}, {"inout", func(d *swiftinterface.Decl) { d.Params[2].InOut = true }},
			} {
				t.Run("admission/"+arm.name, func(t *testing.T) {
					copy := d
					copy.Params = append([]swiftinterface.Param(nil), d.Params...)
					arm.change(&copy)
					if searchPathDecl(&copy) {
						t.Fatal("unmeasured shape admitted")
					}
				})
			}
			ds = append(ds, d)
			found = true
			continue
		}
		if d.Kind == swiftinterface.KindStruct && d.Name == "URL" || d.ParentType == "URL" && (d.Kind == swiftinterface.KindInit && len(d.Params) == 1 && d.Params[0].Label == "fileURLWithPath" || d.Kind == swiftinterface.KindVar && (d.Name == "path" || d.Name == "absoluteString" || d.Name == "hasDirectoryPath")) {
			ds = append(ds, d)
		}
	}
	if !found {
		t.Fatal("target SDK row missing")
	}
	g.Decls = ds
	r, e := g.Generate()
	if e != nil {
		t.Fatal(e)
	}
	var name string
	for _, receiver := range r.Receivers {
		for _, in := range receiver.Initializers {
			if in.searchPath {
				name = in.GoName
			}
		}
	}
	if name == "" {
		t.Fatal("new constructor absent")
	}

	sample := string(r.Files["foundation.gen_test.go"])
	if !strings.Contains(sample, name+"(") || !strings.Contains(sample, "appropriateFor: nil, create: false") || !strings.Contains(sample, "try ") {
		t.Fatal("actual generated throwing constructor sample absent")
	}
	credit := 0
	for _, a := range r.Accepted {
		if a.Identity == searchPathIdentity {
			credit++
			if len(a.Symbols) != 1 || a.Symbols[0] != searchPathSymbol {
				t.Fatal("exact accepted symbol")
			}
		}
	}
	if credit != 1 {
		t.Fatalf("exact identity count%d", credit)
	}
	for _, receiver := range r.Receivers {
		if receiver.TypeName != "URL" {
			continue
		}
		before := len(receiver.Initializers)
		copy := receiver
		g.Selection = &Selection{}
		g.addSearchPath(&copy)
		g.Selection = nil
		if len(copy.Initializers) != before {
			t.Fatal("Selection expanded")
		}
		copy = receiver
		g.ReceiverInitializers = map[string][]string{"URL": {"fileURLWithPath"}}
		g.addSearchPath(&copy)
		g.ReceiverInitializers = nil
		if len(copy.Initializers) != before {
			t.Fatal("constructor selection expanded")
		}
	}
	checkSearchConstructorSignatures(t, r.Files, name)
	fixture, e := os.ReadFile("search_path_gate_test.go.txt")
	if e != nil {
		t.Fatal(e)
	}
	r.Files["search_native_test.go"] = []byte(strings.ReplaceAll(string(fixture), "FACTORY", name))
	for file, data := range r.Files {
		src := string(data)
		start := strings.Index(src, "func (lib *Handle) "+name+"(")
		if start < 0 {
			continue
		}
		end := start + strings.Index(src[start:], "\n}")
		body := src[start:end]
		body = strings.Replace(body, "consumed := false", "searchOptional = optional; consumed := false", 1)
		body = strings.Replace(body, "creation := uintptr(0)", "searchResult = value; creation := uintptr(0)", 1)
		body = strings.Replace(body, "lib.runtime.ErrorRelease(result.Err)", "if !searchSkipErrorRelease { lib.runtime.ErrorRelease(result.Err) }", 1)
		r.Files[file] = []byte(src[:start] + body + src[end:])
	}
	dir := writeTempPackage(t, r.Files)
	for _, raw := range []string{""} {
		cmd := exec.Command("go", "test", "-count=1", "-v", "-run", "TestSearch|TestDifferential|ExampleHandle", ".")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0", "SEARCH_RAW="+raw)
		out, e := cmd.CombinedOutput()
		t.Log(string(out))
		if e != nil || strings.Contains(string(out), "SKIP") || !strings.Contains(string(out), "--- PASS: TestSearchNative") || strings.Count(string(out), "--- PASS: TestSearchNative/") < 20 || !strings.Contains(string(out), "--- PASS: TestDifferential") || !strings.Contains(string(out), "--- PASS: ExampleHandle_") {
			t.Fatalf("native prerequisite raw%q: %v", raw, e)
		}
	}
	data, e := os.ReadFile(filepath.Join(dir, "foundation.gen.go"))
	if e != nil {
		t.Fatal(e)
	}
	for _, arm := range []struct {
		name, old, new, want string
		survives             bool
	}{
		{"directory valid replacement", "uintptr(directory)", "uintptr(13)", "argument semantics path", false},
		{"domain valid replacement", "uintptr(domain)", "func() uintptr { if domain==0 {return 0};return 2 }()", "argument semantics path", false},
		{"base Some to None survivor", "lib.runtime.NewOptionalSome(base.value)", "lib.runtime.NewOptionalNone(typ)", "", true},
		{"create drop survivor", "creation = 1", "creation = 0", "", true},
		{"consumed optional cleanup", "optional.Discard()", "_ = optional.Initialized()", "consumed Optional buffer cleanup", false},
		{"precall optional cleanup", "_ = optional.Destroy()", "_ = optional.Initialized()", "precall Optional cleanup", false},
		{"result refusal cleanup", "value.Discard()", "_ = value.Initialized()", "uninitialized result refusal cleanup", false},
		{"owned SwiftError release", "lib.runtime.ErrorRelease(result.Err)", "_ = result.Err", "measurement cannot see a leak", false},
	} {
		t.Run("mutant/"+arm.name, func(t *testing.T) {
			src := string(data)
			start := strings.Index(src, "func (lib *Handle) "+name+"(")
			end := start + strings.Index(src[start:], "\n}")
			body := src[start:end]
			if strings.Count(body, arm.old) < 1 {
				t.Fatal("mutation site missing")
			}
			body = strings.ReplaceAll(body, arm.old, arm.new)
			src = src[:start] + body + src[end:]
			if e := os.WriteFile(filepath.Join(dir, "foundation.gen.go"), []byte(src), 0600); e != nil {
				t.Fatal(e)
			}
			pattern := "^TestSearch(Native|Guards)$"
			if arm.name == "owned SwiftError release" {
				pattern = "^TestSearchBalance$"
			}
			if arm.survives {
				pattern = "^TestSearchNative$"
			}
			cmd := exec.Command("go", "test", "-count=1", "-v", "-run", pattern, ".")
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
			out, e := cmd.CombinedOutput()
			t.Log(string(out))
			if arm.survives {
				if e != nil {
					t.Fatalf("expected semantic survivor: %v", e)
				}
				t.Log("SURVIVED: no safe Foundation outcome distinguishes this parameter in this corpus")
			} else if e == nil || !strings.Contains(string(out), arm.want) {
				t.Fatalf("missing named RED %s: %v", arm.want, e)
			}
		})
	}

}

func TestSearchPathABI(t *testing.T) {
	p := filepath.Join(t.TempDir(), "probe.swift")
	source := `import Foundation
@inline(never) public func search(_ directory:FileManager.SearchPathDirectory,_ domain:FileManager.SearchPathDomainMask,_ base:URL?,_ create:Bool)throws->URL{try URL(for:directory,in:domain,appropriateFor:base,create:create)}
`
	if e := os.WriteFile(p, []byte(source), 0600); e != nil {
		t.Fatal(e)
	}
	for _, arm := range []struct{ flag, want string }{{"-emit-sil", "(FileManager.SearchPathDirectory, FileManager.SearchPathDomainMask, @in Optional<URL>, Bool, @thin URL.Type) -> (@out URL, @error any Error)"}, {"-emit-ir", `declare swiftcc void @"` + searchPathSymbol + `"(ptr noalias sret(%swift.opaque), i64, i64, ptr noalias, i1, ptr swiftself, ptr noalias swifterror captures(none) dereferenceable(8))`}} {
		out, e := exec.Command("swiftc", "-O", arm.flag, p).CombinedOutput()
		if e != nil || !strings.Contains(string(out), arm.want) {
			t.Fatalf("actual constructor ABI %s: %v %s", arm.flag, e, out)
		}
	}
}

func checkSearchConstructorSignatures(t *testing.T, files map[string][]byte, name string) {
	t.Helper()
	set := token.NewFileSet()
	f, e := parser.ParseFile(set, "foundation.gen.go", files["foundation.gen.go"], 0)
	if e != nil {
		t.Fatal(e)
	}
	want := map[string]string{"NewURL": "func (lib *Handle) NewURL(a0 string) (*URL, error)", name: "func (lib *Handle) " + name + "(directory, domain uint64, base *URL, create bool) (*URL, error)"}
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		expected, ok := want[fn.Name.Name]
		if !ok {
			continue
		}
		fn.Body = nil
		fn.Doc = nil
		var b bytes.Buffer
		if e := printer.Fprint(&b, set, fn); e != nil {
			t.Fatal(e)
		}
		if b.String() != expected {
			t.Fatalf("actual constructor signature %s want%s", b.String(), expected)
		}
		delete(want, fn.Name.Name)
	}
	if len(want) != 0 {
		t.Fatalf("missing emitted constructor signatures %v", want)
	}
}
