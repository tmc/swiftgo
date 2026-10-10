//go:build darwin && arm64

package swiftgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

func TestURLComponentRawValueInitializer(t *testing.T) {
	parsed, err := swiftinterface.ParseModuleFile(foundationInterfacePath(t), "Foundation")
	if err != nil {
		t.Fatal(err)
	}
	var decls []swiftinterface.Decl
	for _, d := range parsed.Decls {
		if d.ParentType == "URL.FormatStyle.Component" || d.Kind == swiftinterface.KindStruct && (d.Name == "URL" || d.ParentType == "URL" && d.Name == "FormatStyle") || d.Kind == swiftinterface.KindEnum && d.ParentType == "URL.FormatStyle" && d.Name == "Component" {
			d.Module = "Foundation"
			swiftinterface.Classify(&d, 0)
			decls = append(decls, d)
		}
	}
	g := &Generator{Module: "Foundation", Header: testHeader("Foundation"), MinimumMacOS: "26.0", Library: "/System/Library/Frameworks/Foundation.framework/Foundation", Decls: decls, Probe: resolveAll}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	id := "Foundation.URL.FormatStyle.Component.init?(rawValue: Swift.Int)"
	const expectedSymbol = "$s10Foundation3URLV11FormatStyleV9ComponentO8rawValueAGSgSi_tcfC"
	for _, v := range res.OwnedValues {
		for _, in := range v.Initializers {
			if in.Symbol != expectedSymbol || !in.Failable || !in.Plan.IndirectResult || len(in.Plan.Args) != 1 || in.Plan.Args[0].Reg != 0 {
				t.Fatalf("unmeasured initializer: %+v", in)
			}
		}
	}
	found := false
	for _, a := range res.Accepted {
		if a.Identity == id {
			found = true
		}
	}
	if !found {
		t.Fatalf("constructor absent: %+v", res.Refused)
	}
	g.Selection = &Selection{Module: "Foundation"}
	if got := g.ownedEnumInitializers(res.OwnedValues[0]); len(got) != 0 {
		t.Fatal("constructor escaped explicit selection")
	}
	g.Selection = nil
	for _, arm := range []struct {
		name   string
		change func(*swiftinterface.Decl)
	}{
		{"private", func(d *swiftinterface.Decl) { d.IsPublic = false }},
		{"generic parameters unread", func(d *swiftinterface.Decl) { d.GenericParamsUnread = true }},
		{"generic context unread", func(d *swiftinterface.Decl) { d.GenericContextUnread = true }},
		{"wrong parameter", func(d *swiftinterface.Decl) {
			d.Params = []swiftinterface.Param{{Label: "rawValue", Type: "Swift.String"}}
		}},
	} {
		t.Run(arm.name, func(t *testing.T) {
			copyG := *g
			copyG.Decls = append([]swiftinterface.Decl(nil), g.Decls...)
			for i := range copyG.Decls {
				if copyG.Decls[i].Kind == swiftinterface.KindInit {
					arm.change(&copyG.Decls[i])
				}
			}
			if len(copyG.ownedEnumInitializers(res.OwnedValues[0])) != 0 {
				t.Fatal("unmeasured constructor admitted")
			}
		})
	}
	run := func(files map[string][]byte) (string, error) {
		dir := writeTempDir(t, "componentrawinit")
		for n, b := range files {
			if err := os.WriteFile(filepath.Join(dir, n), b, 0644); err != nil {
				t.Fatal(err)
			}
		}
		cmd := namedGoTestCommand(dir, "TestComponentRawValueOracle")
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
		out, e := runNamedGoTest(cmd, "TestComponentRawValueOracle")
		return string(out), e
	}
	files := map[string][]byte{}
	for n, b := range res.Files {
		files[n] = b
	}
	files["zz_component_test.go"] = []byte(componentRawGate)
	out, err := run(files)
	t.Log(out)
	if err != nil {
		t.Fatalf("null control: %v", err)
	}
	const from = "args = append(args, swiftcall.Int(uintptr(a0)))"
	replaced := false
	for name, content := range files {
		source := string(content)
		start := strings.Index(source, "func (lib *Handle) NewURLFormatStyleComponentRawValue(")
		if start < 0 {
			continue
		}
		end := strings.Index(source[start:], "\n}") + start
		if end < start || strings.Count(source[start:end], from) != 1 {
			t.Fatal("constructor mutation site is ambiguous")
		}
		files[name] = []byte(source[:start] + strings.Replace(source[start:end], from, "args = append(args, swiftcall.Int(uintptr(1)))", 1) + source[end:])
		replaced = true
	}

	if !replaced {
		t.Fatal("argument mutation site absent")
	}
	out, err = run(files)
	t.Log(out)
	if err == nil || !strings.Contains(out, "raw value mismatch") {
		t.Fatalf("mutation did not fail semantically: %v", err)
	}
}

const componentRawGate = `package foundation
import (
 "fmt"
 "strconv"
 "testing"
 "github.com/tmc/swiftgo/swiftgen"
 "github.com/tmc/swiftgo/swiftcall"
 "errors"
)
func TestComponentRawValueOracle(t *testing.T) {
 lib,err:=Open("/System/Library/Frameworks/Foundation.framework/Foundation");if err!=nil{t.Fatal(err)};defer lib.Close()
 var cases []swiftgen.Case
 some,none:=0,0
 for _,n:=range []int{-1,0,1,2,3,4,8,16,32,64,128,256,-1<<63,1<<63-1} {
  n:=n
  cases=append(cases,swiftgen.Case{Name:fmt.Sprint(n),Swift:"URL.FormatStyle.Component(rawValue: "+strconv.Itoa(n)+").map { String($0.rawValue) } ?? \"nil\"",Go:func()string{
   v,e:=lib.NewURLFormatStyleComponentRawValue(n);if e!=nil{t.Fatal(e)};if v==nil{none++;t.Logf("rawValue/%d NONE",n);return "nil"};some++;t.Logf("rawValue/%d SOME",n);defer v.Close();got,e:=v.RawValue();if e!=nil{t.Fatal(e)};if got!=n{t.Fatalf("raw value mismatch: got %d want %d",got,n)};return strconv.Itoa(got)
  }})
 }
 swiftgen.Verify(t,swiftgen.Config{Imports:[]string{"Foundation"}},cases)
 if len(cases)<14 || some<8 || none<6 {t.Fatalf("coverage floor: cases=%d SOME=%d NONE=%d",len(cases),some,none)}
 v,err:=lib.NewURLFormatStyleComponentRawValue(128);if err!=nil||v==nil{t.Fatalf("owned value: %v",err)}
 if err:=v.Close();err!=nil{t.Fatal(err)};if err:=v.Close();err!=nil{t.Fatal(err)};if _,err:=v.RawValue();!errors.Is(err,swiftcall.ErrClosed){t.Fatalf("closed getter: %v",err)}
 t.Logf("COUNT component raw value observables=%d SOME=%d NONE=%d",len(cases),some,none)
}
`
