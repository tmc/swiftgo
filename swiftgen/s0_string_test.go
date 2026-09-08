package swiftgen

import (
	"github.com/tmc/swiftgo/swiftinterface"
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
