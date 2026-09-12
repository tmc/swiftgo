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
func k2Chain() (*Generator, []swiftinterface.Decl) {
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
		Decls:       decls,
	}
	return g, decls
}

// TestK2ValueChainAdmissionIsByShape requires the shape to be the admission:
// a resilient struct with members written in its own body is a value chain
// without anyone naming it. The sole-cause knob that turns the chain off is
// what the tests measuring the chain's movement use for their baseline, and
// with it set every member keeps the refusal it had before K2 — the
// classifier's verdict, which admission does not move.
func TestK2ValueChainAdmissionIsByShape(t *testing.T) {
	silent, decls := k2Chain()
	silent.valueChainsOff = true
	receivers, _ := silent.receiverBindings()
	if len(receivers) != 0 {
		t.Fatalf("with the chain off, a conforming struct was wrapped: %d receivers", len(receivers))
	}
	for i := range decls {
		d := &decls[i]
		if d.ParentType != "Hasher" {
			continue
		}
		want := map[string]string{
			"":         "initializer is ambiguous or unsupported",
			"update":   "mutating-self: mutating method; self is inout and its storage is unmeasured",
			"finalize": "receiver method is ambiguous or unsupported",
		}[d.Name]
		if why := receiverRefusal(d, false); why != want {
			t.Errorf("%s %q refused with %q, want %q", d.Kind, d.Name, why, want)
		}
	}

	byShape, _ := k2Chain()
	receivers, _ = byShape.receiverBindings()
	if len(receivers) != 1 {
		t.Fatalf("the chain produced %d receivers, want 1", len(receivers))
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
		// This row is the finalize shape, which is admitted, with
		// nothing varying but throws: so it isolates the pairing and
		// not the result. A throwing mutating Void method IS now
		// admitted; TestK2ValueChainAdmitsAThrowingMutatingVoidMethod
		// is that side and says what was measured.
		{"a throwing method that also answers a value: x8 and x21 are spent on one call, and whether the callee leaves the indirect-result storage alone on the thrown path was not measured",
			func(d *swiftinterface.Decl) {
				d.IsMutating = false
				d.Verdict = swiftinterface.VerdictDirect
				d.IsThrows = true
				d.Results = []string{"m.Hasher.Digest"}
			}},
		{"an async mutating method: the self register at entry is not the self register on resume",
			func(d *swiftinterface.Decl) { d.IsAsync = true }},
		{"a static mutating method: there is no receiver value at all",
			func(d *swiftinterface.Decl) { d.IsStatic = true }},
		{"a non-mutating Void method: its only evidence would be that it did not crash",
			func(d *swiftinterface.Decl) { d.IsMutating = false; d.Verdict = swiftinterface.VerdictDirect }},
		{"a Double parameter: it travels in the float file and valueChainPlacements spends integer registers only",
			func(d *swiftinterface.Decl) {
				d.Params = []swiftinterface.Param{{Type: "Swift.Double"}}
			}},
		{"a parameter that is neither an integer word, a String nor an UnsafeRawBufferPointer",
			func(d *swiftinterface.Decl) {
				d.Params = []swiftinterface.Param{{Type: "Foundation.Data"}}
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
			g, _ := k2Chain()
			d := base()
			row.with(&d)
			gr := &receiverGroup{name: "Hasher", kind: swiftmangle.Struct, manglingModule: "m"}
			if mb, ok := g.valueChainMethodBinding(&d, gr, "Hasher", "F"); ok {
				t.Errorf("the value chain bound %+v; this shape was not measured", mb)
			}
		})
	}
}

// TestK2ValueChainAdmitsAStringParameter is the other side of the table
// above: a String parameter IS measured, so refusing it would be a hole
// rather than a disclosure.
//
// The convention is the initializer's -- the two String words in x0/x1 beside
// an indirect result -- with the receiver's own storage in the self register
// instead of a metatype. It was measured on
// Foundation.URL.appendingPathComponent(_:) and is gated, outside any
// generated differential, by
// TestURLPathCompositionAgreesWithSwiftAndWithFilepath in
// example/localefacts/internal/foundation.
func TestK2ValueChainAdmitsAStringParameter(t *testing.T) {
	for _, params := range [][]swiftinterface.Param{
		{{Type: "Swift.String"}},
		{{Type: "Swift.String"}, {Type: "Swift.Bool"}},
	} {
		g, _ := k2Chain()
		// A mutating Void method, which is the shape the value chain
		// admits with nothing else varying.
		d := swiftinterface.Decl{
			Module: "m", Kind: swiftinterface.KindFunc, Name: "f",
			Scope: swiftinterface.ScopeType, ScopeName: "Hasher", ParentType: "Hasher",
			ParentKind: swiftinterface.KindStruct, ParentHasInheritance: true, IsPublic: true,
			IsMutating: true, Verdict: swiftinterface.VerdictMutatingSelf,
			Params: params,
		}
		gr := &receiverGroup{name: "Hasher", kind: swiftmangle.Struct, manglingModule: "m"}
		mb, ok := g.valueChainMethodBinding(&d, gr, "Hasher", "F")
		if !ok {
			t.Fatalf("%v: the value chain refused a String parameter, which is measured", params)
		}
		if got := mb.Plan.Args[0]; got.Count != 2 || got.Kind != swiftcall.KindInt || got.Reg != 0 {
			t.Errorf("%v: the String landed as %+v, want two integer words at register 0", params, got)
		}
		if len(params) == 2 {
			if got := mb.Plan.Args[1]; got.Reg != 2 {
				t.Errorf("%v: the argument after the String landed at register %d, want 2: the String consumed x0 and x1", params, got.Reg)
			}
		}
	}
}

