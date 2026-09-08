//go:build darwin && arm64

package swiftgen

import (
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// TestReceiverlessScalarPropertySoleCounterfactual measures what happens when
// receiverRefusalKind lifts the receiver construction requirement for scalar
// properties of value-chain reachable parents.
//
// Measured result: population 54, gained/lost/changed = 0/0/0. The getter
// symbol resolves and the parent nominal is a resilient struct, but no bound
// call in the package hands the parent back as an owned value, so there is no
// receiver-free value to read the property out of.
//
// The population is what the owned-value pass leaves behind. Since the
// hashValue routing landed, that pass promotes 27 SwiftUI hashValue getters
// whose parents ARE handed back, and those 27 are not among the 54; the 12
// hashValue rows that remain are the ones whose parent is not.
func TestReceiverlessScalarPropertySoleCounterfactual(t *testing.T) {
	g, parsed := b3SwiftUIGenerator(t)
	base, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}

	// In SwiftUI, find declarations whose parent has valueChain == true and
	// result is a supported scalar/string type.
	target := make(map[int]bool)
	for _, ref := range base.Refused {
		if ref.Reason != "property accessor is unresolved or unsupported" {
			continue
		}
		d := &parsed.Decls[ref.Index]
		if d.Kind != swiftinterface.KindVar || d.IsStatic {
			continue
		}
		if len(d.Results) == 1 && g.valueChain(d.ParentType) {
			if goRes, ok := propertyGoType(d.Results[0]); ok && propertyGoTypeSupported(goRes) {
				target[ref.Index] = true
			}
		}
	}

	alt := g
	alt.measureReceiverlessScalarProperty = true
	after, err := alt.Generate()
	if err != nil {
		t.Fatal(err)
	}

	diff := receiverPropertyAcceptedDiff(base, after)
	if got, want := [3]int{diff.gained, diff.lost, diff.changed}, [3]int{0, 0, 0}; got != want {
		t.Fatalf("gained/lost/changed = %v, want %v", got, want)
	}

	// Check next blockers
	nextBlockers := make(map[string]int)
	for idx := range target {
		d := &parsed.Decls[idx]
		if d.Name == "hashValue" {
			nextBlockers["owned value property: hashValue is seeded per process"]++
			continue
		}
		nextBlockers["parent nominal not emitted as owned value (unreachable / unreturned)"]++
	}

	t.Logf("population=%d gained/lost/changed=%d/%d/%d next=%v", len(target), diff.gained, diff.lost, diff.changed, nextBlockers)
}
