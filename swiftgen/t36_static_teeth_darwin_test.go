//go:build darwin && swiftgenmutation

package swiftgen

import "testing"

// TestT36StaticEmissionTeeth mutates one decision at each boundary of the
// static conformance proof: section placement, relative relocation, object
// scope, and witness-table use.
func TestT36StaticEmissionTeeth(t *testing.T) {
	runTreeMutationTeeth(t, "./internal/swiftuiprobe/", []treeMutation{
		{
			name: "the static record emitted into writable data",
			file: "internal/swiftuiprobe/t36_static_darwin_arm64.s",
			gate: "TestT36StaticRelocations",
			old:  "GLOBL T36_STATIC_IMAGE(SB), NOPTR|RODATA, $280",
			new:  "GLOBL T36_STATIC_IMAGE(SB), NOPTR, $280",
		},
		{
			name: "the conformance record points four bytes past its descriptor",
			file: "internal/swiftuiprobe/t36_static_darwin_arm64.s",
			gate: "TestT36StaticRelocations",
			old:  "DATA T36_STATIC_IMAGE+0(SB)/4, $8",
			new:  "DATA T36_STATIC_IMAGE+0(SB)/4, $12",
		},
		{
			name: "the static image symbol given process-wide scope",
			file: "internal/swiftuiprobe/t36_static_darwin_arm64.s",
			gate: "TestT36StaticSymbolsAreObjectLocal",
			old:  "#define T36_STATIC_IMAGE t36StaticImage<>",
			new:  "#define T36_STATIC_IMAGE t36StaticImage",
		},
		{
			name: "the static witness computes the adjacent answer",
			file: "internal/swiftuiprobe/t36_static_darwin_arm64.s",
			gate: "TestT36StaticConformanceDispatch",
			old:  "\tADD $36, R0",
			new:  "\tADD $37, R0",
		},
	})
}
