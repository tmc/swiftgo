//go:build darwin

package cryptokit

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/tmc/swiftgo/swiftgen"
)

var k4SHA3Identities = []string{
	"CryptoKit.SHA3_256.init()",
	"CryptoKit.SHA3_256.update:bufferPointer=Swift.UnsafeRawBufferPointer#false",
	"CryptoKit.SHA3_256.finalize->CryptoKit.SHA3_256.Digest",
	"CryptoKit.SHA3_384.init()",
	"CryptoKit.SHA3_384.update:bufferPointer=Swift.UnsafeRawBufferPointer#false",
	"CryptoKit.SHA3_384.finalize->CryptoKit.SHA3_384.Digest",
	"CryptoKit.SHA3_512.init()",
	"CryptoKit.SHA3_512.update:bufferPointer=Swift.UnsafeRawBufferPointer#false",
	"CryptoKit.SHA3_512.finalize->CryptoKit.SHA3_512.Digest",
}

// TestK4SHA3ValueChainsAreCommitted freezes the nine declarations admitted by
// adding the three SHA-3 types to the already measured value-chain mechanism.
func TestK4SHA3ValueChainsAreCommitted(t *testing.T) {
	data, err := os.ReadFile("conformance.json")
	if err != nil {
		t.Fatal(err)
	}
	var conformance swiftgen.Conformance
	if err := json.Unmarshal(data, &conformance); err != nil {
		t.Fatal(err)
	}
	accepted := make(map[string]bool, len(conformance.Accepted))
	for _, declaration := range conformance.Accepted {
		accepted[declaration.Identity] = true
	}
	for _, identity := range k4SHA3Identities {
		if !accepted[identity] {
			t.Errorf("conformance does not accept %s", identity)
		}
	}
}
