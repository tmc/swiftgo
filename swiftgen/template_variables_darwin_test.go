//go:build darwin && arm64

package swiftgen

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

func TestTemplateVariables(t *testing.T) {
	g, ok := blockerGenerator(foundationInterface(t), "Foundation")
	if !ok {
		t.Fatal("Foundation absent")
	}
	found := false
	for i := range g.Decls {
		d := &g.Decls[i]
		if declIdentity(d) == templateVariablesIdentity {
			t.Logf("target %+v", *d)
			if !templateVariablesDecl(d) {
				t.Fatal("declaration guard rejected")
			}
			found = true
			for _, arm := range []struct {
				name   string
				change func(*swiftinterface.Decl)
			}{
				{"private", func(d *swiftinterface.Decl) { d.IsPublic = false }},
				{"foreign module", func(d *swiftinterface.Decl) { d.Module = "Other" }},
				{"unread generic", func(d *swiftinterface.Decl) { d.GenericContextUnread = true }},
				{"throws", func(d *swiftinterface.Decl) { d.IsThrows = true }},
				{"async", func(d *swiftinterface.Decl) { d.IsAsync = true }},
				{"wrong dictionary", func(d *swiftinterface.Decl) { d.Params[1].Type = "[Swift.String : Foundation.URL.Template.Value]" }},
				{"borrowed template", func(d *swiftinterface.Decl) { d.Params[0].Ownership = "__shared" }},
				{"inout", func(d *swiftinterface.Decl) { d.Params[1].InOut = true }},
				{"wrong extension", func(d *swiftinterface.Decl) { d.ExtensionRawTarget = "Foundation.URL : Other" }},
			} {
				t.Run("admission/"+arm.name, func(t *testing.T) {
					copy := *d
					copy.Params = append([]swiftinterface.Param(nil), d.Params...)
					arm.change(&copy)
					if templateVariablesDecl(&copy) {
						t.Fatal("unmeasured declaration admitted")
					}
				})
			}
		}
	}
	if !found {
		t.Fatal("target absent")
	}
	var ds []swiftinterface.Decl
	for _, d := range g.Decls {
		id := declIdentity(&d)
		if d.Kind == swiftinterface.KindStruct && (d.Name == "URL" || d.Name == "Template" || d.Name == "Value" || d.Name == "VariableName") || strings.HasPrefix(d.ParentType, "URL.Template") || strings.HasPrefix(d.ExtensionNominal, "URL.Template") || id == templateVariablesIdentity || id == "Foundation.URL.absoluteString.getter" || d.ParentType == "URL" && d.Kind == swiftinterface.KindInit && len(d.Params) == 1 && d.Params[0].Label == "fileURLWithPath" {
			ds = append(ds, d)
		}
	}
	g.Decls = ds
	r, e := g.Generate()
	if e != nil {
		t.Fatal(e)
	}
	count := 0
	for _, a := range r.Accepted {
		if a.Identity == templateVariablesIdentity {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("accepted %d", count)
	}
	gate, e := os.ReadFile("template_variables_gate_test.go.txt")
	if e != nil {
		t.Fatal(e)
	}
	r.Files["template_variables_test.go"] = gate
	for n, b := range r.Files {
		src := string(b)
		if strings.Contains(src, "func (lib *Handle) NewURLWithTemplateVariables(") {
			src = strings.Replace(src, "e=valueType.Copy(", "e=variablesCopyValue(valueType,", 1)
			src = strings.Replace(src, "dictionaryLiteral consumes the completed Array; URL consumes the dictionary.", "dictionaryLiteral consumes the completed Array; URL consumes the dictionary.\nif err=variablesCaptureDictionary(lib,dictType,dictionary);err!=nil{return nil,err}", 1)
			// The emitter has been formatted, so instrument the exact formatted call.
			src = strings.Replace(src, "e = valueType.Copy(", "e = variablesCopyValue(valueType, ", 1)
			r.Files[n] = []byte(src)
		}
	}
	dir := os.Getenv("TEMPLATE_VARIABLES_OUTPUT")
	if dir != "" {
		for n, b := range r.Files {
			if e := os.WriteFile(dir+"/"+n, b, 0600); e != nil {
				t.Fatal(e)
			}
		}
	}
	{
		dir := writeTempPackage(t, r.Files)
		cmd := exec.Command("go", "test", "-count=1", "-v", "-run", "^(TestTemplateVariables|TestDifferential|ExampleHandle_NewURLWithTemplateVariables)", ".")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
		out, e := cmd.CombinedOutput()
		t.Log(string(out))
		if e != nil {
			t.Fatalf("native gate %v", e)
		}
		for _, name := range []string{"TestDifferential", "TestTemplateVariablesOracle", "TestTemplateVariablesTemplateOwnership", "TestTemplateVariablesDictionaryOwnership", "TestTemplateVariablesKeyRollback", "ExampleHandle_NewURLWithTemplateVariables"} {
			if !strings.Contains(string(out), "--- PASS: "+name) {
				t.Fatalf("missing named gate %s", name)
			}
		}
		if strings.Contains(string(out), "--- SKIP:") {
			t.Fatal("native gate skipped a case")
		}
	}
}
