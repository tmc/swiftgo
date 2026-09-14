//go:build darwin

package foundation

import (
	"testing"

	"github.com/tmc/swiftgo/swiftgen"
)

// TestURLComponentsFailableStringOwnership qualifies the bare failable string
// initializer admitted by swiftgen.json. It checks both optional outcomes,
// closes every owned value, and repeats the pair to expose retained results.
func TestURLComponentsFailableStringOwnership(t *testing.T) {
	before, err := swiftgen.LiveBlocks()
	if err != nil {
		t.Skipf("live block count unavailable: %v", err)
	}
	for i := 0; i < 3000; i++ {
		got, err := lib.NewURLComponentsWithString("https://example.com/a?x=1")
		if err != nil {
			t.Fatal(err)
		}
		if got == nil {
			t.Fatal("valid URLComponents returned nil")
		}
		if err := got.Close(); err != nil {
			t.Fatal(err)
		}

		invalid, err := lib.NewURLComponentsWithString("%")
		if err != nil {
			t.Fatal(err)
		}
		if invalid != nil {
			if err := invalid.Close(); err != nil {
				t.Fatal(err)
			}
		}
	}
	after, err := swiftgen.LiveBlocks()
	if err != nil {
		t.Fatal(err)
	}
	if delta := after - before; delta > 8 {
		t.Fatalf("live blocks grew by %d", delta)
	}
}
