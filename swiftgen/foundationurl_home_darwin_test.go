//go:build darwin

package swiftgen

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

func TestFoundationURLHomeDirectoryOptionalResult(t *testing.T) {
	f, err := swiftinterface.ParseModuleFile(foundationInterfacePath(t), "Foundation")
	if err != nil {
		t.Fatal(err)
	}
	var ds []swiftinterface.Decl
	for _, d := range f.Decls {
		d.Module = "Foundation"
		swiftinterface.Classify(&d, 0)
		if d.Kind == swiftinterface.KindStruct && d.Name == "URL" || d.ParentType == "URL" && (d.Name == "absoluteString" || d.Kind == swiftinterface.KindInit && len(d.Params) == 1 && d.Params[0].Label == "fileURLWithPath") || d.ParentType == "Foundation.URL" && d.Name == "homeDirectory" && (d.Kind == swiftinterface.KindFunc || d.Kind == swiftinterface.KindVar) {
			ds = append(ds, d)
		}
	}
	g := Generator{Module: "Foundation", Header: testHeader("Foundation"), MinimumMacOS: "26.0", Library: "/System/Library/Frameworks/Foundation.framework/Foundation", Decls: ds, Probe: resolveAll, ConformingReceivers: []string{"URL"}}
	r, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Bound) != 2 {
		t.Fatalf("bound=%+v refused=%+v", r.Bound, r.Refused)
	}
	found := false
	for _, b := range r.Bound {
		if b.GoName == "URLHomeDirectoryForUser" {
			found = true
			if !b.OptionalValue || !b.Plan.IndirectResult || b.Symbol != "$s10Foundation3URLV13homeDirectory7forUserACSgSS_tFZ" {
				t.Fatalf("bound=%+v", b)
			}
		}
	}
	if !found {
		t.Fatal("home directory lookup not bound")
	}

	r.Files["home_test.go"] = []byte(`package foundation
import ("testing"; "github.com/tmc/swiftgo/swiftgen")
func TestHomeOwnership(t *testing.T) {
 requireImage(t)
 for i:=0;i<100;i++ {
  v,err:=lib.URLHomeDirectoryForUser("root"); if err!=nil||v==nil {t.Fatalf("some: %v %v",v,err)}
  none,err:=lib.URLHomeDirectoryForUser("swiftgo-user-that-does-not-exist-20260912"); if err!=nil||none!=nil {t.Fatalf("none: %v %v",none,err)}
  got,err:=v.AbsoluteString(); if err!=nil||got=="" {t.Fatalf("retained some: %q %v",got,err)}
  if err:=v.Close();err!=nil {t.Fatal(err)}
  if _,err:=v.AbsoluteString();err==nil {t.Fatal("closed result readable")}
 }
 const n=256
 // A window of n calls that balances is the assertion, and it is read over
 // repeated windows rather than one. Foundation reaches getpwnam once per
 // call, and a getpwnam that finds no such user grows libSystem's
 // user-lookup cache in bursts of about 2000 blocks. That is measured with
 // no binding in the loop at all: 4096 raw getpwnam calls on a missing user
 // move this same counter by 2137, 460, 0, 0, 170, 0 ... in the same
 // magnitudes the binding path shows, while the same loop on an existing
 // user moves it by 4. The bursts are the platform's, they are not
 // proportional to n, and they land in an arbitrary window.
 //
 // Repeating is sound rather than a retry that launders a failure: a
 // binding that leaks k>=1 blocks per call moves a window by at least n,
 // always, so it can never produce a balanced window at any attempt. Only
 // the platform's burst can, and it is quiescent in most windows.
 for _,user:=range []string{"root","swiftgo-user-that-does-not-exist-20260912"} {
  balanced,last:=false,0
  for attempt:=0;attempt<16&&!balanced;attempt++ {
   before,err:=swiftgen.LiveBlocks(); if err!=nil {t.Fatal(err)}
   for i:=0;i<n;i++ {v,err:=lib.URLHomeDirectoryForUser(user);if err!=nil {t.Fatal(err)};if v!=nil {if err:=v.Close();err!=nil {t.Fatal(err)}}}
   after,err:=swiftgen.LiveBlocks();if err!=nil {t.Fatal(err)}
   last=after-before
   balanced=last<=n/4
   t.Logf("%s balanced live blocks: %d",user,last)
  }
  if !balanced {t.Fatalf("optional storage leak: no balanced window in 16 attempts, last %d",last)}
 }
 before,err:=swiftgen.LiveBlocks();if err!=nil {t.Fatal(err)}
 kept:=make([]*URL,0,n)
 for i:=0;i<n;i++ {v,err:=lib.URLHomeDirectoryForUser("root");if err!=nil||v==nil {t.Fatalf("leak control: %v",err)};kept=append(kept,v)}
 after,err:=swiftgen.LiveBlocks();if err!=nil {t.Fatal(err)}
 if after-before<n/2 {t.Fatalf("allocation control insensitive: %d",after-before)}
 for _,v:=range kept {if err:=v.Close();err!=nil {t.Fatal(err)}}
 recovered,err:=swiftgen.LiveBlocks();if err!=nil {t.Fatal(err)}
 if after-recovered<n/2 {t.Fatalf("destroy control insensitive: %d",after-recovered)}
 t.Logf("withheld-close control grew %d, recovered %d",after-before,after-recovered)

}
`)
	run := func(files map[string][]byte) (string, error) {
		dir := writeTempPackage(t, files)
		cmd := exec.Command("go", "test", "-timeout=900s", "-count=1", "-v", "-run", "^(TestDifferential|TestHomeOwnership)$", ".")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	out, err := run(r.Files)
	t.Log(out)
	if err != nil || !strings.Contains(out, "--- PASS: TestDifferential") || !strings.Contains(out, "--- PASS: TestHomeOwnership") || strings.Contains(out, "--- SKIP:") {
		t.Fatalf("native control: %v", err)
	}
	for _, mutation := range []struct{ name, from, to string }{
		{"always-none", "if tag == 1 {", "if tag <= 1 {"},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			files := make(map[string][]byte, len(r.Files))
			for name, data := range r.Files {
				files[name] = append([]byte(nil), data...)
			}
			source := string(files["foundation.gen.go"])
			if strings.Count(source, mutation.from) != 1 {
				t.Fatalf("mutation site count=%d", strings.Count(source, mutation.from))
			}
			files["foundation.gen.go"] = []byte(strings.Replace(source, mutation.from, mutation.to, 1))
			out, err := run(files)
			t.Log(out)
			if err == nil || !strings.Contains(out, "Go = ") || !strings.Contains(out, "Swift = ") {
				t.Fatalf("mutation lacked differential disagreement: %v", err)
			}
		})
	}
}

