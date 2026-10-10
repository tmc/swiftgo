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

func TestBookmarkCreation(t *testing.T) {
	parsed, err := swiftinterface.ParseModuleFile(foundationInterfacePath(t), "Foundation")
	if err != nil {
		t.Fatal(err)
	}
	var decls []swiftinterface.Decl
	for _, d := range parsed.Decls {
		d.Module = "Foundation"
		swiftinterface.Classify(&d, 0)
		if d.Kind == swiftinterface.KindStruct && (d.Name == "URL" || d.Name == "Data") || d.ParentType == "Data" || d.ParentType == "URL" && (d.Kind == swiftinterface.KindVar && foundationURLProperties[d.Name] || d.Kind == swiftinterface.KindFunc && (d.Name == "bookmarkData" || d.Name == "writeBookmarkData") || d.Kind == swiftinterface.KindInit && len(d.Params) == 1 && d.Params[0].Label == "fileURLWithPath") {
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
		for _, m := range r.Methods {
			if m.bookmarkCreation {
				name = m.GoName
				t.Logf("identity admitted: %s symbol=%s", m.GoName, m.Symbol)
			}
		}
	}
	if name == "" {
		for _, r := range result.Refused {
			if r.Name == "bookmarkData" {
				t.Logf("refused: %+v", r)
			}
		}
		t.Fatal("bookmark creation missing")
	}

	var original swiftinterface.Decl
	for _, d := range decls {
		if d.Name == "bookmarkData" && len(d.Params) == 3 {
			original = d
		}
	}
	const identity = "Foundation.URL.bookmarkData:options=Foundation.URL.BookmarkCreationOptions#false:includingResourceValuesForKeys=Swift.Set<Foundation.URLResourceKey>?#false:relativeTo=Foundation.URL?#false->Foundation.Data"
	if got := declIdentity(&original); got != identity {
		t.Fatalf("identity: %s", got)
	}
	gr := &receiverGroup{name: "URL"}
	for i := range decls {
		if decls[i].ParentType == "URL" && decls[i].Kind == swiftinterface.KindInit {
			gr.inits = append(gr.inits, &decls[i])
		}
	}
	for _, arm := range []struct {
		name   string
		change func(*swiftinterface.Decl)
	}{
		{"generic unread", func(d *swiftinterface.Decl) { d.GenericParamsUnread = true }},
		{"generic context unread", func(d *swiftinterface.Decl) { d.GenericContextUnread = true }},
		{"generic", func(d *swiftinterface.Decl) { d.GenericParams = []swiftinterface.GenericParam{{}} }},
		{"async", func(d *swiftinterface.Decl) { d.IsAsync = true }},
		{"static", func(d *swiftinterface.Decl) { d.IsStatic = true }},
		{"mutating", func(d *swiftinterface.Decl) { d.IsMutating = true }},
		{"nonthrowing", func(d *swiftinterface.Decl) { d.IsThrows = false }},
		{"wrong result", func(d *swiftinterface.Decl) { d.Results = []string{"Foundation.URL"} }},
		{"wrong options", func(d *swiftinterface.Decl) { d.Params[0].Type = "Swift.UInt" }},
		{"nonoptional keys", func(d *swiftinterface.Decl) { d.Params[1].Type = urlResourceKeySet }},
		{"nonoptional base", func(d *swiftinterface.Decl) { d.Params[2].Type = "Foundation.URL" }},
		{"consuming base", func(d *swiftinterface.Decl) { d.Params[2].Ownership = "consuming" }},
		{"wrong label", func(d *swiftinterface.Decl) { d.Params[0].Label = "wrong" }},
	} {
		t.Run("admission/"+arm.name, func(t *testing.T) {
			d := original
			d.Params = append([]swiftinterface.Param(nil), original.Params...)
			arm.change(&d)
			if _, ok := g.bookmarkCreationBinding(&d, gr, name); ok {
				t.Fatal("unmeasured shape admitted")
			}
		})
	}
	dir := writeTempPackage(t, result.Files)
	run := func() (string, error) {
		cmd := exec.Command("go", "test", "-count=1", "-v", "-run", "^(TestBookmarkCreationNative|ExampleURL_BookmarkData)$", ".")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	out, err := run()
	t.Log(out)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "foundation.gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, arm := range []struct{ name, old, new string }{
		{"options", "swiftcall.Int(uintptr(options))", "swiftcall.Int(0)"},
		{"keys", "NewOptionalURLResourceKeySet(keys)", "NewOptionalURLResourceKeySet(nil)"},
		{"base", "NewOptionalSome(base.value)", "NewOptionalNone(typ)"},
	} {
		t.Run(arm.name, func(t *testing.T) {
			s := strings.Replace(string(data), arm.old, arm.new, 1)
			if s == string(data) {
				t.Fatal("mutation missing")
			}
			if err := os.WriteFile(filepath.Join(dir, "foundation.gen.go"), []byte(s), 0600); err != nil {
				t.Fatal(err)
			}
			out, err := run()
			t.Log(out)
			if err == nil || !strings.Contains(out, "argument semantics all:") {
				t.Fatalf("mutation survived or failed for wrong cause: %v", err)
			}
		})
	}
}

func TestBookmarkCreationABI(t *testing.T) {
	source := filepath.Join(t.TempDir(), "creation.swift")
	if err := os.WriteFile(source, []byte(`import Foundation
@inline(never) public func create(_ u: URL,_ options: URL.BookmarkCreationOptions,_ keys: Set<URLResourceKey>?,_ base: URL?) throws -> Data {try u.bookmarkData(options:options,includingResourceValuesForKeys:keys,relativeTo:base)}
`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, arm := range []struct{ flag, want string }{
		{"-emit-sil", "@convention(method) (NSURL.BookmarkCreationOptions, @guaranteed Optional<Set<URLResourceKey>>, @in_guaranteed Optional<URL>, @in_guaranteed URL) -> (@owned Data, @error any Error)"},
		{"-emit-ir", `declare swiftcc { i64, i64 } @"` + bookmarkCreationSymbol + `"(i64, i64, ptr noalias, ptr noalias swiftself, ptr noalias swifterror`},
	} {
		out, err := exec.Command("swiftc", "-O", arm.flag, source).CombinedOutput()
		if err != nil || !strings.Contains(string(out), arm.want) {
			t.Fatalf("creation ABI %s: %v\n%s", arm.flag, err, out)
		}
	}
}
