//go:build darwin

package foundation

import (
	"testing"

	"github.com/tmc/swiftgo/swiftgen"
)

// urlComponentsSample is long enough that the parsed components hold heap
// storage, so a value whose destroy never runs leaves blocks behind.
const urlComponentsSample = "https://example.com/a?x=1"

// closeOrLeakComponents releases v, or with leak set frees only the Go
// storage and leaves the Swift value alive: an allocation leaked on purpose,
// not a pinned Go pointer, which the runtime.Pinner check would turn into a
// crash before the footprint is read.
func closeOrLeakComponents(t *testing.T, v *URLComponents, leak bool) {
	t.Helper()
	if leak {
		v.value.Discard()
		return
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
}

// TestURLComponentsFailableStringOwnership qualifies the bare failable string
// initializer admitted by swiftgen.json. It checks both optional outcomes and
// closes every owned value; the footprint is judged by swiftgen.Balance
// against a loop that leaks the .some value instead of closing it.
func TestURLComponentsFailableStringOwnership(t *testing.T) {
	cycle := func(leak bool) {
		got, err := lib.NewURLComponentsWithString(urlComponentsSample)
		if err != nil {
			t.Fatal(err)
		}
		if got == nil {
			t.Fatal("valid URLComponents returned nil")
		}
		closeOrLeakComponents(t, got, leak)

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
	swiftgen.Balance(t, 8000, func(n int) {
		for range n {
			cycle(false)
		}
	}, func(n int) {
		for range n {
			cycle(true)
		}
	})
	heldThenClosed(t, func() (*URLComponents, error) {
		return lib.NewURLComponentsWithString(urlComponentsSample)
	})
}

// TestURLComponentsEncodingFailableStringOwnership is the same gate for
// init?(string:encodingInvalidCharacters:), both values of the flag in every
// cycle.
func TestURLComponentsEncodingFailableStringOwnership(t *testing.T) {
	cycle := func(leak bool) {
		for _, encodeInvalid := range []bool{false, true} {
			got, err := lib.NewURLComponentsWithStringEncodingInvalidCharacters(urlComponentsSample, encodeInvalid)
			if err != nil {
				t.Fatal(err)
			}
			if got == nil {
				t.Fatalf("valid result was nil for encodingInvalidCharacters=%v", encodeInvalid)
			}
			closeOrLeakComponents(t, got, leak)
		}
	}
	swiftgen.Balance(t, 8000, func(n int) {
		for range n {
			cycle(false)
		}
	}, func(n int) {
		for range n {
			cycle(true)
		}
	})
	heldThenClosed(t, func() (*URLComponents, error) {
		return lib.NewURLComponentsWithStringEncodingInvalidCharacters(urlComponentsSample, false)
	})
}

// heldThenClosed exercises the retained-result shape that once exposed
// optional copy/destroy bugs: 256 values alive at once, then every one
// closed. What it checks is that each is a live, independent value -- the
// held set grows the heap and every Close succeeds. Whether closing gave the
// storage back is Balance's question, not this one's: a single before/after
// window cannot tell a leak from the allocator's own chunked growth.
func heldThenClosed(t *testing.T, build func() (*URLComponents, error)) {
	t.Helper()
	before, err := swiftgen.LiveBlocks()
	if err != nil {
		t.Skipf("live block count unavailable: %v", err)
	}
	held := make([]*URLComponents, 0, 256)
	for i := 0; i < 256; i++ {
		v, err := build()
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
}
