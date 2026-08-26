//go:build darwin

package swiftgen

import (
	"testing"

	"github.com/tmc/swiftgo/swiftcall"
)

// TestInitResultReceiverPopulationUnmoved MEASURES that replacing the
// categorical isClass rule with initResult moved no emitted plan, rather than
// asserting it. Every receiver the generator admits today is either a class or
// a RESILIENT struct — frozen struct receivers are skipped upstream
// (swiftgen.go, "d.ParentKind == swiftinterface.KindStruct && d.ParentFrozen")
// — so the two rules must agree on the whole live population.
//
// The day a frozen struct receiver is admitted this test goes RED, and that is
// the correct signal: it says the population has grown past the window in
// which the old rule happened to be right, and that the new answers need their
// own live differential before they are trusted. It is not a claim that the
// predicate is wrong.
func TestInitResultReceiverPopulationUnmoved(t *testing.T) {
	res, _ := generate(t)
	if len(res.Receivers) == 0 {
		t.Fatal("generator admitted no receivers; this check would pass by finding nothing")
	}
	classes, structs := 0, 0
	for _, r := range res.Receivers {
		// What the categorical rule would have emitted.
		wantIndirect := !r.IsClass
		wantResult := swiftcall.ResultSpec{Kind: swiftcall.ResultNone}
		if r.IsClass {
			classes++
			wantResult = swiftcall.ResultSpec{Kind: swiftcall.ResultInt, Reg: 0}
		} else {
			structs++
		}
		if r.InitPlan.IndirectResult != wantIndirect || r.InitPlan.Result != wantResult {
			t.Errorf("%s (%s) InitPlan = indirect %t result %+v; the categorical rule emitted indirect %t result %+v",
				r.GoName, r.TypeName, r.InitPlan.IndirectResult, r.InitPlan.Result, wantIndirect, wantResult)
		}
	}
	// Both regimes must be present, or the comparison covered one branch.
	if classes == 0 || structs == 0 {
		t.Fatalf("receiver population is one-regime: %d classes, %d structs", classes, structs)
	}
	t.Logf("receiver population: %d classes, %d structs, all init plans unmoved", classes, structs)
}
