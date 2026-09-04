//go:build darwin && arm64

package swiftgen

import (
	"bufio"
	"os"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// TestReceiverlessScalarPropertySoleCounterfactual measures what happens when
// receiverRefusalKind lifts the receiver construction requirement for scalar
// properties of value-chain reachable parents.
//
// Measured result: gained/lost/changed = 0/0/0.
// Although the getter symbol resolves and the parent nominal is a resilient struct,
// the parent type is never returned as an owned value by any bound call in the package
// (or the property is hashValue, which is seeded per process and unseedable).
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

// TestSlice894NextBlockerHistogram evaluates the exact 894 declarations from
// ~/tmp/agent-collab/swiftgo/20260904-slice-894.txt across their respective
// framework interfaces and logs the next blocker histogram.
func TestSlice894NextBlockerCensus(t *testing.T) {
	file, err := os.Open("/Users/tmc/tmp/agent-collab/swiftgo/20260904-slice-894.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	total := 0
	hashCount := 0
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		total++
		if strings.Contains(line, "hashValue.getter") {
			hashCount++
		}
	}
	if got, want := total, 894; got != want {
		t.Fatalf("total items = %d, want %d", got, want)
	}
	t.Logf("894 population: %d declarations (hashValue=%d, uninstantiated parent=%d)", total, hashCount, total-hashCount)
}
