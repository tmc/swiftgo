//go:build darwin && arm64

package swiftgen

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

func TestURLBookmarkResourceValuesABI(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "probe.swift")
	if err := os.WriteFile(src, []byte(`import Foundation
@inline(never) public func values(_ keys: Set<URLResourceKey>, _ data: Data) -> URLResourceValues? { URL.resourceValues(forKeys:keys,fromBookmarkData:data) }
`), 0644); err != nil {
		t.Fatal(err)
	}
	for _, arm := range []struct{ flag, want string }{
		{"-emit-sil", "(@guaranteed Set<URLResourceKey>, @guaranteed Data, @thin URL.Type) -> @out Optional<URLResourceValues>"},
		{"-emit-ir", `(ptr noalias sret(%swift.opaque), ptr, i64, i64)`},
	} {
		out, err := exec.Command("swiftc", "-O", arm.flag, src).CombinedOutput()
		if err != nil || !strings.Contains(string(out), bookmarkResourceValuesSymbol) || !strings.Contains(string(out), arm.want) {
			t.Fatalf("ABI %s: %v\n%s", arm.flag, err, out)
		}
	}
}

func TestURLBookmarkResourceValues(t *testing.T) {
	parsed, err := swiftinterface.ParseModuleFile(foundationInterfacePath(t), "Foundation")
	if err != nil {
		t.Fatal(err)
	}
	var decls []swiftinterface.Decl
	var original swiftinterface.Decl
	for _, d := range parsed.Decls {
		d.Module = "Foundation"
		swiftinterface.Classify(&d, 0)
		if d.Kind == swiftinterface.KindStruct && (d.Name == "Data" || d.Name == "URL" || d.Name == "URLResourceValues") || d.ParentType == "Data" || d.ParentType == "URLResourceValues" && (d.Kind == swiftinterface.KindInit && len(d.Params) == 0 || d.Kind == swiftinterface.KindVar && (d.Name == "fileSize" || d.Name == "name")) || d.ParentType == "URL" && (d.Kind == swiftinterface.KindVar && foundationURLProperties[d.Name] || d.Kind == swiftinterface.KindFunc && d.IsStatic && (d.Name == "resourceValues" || d.Name == "bookmarkData") || d.Kind == swiftinterface.KindInit && len(d.Params) == 1 && d.Params[0].Label == "fileURLWithPath") {
			decls = append(decls, d)
			if d.ParentType == "URL" && d.Name == "resourceValues" && d.IsStatic {
				original = d
				t.Logf("decl %+v", d)
			}
		}
	}
	probe, err := ProbeImage("/System/Library/Frameworks/Foundation.framework/Foundation")
	if err != nil {
		t.Fatal(err)
	}
	req, err := RequirementsFor("Foundation", "arm64e")
	if err != nil {
		t.Fatal(err)
	}
	g := &Generator{Module: "Foundation", Header: parsed.Header, MinimumMacOS: "26.0", Library: "/System/Library/Frameworks/Foundation.framework/Foundation", Decls: decls, Typealiases: parsed.Typealiases, Probe: probe, Require: &req, ConformingReceivers: []string{"URL"}}
	context := staticContext{module: "Foundation", nominalModule: "Foundation", nominal: "URL", kind: swiftmangle.Struct}
	if b, why, ok := g.bindBookmarkResourceValues(&original, &context); !ok || why != "" || !b.bookmarkResourceValues || b.Plan.Self != swiftcall.SelfNone {
		t.Fatalf("positive shape: %+v %v %s", b, ok, why)
	}
	for _, arm := range []struct {
		name   string
		change func(*swiftinterface.Decl)
	}{
		{"private", func(d *swiftinterface.Decl) { d.IsPublic = false }},
		{"throws", func(d *swiftinterface.Decl) { d.IsThrows = true }},
		{"instance", func(d *swiftinterface.Decl) { d.IsStatic = false }},
		{"nonoptional result", func(d *swiftinterface.Decl) { d.Results[0] = "Foundation.URLResourceValues" }},
		{"inout Data", func(d *swiftinterface.Decl) { d.Params[1].InOut = true }},
		{"consuming Data", func(d *swiftinterface.Decl) { d.Params[1].Ownership = "consuming" }},
	} {
		t.Run(arm.name, func(t *testing.T) {
			d := original
			d.Params = append([]swiftinterface.Param(nil), d.Params...)
			d.Results = append([]string(nil), d.Results...)
			arm.change(&d)
			if b, _, _ := g.bindBookmarkResourceValues(&d, &context); b.bookmarkResourceValues {
				t.Fatal("unmeasured shape admitted")
			}
		})
	}
	for _, arm := range []struct {
		name string
		drop func(swiftinterface.Decl) bool
	}{
		{"missing result wrapper", func(d swiftinterface.Decl) bool {
			return d.ParentType == "URLResourceValues" && d.Kind == swiftinterface.KindInit
		}},
		{"missing file URL constructor", func(d swiftinterface.Decl) bool { return d.ParentType == "URL" && d.Kind == swiftinterface.KindInit }},
	} {
		t.Run(arm.name, func(t *testing.T) {
			copyG := *g
			copyG.Decls = nil
			copyG.dataBindingDone = false
			copyG.dataBinding = nil
			for _, d := range g.Decls {
				if !arm.drop(d) {
					copyG.Decls = append(copyG.Decls, d)
				}
			}
			if b, _, _ := copyG.bindBookmarkResourceValues(&original, &context); b.bookmarkResourceValues {
				t.Fatal("missing dependency admitted")
			}
		})
	}
	g.Selection = &Selection{Module: "Foundation"}
	if b, _, _ := g.bindBookmarkResourceValues(&original, &context); b.bookmarkResourceValues {
		t.Fatal("selection escaped")
	}
	g.Selection = nil
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	credited := 0
	for _, a := range res.Accepted {
		if a.Identity == declIdentity(&original) {
			credited++
			if len(a.Symbols) != 1 || a.Symbols[0] != bookmarkResourceValuesSymbol {
				t.Fatalf("symbol credit: %+v", a)
			}
		}
	}
	if credited != 1 {
		t.Fatalf("acceptance count%d: %+v", credited, res.Refused)
	}
	run := func(files map[string][]byte, example bool) (string, error) {
		dir := writeTempDir(t, "bookmarkresourcevalues")
		for n, b := range files {
			if err := os.WriteFile(filepath.Join(dir, n), b, 0644); err != nil {
				t.Fatal(err)
			}
		}
		cmd := namedGoTestCommand(dir, "TestBookmarkResourceValuesOracle")
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
		out, e := runNamedGoTest(cmd, "TestBookmarkResourceValuesOracle")
		if e != nil || !example {
			return string(out), e
		}
		const name = "ExampleHandle_URLResourceValuesForKeysFromBookmarkData"
		cmd = namedGoTestCommand(dir, name)
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
		exampleOut, e := runNamedGoTest(cmd, name)
		return string(out) + string(exampleOut), e
	}
	out, err := run(res.Files, true)
	t.Log(out)
	if err != nil {
		t.Fatalf("native control: %v", err)
	}
	for _, arm := range []struct{ name, from, to, want string }{
		{"drop keys", "set, err := swifthashed.NewURLResourceKeySet(keys)", "set, err := swifthashed.NewURLResourceKeySet(nil)", "file-size"},
		{"leak Optional owner", "if err := optVal.Destroy(); err != nil {\n\t\tif dErr := value.Destroy();", "if err := error(nil); err != nil {\n\t\tif dErr := value.Destroy();", "ownership/payload"},
		{"leak Data copy", "defer func() { _ = dataArg1.Destroy() }()", "// omitted owned borrowed Data copy cleanup", "ownership/payload"},
		{"drop Data", "args = append(args, swiftcall.Arg{Lo: dataWords1[0], Hi: dataWords1[1], Kind: swiftcall.KindInt})", "_ = dataWords1\nargs = append(args, swiftcall.Arg{Kind: swiftcall.KindInt})", "valid"},
	} {
		t.Run(arm.name, func(t *testing.T) {
			files := map[string][]byte{}
			found := false
			for n, b := range res.Files {
				s := string(b)
				start := strings.Index(s, "func (lib *Handle) bookmarkResourceValues(")
				if start >= 0 {
					end := strings.Index(s[start:], "\n}") + start
					if end < start || strings.Count(s[start:end], arm.from) != 1 {
						t.Fatal("mutation site ambiguous")
					}
					s = s[:start] + strings.Replace(s[start:end], arm.from, arm.to, 1) + s[end:]
					found = true
				}
				files[n] = []byte(s)
			}
			if !found {
				t.Fatal("mutation never fired")
			}
			out, err := run(files, false)
			t.Log(out)
			if err == nil || !strings.Contains(out, arm.want) || !strings.Contains(out, "FAIL") {
				t.Fatalf("semantic mutant survived: %v", err)
			}
		})
	}
}
