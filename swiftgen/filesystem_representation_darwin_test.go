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

func TestFileSystemRepresentationABI(t *testing.T) {
	p := filepath.Join(t.TempDir(), "probe.swift")
	if e := os.WriteFile(p, []byte(`import Foundation
@inline(never) public func file(_ p:UnsafePointer<Int8>,_ d:Bool,_ base:URL?)->URL {URL(fileURLWithFileSystemRepresentation:p,isDirectory:d,relativeTo:base)}
`), 0600); e != nil {
		t.Fatal(e)
	}
	for _, a := range []struct{ flag, want string }{{"-emit-sil", "(UnsafePointer<Int8>, Bool, @in_guaranteed Optional<URL>, @thin URL.Type) -> @out URL"}, {"-emit-ir", `declare swiftcc void @"` + fileSystemRepresentationSymbol + `"(ptr noalias sret(%swift.opaque), ptr, i1, ptr noalias)`}} {
		out, e := exec.Command("swiftc", "-O", a.flag, p).CombinedOutput()
		if e != nil || !strings.Contains(string(out), a.want) {
			t.Fatalf("actual constructor ABI %s: %v %s", a.flag, e, out)
		}
	}
}
func TestFileSystemRepresentation(t *testing.T) {
	g, ok := blockerGenerator(foundationInterface(t), "Foundation")
	if !ok {
		t.Fatal("no generator")
	}
	var ds []swiftinterface.Decl
	var target *swiftinterface.Decl
	for _, d := range g.Decls {
		if declIdentity(&d) == fileSystemRepresentationIdentity {
			copy := d
			target = &copy
		}
		if d.Kind == swiftinterface.KindStruct && d.Name == "URL" || d.ParentType == "URL" && (d.Kind == swiftinterface.KindInit && (len(d.Params) == 1 && d.Params[0].Label == "fileURLWithPath" || declIdentity(&d) == fileSystemRepresentationIdentity) || d.Kind == swiftinterface.KindVar && (d.Name == "path" || d.Name == "absoluteString" || d.Name == "hasDirectoryPath")) {
			ds = append(ds, d)
		}
	}
	if target == nil || !fileSystemRepresentationDecl(target) {
		t.Fatal("actual exact declaration refused")
	}
	for _, arm := range []struct {
		name   string
		change func(*swiftinterface.Decl)
	}{
		{"private", func(d *swiftinterface.Decl) { d.IsPublic = false }}, {"unread generic", func(d *swiftinterface.Decl) { d.GenericParamsUnread = true }}, {"unread context", func(d *swiftinterface.Decl) { d.GenericContextUnread = true }}, {"throws", func(d *swiftinterface.Decl) { d.IsThrows = true }}, {"failable", func(d *swiftinterface.Decl) { d.InitFailability = swiftinterface.FailableOptional }}, {"pointer type", func(d *swiftinterface.Decl) { d.Params[0].Type = "Swift.UnsafePointer<Swift.UInt8>" }}, {"base ownership", func(d *swiftinterface.Decl) { d.Params[2].Ownership = "" }}, {"inout", func(d *swiftinterface.Decl) { d.Params[0].InOut = true }}, {"generic", func(d *swiftinterface.Decl) { d.GenericParams = []swiftinterface.GenericParam{{Name: "S"}} }},
	} {
		t.Run("admission/"+arm.name, func(t *testing.T) {
			d := *target
			d.Params = append([]swiftinterface.Param(nil), target.Params...)
			arm.change(&d)
			if fileSystemRepresentationDecl(&d) {
				t.Fatal("unmeasured shape admitted")
			}
		})
	}
	g.Decls = ds
	r, e := g.Generate()
	if e != nil {
		t.Fatal(e)
	}
	var name string
	for _, receiver := range r.Receivers {
		for _, in := range receiver.Initializers {
			if in.fileSystemRepresentation {
				name = in.GoName
				t.Logf("exact factory %s %+v", name, in)
			}
		}
	}
	if name == "" {
		t.Fatal("new constructor absent")
	}
	for _, receiver := range r.Receivers {
		if receiver.TypeName != "URL" {
			continue
		}
		base := receiver
		before := len(base.Initializers)
		g.Selection = &Selection{}
		g.addFileSystemRepresentation(&base)
		g.Selection = nil
		if len(base.Initializers) != before {
			t.Fatal("selection expanded")
		}
		base = receiver
		before = len(base.Initializers)
		g.ReceiverInitializers = map[string][]string{"URL": {"fileURLWithPath"}}
		g.addFileSystemRepresentation(&base)
		g.ReceiverInitializers = nil
		if len(base.Initializers) != before {
			t.Fatal("constructor selection expanded")
		}
	}
	credit := 0
	for _, a := range r.Accepted {
		if a.Identity == fileSystemRepresentationIdentity {
			credit++
			if len(a.Symbols) != 1 || a.Symbols[0] != fileSystemRepresentationSymbol {
				t.Fatal("exact symbol changed")
			}
		}
	}
	if credit != 1 {
		t.Fatalf("exact acceptance %d", credit)
	}
	checkFileSystemConstructorSignatures(t, r.Files, name)
	fixture, e := os.ReadFile("filesystem_representation_gate_test.go.txt")
	if e != nil {
		t.Fatal(e)
	}
	source := strings.ReplaceAll(string(fixture), "FACTORY", name)
	r.Files["filesystem_native_test.go"] = []byte(source)
	for file, data := range r.Files {
		src := string(data)
		start := strings.Index(src, "func (lib *Handle) "+name+"(")
		if start < 0 {
			continue
		}
		end := start + strings.Index(src[start:], "\n}")
		body := src[start:end]
		body = strings.Replace(body, "defer func() { _ = optional.Destroy() }()", "filesystemOptional = optional; defer func() { _ = optional.Destroy() }()", 1)
		body = strings.Replace(body, "_, err =", "filesystemResult = value; _, err =", 1)
		r.Files[file] = []byte(src[:start] + body + src[end:])
	}

	dir := writeTempPackage(t, r.Files)
	cmd := exec.Command("go", "test", "-count=1", "-v", "-run", "TestFileSystem|TestDifferential|ExampleHandle", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	out, e := cmd.CombinedOutput()
	t.Log(string(out))
	if e != nil || strings.Count(string(out), "--- PASS: TestFileSystemNative/") < 20 || !strings.Contains(string(out), "--- PASS: TestDifferential") || !strings.Contains(string(out), "--- PASS: ExampleHandle_") || strings.Contains(string(out), "--- SKIP:") {
		t.Fatalf("generated gate: %v", e)
	}
	data, e := os.ReadFile(filepath.Join(dir, "foundation.gen.go"))
	if e != nil {
		t.Fatal(e)
	}
	for _, arm := range []struct{ name, old, new, want string }{
		{"replace valid path", "buffer := append(append([]byte{}, path...), 0)", `buffer := append([]byte("/tmp/other-valid"), 0)`, "argument semantics absolute:"},
		{"flip directory", "if isDirectory {", "if !isDirectory {", "argument semantics absolute:"},
		{"Some to None", "lib.runtime.NewOptionalSome(base.value)", "lib.runtime.NewOptionalNone(typ)", "argument semantics relative base:"},
		{"skip Optional cleanup", "_ = optional.Destroy()", "_ = optional.Initialized()", "borrowed Optional cleanup"},
		{"skip result refusal cleanup", "value.Discard()", "_ = value.Initialized()", "uninitialized result refusal cleanup"},
	} {
		t.Run("mutant/"+arm.name, func(t *testing.T) {
			src := string(data)
			start := strings.Index(src, "func (lib *Handle) "+name+"(")
			end := start + strings.Index(src[start:], "\n}")
			if strings.Count(src[start:end], arm.old) != 1 {
				t.Fatalf("ambiguous site %q", arm.old)
			}
			src = src[:start] + strings.Replace(src[start:end], arm.old, arm.new, 1) + src[end:]
			if e := os.WriteFile(filepath.Join(dir, "foundation.gen.go"), []byte(src), 0600); e != nil {
				t.Fatal(e)
			}
			cmd := exec.Command("go", "test", "-count=1", "-v", "-run", "^TestFileSystem(Native|Guards)$", ".")
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
			out, e := cmd.CombinedOutput()
			t.Log(string(out))
			if e == nil || !strings.Contains(string(out), arm.want) {
				t.Fatalf("missing named semantic RED: %v", e)
			}
		})
	}
}

func checkFileSystemConstructorSignatures(t *testing.T, files map[string][]byte, name string) {
	t.Helper()
	set := token.NewFileSet()
	f, e := parser.ParseFile(set, "foundation.gen.go", files["foundation.gen.go"], 0)
	if e != nil {
		t.Fatal(e)
	}
	want := map[string]string{"NewURL": "func (lib *Handle) NewURL(a0 string) (*URL, error)", name: "func (lib *Handle) " + name + "(path []byte, isDirectory bool, base *URL) (*URL, error)"}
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
