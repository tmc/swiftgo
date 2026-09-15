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

func TestFoundationURLEquality(t *testing.T) {
	probe := filepath.Join(t.TempDir(), "equality.swift")
	if err := os.WriteFile(probe, []byte(`import Foundation
@inline(never) public func cmp(_ a: URL, _ b: URL) -> Bool { a == b }
@inline(never) public func enumcmp(_ a: URL.DirectoryHint, _ b: URL.DirectoryHint) -> Bool { a == b }
let a = URL(string: "http://a/b")!
let base = URL(string: "http://a/")!
let relative = URL(string: "b", relativeTo: base)!
print(a == URL(string: "http://a/b")!)
print(a == URL(string: "http://a/c")!)
print(relative.absoluteString == a.absoluteString)
print(relative == a)
`), 0644); err != nil {
		t.Fatal(err)
	}
	sil, err := exec.Command("swiftc", "-emit-sil", "-O", "-enable-library-evolution", probe).CombinedOutput()
	if err != nil {
		t.Fatalf("SIL probe: %v\n%s", err, sil)
	}
	for _, signature := range []string{
		"$s10Foundation3URLV2eeoiySbAC_ACtFZ : $@convention(method) (@in_guaranteed URL, @in_guaranteed URL, @thin URL.Type) -> Bool",
		"$s10Foundation3URLV13DirectoryHintO2eeoiySbAE_AEtFZ : $@convention(method) (@in_guaranteed URL.DirectoryHint, @in_guaranteed URL.DirectoryHint, @thin URL.DirectoryHint.Type) -> Bool",
	} {
		if !strings.Contains(string(sil), signature) {
			t.Fatalf("unmeasured equality convention: missing %s\n%s", signature, sil)
		}
	}
	oracle, err := exec.Command("swift", probe).CombinedOutput()
	if err != nil || string(oracle) != "true\nfalse\ntrue\nfalse\n" {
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
		if d.Kind == swiftinterface.KindStruct && d.Name == "URL" || d.ParentType == "URL" && (d.Kind == swiftinterface.KindFunc && d.Name == "==" || d.Kind == swiftinterface.KindVar && foundationURLProperties[d.Name] || d.Kind == swiftinterface.KindInit && declIdentity(&d) == "Foundation.URL.init?(string: Swift.String, relativeTo: Foundation.URL?)") {
			decls = append(decls, d)
		}
	}
	g := &Generator{Module: "Foundation", Header: testHeader("Foundation"), MinimumMacOS: "26.0", Library: "/System/Library/Frameworks/Foundation.framework/Foundation", Decls: decls, Probe: resolveAll, ConformingReceivers: []string{"URL"}, ReceiverInitializers: map[string][]string{"URL": {"string", "relativeTo"}}, FailableInitializers: []string{"Foundation.URL.init?(string: Swift.String, relativeTo: Foundation.URL?)"}}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	var equality Binding
	for _, b := range res.Bound {
		if b.SwiftName == "==" {
			equality = b
		}
	}
	if equality.Symbol != "$s10Foundation3URLV2eeoiySbAC_ACtFZ" {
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
		{"optional lhs", func(d *swiftinterface.Decl, s *staticContext) { d.Params[0].Type = "Foundation.URL?" }},
		{"foreign rhs", func(d *swiftinterface.Decl, s *staticContext) { d.Params[1].Type = "Other.URL" }},
		{"consuming lhs", func(d *swiftinterface.Decl, s *staticContext) { d.Params[0].Ownership = "consuming" }},
		{"owned rhs", func(d *swiftinterface.Decl, s *staticContext) { d.Params[1].Ownership = "__owned" }},
		{"inout lhs", func(d *swiftinterface.Decl, s *staticContext) { d.Params[0].InOut = true }},
		{"enum", func(d *swiftinterface.Decl, s *staticContext) { s.kind = swiftmangle.Enum }},
		{"other nominal", func(d *swiftinterface.Decl, s *staticContext) { s.nominal = "URLComponents" }},
		{"foreign extension", func(d *swiftinterface.Decl, s *staticContext) { s.module = "Other" }},
		{"throwing", func(d *swiftinterface.Decl, s *staticContext) { d.IsThrows = true }},
		{"frozen", func(d *swiftinterface.Decl, s *staticContext) { d.ParentFrozen = true }},
		{"generic", func(d *swiftinterface.Decl, s *staticContext) { d.ParentGeneric = true }},
		{"async", func(d *swiftinterface.Decl, s *staticContext) { d.IsAsync = true }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := original
			d.Params = append([]swiftinterface.Param(nil), d.Params...)
			context := staticContext{module: "Foundation", nominalModule: "Foundation", nominal: "URL", kind: swiftmangle.Struct}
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
	files["equality_semantics_test.go"] = []byte(equalitySemanticsTest)
	dir := writeTempPackage(t, files)
	run := func(dir string) (string, error) {
		cmd := exec.Command("go", "test", "-timeout=900s", "-count=1", "-v", "-run", "^(TestDifferential|TestEqualitySemantics)$", ".")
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
	// Make the plausible wrong implementation compare absoluteString. The
	// relative URL and its absolute spelling must expose this semantic error.
	file := filepath.Join(dir, "foundation.gen.go")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	start := strings.Index(string(data), "func (lib *Handle) URLEquals(")
	if start < 0 {
		t.Fatal("missing equality implementation")
	}
	body := strings.Index(string(data)[start:], "\n}") + start
	if body < start {
		t.Fatal("missing equality body terminator")
	}
	replacement := "func (lib *Handle) URLEquals(a0 *URL, a1 *URL) (bool, error) {\nif err := lib.check(); err != nil { return false, err }; if err := a0.check(lib); err != nil { return false, err }; if err := a1.check(lib); err != nil { return false, err }; a, err := a0.AbsoluteString(); if err != nil { return false, err }; b, err := a1.AbsoluteString(); return a == b, err\n}"
	mutant := string(data[:start]) + replacement + string(data[body+2:])
	if err := os.WriteFile(file, []byte(mutant), 0644); err != nil {
		t.Fatal(err)
	}
	out, err = run(dir)
	if err == nil || !strings.Contains(out, "wrong equality: relative versus absolute") {
		t.Fatalf("absoluteString mutant was not falsified semantically: %v\n%s", err, out)
	}
	t.Log("absoluteString mutant rejected by relative-versus-absolute equality witness")
}

const equalitySemanticsTest = `package foundation
import "testing"
func TestEqualitySemantics(t *testing.T) {
 h, err := Open("/System/Library/Frameworks/Foundation.framework/Foundation"); if err != nil { t.Fatal(err) }; defer h.Close()
 makeURL := func(s string, base *URL) *URL { v, err := h.NewURL(s, base); if err != nil || v == nil { t.Fatalf("construct %q: %v",s,err) }; t.Cleanup(func(){v.Close()}); return v }
 base := makeURL("http://a/",nil)
 a := makeURL("http://a/b",nil)
 same := makeURL("http://a/b",nil)
 different := makeURL("http://a/c",nil)
 relative := makeURL("b",base)
 for _, tt := range []struct{name string; a,b *URL; want bool}{{"same instance",a,a,true},{"equal values",a,same,true},{"distinct values",a,different,false},{"relative versus absolute",relative,a,false},{"reverse relative versus absolute",a,relative,false}} {
  got,err := h.URLEquals(tt.a,tt.b); if err != nil || got != tt.want { t.Fatalf("wrong equality: %s: got %v, %v; want %v",tt.name,got,err,tt.want) }
 }
 sa,_ := a.AbsoluteString(); sr,_ := relative.AbsoluteString(); if sa != sr { t.Fatalf("semantic oracle needs equal absolute strings: %q != %q",sa,sr) }
 closed := makeURL("http://a/b",nil); closed.Close()
 foreignHandle,err := Open("/System/Library/Frameworks/Foundation.framework/Foundation"); if err != nil {t.Fatal(err)}; defer foreignHandle.Close()
 foreign,err := foreignHandle.NewURL("http://a/b",nil); if err != nil {t.Fatal(err)}; defer foreign.Close()
 for _, v := range []*URL{nil,{},closed,foreign} {
  if _,err := h.URLEquals(v,a); err == nil { t.Fatal("invalid lhs accepted") }
  if _,err := h.URLEquals(a,v); err == nil { t.Fatal("invalid rhs accepted") }
 }
 if err := a.Close(); err != nil {t.Fatal(err)}
 if _,err := h.URLEquals(a,same); err == nil { t.Fatal("closed lhs accepted") }
 h.Close(); if _,err := h.URLEquals(same,same); err == nil { t.Fatal("closed library accepted") }
}
`
