//go:build darwin

package swiftgen

import (
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// TestStep3ConformanceSoleRetrodiction freezes the measured fixture
// counterfactual. The framework controls are run by the census command because
// they are SDK-sized inputs, while this fixture gate stays in the fast suite.
func TestStep3ConformanceSoleRetrodiction(t *testing.T) {
	res, _ := generate(t)
	t.Logf("conformance sole=%d resilient-result sole=%d class-method=%d class-property=%d class-subscript=%d compound-method=%d compound-property=%d compound-subscript=%d", res.ConformanceSoleRefusal, res.ResilientResultSoleRefusal, res.ClassMethodSoleRefusal, res.ClassPropertySoleRefusal, res.ClassSubscriptSoleRefusal, res.ClassMethodReceiverSoleRefusal, res.ClassPropertyReceiverSoleRefusal, res.ClassSubscriptReceiverSoleRefusal)
	if got, want := res.ConformanceSoleRefusal, 29; got != want {
		t.Fatalf("conformance sole refusal = %d, want %d", got, want)
	}
	if got, want := res.ResilientResultSoleRefusal, 10; got != want {
		t.Fatalf("resilient-result sole refusal = %d, want %d", got, want)
	}
	for name, got := range map[string]int{"method": res.ClassMethodSoleRefusal, "property": res.ClassPropertySoleRefusal, "subscript": res.ClassSubscriptSoleRefusal} {
		want := map[string]int{"method": 4, "property": 3, "subscript": 1}[name]
		if got != want {
			t.Fatalf("class %s sole refusal = %d, want %d", name, got, want)
		}
	}
	if got, want := [3]int{res.ClassMethodReceiverSoleRefusal, res.ClassPropertyReceiverSoleRefusal, res.ClassSubscriptReceiverSoleRefusal}, [3]int{4, 3, 1}; got != want {
		t.Fatalf("compound class sole refusal = %v, want %v", got, want)
	}
	for _, r := range res.Refused {
		d := fixtureDecls[r.Index]
		if d.ParentKind == swiftinterface.KindClass && (d.Kind == swiftinterface.KindFunc || d.Kind == swiftinterface.KindVar || d.Kind == swiftinterface.KindSubscript) {
			t.Logf("class refusal %s: %s", r.Identity, r.Reason)
		}
	}
}

func TestStep3ResilientResultSoleRetrodictionTooth(t *testing.T) {
	old := make([][]string, len(fixtureDecls))
	for i := range fixtureDecls {
		old[i] = append([]string(nil), fixtureDecls[i].Attributes...)
		if fixtureDecls[i].Kind == swiftinterface.KindStruct &&
			(fixtureDecls[i].Name == "ResilientLargeStruct" || fixtureDecls[i].Name == "NonTrivialValue") {
			fixtureDecls[i].Attributes = append(fixtureDecls[i].Attributes, "@frozen")
		}
	}
	defer func() {
		for i := range fixtureDecls {
			fixtureDecls[i].Attributes = old[i]
		}
	}()
	res, _ := generate(t)
	// Freezing the two nominal declarations admits makeResilientLargeStruct;
	// it is the only accepted-index delta, so the sole count decreases from
	// 10 to 9 because that declaration leaves the counterfactual set.
	if got, want := res.ResilientResultSoleRefusal, 9; got != want {
		t.Fatalf("mutated resilient-result sole refusal = %d, want %d", got, want)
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

func TestStep3ConformanceSoleRetrodictionTooth(t *testing.T) {
	for i := range fixtureDecls {
		if fixtureDecls[i].ParentType == "ConcreteCustomValue" && fixtureDecls[i].Name == "getValue" {
			old := fixtureDecls[i].ParentHasInheritance
			fixtureDecls[i].ParentHasInheritance = false
			defer func() { fixtureDecls[i].ParentHasInheritance = old }()
			res, _ := generate(t)
			if got, want := res.ConformanceSoleRefusal, 28; got != want {
				t.Fatalf("mutated conformance sole refusal = %d, want %d", got, want)
			}
			return
		}
	}
	t.Fatal("fixture getValue declaration not found")
}
