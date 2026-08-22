//go:build darwin

package cryptokit

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/tmc/swiftgo/swiftgen"
)

var k5InsecureIdentities = []string{
	"CryptoKit.Insecure.SHA1.blockByteCount.getter",
	"CryptoKit.Insecure.SHA1.byteCount.getter",
	"CryptoKit.Insecure.SHA1.init()",
	"CryptoKit.Insecure.SHA1.update:bufferPointer=Swift.UnsafeRawBufferPointer#false",
	"CryptoKit.Insecure.SHA1.finalize->CryptoKit.Insecure.SHA1.Digest",
	"CryptoKit.Insecure.MD5.blockByteCount.getter",
	"CryptoKit.Insecure.MD5.byteCount.getter",
	"CryptoKit.Insecure.MD5.init()",
	"CryptoKit.Insecure.MD5.update:bufferPointer=Swift.UnsafeRawBufferPointer#false",
	"CryptoKit.Insecure.MD5.finalize->CryptoKit.Insecure.MD5.Digest",
	"CryptoKit.Insecure.SHA1Digest.byteCount.getter",
	"CryptoKit.Insecure.MD5Digest.byteCount.getter",
}

func TestK5InsecureValueChainsAreCommitted(t *testing.T) {
	data, err := os.ReadFile("conformance.json")
	if err != nil {
		t.Fatal(err)
	}
	var conformance swiftgen.Conformance
	if err := json.Unmarshal(data, &conformance); err != nil {
		t.Fatal(err)
	}
	// K6 adds five HPKE.Ciphersuite getters after K5's twelve nested hash
	// bindings. K7 adds twelve NIST private-key initializer/getter bindings.
	// K1 freezes the complete current accounting; this check keeps K5's view
	// consistent with that same committed artifact.
	if got := [2]int{len(conformance.Accepted), len(conformance.Refused)}; got != [2]int{71, 451} {
		t.Errorf("accepted/refused = %v, want [71 451]", got)
	}
	accepted := make(map[string]bool, len(conformance.Accepted))
	for _, declaration := range conformance.Accepted {
		accepted[declaration.Identity] = true
	}
	for _, identity := range k5InsecureIdentities {
		if !accepted[identity] {
			t.Errorf("conformance does not accept %s", identity)
		}
	}
}
