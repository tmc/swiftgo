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

const templateLiteralIdentity = "Foundation.ext:URL.Template.Value.init(stringLiteral: Swift.String)"
const templateLiteralSymbol = "$s10Foundation3URLV8TemplateV5ValueV13stringLiteralAGSS_tcfC"

func TestURLTemplateLiteralABI(t *testing.T) {
	path := filepath.Join(t.TempDir(), "probe.swift")
	if e := os.WriteFile(path, []byte(`import Foundation
@inline(never) public func literal(_ text:String)->URL.Template.Value { URL.Template.Value(stringLiteral:text) }
`), 0600); e != nil {
		t.Fatal(e)
	}
	for _, arm := range []struct{ flag, want string }{{"-emit-sil", "(@owned String, @thin URL.Template.Value.Type) -> @out URL.Template.Value"}, {"-emit-ir", "(ptr noalias sret(%swift.opaque), i64, ptr)"}} {
		out, e := exec.Command("swiftc", "-O", arm.flag, path).CombinedOutput()
		if e != nil || !strings.Contains(string(out), templateLiteralSymbol) || !strings.Contains(string(out), arm.want) {
			t.Fatalf("%s consuming ABI: %v\n%s", arm.flag, e, out)
		}
	}
}

func TestURLTemplateLiteral(t *testing.T) {
	g, ok := blockerGenerator(foundationInterface(t), "Foundation")
	if !ok {
		t.Fatal("Foundation generator unavailable")
	}
	var decls []swiftinterface.Decl
	target := 0
	for _, d := range g.Decls {
		if declIdentity(&d) == templateLiteralIdentity {
			target++
			if !d.ExtensionResolved || d.Verdict != swiftinterface.VerdictDirect {
				t.Fatalf("literal not direct: %+v", d)
			}
		}
		if (d.Kind == swiftinterface.KindStruct && (d.Name == "URL" || d.Name == "Template" || d.Name == "Value")) || d.ParentType == "URL.Template.Value" || d.ExtensionNominal == "URL.Template.Value" {
			decls = append(decls, d)
		}
	}
	if target != 1 {
		t.Fatalf("target fired%d", target)
	}
	g.Decls = decls
	res, e := g.Generate()
	if e != nil {
		t.Fatal(e)
	}
	credit := 0
	for _, a := range res.Accepted {
		if a.Identity == templateLiteralIdentity {
			credit++
			if len(a.Symbols) != 1 || a.Symbols[0] != templateLiteralSymbol {
				t.Fatalf("literal symbol %+v", a)
			}
		}
	}
	if credit != 1 {
		t.Fatalf("literal acceptance count%d", credit)
	}
	runName := "TestTemplateLiteralOracle"
	run := func(files map[string][]byte, example bool) (string, error) {
		dir := writeTempDir(t, "templateliteral")
		for n, v := range files {
			text := string(v)
			start := strings.Index(text, "func (lib *Handle) NewURLTemplateValue(")
			if start >= 0 {
				end := start + strings.Index(text[start:], "\n}")
				text = text[:start] + strings.Replace(text[start:end], "swiftstring.FromUTF8(", "literalFromUTF8(", 1) + text[end:]
				v = []byte(text)
			}
			if e := os.WriteFile(filepath.Join(dir, n), v, 0644); e != nil {
				t.Fatal(e)
			}
		}
		v, e := os.ReadFile("template_literal_gate_test.go.txt")
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, "template_literal_test.go"), v, 0644); e != nil {
			t.Fatal(e)
		}
		name := runName
		cmd := namedGoTestCommand(dir, name)
		cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
		out, e := runNamedGoTest(cmd, name)
		if e != nil || !example {
			return string(out), e
		}
		const exampleName = "ExampleHandle_NewURLTemplateValue"
		cmd = namedGoTestCommand(dir, exampleName)
		cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
		extra, e := runNamedGoTest(cmd, exampleName)
		return string(out) + string(extra), e
	}
	out, e := run(res.Files, true)
	t.Log(out)
	if e != nil {
		t.Fatalf("native control: %v", e)
	}
	for _, arm := range []struct{ name, method, from, to, want string }{
		{"drop literal", "func (lib *Handle) NewURLTemplateValue(", "swiftstring.FromUTF8(a0)", "swiftstring.FromUTF8(\"\")", "plain"},
		{"leak refusal String", "func (lib *Handle) NewURLTemplateValue(", "if !consumed0 {", "if false && !consumed0 {", "ownership/refusal"},
		{"drop consumed handoff", "func (lib *Handle) NewURLTemplateValue(", "consumed0 = true", "consumed0 = false", "ownership/success"},
		{"discard result", "func (v *URLTemplateValue) Close(", "err := v.value.Destroy()", "v.value.Discard()\nerr := error(nil)", "ownership/success"},
	} {
		t.Run(arm.name, func(t *testing.T) {
			files := map[string][]byte{}
			fired := 0
			for n, v := range res.Files {
				s := string(v)
				start := strings.Index(s, arm.method)
				if start >= 0 {
					end := start + strings.Index(s[start:], "\n}")
					if end < start || strings.Count(s[start:end], arm.from) != 1 {
						t.Fatal("mutation site ambiguous")
					}
					s = s[:start] + strings.Replace(s[start:end], arm.from, arm.to, 1) + s[end:]
					fired++
				}
				files[n] = []byte(s)
			}
			if fired != 1 {
				t.Fatalf("mutant guard%d", fired)
			}
			runName = "TestTemplateLiteralOracle"
			if strings.HasPrefix(arm.want, "ownership/") {
				runName += "/" + arm.want
			}
			out, e := run(files, false)
			t.Log(out)
			if e == nil || !strings.Contains(out, arm.want) || !strings.Contains(out, "FAIL") {
				t.Fatalf("mutant lacked named RED: %v", e)
			}
		})
	}
}
