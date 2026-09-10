//go:build darwin && arm64

package swiftgen

import (
	"path/filepath"
	"testing"

	fixturebuild "github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftinterface"
)

// TestIteratorFixtureInterface keeps the generated-iterator fixture honest:
// its two concrete IteratorProtocol conformers must expose next and Element in
// the compiler-emitted interface. Later generated emission consumes this
// interface, never the handwritten runtime probe's private source.
func TestIteratorFixtureInterface(t *testing.T) {
	dir, err := fixturebuild.BuildAs("iteratorfixture", filepath.Join("testdata", "iteratorfixture.swift"))
	if err != nil {
		fixturebuild.SkipOrFail(t, "iterator fixture: %v", err)
		return
	}
	parsed, err := swiftinterface.ParseModuleFile(filepath.Join(dir, "iteratorfixture.swiftinterface"), "iteratorfixture")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"IntIterator": "Swift.Int?", "ItemIterator": "iteratorfixture.Item?"}
	seen := make(map[string]bool)
	for i := range parsed.Decls {
		d := &parsed.Decls[i]
		if d.Kind != swiftinterface.KindFunc || d.Name != "next" || d.ParentType == "" {
			continue
		}
		result, ok := want[d.ParentType]
		if !ok {
			continue
		}
		if !d.IsMutating || len(d.Results) != 1 || d.Results[0] != result {
			t.Errorf("%s.next = mutating=%t results=%v, want mutating %s", d.ParentType, d.IsMutating, d.Results, result)
		}
		seen[d.ParentType] = true
	}
	for name := range want {
		if !seen[name] {
			t.Errorf("compiler interface has no %s.next", name)
		}
	}
}
