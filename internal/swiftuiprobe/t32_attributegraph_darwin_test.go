//go:build darwin && arm64 && swiftuioracle

package swiftuiprobe

import (
	"testing"

	"github.com/tmc/swiftgo/internal/dl"
)

const attributeGraphPath = "/System/Library/PrivateFrameworks/AttributeGraph.framework/AttributeGraph"

// TestT32AttributeGraphReachability establishes the bounded Route B result:
// AttributeGraph is present at runtime, but its C graph-handle surface is not
// exported for the arm64 process that hosts this probe.
func TestT32AttributeGraphReachability(t *testing.T) {
	onMain(t, func(t testT) {
		h, err := dl.Dlopen(attributeGraphPath, dl.RTLD_NOW|dl.RTLD_LOCAL)
		if err != nil {
			t.Fatalf("load AttributeGraph: %v", err)
		}
		if _, err := dl.Dlsym(h, "$s14AttributeGraph0A0VMa"); err != nil {
			t.Fatalf("resolve AttributeGraph Swift metadata accessor: %v", err)
		}
		for _, name := range []string{
			"_AGGraphGetCurrent",
			"_AGGraphGetContext",
			"_AGGraphInvalidateAllValues",
			"_AGGraphInvalidateValue",
		} {
			if _, err := dl.Dlsym(h, name); err == nil {
				t.Fatalf("AttributeGraph %s unexpectedly resolves on arm64", name)
			}
		}
	})
}