func TestOptionalOwnedFunctionResultBoundary(t *testing.T) {
	g := Generator{Module: "Foundation"}
	control := swiftinterface.Decl{Kind: swiftinterface.KindFunc, IsStatic: true, ParentType: "Foundation.URL", Name: "homeDirectory", Params: []swiftinterface.Param{{Label: "forUser", Type: "Swift.String"}}, Results: []string{"Foundation.URL?"}}
	if !g.optionalOwnedFunctionResult(&control) {
		t.Fatal("control refused")
	}
	for _, tc := range []struct {
		name   string
		change func(*swiftinterface.Decl)
	}{
		{"instance", func(d *swiftinterface.Decl) { d.IsStatic = false }},
		{"throwing", func(d *swiftinterface.Decl) { d.IsThrows = true }},
		{"async", func(d *swiftinterface.Decl) { d.IsAsync = true }},
		{"free", func(d *swiftinterface.Decl) { d.ParentType = ""; d.IsStatic = false }},
		{"foreign-module", func(d *swiftinterface.Decl) { d.ManglingModule = "Other" }},
		{"unknown-module", func(d *swiftinterface.Decl) { d.ManglingModuleUnread = true }},
		{"foreign-nominal", func(d *swiftinterface.Decl) { d.ParentType = "Other.URL" }},
		{"other-method", func(d *swiftinterface.Decl) { d.Name = "lookup" }},
		{"other-label", func(d *swiftinterface.Decl) { d.Params[0].Label = "user" }},
		{"other-argument", func(d *swiftinterface.Decl) { d.Params[0].Type = "Swift.Int" }},
		{"inout", func(d *swiftinterface.Decl) { d.Params[0].InOut = true }},
		{"consuming", func(d *swiftinterface.Decl) { d.Params[0].Ownership = "consuming" }},
		{"owned", func(d *swiftinterface.Decl) { d.Params[0].Ownership = "__owned" }},
		{"other-payload", func(d *swiftinterface.Decl) { d.Results[0] = "Foundation.Date?" }},
		{"nested-optional", func(d *swiftinterface.Decl) { d.Results[0] = "Foundation.URL??" }},
		{"plain-result", func(d *swiftinterface.Decl) { d.Results[0] = "Foundation.URL" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := control
			d.Params = append([]swiftinterface.Param(nil), control.Params...)
			d.Results = append([]string(nil), control.Results...)
			tc.change(&d)
			if g.optionalOwnedFunctionResult(&d) {
				t.Fatal("unmeasured shape admitted")
			}
		})
	}
}
