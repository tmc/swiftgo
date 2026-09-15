//go:build darwin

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

func TestFoundationURLComponentsEquality(t *testing.T) {
	probe := filepath.Join(t.TempDir(), "equality.swift")
	if err := os.WriteFile(probe, []byte(`import Foundation
@inline(never) public func cmp(_ a: URLComponents, _ b: URLComponents) -> Bool { a == b }
for (a,b) in [("http://a/b","http://a/b"),("http://a/b","http://a/c"),("http://a/%62","http://a/b"),("http://a/","http://a/?"),("http://a/","http://a/#"),("http://a/?q=%61","http://a/?q=a"),("http://a/%2f","http://a/%2F")] { print(URLComponents(string:a)! == URLComponents(string:b)!) }
`), 0644); err != nil {
		t.Fatal(err)
	}
	sil, err := exec.Command("swiftc", "-emit-sil", "-O", "-enable-library-evolution", probe).CombinedOutput()
	if err != nil {
		t.Fatalf("SIL probe: %v\n%s", err, sil)
	}
	for _, signature := range []string{
		"$s10Foundation13URLComponentsV2eeoiySbAC_ACtFZ : $@convention(method) (@in_guaranteed URLComponents, @in_guaranteed URLComponents, @thin URLComponents.Type) -> Bool",
	} {
		if !strings.Contains(string(sil), signature) {
			t.Fatalf("unmeasured equality convention: missing %s\n%s", signature, sil)
		}
	}
	oracle, err := exec.Command("swift", probe).CombinedOutput()
	if err != nil || string(oracle) != "true\nfalse\nfalse\nfalse\nfalse\nfalse\nfalse\n" {
		t.Fatalf("Swift equality semantics changed: %v\n%s", err, oracle)
	}
	parsed, err := swiftinterface.ParseModuleFile(foundationInterfacePath(t), "Foundation")
	if err != nil {
		t.Fatal(err)
	}
	var decls []swiftinterface.Decl
	for _, d := range parsed.Decls {
		d.Module = "Foundation"
		swiftinterface.Classify(&d, 0)
		if d.Kind == swiftinterface.KindStruct && d.Name == "URLComponents" || d.ParentType == "URLComponents" && (d.Kind == swiftinterface.KindFunc && d.Name == "==" || d.Kind == swiftinterface.KindVar && d.Name == "string" || d.Kind == swiftinterface.KindInit && (len(d.Params) == 0 || declIdentity(&d) == "Foundation.URLComponents.init?(string: Swift.String)")) {
			decls = append(decls, d)
		}
	}
	g := &Generator{Module: "Foundation", Header: testHeader("Foundation"), MinimumMacOS: "26.0", Library: "/System/Library/Frameworks/Foundation.framework/Foundation", Decls: decls, Probe: resolveAll, ConformingReceivers: []string{"URLComponents"}, ReceiverInitializers: map[string][]string{"URLComponents": {"string"}}, FailableInitializers: []string{"Foundation.URLComponents.init?(string: Swift.String)"}}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	// Default generation constructs empty components without arguments.
	// Keep that recipe alongside the independently selected string fixture.
	defaultGenerator := *g
	defaultGenerator.ReceiverInitializers = nil
	defaultGenerator.FailableInitializers = nil
	defaultResult, err := defaultGenerator.Generate()
	if err != nil {
		t.Fatal(err)
	}
	defaultCmd := exec.Command("go", "test", "-timeout=900s", "-count=1", "-v", "-run", "^TestDifferential$", ".")
	defaultCmd.Dir = writeTempPackage(t, defaultResult.Files)
	defaultCmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
	defaultOut, err := defaultCmd.CombinedOutput()
	if err != nil || !strings.Contains(string(defaultOut), "--- PASS: TestDifferential") || strings.Contains(string(defaultOut), "--- SKIP:") {
		t.Fatalf("default constructor differential: %v\n%s", err, defaultOut)
	}
	var equality Binding
	for _, b := range res.Bound {
		if b.SwiftName == "==" {
			equality = b
		}
	}
	if equality.Symbol != "$s10Foundation13URLComponentsV2eeoiySbAC_ACtFZ" {
		t.Fatalf("equality binding = %+v; refused=%+v", equality, res.Refused)
	}
	if equality.Plan.Self != swiftcall.SelfNone || equality.Plan.IndirectResult || len(equality.Plan.Args) != 2 || equality.Plan.Args[0].Reg != 0 || equality.Plan.Args[1].Reg != 1 || equality.SelfMetatype || len(equality.Metadata) != 0 {
		t.Fatalf("wrong plan: %+v", equality)
	}

	var original swiftinterface.Decl
	for _, d := range decls {
		if d.Name == "==" {
			original = d
		}
	}
	for _, tt := range []struct {
		name   string
		mutate func(*swiftinterface.Decl, *staticContext)
	}{
		{"other operator", func(d *swiftinterface.Decl, s *staticContext) { d.Name = "+" }},
		{"optional lhs", func(d *swiftinterface.Decl, s *staticContext) { d.Params[0].Type = "Foundation.URLComponents?" }},
		{"foreign rhs", func(d *swiftinterface.Decl, s *staticContext) { d.Params[1].Type = "Other.URLComponents" }},
		{"consuming lhs", func(d *swiftinterface.Decl, s *staticContext) { d.Params[0].Ownership = "consuming" }},
		{"owned rhs", func(d *swiftinterface.Decl, s *staticContext) { d.Params[1].Ownership = "__owned" }},
		{"inout lhs", func(d *swiftinterface.Decl, s *staticContext) { d.Params[0].InOut = true }},
		{"enum", func(d *swiftinterface.Decl, s *staticContext) { s.kind = swiftmangle.Enum }},
		{"other nominal", func(d *swiftinterface.Decl, s *staticContext) { s.nominal = "Other" }},
		{"foreign extension", func(d *swiftinterface.Decl, s *staticContext) { s.module = "Other" }},
		{"throwing", func(d *swiftinterface.Decl, s *staticContext) { d.IsThrows = true }},
		{"frozen", func(d *swiftinterface.Decl, s *staticContext) { d.ParentFrozen = true }},
		{"generic", func(d *swiftinterface.Decl, s *staticContext) { d.ParentGeneric = true }},
		{"instance", func(d *swiftinterface.Decl, s *staticContext) { d.IsStatic = false }},
		{"non-bool", func(d *swiftinterface.Decl, s *staticContext) { d.Results = []string{"Swift.Int"} }},
		{"foreign nominal module", func(d *swiftinterface.Decl, s *staticContext) { s.nominalModule = "Other" }},
		{"async", func(d *swiftinterface.Decl, s *staticContext) { d.IsAsync = true }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := original
			d.Params = append([]swiftinterface.Param(nil), d.Params...)
			context := staticContext{module: "Foundation", nominalModule: "Foundation", nominal: "URLComponents", kind: swiftmangle.Struct}
			if g.equalityReceiver(&d, &context) == nil {
				t.Fatal("positive admission control refused")
			}
			tt.mutate(&d, &context)
			if g.equalityReceiver(&d, &context) != nil {
				t.Fatal("unmeasured equality shape admitted")
			}
		})
	}
	files := map[string][]byte{}
	for n, b := range res.Files {
		files[n] = b
	}
	files["equality_semantics_test.go"] = []byte(componentsEqualitySemanticsTest)
	dir := writeTempPackage(t, files)
	run := func(dir string) (string, error) {
		cmd := exec.Command("go", "test", "-timeout=900s", "-count=1", "-v", "-run", "^(TestDifferential|TestEqualitySemantics|ExampleHandle_URLComponentsEquals)$", ".")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	out, err := run(dir)
	if err != nil || !strings.Contains(out, "--- PASS: TestDifferential") || !strings.Contains(out, "--- PASS: TestEqualitySemantics") || strings.Contains(out, "--- SKIP") {
		t.Fatalf("native equality gates: %v\n%s", err, out)
	}
	t.Log(out)
	file := filepath.Join(dir, "foundation.gen.go")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	start := strings.Index(string(data), "func (lib *Handle) URLComponentsEquals(")
	if start < 0 {
		t.Fatal("missing equality implementation")
	}
	body := strings.Index(string(data)[start:], "\n}") + start
	if body < start {
		t.Fatal("missing equality body terminator")
	}
	for _, mutant := range []struct{ name, body, want string }{
		{"constant true", "return true, nil", "distinct values"},
		{"constant false", "return false, nil", "same instance"},
		{"normalized encoding", "a,err := a0.String(); if err != nil { return false,err }; b,err := a1.String(); if err != nil { return false,err }; return strings.ReplaceAll(a.Value, \"%62\", \"b\") == strings.ReplaceAll(b.Value, \"%62\", \"b\"),nil", "encoded path"},
	} {
		replacement := "func (lib *Handle) URLComponentsEquals(a0 *URLComponents, a1 *URLComponents) (bool, error) {\n" + mutant.body + "\n}"
		mutated := string(data[:start]) + replacement + string(data[body+2:])
		if err := os.WriteFile(file, []byte(mutated), 0644); err != nil {
			t.Fatal(err)
		}
		out, err := run(dir)
		if err == nil || !strings.Contains(out, "wrong equality: "+mutant.want) {
			t.Fatalf("%s mutant not falsified semantically: %v\n%s", mutant.name, err, out)
		}
		t.Log(mutant.name + " mutant rejected semantically")
	}
}

