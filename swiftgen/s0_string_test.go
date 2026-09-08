package swiftgen

import (
	"github.com/tmc/swiftgo/swiftinterface"
	"strings"
	"testing"
)

func TestS0StringGetterAdmission(t *testing.T) {
	d := directFunc("installA", []swiftinterface.Param{{Type: "() -> Swift.String", Escaping: true}}, "Swift.Int")
	g := Generator{Module: "stringprep", Header: testHeader("stringprep"), MinimumMacOS: "26.0", Library: "libstringprep.dylib", Decls: []swiftinterface.Decl{d}, Probe: resolveAll}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Bound) != 1 || len(res.Refused) != 0 {
		t.Fatalf("String getter admission: bound=%d refused=%+v", len(res.Bound), res.Refused)
	}
}

func TestS0RejectsUnclassifiedDeclaration(t *testing.T) {
	d := swiftinterface.Decl{Module: "stringprep", Name: "readA", Kind: swiftinterface.KindFunc, Results: []string{"Swift.String"}}
	g := Generator{Module: "stringprep", Header: testHeader("stringprep"), MinimumMacOS: "26.0", Library: "libstringprep.dylib", Decls: []swiftinterface.Decl{d}, Probe: resolveAll}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Bound) != 0 || len(res.Refused) != 1 {
		t.Fatalf("bound=%+v refused=%+v", res.Bound, res.Refused)
	}
	if !strings.Contains(res.Refused[0].Reason, "no classification") {
		t.Fatalf("refusal=%q, want missing classification", res.Refused[0].Reason)
	}
}

func TestS0RejectsUnlistedVoidDeclaration(t *testing.T) {
	d := directFunc("clearA", nil, "")
	g := Generator{Module: "stringprep", Header: testHeader("stringprep"), MinimumMacOS: "26.0", Library: "libstringprep.dylib", Decls: []swiftinterface.Decl{d}, Probe: resolveAll, VoidFuncs: []string{"clearB"}}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Bound) != 0 || len(res.Refused) != 1 {
		t.Fatalf("bound=%+v refused=%+v", res.Bound, res.Refused)
	}
	if !strings.Contains(res.Refused[0].Reason, "returns Void") {
		t.Fatalf("refusal=%q, want Void refusal", res.Refused[0].Reason)
	}
}
