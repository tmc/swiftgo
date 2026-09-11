//go:build darwin && swiftgenmutation

package swiftgen

import "testing"

// TestK5InsecureMutationTeeth proves the nested SHA1 execution gate observes
// the newly emitted update call. runTreeMutationTeeth runs the null control
// first; the mutation must then fail by a digest assertion.
func TestK5InsecureMutationTeeth(t *testing.T) {
	runTreeMutationTeeth(t, "./internal/cryptokit/", []treeMutation{
		{
			name: "Insecure SHA1 update is not called",
			file: "internal/cryptokit/cryptokit.gen.go",
			gate: "TestK5InsecureHashesAgreeWithGoAndSwift",
			old:  "\t_, err := planInsecureSHA1Update.Execute(v.lib.symInsecureSHA1Update, uintptr(v.value.Pointer()), 0, args)",
			new:  "\t_ = args\n\tvar err error",
		},
	})
}
