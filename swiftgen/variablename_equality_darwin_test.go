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

func TestFoundationURLTemplateVariableNameEquality(t *testing.T) {
	parsed, err := swiftinterface.ParseModuleFile(foundationInterfacePath(t), "Foundation")
	if err != nil {
		t.Fatal(err)
	}
	decls := make([]swiftinterface.Decl, len(parsed.Decls))
	for i, d := range parsed.Decls {
		d.Module = "Foundation"
		swiftinterface.Classify(&d, 0)
		decls[i] = d
	}
	g := Generator{
		Module:       "Foundation",
		Header:       testHeader("Foundation"),
		MinimumMacOS: "26.0",
		Library:      "/System/Library/Frameworks/Foundation.framework/Foundation",
		Decls:        decls,
		Probe:        resolveAll,
		FailableInitializers: []string{
			"Foundation.URL.init?(string: Swift.String)",
			"Foundation.URL.init?(string: Swift.String, encodingInvalidCharacters: Swift.Bool)",
			"Foundation.URL.init?(string: Swift.String, relativeTo: Foundation.URL?)",
			"Foundation.URLComponents.init?(string: Swift.String)",
			"Foundation.URLComponents.init?(string: Swift.String, encodingInvalidCharacters: Swift.Bool)",
		},
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	const symbol = "$s10Foundation3URLV8TemplateV12VariableNameV2eeoiySbAG_AGtFZ"
	var found bool
	for _, b := range res.Bound {
		if b.Symbol == symbol {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("VariableName equality was not bound: %+v", res.Refused)
	}
	res.Files["zz_variablename_equality_test.go"] = []byte(variableNameEqualityGate)
	dir := writeTempPackage(t, res.Files)
	run := func() (string, error) {
		cmd := exec.Command("go", "test", "-timeout=900s", "-count=1", "-v", "-run", "^TestURLTemplateVariableNameEquality$", ".")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	out, err := run()
	if err != nil || !strings.Contains(out, "variablename equality complete") {
		t.Fatalf("VariableName equality gate: %v\n%s", err, out)
	}
	data, err := os.ReadFile(filepath.Join(dir, "foundation.gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	needle := "func (lib *Handle) URLTemplateVariableNameEquals("
	start := strings.Index(string(data), needle)
	if start < 0 {
		t.Fatal("missing VariableName equality implementation")
	}
	body := strings.Index(string(data)[start:], "\n}") + start
	if body < start {
		t.Fatal("missing VariableName equality body terminator")
	}
	mutated := string(data[:start]) + needle + "a0, a1 *URLTemplateVariableName) (bool, error) { return true, nil }" + string(data[body+2:])
	if err := os.WriteFile(filepath.Join(dir, "foundation.gen.go"), []byte(mutated), 0644); err != nil {
		t.Fatal(err)
	}
	if out, err := run(); err == nil || !strings.Contains(out, "different value") {
		t.Fatalf("constant equality mutant survived: %v\n%s", err, out)
	}
}

const variableNameEqualityGate = `package foundation

import (
 "errors"
 "testing"
 "github.com/tmc/swiftgo/swiftcall"
)

func TestURLTemplateVariableNameEquality(t *testing.T) {
 h,err:=Open("/System/Library/Frameworks/Foundation.framework/Foundation");if err!=nil{t.Fatal(err)};defer h.Close()
 makeValue:=func(s string)*URLTemplateVariableName{v,err:=h.NewURLTemplateVariableName(s);if err!=nil||v==nil{t.Fatalf("constructor %q: %v",s,err)};return v}
 a:=makeValue("世界\x00name");defer a.Close()
 b:=makeValue("世界\x00name");defer b.Close()
 c:=makeValue("different");defer c.Close()
 if got,err:=h.URLTemplateVariableNameEquals(a,b);err!=nil||!got{t.Fatalf("equal values: %v %v",got,err)}
 if got,err:=h.URLTemplateVariableNameEquals(a,c);err!=nil||got{t.Fatalf("different value: %v %v",got,err)}
 for i:=0;i<256;i++{if got,err:=h.URLTemplateVariableNameEquals(a,b);err!=nil||!got{t.Fatalf("repeat %d: %v %v",i,got,err)}}
 closed:=makeValue("closed");closed.Close();if _,err:=h.URLTemplateVariableNameEquals(closed,a);!errors.Is(err,swiftcall.ErrClosed){t.Fatalf("closed lhs: %v",err)}
 h2,err:=Open("/System/Library/Frameworks/Foundation.framework/Foundation");if err!=nil{t.Fatal(err)};defer h2.Close();foreign,err:=h2.NewURLTemplateVariableName("foreign");if err!=nil{t.Fatal(err)};defer foreign.Close();if _,err:=h.URLTemplateVariableNameEquals(foreign,a);!errors.Is(err,swiftcall.ErrForeignHandle){t.Fatalf("foreign lhs: %v",err)}
 h.Close();if _,err:=h.URLTemplateVariableNameEquals(a,b);!errors.Is(err,swiftcall.ErrClosed){t.Fatalf("closed library: %v",err)}
 t.Log("variablename equality complete")
}
`
