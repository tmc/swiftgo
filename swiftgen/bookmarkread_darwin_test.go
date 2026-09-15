//go:build darwin && swiftgenmutation

package swiftgen

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

func TestFoundationBookmarkReadABI(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "write.swift")
	if err := os.WriteFile(source, []byte(`import Foundation
@inline(never) public func read(_ u: URL) throws -> Data { try URL.bookmarkData(withContentsOf: u) }
`), 0644); err != nil {
		t.Fatal(err)
	}
	for _, arm := range []struct{ flag, want string }{
		{"-emit-sil", "@convention(method) (@in_guaranteed URL, @thin URL.Type) -> (@owned Data, @error any Error)"},
		{"-emit-ir", `declare swiftcc { i64, i64 } @"$s10Foundation3URLV12bookmarkData14withContentsOfAA0D0VAC_tKFZ"(ptr noalias, ptr swiftself, ptr noalias swifterror`},
	} {
		out, err := exec.Command("swiftc", "-O", arm.flag, source).CombinedOutput()
		if err != nil || !strings.Contains(string(out), arm.want) {
			t.Fatalf("bookmark ABI %s: %v\n%s", arm.flag, err, out)
		}
	}
}

func TestFoundationBookmarkRead(t *testing.T) {
	parsed, err := swiftinterface.ParseModuleFile(foundationInterfacePath(t), "Foundation")
	if err != nil {
		t.Fatal(err)
	}
	var decls []swiftinterface.Decl
	for _, d := range parsed.Decls {
		d.Module = "Foundation"
		swiftinterface.Classify(&d, 0)
		if d.Kind == swiftinterface.KindStruct && (d.Name == "Data" || d.Name == "URL") || d.ParentType == "Data" || d.ParentType == "URL" && (d.Kind == swiftinterface.KindVar && foundationURLProperties[d.Name] || d.Kind == swiftinterface.KindFunc && d.Name == "bookmarkData" || d.Kind == swiftinterface.KindInit && len(d.Params) == 1 && d.Params[0].Label == "fileURLWithPath") {
			decls = append(decls, d)
		}
	}
	probe, err := ProbeImage("/System/Library/Frameworks/Foundation.framework/Foundation")
	if err != nil {
		t.Fatal(err)
	}
	g := &Generator{Module: "Foundation", Header: parsed.Header, MinimumMacOS: "26.0", Library: "/System/Library/Frameworks/Foundation.framework/Foundation", Decls: decls, Typealiases: parsed.Typealiases, Probe: probe, ConformingReceivers: []string{"URL"}}
	require, err := RequirementsFor("Foundation", "arm64e")
	if err != nil {
		t.Fatal(err)
	}
	g.Require = &require
	result, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, b := range result.Bound {
		if b.bookmarkRead {
			found = true
			if b.Symbol != "$s10Foundation3URLV12bookmarkData14withContentsOfAA0D0VAC_tKFZ" {
				t.Fatalf("bookmark symbol: %s", b.Symbol)
			}
		}
	}
	if !found {
		for _, r := range result.Refused {
			if r.Name == "bookmarkData" {
				t.Fatalf("bookmark write refused: %+v", r)
			}
		}
		t.Fatal("bookmark declaration missing")
	}

	var original swiftinterface.Decl
	for _, d := range decls {
		if d.Name == "bookmarkData" {
			original = d
		}
	}
	context := staticContext{module: "Foundation", nominalModule: "Foundation", nominal: "URL", kind: swiftmangle.Struct}
	if b, why, ok := g.bindBookmarkRead(&original, &context); !ok || why != "" || !b.bookmarkRead {
		t.Fatalf("positive admission: %v %s", ok, why)
	}
	for _, arm := range []struct {
		name   string
		change func(*swiftinterface.Decl, *staticContext)
	}{
		{"other name", func(d *swiftinterface.Decl, c *staticContext) { d.Name = "other" }},
		{"nonthrowing", func(d *swiftinterface.Decl, c *staticContext) { d.IsThrows = false }},
		{"instance", func(d *swiftinterface.Decl, c *staticContext) { d.IsStatic = false }},
		{"async", func(d *swiftinterface.Decl, c *staticContext) { d.IsAsync = true }},
		{"frozen", func(d *swiftinterface.Decl, c *staticContext) { d.ParentFrozen = true }},
		{"generic", func(d *swiftinterface.Decl, c *staticContext) { d.ParentGeneric = true }},
		{"optional URL", func(d *swiftinterface.Decl, c *staticContext) { d.Params[0].Type = "Foundation.URL?" }},
		{"inout URL", func(d *swiftinterface.Decl, c *staticContext) { d.Params[0].InOut = true }},
		{"consuming URL", func(d *swiftinterface.Decl, c *staticContext) { d.Params[0].Ownership = "consuming" }},
		{"label", func(d *swiftinterface.Decl, c *staticContext) { d.Params[0].Label = "other" }},
		{"wrong result", func(d *swiftinterface.Decl, c *staticContext) { d.Results = []string{"Swift.Int"} }},
		{"foreign module", func(d *swiftinterface.Decl, c *staticContext) { c.module = "Fixture" }},
		{"foreign nominal", func(d *swiftinterface.Decl, c *staticContext) { c.nominal = "URLComponents" }},
	} {
		t.Run(arm.name, func(t *testing.T) {
			d := original
			d.Params = append([]swiftinterface.Param(nil), original.Params...)
			c := context
			arm.change(&d, &c)
			if b, _, _ := g.bindBookmarkRead(&d, &c); b.bookmarkRead {
				t.Fatal("unmeasured shape admitted")
			}
		})
	}
	dir := writeTempPackage(t, result.Files)
	run := func() (string, error) {
		cmd := exec.Command("go", "test", "-timeout=900s", "-count=1", "-v", "-run", "^(TestURLBookmarkRead|TestDifferential|ExampleHandle_URLBookmarkDataWithContentsOf)$", ".")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	out, err := run()
	if err != nil || !strings.Contains(out, "--- PASS: TestURLBookmarkRead") || !strings.Contains(out, "--- PASS: TestDifferential") || strings.Contains(out, "--- SKIP:") {
		t.Fatalf("bookmark native gates: %v\n%s", err, out)
	}
	t.Log(out)
	file := filepath.Join(dir, "foundation.gen.go")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, arm := range []struct{ name, old, new, want string }{
		{"missing autorelease pool", "swiftruntime.WithAutoreleasePool", "withoutBookmarkPool", "bookmark ownership leak"},
		{"missing second result word", "[2]uintptr{result.R1, result.R2}", "[2]uintptr{result.R1, 0}", "bookmark result bytes differ"},
		{"missing result ownership", "value.SetInitialized()", "// omitted initialization", "bookmark ownership leak"},
		{"missing error release", "lib.runtime.ErrorRelease(result.Err)", "_ = result.Err", "bookmark ownership leak"},
	} {
		t.Run(arm.name, func(t *testing.T) {
			source := string(data)
			at := strings.Index(source, "func (lib *Handle) URLBookmarkDataWithContentsOf(")
			private := strings.Index(source[at:], "func (lib *Handle) readBookmarkData(") + at
			end := strings.Index(source[private:], "\n}\n") + private + 3
			body := source[at:end]
			if strings.Count(body, arm.old) != 1 {
				t.Fatalf("mutation anchor count=%d for %q", strings.Count(body, arm.old), arm.old)
			}
			changed := source[:at] + strings.Replace(body, arm.old, arm.new, 1) + source[end:]
			if err := os.WriteFile(file, []byte(changed), 0644); err != nil {
				t.Fatal(err)
			}
			out, err := run()
			if err == nil || !strings.Contains(out, arm.want) || !strings.Contains(out, "--- FAIL: TestURLBookmarkRead") || strings.Contains(out, "panic:") {
				t.Fatalf("bookmark mutant did not fail semantically: %v\n%s", err, out)
			}
			t.Log(out)
		})
	}
	if err := os.WriteFile(file, data, 0644); err != nil {
		t.Fatal(err)
	}
}