// TestK2ValueChainAdmitsAThrowingMutatingVoidMethod is the other side of the
// throwing row in the table above: on the Void path a throw costs exactly one
// register and moves nothing else, so refusing it was refusing a register.
//
// Measured caller-side against the shipped Foundation on
// Foundation.URL.setResourceValues(_:), a mutating throwing Void method that
// takes one resilient struct. swiftc -O emits `mov x20, <url storage> ;
// mov x0, <values storage> ; mov x21, #0 ; bl ...` and reads x21 after the
// branch: self is still the self register, the argument is still x0, and x21
// is the whole difference. [swiftcall.Plan.Throws] is the field that spends
// it. The end-to-end gate is
// TestFoundationURLSetResourceValues, whose calibration arm clears exactly
// this flag and requires the differential to stop seeing the throw.
func TestK2ValueChainAdmitsAThrowingMutatingVoidMethod(t *testing.T) {
	g, _ := k2Chain()
	d := swiftinterface.Decl{
		Module: "m", Kind: swiftinterface.KindFunc, Name: "f",
		Scope: swiftinterface.ScopeType, ScopeName: "Hasher", ParentType: "Hasher",
		ParentKind: swiftinterface.KindStruct, ParentHasInheritance: true, IsPublic: true,
		IsMutating: true, IsThrows: true, Verdict: swiftinterface.VerdictMutatingSelf,
	}
	gr := &receiverGroup{name: "Hasher", kind: swiftmangle.Struct, manglingModule: "m"}
	mb, ok := g.valueChainMethodBinding(&d, gr, "Hasher", "F")
	if !ok {
		t.Fatal("the value chain refused a throwing mutating Void method, which is measured")
	}
	if !mb.Throws || !mb.Plan.Throws {
		t.Errorf("binding records Throws=%v and Plan.Throws=%v, want both true: without the plan flag x21 is never zeroed and every throw reports success", mb.Throws, mb.Plan.Throws)
	}
	if mb.Plan.Self != swiftcall.SelfPointer {
		t.Errorf("self kind is %v, want SelfPointer: the throw does not move self", mb.Plan.Self)
	}
	if mb.Plan.IndirectResult {
		t.Error("a throwing Void method declares an indirect result; x8 is not spent on this path")
	}
}

// TestK2AValueChainIsOnlyAResilientStruct requires the conformance lift to
// be exactly that and nothing more: a frozen struct, a generic one, a class
// and an enum are not value chains, whatever members they carry.
func TestK2AValueChainIsOnlyAResilientStruct(t *testing.T) {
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
			g, _ := k2Chain()
			for i := range g.Decls {
				if g.Decls[i].ParentType == "Hasher" {
					row.with(&g.Decls[i])
				}
			}
			receivers, _ := g.receiverBindings()
			for _, r := range receivers {
				if r.TypeName == "Hasher" {
					t.Errorf("a %s parent was still wrapped as a value chain", row.name)
				}
			}
		})
	}
}

func TestValueChainStructParameterOwnership(t *testing.T) {
	for _, tt := range []struct {
		ownership string
		want      bool
	}{
		{"", true},
		{"borrowing", true},
		{"__shared", true},
		{"consuming", false},
		{"__owned", false},
		{"unknown", false},
	} {
		t.Run(tt.ownership, func(t *testing.T) {
			g, _ := k2Chain()
			g.Decls = append(g.Decls, swiftinterface.Decl{
				Module: "m", Kind: swiftinterface.KindVar, Name: "state", IsPublic: true,
				Scope: swiftinterface.ScopeType, ScopeName: "Hasher", ParentType: "Hasher",
				ParentKind: swiftinterface.KindStruct, Results: []string{"Swift.Bool?"},
				Accessors: []string{"get", "set"},
			})
			_, _, ok := g.valueChainParams([]swiftinterface.Param{{Type: "m.Hasher", Ownership: tt.ownership}})
			if ok != tt.want {
				t.Fatalf("ownership %q admitted=%v, want %v", tt.ownership, ok, tt.want)
			}
		})
	}
}

func TestValueChainStructParameterRegeneration(t *testing.T) {
	g, _ := k2Chain()
	g.Header = testHeader("m")
	g.Library = "libm.dylib"
	g.Decls = append(g.Decls, swiftinterface.Decl{
		Module: "m", Kind: swiftinterface.KindFunc, Name: "apply", IsPublic: true,
		Scope: swiftinterface.ScopeType, ScopeName: "Hasher", ParentType: "Hasher",
		ParentKind: swiftinterface.KindStruct, IsMutating: true, IsThrows: true,
		Verdict: swiftinterface.VerdictMutatingSelf,
		Params:  []swiftinterface.Param{{Type: "m.Hasher"}},
	})
	g.Decls = append(g.Decls, swiftinterface.Decl{
		Module: "m", Kind: swiftinterface.KindVar, Name: "state", IsPublic: true,
		Scope: swiftinterface.ScopeType, ScopeName: "Hasher", ParentType: "Hasher",
		ParentKind: swiftinterface.KindStruct, Results: []string{"Swift.Bool?"},
		Accessors: []string{"get", "set"},
	})
	for _, want := range []bool{true, false} {
		res, err := g.Generate()
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, r := range res.Receivers {
			for _, m := range r.Methods {
				if m.SwiftName == "apply" {
					found = true
				}
			}
		}
		if found != want {
			t.Fatalf("apply admitted=%v, want %v", found, want)
		}
		// Removing the only observable field must invalidate argument admission.
		g.Decls = g.Decls[:len(g.Decls)-1]
	}
}