const componentsEqualitySemanticsTest = `package foundation
import ("testing"; "fmt"; "github.com/tmc/swiftgo/swiftgen"; "github.com/tmc/swiftgo/swiftruntime")
func TestEqualitySemantics(t *testing.T) {
 h,err:=Open("/System/Library/Frameworks/Foundation.framework/Foundation");if err!=nil {t.Fatal(err)};defer h.Close()
 makeValue:=func(s string)*URLComponents {v,err:=h.NewURLComponents(s);if err!=nil||v==nil {t.Fatalf("construct %q: %v",s,err)};t.Cleanup(func(){v.Close()});return v}
 a:=makeValue("http://a/b")
 if got,err:=h.URLComponentsEquals(a,a);err!=nil||!got {t.Fatalf("wrong equality: same instance: %v %v",got,err)}
 for _,tt:=range []struct{name,left,right string;want bool}{
 {"equal values","http://a/b","http://a/b",true},
 {"distinct values","http://a/b","http://a/c",false},
 {"encoded path","http://a/%62","http://a/b",false},
 {"nil versus empty query","http://a/","http://a/?",false},
 {"nil versus empty fragment","http://a/","http://a/#",false},
 {"encoded query","http://a/?q=%61","http://a/?q=a",false},
 {"escape case","http://a/%2f","http://a/%2F",false},
 } {left,right:=makeValue(tt.left),makeValue(tt.right);for i:=0;i<256;i++ {got,err:=h.URLComponentsEquals(left,right);if err!=nil||got!=tt.want {t.Fatalf("wrong equality: %s: %v %v want %v",tt.name,got,err,tt.want)}};left.Close();if _,err:=right.String();err!=nil {t.Fatal("borrowed rhs did not survive lhs close",err)}}
 if got,err:=h.URLComponentsEquals(a,a);err!=nil||!got {t.Fatalf("wrong equality: same instance: %v %v",got,err)}
 closed:=makeValue("http://a/b");closed.Close()
 other,err:=Open("/System/Library/Frameworks/Foundation.framework/Foundation");if err!=nil {t.Fatal(err)};defer other.Close()
 foreign,err:=other.NewURLComponents("http://a/b");if err!=nil {t.Fatal(err)};defer foreign.Close()
 for _,v:=range []*URLComponents{nil,{},closed,foreign} {if _,err:=h.URLComponentsEquals(v,a);err==nil {t.Fatal("invalid lhs accepted")};if _,err:=h.URLComponentsEquals(a,v);err==nil {t.Fatal("invalid rhs accepted")}}
 // Equality borrows both operands: repeated calls must not accumulate allocations.
 b:=makeValue("http://a/heap-backed-path-long-enough-to-allocate")
 // Measured through swiftgen.Balance rather than a raw LiveBlocks delta.
 // LiveBlocks is the whole default malloc zone, so one window of 256 calls
 // compared against a threshold of 16 cannot tell a borrowed call from an
 // ambient allocation. It was also never shown to be able to fail: every
 // mutation arm in the parent gate is a refusal arm, so no arm has ever driven
 // this number above zero. Balance supplies the control that was missing --
 // the leaking loop retains one operand per cycle, and Balance fatals if a
 // leak of that size is invisible -- and then judges the balanced direction on
 // the floor over eight windows.
 balanced:=func(n int){if err:=swiftruntime.WithAutoreleasePool(func()error {for i:=0;i<n;i++ {if _,err:=h.URLComponentsEquals(a,b);err!=nil{return err}};return nil});err!=nil {t.Fatal(err)}}
 var leaked []*URLComponents
 leaking:=func(n int){for i:=0;i<n;i++ {v:=makeValue("http://a/heap-backed-path-long-enough-to-allocate");if _,err:=h.URLComponentsEquals(a,v);err!=nil {t.Fatal(err)};leaked=append(leaked,v)}}
 swiftgen.Balance(t,2048,balanced,leaking)
 if len(leaked)!=2048 {t.Fatalf("equality leak calibration retained %d values, want 2048: Balance did not run the loops it was given",len(leaked))}
 t.Logf("equality borrowed-call balance: windows=8 cycles=2048 calibration values retained=%d",len(leaked))
 if _,err:=a.String();err!=nil {t.Fatal("lhs consumed",err)};if _,err:=b.String();err!=nil {t.Fatal("rhs consumed",err)}
 h.Close();if _,err:=h.URLComponentsEquals(a,a);err==nil {t.Fatal("closed library accepted")}
}
func ExampleHandle_URLComponentsEquals() {
 h,err:=Open("/System/Library/Frameworks/Foundation.framework/Foundation");if err!=nil {fmt.Println(err);return};defer h.Close()
 a,err:=h.NewURLComponents("https://example.com/path");if err!=nil||a==nil {fmt.Println(err);return};defer a.Close()
 b,err:=h.NewURLComponents("https://example.com/path");if err!=nil||b==nil {fmt.Println(err);return};defer b.Close()
 equal,err:=h.URLComponentsEquals(a,b);if err!=nil {fmt.Println(err);return};fmt.Println(equal)
 // Output: true
}

`
