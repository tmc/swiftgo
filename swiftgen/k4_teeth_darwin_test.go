//go:build darwin && swiftgenmutation

package swiftgen

import "testing"

// TestK4SHA3MutationTeeth proves the SHA-3 execution gate observes the newly
// admitted update path. The null control runs first inside
// runTreeMutationTeeth; the mutation must then fail by a digest assertion.
func TestK4SHA3MutationTeeth(t *testing.T) {
	runTreeMutationTeeth(t, "./internal/cryptokit/", []treeMutation{
		{
			name: "SHA3_256 update is not called",
			file: "internal/cryptokit/cryptokit.gen.go",
			gate: "TestK4SHA3AgreesWithGoAndSwift",
			old:  "\t_, err := planSHA3_256Update.Execute(v.lib.symSHA3_256Update, uintptr(v.value.Pointer()), 0, args)",
			new:  "\t_ = args\n\tvar err error",
		},
	})
}
