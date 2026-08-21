//go:build darwin

package swiftgen

import "testing"

// TestStep3ConformanceSoleRetrodiction freezes the measured fixture
// counterfactual. The framework controls are run by the census command because
// they are SDK-sized inputs, while this fixture gate stays in the fast suite.
func TestStep3ConformanceSoleRetrodiction(t *testing.T) {
	res, _ := generate(t)
	if got, want := res.ConformanceSoleRefusal, 54; got != want {
		t.Fatalf("conformance sole refusal = %d, want %d", got, want)
	}
}

func TestStep3ConformanceSoleRetrodictionTooth(t *testing.T) {
	for i := range fixtureDecls {
		if fixtureDecls[i].ParentType == "ConcreteCustomValue" && fixtureDecls[i].Name == "getValue" {
			old := fixtureDecls[i].ParentHasInheritance
			fixtureDecls[i].ParentHasInheritance = false
			defer func() { fixtureDecls[i].ParentHasInheritance = old }()
			res, _ := generate(t)
			if got, want := res.ConformanceSoleRefusal, 53; got != want {
				t.Fatalf("mutated conformance sole refusal = %d, want %d", got, want)
			}
			return
		}
	}
	t.Fatal("fixture getValue declaration not found")
}
