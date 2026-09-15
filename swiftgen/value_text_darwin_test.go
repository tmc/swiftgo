//go:build darwin && arm64 && swiftgenmutation

package swiftgen

import (
	"github.com/tmc/swiftgo/swiftinterface"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestFoundationURLTemplateValueText(t *testing.T) {
	p, err := swiftinterface.ParseModuleFile(foundationInterfacePath(t), "Foundation")
	if err != nil {
		t.Fatal(err)
	}
	for i := range p.Decls {
		p.Decls[i].Module = "Foundation"
		swiftinterface.Classify(&p.Decls[i], 0)
	}
	g := Generator{Module: "Foundation", Header: testHeader("Foundation"), MinimumMacOS: "26.0", Library: "/System/Library/Frameworks/Foundation.framework/Foundation", Decls: p.Decls, Probe: resolveAll}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, b := range res.Bound {
		if b.Symbol == "$s10Foundation3URLV8TemplateV5ValueV4textyAGSSFZ" {
			found = true
		}
	}
	if !found {
		t.Fatalf("text not bound")
	}
	res.Files["zz_value_text_test.go"] = []byte(valueTextGate)
	dir := writeTempPackage(t, res.Files)
	run := func() ([]byte, error) {
		cmd := exec.Command("go", "test", "-timeout=900s", "-count=1", "-v", "-run", "^TestURLTemplateValueText$")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
		return cmd.CombinedOutput()
	}
	out, e := run()
	if e != nil || !strings.Contains(string(out), "value text complete") {
		t.Fatalf("gate: %v\n%s", e, out)
	}
	data, err := os.ReadFile(filepath.Join(dir, "foundation.gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	needle := "func (lib *Handle) URLTemplateValueText("
	start := strings.Index(text, needle)
	if start < 0 {
		t.Fatal("missing Value.text binding")
	}
	body := strings.Index(text[start:], "\n}")
	if body < 0 {
		t.Fatal("missing Value.text body")
	}
	body += start
	mutated := text[:start] + needle + "a0 string) (*URLTemplateValue, error) { return nil, nil }" + text[body+2:]
	if err := os.WriteFile(filepath.Join(dir, "foundation.gen.go"), []byte(mutated), 0644); err != nil {
		t.Fatal(err)
	}
	if out, err := run(); err == nil || !strings.Contains(string(out), "text") {
		t.Fatalf("constant Value.text mutant survived: %v\n%s", err, out)
	}
}

const valueTextGate = `package foundation
import("errors";"strings";"testing";"github.com/tmc/swiftgo/swiftcall")
func TestURLTemplateValueText(t *testing.T) {
 h,e:=Open("/System/Library/Frameworks/Foundation.framework/Foundation");if e!=nil{t.Fatal(e)}
 vals:=[]string{"ascii","世界","nul\x00value",strings.Repeat("x",220)}
 for _,s:=range vals { v,e:=h.URLTemplateValueText(s);if e!=nil||v==nil{t.Fatalf("text %q: %v",s,e)}; got,e:=v.Description();if e!=nil||got!=s{t.Fatalf("description %q: %q %v",s,got,e)};v.Close() }
 v,e:=h.URLTemplateValueText("closed");if e!=nil{t.Fatal(e)};v.Close();if _,e=v.Description();!errors.Is(e,swiftcall.ErrClosed){t.Fatalf("closed value: %v",e)}
 h2,e:=Open("/System/Library/Frameworks/Foundation.framework/Foundation");if e!=nil{t.Fatal(e)}; f,e:=h2.URLTemplateValueText("foreign");if e!=nil{t.Fatal(e)};if e=f.check(h);!errors.Is(e,swiftcall.ErrForeignHandle){t.Fatalf("foreign value: %v",e)}; h2.Close(); if _,e=f.Description();!errors.Is(e,swiftcall.ErrClosed){t.Fatalf("closed foreign library: %v",e)};f.Close()
 h.Close();t.Log("value text complete")
}
`
