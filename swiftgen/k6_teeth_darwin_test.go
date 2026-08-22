//go:build darwin && swiftgenmutation

package swiftgen

import "testing"

// TestK6HPKECiphersuiteMutationTeeth proves the Swift differential observes
// the newly admitted getter path. The null control runs first; routing P256's
// call to P384's resolved symbol must then fail by a storage assertion.
func TestK6HPKECiphersuiteMutationTeeth(t *testing.T) {
	runTreeMutationTeeth(t, "./internal/cryptokit/", []treeMutation{
		{
			name: "P256 Ciphersuite getter calls P384",
			file: "internal/cryptokit/cryptokit.gen.go",
			gate: "TestK6HPKECiphersuitesAgreeWithSwift",
			old:  "planHPKECiphersuiteP256_SHA256_AES_GCM_256.Execute(lib.symHPKECiphersuiteP256_SHA256_AES_GCM_256, m0.R1, uintptr(value.Pointer()), args)",
			new:  "planHPKECiphersuiteP256_SHA256_AES_GCM_256.Execute(lib.symHPKECiphersuiteP384_SHA384_AES_GCM_256, m0.R1, uintptr(value.Pointer()), args)",
		},
	})
}
