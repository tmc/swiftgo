package swiftgen

import (
	"github.com/tmc/swiftgo/swiftinterface"
	"testing"
)

func TestURLPercentEncodedAdmission(t *testing.T) {
	base := swiftinterface.Decl{Module: "Foundation", ParentType: "URL", ParentKind: swiftinterface.KindStruct, Kind: swiftinterface.KindFunc, Name: "query", Params: []swiftinterface.Param{{Label: "percentEncoded", Type: "Swift.Bool"}}, Results: []string{"Swift.String?"}}
	if !urlEncodedStringMethod(&base) {
		t.Fatal("control refused")
	}
	path := base
	path.Name = "path"
	path.Results = []string{"Swift.String"}
	if !urlEncodedStringMethod(&path) {
		t.Fatal("path control refused")
	}
	for _, tc := range []struct {
		name   string
		change func(*swiftinterface.Decl)
	}{
		{"foreign module", func(d *swiftinterface.Decl) { d.Module = "Other" }},
		{"foreign receiver", func(d *swiftinterface.Decl) { d.ParentType = "URLComponents" }},
		{"class", func(d *swiftinterface.Decl) { d.ParentKind = swiftinterface.KindClass }},
		{"frozen", func(d *swiftinterface.Decl) { d.ParentFrozen = true }},
		{"generic parent", func(d *swiftinterface.Decl) { d.ParentGeneric = true }},
		{"extension", func(d *swiftinterface.Decl) { d.Scope = swiftinterface.ScopeExtension }},
		{"different method", func(d *swiftinterface.Decl) { d.Name = "description" }},
		{"static", func(d *swiftinterface.Decl) { d.IsStatic = true }},
		{"mutating", func(d *swiftinterface.Decl) { d.IsMutating = true }},
		{"throwing", func(d *swiftinterface.Decl) { d.IsThrows = true }},
		{"async", func(d *swiftinterface.Decl) { d.IsAsync = true }},
		{"result", func(d *swiftinterface.Decl) { d.Results = []string{"Swift.String"} }},
		{"argument", func(d *swiftinterface.Decl) {
			d.Params = []swiftinterface.Param{{Label: "percentEncoded", Type: "Swift.Int"}}
		}},
		{"owned", func(d *swiftinterface.Decl) {
			d.Params = []swiftinterface.Param{{Label: "percentEncoded", Type: "Swift.Bool", Ownership: "__owned"}}
		}},
		{"inout", func(d *swiftinterface.Decl) {
			d.Params = []swiftinterface.Param{{Label: "percentEncoded", Type: "Swift.Bool", InOut: true}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := base
			tc.change(&d)
			if urlEncodedStringMethod(&d) {
				t.Fatal("unmeasured shape admitted")
			}
		})
	}
}
