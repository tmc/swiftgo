//go:build darwin && arm64

package swiftui

import (
	"strings"
	"testing"
)

func TestS1PathfinderCallTooth(t *testing.T) {
	onMain(t, func(t testT) {
		if err := Run(func(a *App) error {
			divider, err := a.Divider()
			if err != nil {
				t.Fatalf("null control: %v", err)
			}
			if err := divider.Close(); err != nil {
				t.Fatalf("close null control: %v", err)
			}

			mutant := s1DividerInit
			mutant.Plan.Symbol = "$s7SwiftUI24FabricatedPathfinderLeafVACycfC"
			_, err = a.leafView(s1TypeDivider, "Divider", mutant)
			if err == nil {
				t.Fatal("fabricated Divider constructor resolved")
			}
			if !strings.Contains(err.Error(), "FabricatedPathfinderLeaf") {
				t.Fatalf("mutant failed for the wrong reason: %v", err)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	})
}
