package swiftgen

import (
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
)

func TestSelectedNonfrozenStructUsesReceiverBuilder(t *testing.T) {
	g := selectedStructGenerator(false)
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Receivers) != 1 || len(res.Accepted) != 2 || len(res.Refused) != 0 {
		t.Fatalf("receivers=%d accepted=%d refused=%d", len(res.Receivers), len(res.Accepted), len(res.Refused))
	}
	r := res.Receivers[0]
	if r.IsClass || !r.InitPlan.IndirectResult || r.InitPlan.Result.Kind != swiftcall.ResultNone {
		t.Fatalf("receiver = %+v, want non-class indirect initializer", r)
	}
	if len(r.Properties) != 1 {
		t.Fatalf("properties=%d, want 1", len(r.Properties))
	}
	p := r.Properties[0]
	if p.GetterPlan.Self != swiftcall.SelfPointer || p.GetterPlan.Result.Kind != swiftcall.ResultInt || p.GetterPlan.Result.Count != 1 {
		t.Fatalf("getter plan = %+v, want one-word Int with pointer self", p.GetterPlan)
	}
	src := string(res.Files["demo.gen.go"])
	for _, want := range []string{"value *swiftruntime.ManagedValue", "swiftruntime.NewManagedValue(typ)", "value.SetInitialized()", "func (v *ActionIdentifier) RawValue()"} {
		if !strings.Contains(src, want) {
			t.Errorf("generated source missing %q", want)
		}
	}
}

func TestSelectedFrozenStructIsRefused(t *testing.T) {
	g := selectedStructGenerator(true)
	_, err := g.Generate()
	if err == nil || !strings.Contains(err.Error(), "only nonfrozen nongeneric structs are supported") {
		t.Fatalf("Generate error = %v", err)
	}
}

func selectedStructGenerator(frozen bool) Generator {
	init := swiftinterface.Decl{
		Module: "Demo", ParentType: "ActionIdentifier", ParentKind: swiftinterface.KindStruct,
		Scope: swiftinterface.ScopeType, ScopeName: "ActionIdentifier", ParentFrozen: frozen,
		Kind: swiftinterface.KindInit, Params: []swiftinterface.Param{{Label: "rawValue", Type: "Swift.Int"}}, Verdict: swiftinterface.VerdictDirect,
	}
	property := swiftinterface.Decl{
		Module: "Demo", ParentType: "ActionIdentifier", ParentKind: swiftinterface.KindStruct,
		Scope: swiftinterface.ScopeType, ScopeName: "ActionIdentifier", ParentFrozen: frozen,
		Kind: swiftinterface.KindVar, Name: "rawValue", Results: []string{"Swift.Int"}, IsLet: true, Verdict: swiftinterface.VerdictDirect,
	}
	return Generator{
		Module: "Demo", Header: testHeader("Demo"), MinimumMacOS: "26.0", Library: "libDemo.dylib",
		Probe: resolveAll, Decls: []swiftinterface.Decl{init, property},
		Selection: &Selection{Module: "Demo", Receivers: []ReceiverSelection{{
			Kind: swiftinterface.KindStruct, Name: "ActionIdentifier",
			Initializers: []Signature{{Labels: []string{"rawValue"}, Params: []string{"Swift.Int"}}},
			Members:      []MemberSelection{{Kind: swiftinterface.KindVar, Name: "rawValue"}},
		}}},
	}
}
