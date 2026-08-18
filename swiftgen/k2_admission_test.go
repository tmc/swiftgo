package swiftgen

import (
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// k2Chain builds a generator over a two-type module in the shape K2 measured:
// a resilient struct that conforms to a protocol, constructs, mutates itself
// through a buffer, and answers a second resilient struct.
//
// The probe accepts every symbol, because what is under test here is the
// ADMISSION and not the resolution. Resolution is what the K1 and K2 gates in
// internal/cryptokit exercise, against the shipped framework.
func k2Chain(chains ...string) (*Generator, []swiftinterface.Decl) {
	member := func(d swiftinterface.Decl) swiftinterface.Decl {
		d.Module = "m"
		d.Scope = swiftinterface.ScopeType
		d.ScopeName = d.ParentType
		d.ParentKind = swiftinterface.KindStruct
		d.IsPublic = true
		return d
	}
	decls := []swiftinterface.Decl{
		// The two nominals themselves, at file scope. They are what
		// says which module the types mangle in.
		{Module: "m", Kind: swiftinterface.KindStruct, Name: "Hasher", Scope: swiftinterface.ScopeTopLevel, IsPublic: true},
		{Module: "m", Kind: swiftinterface.KindStruct, Name: "Answer", Scope: swiftinterface.ScopeTopLevel, IsPublic: true},
		member(swiftinterface.Decl{Kind: swiftinterface.KindInit, ParentType: "Hasher",
			ParentHasInheritance: true, Verdict: swiftinterface.VerdictDirect}),
		member(swiftinterface.Decl{Kind: swiftinterface.KindFunc, Name: "update", ParentType: "Hasher",
			ParentHasInheritance: true, IsMutating: true,
			Params:  []swiftinterface.Param{{Label: "bufferPointer", Name: "bufferPointer", Type: "Swift.UnsafeRawBufferPointer"}},
			Verdict: swiftinterface.VerdictMutatingSelf, Reason: "mutating method; self is inout and its storage is unmeasured"}),
		member(swiftinterface.Decl{Kind: swiftinterface.KindFunc, Name: "finalize", ParentType: "Hasher",
			ParentHasInheritance: true, Results: []string{"m.Hasher.Digest"},
			Verdict: swiftinterface.VerdictDirect}),
		member(swiftinterface.Decl{Kind: swiftinterface.KindVar, Name: "byteCount", ParentType: "Answer",
			Results: []string{"Swift.Int"}, IsStatic: true, Verdict: swiftinterface.VerdictDirect}),
	}
	g := &Generator{
		Module: "m", MinimumMacOS: "26.0",
		Probe:       func(string) error { return nil },
		Typealiases: map[string]string{"m.Hasher.Digest": "m.Answer"},
		ValueChains: chains,
		Decls:       decls,
	}
	return g, decls
}

// TestK2ValueChainAdmissionIsOptIn requires the opt-in to be the admission
// rather than a filter over one.
//
// Without it the three members keep the refusals they had before K2: the
// conforming parent for all three, which is a generator policy, and never a
// silently different answer.
func TestK2ValueChainAdmissionIsOptIn(t *testing.T) {
	silent, decls := k2Chain()
	receivers, _ := silent.receiverBindings()
	if len(receivers) != 0 {
		t.Fatalf("a conforming struct was wrapped with no value chain admitted: %d receivers", len(receivers))
	}
	for i := range decls {
		d := &decls[i]
		if d.ParentType != "Hasher" {
			continue
		}
		// false: this asserts the refusal a NON-admitted conforming
		// parent gets. V1 gave receiverRefusal a second argument for
		// its own admission after K2 branched, and the two admissions
		// are independent — a type K2 did not admit must still see the
		// pre-K2 reason whether or not V1 admits it.
		if why := receiverRefusal(d, false); why != "receiver parent has inheritance or conformance" {
			t.Errorf("%s %q refused with %q, want the pre-K2 reason", d.Kind, d.Name, why)
		}
	}

	told, _ := k2Chain("Hasher")
	receivers, _ = told.receiverBindings()
	if len(receivers) != 1 {
		t.Fatalf("the admitted chain produced %d receivers, want 1", len(receivers))
	}
	r := receivers[0]
	if len(r.Methods) != 2 {
		t.Fatalf("the admitted chain bound %d methods, want 2 (update and finalize)", len(r.Methods))
	}
	byName := map[string]MethodBinding{}
	for _, m := range r.Methods {
		byName[m.GoName] = m
	}

	update, ok := byName["Update"]
	if !ok {
		t.Fatal("update was not bound")
	}
	if !update.Mutating {
		t.Error("update is not marked mutating")
	}
	if update.Result != "" || update.ValueResult != "" {
		t.Errorf("update answers %q/%q, want Void", update.Result, update.ValueResult)
	}
	if len(update.Params) != 1 || update.Params[0] != "[]byte" {
		t.Errorf("update takes %v, want []byte", update.Params)
	}
	// Two words, both integer, in x0 and x1: the start and the END.
	if len(update.Plan.Args) != 2 {
		t.Fatalf("update places %d arguments, want 2", len(update.Plan.Args))
	}
	for i, a := range update.Plan.Args {
		if a.Kind != swiftcall.KindInt || a.Reg != i {
			t.Errorf("update argument %d is %+v, want an integer word in x%d", i, a, i)
		}
	}
	if update.Plan.Self != swiftcall.SelfPointer {
		t.Errorf("update's self kind is %v, want SelfPointer", update.Plan.Self)
	}
	if update.Plan.IndirectResult {
		t.Error("update declares an indirect result and answers Void")
	}

	finalize, ok := byName["Finalize"]
	if !ok {
		t.Fatal("finalize was not bound")
	}
	// The typealias was followed: the declaration says m.Hasher.Digest and
	// the owned value is m.Answer.
	if finalize.ValueResult != "Answer" || finalize.Result != "*Answer" {
		t.Errorf("finalize answers %q as Go %q, want the resolved alias Answer", finalize.ValueResult, finalize.Result)
	}
	if !finalize.Plan.IndirectResult {
		t.Error("finalize does not declare an indirect result")
	}
	if finalize.Plan.Self != swiftcall.SelfPointer {
		t.Errorf("finalize's self kind is %v, want SelfPointer", finalize.Plan.Self)
	}
}

// TestK2ValueChainRefusesEveryShapeItDidNotMeasure names each refusal, because
// an admission that widened further than the measurement would be invisible
// otherwise.
func TestK2ValueChainRefusesEveryShapeItDidNotMeasure(t *testing.T) {
	base := func() swiftinterface.Decl {
		return swiftinterface.Decl{
			Module: "m", Kind: swiftinterface.KindFunc, Name: "f",
			Scope: swiftinterface.ScopeType, ScopeName: "Hasher", ParentType: "Hasher",
			ParentKind: swiftinterface.KindStruct, ParentHasInheritance: true, IsPublic: true,
			IsMutating: true, Verdict: swiftinterface.VerdictMutatingSelf,
		}
	}
	for _, row := range []struct {
		name string
		with func(*swiftinterface.Decl)
	}{
		{"a mutating method that also answers a value: the write through the self register and the answer are two effects and only the first was measured",
			func(d *swiftinterface.Decl) { d.Results = []string{"Swift.Int"} }},
		{"a throwing mutating method: x21 and the self store are separate measurements",
			func(d *swiftinterface.Decl) { d.IsThrows = true }},
		{"an async mutating method: the self register at entry is not the self register on resume",
			func(d *swiftinterface.Decl) { d.IsAsync = true }},
		{"a static mutating method: there is no receiver value at all",
			func(d *swiftinterface.Decl) { d.IsStatic = true }},
		{"a non-mutating Void method: its only evidence would be that it did not crash",
			func(d *swiftinterface.Decl) { d.IsMutating = false; d.Verdict = swiftinterface.VerdictDirect }},
		{"a parameter that is neither a whole integer word nor an UnsafeRawBufferPointer",
			func(d *swiftinterface.Decl) {
				d.Params = []swiftinterface.Param{{Type: "Swift.String"}}
			}},
		{"an inout parameter beside the inout self",
			func(d *swiftinterface.Decl) {
				d.Params = []swiftinterface.Param{{Type: "Swift.Int", InOut: true}}
			}},
		{"a result naming a type this module does not declare in a body",
			func(d *swiftinterface.Decl) {
				d.IsMutating = false
				d.Verdict = swiftinterface.VerdictDirect
				d.Results = []string{"Foundation.Data"}
			}},
	} {
		t.Run(row.name, func(t *testing.T) {
			g, _ := k2Chain("Hasher")
			d := base()
			row.with(&d)
			gr := &receiverGroup{name: "Hasher", kind: swiftmangle.Struct, manglingModule: "m"}
			if mb, ok := g.valueChainMethodBinding(&d, gr, "Hasher", "F"); ok {
				t.Errorf("the value chain bound %+v; this shape was not measured", mb)
			}
		})
	}
}

// TestK2AnOptedInTypeStillNeedsToBeAResilientStruct requires the conformance
// lift to be exactly that and nothing more: naming a type does not make a
// frozen struct, a generic one, a class or an enum into a value chain.
func TestK2AnOptedInTypeStillNeedsToBeAResilientStruct(t *testing.T) {
	for _, row := range []struct {
		name string
		with func(*swiftinterface.Decl)
	}{
		{"frozen", func(d *swiftinterface.Decl) { d.ParentFrozen = true }},
		{"generic", func(d *swiftinterface.Decl) { d.ParentGeneric = true }},
		{"a class", func(d *swiftinterface.Decl) { d.ParentKind = swiftinterface.KindClass }},
		{"an enum", func(d *swiftinterface.Decl) { d.ParentKind = swiftinterface.KindEnum }},
	} {
		t.Run(row.name, func(t *testing.T) {
			g, decls := k2Chain("Hasher")
			for i := range g.Decls {
				if g.Decls[i].ParentType == "Hasher" {
					row.with(&g.Decls[i])
				}
			}
			_ = decls
			receivers, _ := g.receiverBindings()
			for _, r := range receivers {
				if r.TypeName == "Hasher" {
					t.Errorf("a %s parent named in ValueChains was still wrapped", row.name)
				}
			}
		})
	}
}
