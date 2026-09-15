//go:build darwin && arm64 && swiftgenmutation

package swiftgen

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

func TestFoundationURLResourceTagNamesGeneration(t *testing.T) {
	parsed, err := swiftinterface.ParseModuleFile(foundationInterfacePath(t), "Foundation")
	if err != nil {
		t.Fatal(err)
	}
	var decls []swiftinterface.Decl
	for _, d := range parsed.Decls {
		d.Module = "Foundation"
		swiftinterface.Classify(&d, 0)
		nominal := strings.TrimPrefix(d.ParentType, "Foundation.")
		if d.Kind == swiftinterface.KindStruct && (d.Name == "URLResourceValues" || d.Name == "URL") ||
			(nominal == "URLResourceValues" && (d.Kind == swiftinterface.KindInit && len(d.Params) == 0 || d.Kind == swiftinterface.KindVar && d.Name == "tagNames")) {
			decls = append(decls, d)
		}
	}
	g := Generator{Module: "Foundation", Header: testHeader("Foundation"), MinimumMacOS: "26.0", Library: "/System/Library/Frameworks/Foundation.framework/Foundation", Decls: decls, Probe: resolveAll, ConformingReceivers: []string{"URLResourceValues"}}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	var generated []byte
	for name, data := range res.Files {
		if strings.HasSuffix(name, ".gen.go") {
			generated = data
		}
	}
	if len(generated) == 0 || !strings.Contains(string(generated), "SetTagNames") {
		t.Fatalf("tagNames route was not emitted")
	}
	res.Files["zz_tag_names_gate_test.go"] = []byte(tagNamesGate)
	dir := writeTagNamesPackage(t, res.Files)
	cmd := exec.Command("go", "test", "-timeout=900s", "-v", "-count=1", "-run", "^TestURLResourceTagNames$", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
	if out, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(out), "tag names complete") {
		t.Fatalf("generated package: %v\n%s", err, out)
	} else {
		t.Log(string(out))
	}
}

const tagNamesGate = `package foundation

import (
 "errors"
 "runtime"
 "testing"
 "github.com/ebitengine/purego"
 "github.com/tmc/swiftgo/swiftcall"
)

func TestURLResourceTagNames(t *testing.T) {
 requireImage(t)
 v, err := lib.NewURLResourceValues(); if err != nil { t.Fatal(err) }
 values := []string{"世界", "a\x00b", "heap-"+string(make([]byte, 128))}
 if err := v.SetTagNames(values); err != nil { t.Fatal(err) }
 got, err := v.TagNames(); if err != nil { t.Fatal(err) }
 if len(got) != len(values) { t.Fatalf("some length=%d want %d", len(got), len(values)) }
 for i := range values { if got[i] != values[i] { t.Errorf("some[%d]=%q want %q", i, got[i], values[i]) } }
 for _, s := range got { _ = s }
 if err := v.SetTagNames([]string{}); err != nil { t.Fatal(err) }
 got, err = v.TagNames(); if err != nil { t.Fatal(err) }
 if got == nil || len(got) != 0 { t.Fatalf("empty result=%v, want nonnil empty", got) }
 if err := v.SetTagNames(nil); err != nil { t.Fatal(err) }
 got, err = v.TagNames(); if err != nil { t.Fatal(err) }
 if got != nil { t.Fatalf("nil result=%v, want nil", got) }
 if err := v.Close(); err != nil { t.Fatal(err) }
 if _, err := v.TagNames(); !errors.Is(err, swiftcall.ErrClosed) { t.Fatalf("closed getter=%v", err) }
 if err := v.SetTagNames(nil); !errors.Is(err, swiftcall.ErrClosed) { t.Fatalf("closed setter=%v", err) }
 var nilV *URLResourceValues
 if _, err := nilV.TagNames(); !errors.Is(err, swiftcall.ErrClosed) { t.Fatalf("nil getter=%v", err) }
 if err := nilV.SetTagNames(nil); !errors.Is(err, swiftcall.ErrClosed) { t.Fatalf("nil setter=%v", err) }

 h2, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL); if err != nil { t.Fatal(err) }; defer purego.Dlclose(h2)
 type stats struct { blocks, padding uint32; size, max, allocated uint64 }
 var stat func(uintptr, *stats); purego.RegisterLibFunc(&stat, h2, "malloc_zone_statistics")
 live := func() int { runtime.GC(); var s stats; stat(0, &s); return int(s.blocks) }
 v, err = lib.NewURLResourceValues(); if err != nil { t.Fatal(err) }
 defer v.Close()
 cycle := func(n int) { for i:=0; i<n; i++ { if err:=v.SetTagNames(values); err!=nil {t.Fatal(err)}; x,err:=v.TagNames(); if err!=nil || len(x)!=len(values) {t.Fatalf("cycle: %v %v",x,err)}; if err:=v.SetTagNames(nil);err!=nil{t.Fatal(err)} } }
 cycle(50); before:=live(); cycle(1000); diff:=live()-before; t.Logf("tag-name ownership cycles=1000 malloc-zone delta=%d", diff); if diff>100 { t.Fatalf("tag-name ownership leak=%d", diff) }
 t.Log("tag names complete")
}
`

func writeTagNamesPackage(t *testing.T, files map[string][]byte) string {
	t.Helper()
	dir := t.TempDir()
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	mod := "module github.com/tmc/swiftgo/tagnamesgen\n\ngo 1.25\n\nrequire github.com/tmc/swiftgo v0.0.0\n\nreplace github.com/tmc/swiftgo => " + root + "\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(mod), 0600); err != nil {
		t.Fatal(err)
	}
	for name, data := range files {
		if filepath.Ext(name) != ".go" {
			continue
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("go", "mod", "tidy")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("prepare generated package: %v\n%s", err, out)
	}
	return dir
}

func TestFoundationURLResourceTagNamesAdmission(t *testing.T) {
	parsed, err := swiftinterface.ParseModuleFile(foundationInterfacePath(t), "Foundation")
	if err != nil {
		t.Fatal(err)
	}
	var decl swiftinterface.Decl
	for _, candidate := range parsed.Decls {
		candidate.Module = "Foundation"
		swiftinterface.Classify(&candidate, 0)
		if candidate.ParentType == "URLResourceValues" && candidate.Name == "tagNames" {
			decl = candidate
			break
		}
	}
	if decl.Name == "" {
		t.Fatal("tagNames declaration missing")
	}
	g := Generator{Module: "Foundation", Header: testHeader("Foundation"), MinimumMacOS: "26.0", Probe: func(string) error { return nil }}
	if _, ok := g.urlResourceTagNamesProperty(&decl); !ok {
		t.Fatal("control refused")
	}
	cases := []struct {
		name   string
		mutate func(*swiftinterface.Decl)
	}{
		{"wrong module", func(d *swiftinterface.Decl) { d.ManglingModule = "Other" }},
		{"wrong parent", func(d *swiftinterface.Decl) { d.ParentType = "URLComponents" }},
		{"wrong result", func(d *swiftinterface.Decl) { d.Results = []string{"[Swift.Int]?"} }},
		{"getter only", func(d *swiftinterface.Decl) { d.Accessors = []string{"get"} }},
		{"wrong name", func(d *swiftinterface.Decl) { d.Name = "allValues" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := decl
			tc.mutate(&d)
			if _, ok := g.urlResourceTagNamesProperty(&d); ok {
				t.Fatal("mutant admitted")
			}
		})
	}
	g.Probe = func(string) error { return os.ErrNotExist }
	if _, ok := g.urlResourceTagNamesProperty(&decl); ok {
		t.Fatal("unresolved symbols admitted")
	}
}
