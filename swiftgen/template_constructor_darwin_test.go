//go:build darwin && arm64

package swiftgen

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

func TestURLTemplateConstructor(t *testing.T) {
	g, ok := blockerGenerator(foundationInterface(t), "Foundation")
	if !ok {
		t.Fatal("Foundation unavailable")
	}
	var ds []swiftinterface.Decl
	for _, d := range g.Decls {
		if d.Kind == swiftinterface.KindStruct && (d.Name == "URL" || d.Name == "Template") || declIdentity(&d) == templateConstructorIdentity || strings.Contains(declIdentity(&d), "URL.Template.description") {
			t.Logf("actual %s %+v", declIdentity(&d), d)
			ds = append(ds, d)
		}
	}
	g.Decls = ds
	if _, ok := g.foundationTemplateBinding(); !ok {
		t.Fatal("live narrow binding refused")
	}
	for _, arm := range []struct {
		name   string
		match  func(*swiftinterface.Decl) bool
		change func(*swiftinterface.Decl)
	}{
		{"constructor borrowed", templateConstructorDecl, func(d *swiftinterface.Decl) { d.Params[0].Ownership = "__shared" }},
		{"constructor inout", templateConstructorDecl, func(d *swiftinterface.Decl) { d.Params[0].InOut = true }},
		{"constructor generic", templateConstructorDecl, func(d *swiftinterface.Decl) { d.GenericParamsUnread = true }},
		{"constructor throws", templateConstructorDecl, func(d *swiftinterface.Decl) { d.IsThrows = true }},
		{"nominal frozen", func(d *swiftinterface.Decl) bool { return d.Name == "Template" }, func(d *swiftinterface.Decl) { d.Attributes = append(d.Attributes, "@frozen") }},
		{"description generic", func(d *swiftinterface.Decl) bool { return d.Name == "description" }, func(d *swiftinterface.Decl) { d.GenericContextUnread = true }},
		{"description foreign module", func(d *swiftinterface.Decl) bool { return d.Name == "description" }, func(d *swiftinterface.Decl) { d.ExtensionModule = "Other" }},
		{"description setter", func(d *swiftinterface.Decl) bool { return d.Name == "description" }, func(d *swiftinterface.Decl) { d.Accessors = append(d.Accessors, "set") }},
	} {
		t.Run("admission/"+arm.name, func(t *testing.T) {
			copy := g
			copy.Decls = append([]swiftinterface.Decl(nil), ds...)
			fired := 0
			for i := range copy.Decls {
				d := &copy.Decls[i]
				d.Params = append([]swiftinterface.Param(nil), d.Params...)
				d.Attributes = append([]string(nil), d.Attributes...)
				d.Accessors = append([]string(nil), d.Accessors...)
				if arm.match(d) {
					arm.change(d)
					fired++
				}
			}
			if fired != 1 {
				t.Fatalf("mutation fired%d", fired)
			}
			if _, ok := copy.foundationTemplateBinding(); ok {
				t.Fatal("malformed binding admitted")
			}
		})
	}
	t.Run("admission/selection", func(t *testing.T) {
		copy := g
		copy.Selection = &Selection{}
		if _, ok := copy.foundationTemplateBinding(); ok {
			t.Fatal("selection expanded")
		}
	})
	t.Run("admission/unavailable", func(t *testing.T) {
		copy := g
		copy.MinimumMacOS = "25.0"
		if _, ok := copy.foundationTemplateBinding(); ok {
			t.Fatal("unavailable binding admitted")
		}
	})
	for _, symbol := range []string{templateConstructorSymbol, "$s10Foundation3URLV8TemplateVMa", "$s10Foundation3URLV8TemplateV11descriptionSSvg"} {
		t.Run("admission/probe/"+symbol, func(t *testing.T) {
			copy := g
			copy.Probe = func(s string) error {
				if s == symbol {
					return fmt.Errorf("missing symbol")
				}
				return g.Probe(s)
			}
			if _, ok := copy.foundationTemplateBinding(); ok {
				t.Fatal("missing symbol admitted")
			}
		})
	}

	t.Run("admission/malformed duplicate accounting", func(t *testing.T) {
		receiver, ok := g.foundationTemplateBinding()
		if !ok {
			t.Fatal("live receiver absent")
		}
		for _, d := range ds {
			if !templateDescriptionDecl(&d) {
				continue
			}
			d.GenericContextUnread = true
			if receiverDeclAccepted(receiver, &d) || len(receiverDeclSymbols(receiver, &d)) != 0 {
				t.Fatal("malformed duplicate borrowed getter credit")
			}
		}
	})
	g.VerifySamples = &VerifySamples{Module: "Foundation", Bindings: []BindingSample{{Identity: templateConstructorIdentity, Source: "fresh live compiler and Template constructor prerequisite", StringRows: [][]string{{""}, {"plain"}, {"https://fresh.invalid/{name}"}, {"{{x}}"}, {"日本語/🦀/{値}"}, {"nul\x00tail"}}}}}
	r, e := g.Generate()
	if e != nil {
		t.Fatal(e)
	}
	found := false
	for _, receiver := range r.Receivers {
		if receiver.GoName == "URLTemplate" {
			found = true
		}
	}
	if !found {
		t.Fatalf("Template receiver absent: %+v", r.Refused)
	}
	dir := os.Getenv("TEMPLATE_EMIT_DIR")
	if dir == "" {
		dir = t.TempDir()
	}
	if e = os.MkdirAll(dir, 0755); e != nil {
		t.Fatal(e)
	}
	root, e := filepath.Abs("..")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(dir, "go.mod"), []byte(fmt.Sprintf("module templateemitted\n\ngo 1.25.0\nrequire github.com/tmc/swiftgo v0.0.0\nreplace github.com/tmc/swiftgo => %s\n", root)), 0600); e != nil {
		t.Fatal(e)
	}
	for name, data := range r.Files {
		data = []byte(strings.ReplaceAll(string(data), "input, err := swiftstring.FromUTF8(a0)", "input, err := templateFromUTF8(a0)"))
		data = []byte(strings.ReplaceAll(string(data), "text, err := ret.GoString()", "templateWatchGetter(ret)\ntext, err := ret.GoString()"))
		if e = os.WriteFile(filepath.Join(dir, name), data, 0600); e != nil {
			t.Fatal(e)
		}
	}
	fixture, e := os.ReadFile("template_constructor_gate_test.go.txt")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(dir, "template_constructor_test.go"), fixture, 0600); e != nil {
		t.Fatal(e)
	}
	cmd := exec.Command("go", "test", "-mod=mod", "-count=1", "-v", "-timeout", "10m", "-run", "^(TestTemplateConstructorOracle|TestTemplateConstructorOwnership|TestTemplateConstructorGetterOwnership|TestDifferential|ExampleHandle_NewURLTemplate)$", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
	out, e := cmd.CombinedOutput()
	t.Log(string(out))
	if e != nil || !strings.Contains(string(out), "--- PASS: TestTemplateConstructorOracle") || !strings.Contains(string(out), "--- PASS: TestTemplateConstructorGetterOwnership") || !strings.Contains(string(out), "--- PASS: TestTemplateConstructorOwnership") || !strings.Contains(string(out), "--- PASS: TestDifferential") || !strings.Contains(string(out), "--- PASS: ExampleHandle_NewURLTemplate") {
		t.Fatalf("emitted native gate: %v", e)
	}
	baseline, e := os.ReadFile(filepath.Join(dir, "foundation.gen.go"))
	if e != nil {
		t.Fatal(e)
	}
	for _, arm := range []struct{ name, from, to, run, want string }{
		{"drop argument", "templateFromUTF8(a0)", `templateFromUTF8("")`, "^TestTemplateConstructorOracle/case1$", "argument semantics"},
		{"invert tag", "if tag == 1 {", "if tag == 0 {", "^TestTemplateConstructorOracle/case0$", "tag SOME mismatch"},
		{"leak precall String", "if !consumed {", "if false && !consumed {", "^TestTemplateConstructorOwnership/precall$", "precall String cleanup count2 want1"},
		{"leak consumed String", "consumed = true", "consumed = true\nif templateCapture { lib.runtime.Retain(input.Object) }", "^TestTemplateConstructorOwnership/success_cleanup$", "success cleanup String cleanup count2 want1"},
		{"discard owned payload", "err := v.value.Destroy()", "v.value.Discard()\nerr := error(nil)", "^TestTemplateConstructorOwnership/payload_cleanup$", "payload cleanup before2 after2"},
		{"leak getter String", "return text, errors.Join(err, ret.Release())", "return text, err", "^TestTemplateConstructorGetterOwnership$", "getter String cleanup"},
	} {
		t.Run("mutant/"+arm.name, func(t *testing.T) {
			if strings.Count(string(baseline), arm.from) != 1 {
				t.Fatalf("mutation site count%d", strings.Count(string(baseline), arm.from))
			}
			mutantDir := filepath.Join(dir, "mutant-"+strings.ReplaceAll(arm.name, " ", "-"))
			if e = os.MkdirAll(mutantDir, 0755); e != nil {
				t.Fatal(e)
			}
			for _, name := range []string{"go.mod", "foundation.gen.go", "foundation.gen_test.go", "template_constructor_test.go"} {
				data, e := os.ReadFile(filepath.Join(dir, name))
				if e != nil {
					t.Fatal(e)
				}
				if name == "foundation.gen.go" {
					data = []byte(strings.Replace(string(baseline), arm.from, arm.to, 1))
				}
				if e = os.WriteFile(filepath.Join(mutantDir, name), data, 0600); e != nil {
					t.Fatal(e)
				}
			}
			cmd := exec.Command("go", "test", "-mod=mod", "-count=1", "-v", "-timeout", "3m", "-run", arm.run, ".")
			cmd.Dir = mutantDir
			cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
			out, e := cmd.CombinedOutput()
			t.Log(string(out))
			if e == nil || !strings.Contains(string(out), arm.want) {
				t.Fatalf("named RED absent: %v", e)
			}
		})
	}

}
