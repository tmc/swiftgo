package swiftgen

import (
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

func nestedExtensionGenerator(introduced string) *Generator {
	member := func(d swiftinterface.Decl) swiftinterface.Decl {
		d.Module = "m"
		d.Scope = swiftinterface.ScopeType
		d.ScopeName = "Outer.Inner"
		d.ParentType = "Outer.Inner"
		d.ParentKind = swiftinterface.KindStruct
		d.NestedInExtension = true
		d.IsPublic = true
		return d
	}
	init := member(swiftinterface.Decl{Kind: swiftinterface.KindInit, Verdict: swiftinterface.VerdictDirect})
	if introduced != "" {
		init.Availability = []swiftinterface.Availability{{Platform: "macOS", Introduced: introduced}}
	}
	return &Generator{
		Module:       "m",
		MinimumMacOS: "26.0",
		Probe:        func(string) error { return nil },
		Decls: []swiftinterface.Decl{
			{Module: "m", Kind: swiftinterface.KindStruct, Name: "Outer", Scope: swiftinterface.ScopeTopLevel, IsPublic: true},
			{Module: "m", Kind: swiftinterface.KindStruct, Name: "Inner", Scope: swiftinterface.ScopeType, ParentType: "Outer", NestedInExtension: true, IsPublic: true},
			init,
			member(swiftinterface.Decl{Kind: swiftinterface.KindVar, Name: "count", Results: []string{"Swift.Int"}, Verdict: swiftinterface.VerdictDirect}),
		},
	}
}

// TestNestedExtensionNominalUsesOrdinaryReceiverAdmission pins the absence of
// a separate nested-extension ABI boundary. The nominal still has to satisfy
// every ordinary receiver predicate and resolve every symbol.
func TestNestedExtensionNominalUsesOrdinaryReceiverAdmission(t *testing.T) {
	g := nestedExtensionGenerator("")
	receivers, _ := g.receiverBindings()
	if len(receivers) != 1 {
		t.Fatalf("nested-extension nominal produced %d receivers, want 1", len(receivers))
	}
	if got := receivers[0].TypeName; got != "Outer.Inner" {
		t.Fatalf("receiver type = %q, want Outer.Inner", got)
	}
	if receivers[0].Initializer == "" {
		t.Fatal("nested-extension receiver has no initializer")
	}
}

// TestNestedExtensionAvailabilityKeepsItsReason proves that removing the
// admission skip does not turn an unavailable nested declaration into either
// a binding or a generic receiver-shape refusal.
func TestNestedExtensionAvailabilityKeepsItsReason(t *testing.T) {
	g := nestedExtensionGenerator("99.0")
	_, naming := g.receiverBindings()
	init := &g.Decls[2]
	const want = "unavailable: introduced in macOS 99.0; the target is macOS 26.0"
	if got := naming[init]; got != want {
		t.Fatalf("nested initializer refusal = %q, want %q", got, want)
	}
}
