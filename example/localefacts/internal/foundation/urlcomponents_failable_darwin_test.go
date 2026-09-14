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
	// Exercise the retained-result shape that previously exposed optional
	// copy/destroy bugs: hold 256 values, then close them all and require the
	// allocator to recover.
	held := make([]*URLComponents, 0, 256)
	for i := 0; i < 256; i++ {
		v, err := lib.NewURLComponentsWithString("https://example.com/a?x=1")
		if err != nil || v == nil {
			t.Fatalf("held result %d: value=%v err=%v", i, v, err)
		}
		held = append(held, v)
	}
	heldBlocks, err := swiftgen.LiveBlocks()
	if err != nil {
		t.Fatal(err)
	}
	if delta := heldBlocks - before; delta < 128 {
		t.Fatalf("holding 256 results grew live blocks by %d; want a retained-result signal", delta)
	}
	for _, v := range held {
		if err := v.Close(); err != nil {
			t.Fatal(err)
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

func TestURLComponentsEncodingFailableStringOwnership(t *testing.T) {
	before, err := swiftgen.LiveBlocks()
	if err != nil {
		t.Skipf("live block count unavailable: %v", err)
	}
	for _, encodeInvalid := range []bool{false, true} {
		for i := 0; i < 1000; i++ {
			got, err := lib.NewURLComponentsWithStringEncodingInvalidCharacters("https://example.com/a?x=1", encodeInvalid)
			if err != nil {
				t.Fatal(err)
			}
			if got == nil {
				t.Fatalf("valid result was nil for encodingInvalidCharacters=%v", encodeInvalid)
			}
			if err := got.Close(); err != nil {
				t.Fatal(err)
			}
		}
	}
	held := make([]*URLComponents, 0, 256)
	for i := 0; i < 256; i++ {
		v, err := lib.NewURLComponentsWithStringEncodingInvalidCharacters("https://example.com/a?x=1", false)
		if err != nil || v == nil {
			t.Fatalf("held result %d: value=%v err=%v", i, v, err)
		}
		held = append(held, v)
	}
	heldBlocks, err := swiftgen.LiveBlocks()
	if err != nil {
		t.Fatal(err)
	}
	if delta := heldBlocks - before; delta < 128 {
		t.Fatalf("holding 256 results grew live blocks by %d; want a retained-result signal", delta)
	}
	for _, v := range held {
		if err := v.Close(); err != nil {
			t.Fatal(err)
		}
	}
	after, err := swiftgen.LiveBlocks()
	if err != nil {
		t.Fatal(err)
	}
	if delta := after - before; delta > 8 {
		t.Fatalf("live blocks grew by %d after close", delta)
	}
}
