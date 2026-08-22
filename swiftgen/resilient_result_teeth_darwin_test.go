//go:build darwin && swiftgenmutation

package swiftgen

import "testing"

// TestResilientResultMutationTeeth corrupts the address placed in x8. The
// generated differential calls both result producers, reads their properties,
// and compares them with Swift, so an untouched or misaddressed buffer is red.
func TestResilientResultMutationTeeth(t *testing.T) {
	runTreeMutationTeeth(t, "./swiftgen/", []treeMutation{
		{
			name: "the resilient result address is offset by one word",
			file: "swiftgen/emit_shape.go",
			gate: "TestGenerateFixture",
			old:  "uintptr(value.Pointer()), args)",
			new:  "uintptr(value.Pointer())+8, args)",
		},
	})
}
