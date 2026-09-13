package swiftgen

import (
	"github.com/tmc/swiftgo/swiftinterface"
	"testing"
)

func TestURLQueryItemInitializerAdmission(t *testing.T) {
	base := swiftinterface.Decl{Module: "Foundation", ParentType: "URLQueryItem", ParentKind: swiftinterface.KindStruct, Scope: swiftinterface.ScopeType, Kind: swiftinterface.KindInit, Verdict: swiftinterface.VerdictUnmeasured, Params: []swiftinterface.Param{{Label: "name", Type: "Swift.String", Ownership: "__shared"}, {Label: "value", Type: "Swift.String?", Ownership: "__shared"}}}
	g := Generator{Module: "Foundation"}
	if !g.urlQueryItemInitializer(&base) {
		t.Fatal("control refused")
	}
	for _, tt := range []struct {
		name   string
		mutate func(*swiftinterface.Decl)
	}{
		{"foreign mangling module", func(d *swiftinterface.Decl) { d.ManglingModule = "Other" }},
		{"foreign nominal", func(d *swiftinterface.Decl) { d.ParentType = "Other" }},
		{"extension", func(d *swiftinterface.Decl) { d.Scope = swiftinterface.ScopeExtension }},
		{"class", func(d *swiftinterface.Decl) { d.ParentKind = swiftinterface.KindClass }},
		{"frozen", func(d *swiftinterface.Decl) { d.ParentFrozen = true }},
		{"generic parent", func(d *swiftinterface.Decl) { d.ParentGeneric = true }},
		{"throwing", func(d *swiftinterface.Decl) { d.IsThrows = true }},
		{"async", func(d *swiftinterface.Decl) { d.IsAsync = true }},
		{"static", func(d *swiftinterface.Decl) { d.IsStatic = true }},
		{"failable", func(d *swiftinterface.Decl) { d.InitFailability = swiftinterface.FailableOptional }},
		{"wrong arity", func(d *swiftinterface.Decl) { d.Params = d.Params[:1] }},
		{"owned", func(d *swiftinterface.Decl) { d.Params[1].Ownership = "__owned" }},
		{"plain ownership", func(d *swiftinterface.Decl) { d.Params[1].Ownership = "" }},
		{"inout", func(d *swiftinterface.Decl) { d.Params[1].InOut = true }},
		{"escaping", func(d *swiftinterface.Decl) { d.Params[1].Escaping = true }},
		{"wrong label", func(d *swiftinterface.Decl) { d.Params[1].Label = "other" }},
		{"nested optional", func(d *swiftinterface.Decl) { d.Params[1].Type = "Swift.String??" }},
		{"other refusal", func(d *swiftinterface.Decl) { d.Verdict = swiftinterface.VerdictUnsupportedShape }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := base
			d.Params = append([]swiftinterface.Param(nil), base.Params...)
			tt.mutate(&d)
			if g.urlQueryItemInitializer(&d) {
				t.Fatal("negative admitted")
			}
		})
	}
	for _, ownership := range []string{"", "__owned", "consuming", "unknown"} {
		for i := range base.Params {
			params := append([]swiftinterface.Param(nil), base.Params...)
			params[i].Ownership = ownership
			if receiverParamsMatch(params, []string{"string", "OptionalString"}, []string{"name", "value"}, "URLQueryItem", "Foundation") {
				t.Fatalf("ownership sibling %d %q credited", i, ownership)
			}
		}
	}
	if _, _, _, ok := g.receiverParamShapesOf("Other", base.Params); ok {
		t.Fatal("optional String escaped nominal gate")
	}
	if _, _, _, ok := g.receiverParamShapes(base.Params); ok {
		t.Fatal("optional String escaped initializer gate")
	}
}

func TestURLQueryItemSetterAdmission(t *testing.T) {
	if !urlSetter("Foundation", "URLQueryItem", "string") || !urlSetter("Foundation", "URLQueryItem", "OptionalString") {
		t.Fatal("measured query-item setter refused")
	}
	if urlSetter("Foundation", "URLQueryItem", "OptionalInt") || urlSetter("Other", "URLQueryItem", "OptionalString") {
		t.Fatal("unmeasured query-item setter admitted")
	}
}
