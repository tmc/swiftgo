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
	// Accepted is what this gate keeps consistent with the committed
	// artifact; the module-wide refused count is K1's subject and K1
	// asserts it. Refused moved 446 -> 546 when the initDeclAt restore made
	// 100 generic initializers visible, none of which is a value chain, so
	// asserting it here duplicated K1's accounting and failed for a reason
	// this gate does not measure.
	// 71 -> 81 with the owned-value property getter slice: eight
	// `publicKey` getters on the Curve25519/P256/P384/P521 PrivateKey
	// types, whose type is the matching same-module resilient PublicKey
	// struct, plus the two Curve25519 PrivateKey.init()s that came with
	// the receiver wrapper those getters created. Throwing initializers
	// (docs/specs/abi-edge-throwing-init-2026-09-02.md) then added the
	// twelve init(pemRepresentation:) and six public-key pemRepresentation
	// getters, 89 on that branch alone; on the integration branch, where
	// the two slices meet, the count is 107: the six NIST PrivateKey
	// publicKey getters and the two Curve25519 wrappers' members are bound
	// as well, since a public key that now has a wrapper is a lowerable
	// property type. The second accepted initializer on each private key
	// renamed the constructor to its labeled form. The identities are
	// named one by one in k1AcceptedIdentities.
	// K8 bound the eight Digest description getters: 107 -> 115. The eight
	// hashValue getters beside them followed at 115 -> 123, once 469989c
	// stopped refusing an owned-value hashValue outright. They are bound
	// and emitted, but no bound call here hands back a Digest by value, so
	// no hash row compares them to Swift; K1 owns that measurement.
	if got := len(conformance.Accepted); got != 123 {
		t.Errorf("accepted = %d, want 123", got)
	}
	t.Logf("refused = %d (recorded, not asserted; K1 owns the module accounting)", len(conformance.Refused))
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
