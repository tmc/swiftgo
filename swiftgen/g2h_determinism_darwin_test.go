//go:build darwin

package swiftgen

import (
	"bytes"
	"sort"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
)

// TestG2hRegenerationIsByteIdentical requires two fresh generations from the
// same inputs to produce the same files, byte for byte. G2h changed the shape
// of every generated wrapper, so the package is regenerated wholesale; a
// generator whose output depended on map order would make each regeneration a
// diff nobody could read.
func TestG2hRegenerationIsByteIdentical(t *testing.T) {
	if fixtureLib == "" {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	first, _ := generate(t)
	second, _ := generate(t)

	names := func(res *Result) []string {
		var out []string
		for name := range res.Files {
			out = append(out, name)
		}
		sort.Strings(out)
		return out
	}
	a, b := names(first), names(second)
	if len(a) != len(b) {
		t.Fatalf("two generations produced %v and %v", a, b)
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("two generations produced %v and %v", a, b)
		}
	}
	for _, name := range a {
		if !bytes.Equal(first.Files[name], second.Files[name]) {
			t.Errorf("%s differs between two generations of the same input", name)
		}
	}
}
