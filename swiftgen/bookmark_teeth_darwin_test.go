//go:build darwin && arm64 && swiftgenmutation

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

func TestFoundationBookmarkWrite(t *testing.T) {
	parsed, err := swiftinterface.ParseModuleFile(foundationInterfacePath(t), "Foundation")
	if err != nil {
		t.Fatal(err)
	}
	var decls []swiftinterface.Decl
	for _, d := range parsed.Decls {
		d.Module = "Foundation"
		swiftinterface.Classify(&d, 0)
		if d.Kind == swiftinterface.KindStruct && (d.Name == "Data" || d.Name == "URL") || d.ParentType == "Data" || d.ParentType == "URL" && (d.Kind == swiftinterface.KindVar && foundationURLProperties[d.Name] || d.Kind == swiftinterface.KindFunc && d.Name == "writeBookmarkData" || d.Kind == swiftinterface.KindInit && len(d.Params) == 1 && d.Params[0].Label == "fileURLWithPath") {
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
		if b.bookmarkWrite {
			found = true
			if b.Symbol != "$s10Foundation3URLV17writeBookmarkData_2toyAA0E0V_ACtKFZ" {
				t.Fatalf("bookmark symbol: %s", b.Symbol)
			}
		}
	}
	if !found {
		for _, r := range result.Refused {
			if r.Name == "writeBookmarkData" {
				t.Fatalf("bookmark write refused: %+v", r)
			}
		}
		t.Fatal("bookmark declaration missing")
	}

	var original swiftinterface.Decl
	for _, d := range decls {
		if d.Name == "writeBookmarkData" {
			original = d
		}
	}
	context := staticContext{module: "Foundation", nominalModule: "Foundation", nominal: "URL", kind: swiftmangle.Struct}
	if b, why, ok := g.bindBookmarkWrite(&original, &context); !ok || why != "" || !b.bookmarkWrite {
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
		{"optional Data", func(d *swiftinterface.Decl, c *staticContext) { d.Params[0].Type = "Foundation.Data?" }},
		{"inout Data", func(d *swiftinterface.Decl, c *staticContext) { d.Params[0].InOut = true }},
		{"consuming Data", func(d *swiftinterface.Decl, c *staticContext) { d.Params[0].Ownership = "consuming" }},
		{"label", func(d *swiftinterface.Decl, c *staticContext) { d.Params[1].Label = "other" }},
		{"optional URL", func(d *swiftinterface.Decl, c *staticContext) { d.Params[1].Type = "Foundation.URL?" }},
		{"foreign module", func(d *swiftinterface.Decl, c *staticContext) { c.module = "Fixture" }},
		{"foreign nominal", func(d *swiftinterface.Decl, c *staticContext) { c.nominal = "URLComponents" }},
	} {
		t.Run(arm.name, func(t *testing.T) {
			d := original
			d.Params = append([]swiftinterface.Param(nil), original.Params...)
			c := context
			arm.change(&d, &c)
			if b, _, _ := g.bindBookmarkWrite(&d, &c); b.bookmarkWrite {
				t.Fatal("unmeasured shape admitted")
			}
		})
	}
	dir := writeTempPackage(t, result.Files)
	run := func() (string, error) {
		cmd := exec.Command("go", "test", "-timeout=900s", "-count=1", "-v", "-run", "^(TestURLBookmarkWrite|TestDifferential|ExampleHandle_URLWriteBookmarkData)$", ".")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	out, err := run()
	if err != nil || !strings.Contains(out, "--- PASS: TestURLBookmarkWrite") || !strings.Contains(out, "--- PASS: TestDifferential") || strings.Contains(out, "--- SKIP:") {
		t.Fatalf("bookmark native gates: %v\n%s", err, out)
	}
	t.Log(out)
	file := filepath.Join(dir, "foundation.gen.go")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, arm := range []struct{ name, old, new, want string }{
		{"autorelease pool omitted", "swiftruntime.WithAutoreleasePool", "(func(f func() error) error { return f() })", "bookmark error ownership leak:"},
		{"Swift error release omitted", "lib.runtime.ErrorRelease(result.Err)", "// intentionally omit Swift error release", "bookmark error ownership leak:"},
		{"copy cleanup omitted", "defer func() { _ = copy.Destroy() }()", "_ = copy // omitted owned Data cleanup", "bookmark Data cleanup:"},
		{"native call omitted", "result, err := planURLWriteBookmarkData.Execute(lib.symURLWriteBookmarkData, 0, 0, args)", "_ = args\nresult, err := swiftcall.Result{}, error(nil)", "bookmark file missing:"},
		{"empty Data instead of source", "copy, arg, err := lib.dataArgument(data)", "empty, err := lib.NewDataWithCount(0)\nif err != nil { return err }\ndefer empty.Close()\ncopy, arg, err := lib.dataArgument(empty)", "bookmark write outcome:"},
	} {
		t.Run(arm.name, func(t *testing.T) {
			if strings.Count(string(data), arm.old) != 1 {
				t.Fatalf("mutation anchor count=%d for %q", strings.Count(string(data), arm.old), arm.old)
			}
			changed := strings.Replace(string(data), arm.old, arm.new, 1)
			if err := os.WriteFile(file, []byte(changed), 0644); err != nil {
				t.Fatal(err)
			}
			out, err := run()
			if err == nil || !strings.Contains(out, arm.want) || !strings.Contains(out, "--- FAIL: TestURLBookmarkWrite") {
				t.Fatalf("bookmark mutant did not fail semantically: %v\n%s", err, out)
			}
		})
	}
	if err := os.WriteFile(file, data, 0644); err != nil {
		t.Fatal(err)
	}
}
