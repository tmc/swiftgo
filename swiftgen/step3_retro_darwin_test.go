//go:build darwin

package swiftgen

import (
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// TestStep3ConformanceSoleRetrodiction freezes the measured fixture
// counterfactual. The class figures are deliberately separate: class methods
// remain refused, while property and subscript paths have their own measured
// receiver results. The framework controls are run by the census command because
// they are SDK-sized inputs, while this fixture gate stays in the fast suite.
func TestStep3ConformanceSoleRetrodiction(t *testing.T) {
	res, _ := generate(t)
	t.Logf("conformance sole=%d resilient-result sole=%d class-method=%d class-property=%d class-subscript=%d compound-method=%d compound-property=%d compound-subscript=%d", res.ConformanceSoleRefusal, res.ResilientResultSoleRefusal, res.ClassMethodSoleRefusal, res.ClassPropertySoleRefusal, res.ClassSubscriptSoleRefusal, res.ClassMethodReceiverSoleRefusal, res.ClassPropertyReceiverSoleRefusal, res.ClassSubscriptReceiverSoleRefusal)
	// The value chain is admitted by shape, so a conforming resilient
	// struct is no longer refused for its conformance and the fixture
	// leaves the counterfactual nothing to count. The 57 it measured
	// before that admission (54 before plan 013's compound receivers) is
	// what the sole-cause knob restores in
	// TestStep3ConformanceSoleRetrodictionTooth.
	if got, want := res.ConformanceSoleRefusal, 0; got != want {
		t.Fatalf("conformance sole refusal = %d, want %d", got, want)
	}
	// Before resilient-result admission, 28d9217 measured two fixture
	// declarations in this sole set. Both now bind on the ordinary path, so
	// lifting the removed gate adds nothing.
	if got, want := res.ResilientResultSoleRefusal, 0; got != want {
		t.Fatalf("resilient-result sole refusal = %d, want %d", got, want)
	}
	for name, got := range map[string]int{"method": res.ClassMethodSoleRefusal, "property": res.ClassPropertySoleRefusal, "subscript": res.ClassSubscriptSoleRefusal} {
		want := map[string]int{"method": 0, "property": 3, "subscript": 1}[name]
		if got != want {
			t.Fatalf("class %s sole refusal = %d, want %d", name, got, want)
		}
	}
	if got, want := [3]int{res.ClassMethodReceiverSoleRefusal, res.ClassPropertyReceiverSoleRefusal, res.ClassSubscriptReceiverSoleRefusal}, [3]int{0, 3, 1}; got != want {
		t.Fatalf("compound class sole refusal = %v, want %v", got, want)
	}
	for _, r := range res.Refused {
		d := fixtureDecls[r.Index]
		if d.ParentKind == swiftinterface.KindClass && (d.Kind == swiftinterface.KindFunc || d.Kind == swiftinterface.KindVar || d.Kind == swiftinterface.KindSubscript) {
			t.Logf("class refusal %s: %s", r.Identity, r.Reason)
		}
	}
}

func TestStep3ClassDispatchSoleFinalityTooth(t *testing.T) {
	base, _ := generate(t)
	want := [3]int{base.ClassMethodSoleRefusal, base.ClassPropertySoleRefusal, base.ClassSubscriptSoleRefusal}
	wantCompound := [3]int{base.ClassMethodReceiverSoleRefusal, base.ClassPropertyReceiverSoleRefusal, base.ClassSubscriptReceiverSoleRefusal}
	for i := range fixtureDecls {
		if fixtureDecls[i].ParentKind != swiftinterface.KindClass || fixtureDecls[i].ParentFinal || fixtureDecls[i].Kind != swiftinterface.KindFunc || fixtureDecls[i].IsStatic {
			continue
		}
		parent := fixtureDecls[i].ParentType
		old := make([]bool, len(fixtureDecls))
		for j := range fixtureDecls {
			old[j] = fixtureDecls[j].ParentFinal
			if fixtureDecls[j].ParentType == parent {
				fixtureDecls[j].ParentFinal = true
			}
		}
		res, _ := generate(t)
		for j := range fixtureDecls {
			fixtureDecls[j].ParentFinal = old[j]
		}
		got := [3]int{res.ClassMethodSoleRefusal, res.ClassPropertySoleRefusal, res.ClassSubscriptSoleRefusal}
		if got != want {
			t.Fatalf("finality mutation changed unrelated class sole metrics: got %v want %v", got, want)
		}
		gotCompound := [3]int{res.ClassMethodReceiverSoleRefusal, res.ClassPropertyReceiverSoleRefusal, res.ClassSubscriptReceiverSoleRefusal}
		if gotCompound != wantCompound {
			t.Fatalf("finality mutation changed compound metrics: got %v want %v", gotCompound, wantCompound)
		}
		return
	}
	t.Fatal("fixture has no non-final class declaration")
}

// TestStep3ConformanceSoleRetrodictionTooth turns the value chain off with
// its sole-cause knob and requires the counterfactual to return to the 57 it
// measured before admission by shape, and to move by one when the fixture's
// getValue loses its conformance. The zero the previous test freezes is the
// admission, not a metric that stopped counting.
func TestStep3ConformanceSoleRetrodictionTooth(t *testing.T) {
	generate(t)
	chainOff := func() int {
		t.Helper()
		g := Generator{
			Module: "swiftfixture", Library: fixtureLib, Header: fixtureHeader,
			MinimumMacOS: "26.0", Decls: fixtureDecls, Protocols: fixtureProtocols,
			Probe: fixtureProbe, Substitutions: fixtureSubstitutions,
			AsyncFuncs: fixtureAsyncFuncs, valueChainsOff: true,
		}
		res, err := g.Generate()
		if err != nil {
			t.Fatalf("Generate: %v", err)
		}
		return res.ConformanceSoleRefusal
	}
	// 57 -> 59 when throwing receiver methods were admitted: with the
	// chain off, SwiftwitnessyImpl.fallible and D1xStructImpl.fallible are
	// no longer refused for throwing first, so their conformance becomes
	// the sole cause (docs/specs/abi-edge-throwing-receiver-2026-09-02.md).
	// 60 -> 65 with the round-2 fixture receivers (hasher-inout, rmw, optfloat).
	if got, want := chainOff(), 65; got != want {
		t.Fatalf("conformance sole refusal with the chain off = %d, want %d", got, want)
	}
	for i := range fixtureDecls {
		if fixtureDecls[i].ParentType == "ConcreteCustomValue" && fixtureDecls[i].Name == "getValue" {
			old := fixtureDecls[i].ParentHasInheritance
			fixtureDecls[i].ParentHasInheritance = false
			defer func() { fixtureDecls[i].ParentHasInheritance = old }()
			if got, want := chainOff(), 64; got != want {
				t.Fatalf("mutated conformance sole refusal with the chain off = %d, want %d", got, want)
			}
			return
		}
	}
	t.Fatal("fixture getValue declaration not found")
}
