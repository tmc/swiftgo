//go:build darwin && arm64

package cryptokit

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftgen"
)

type k6CiphersuiteCase struct {
	name string
	get  func(*Handle) (*HPKECiphersuite, error)
}

func k6Ciphersuites() []k6CiphersuiteCase {
	return []k6CiphersuiteCase{
		{"P256_SHA256_AES_GCM_256", (*Handle).HPKECiphersuiteP256_SHA256_AES_GCM_256},
		{"P384_SHA384_AES_GCM_256", (*Handle).HPKECiphersuiteP384_SHA384_AES_GCM_256},
		{"P521_SHA512_AES_GCM_256", (*Handle).HPKECiphersuiteP521_SHA512_AES_GCM_256},
		{"Curve25519_SHA256_ChachaPoly", (*Handle).HPKECiphersuiteCurve25519_SHA256_ChachaPoly},
		{"XWingMLKEM768X25519_SHA256_AES_GCM_256", (*Handle).HPKECiphersuiteXWingMLKEM768X25519_SHA256_AES_GCM_256},
	}
}

func TestK6HPKECiphersuitesAreCommitted(t *testing.T) {
	data, err := os.ReadFile("conformance.json")
	if err != nil {
		t.Fatal(err)
	}
	var conformance swiftgen.Conformance
	if err := json.Unmarshal(data, &conformance); err != nil {
		t.Fatal(err)
	}
	// K7 adds twelve NIST private-key initializer/getter bindings after K6.
	// K1 freezes the complete current accounting; this check keeps K6's view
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
	want := map[string]string{
		"CryptoKit.HPKE.Ciphersuite.P256_SHA256_AES_GCM_256.getter":                "$s9CryptoKit4HPKEO11CiphersuiteV23P256_SHA256_AES_GCM_256AEvgZ",
		"CryptoKit.HPKE.Ciphersuite.P384_SHA384_AES_GCM_256.getter":                "$s9CryptoKit4HPKEO11CiphersuiteV23P384_SHA384_AES_GCM_256AEvgZ",
		"CryptoKit.HPKE.Ciphersuite.P521_SHA512_AES_GCM_256.getter":                "$s9CryptoKit4HPKEO11CiphersuiteV23P521_SHA512_AES_GCM_256AEvgZ",
		"CryptoKit.HPKE.Ciphersuite.Curve25519_SHA256_ChachaPoly.getter":           "$s9CryptoKit4HPKEO11CiphersuiteV28Curve25519_SHA256_ChachaPolyAEvgZ",
		"CryptoKit.HPKE.Ciphersuite.XWingMLKEM768X25519_SHA256_AES_GCM_256.getter": "$s9CryptoKit4HPKEO11CiphersuiteV38XWingMLKEM768X25519_SHA256_AES_GCM_256AEvgZ",
	}
	for _, accepted := range conformance.Accepted {
		symbol, ok := want[accepted.Identity]
		if !ok {
			continue
		}
		if len(accepted.Symbols) != 1 || accepted.Symbols[0] != symbol {
			t.Errorf("%s symbols = %v, want [%s]", accepted.Identity, accepted.Symbols, symbol)
		}
		delete(want, accepted.Identity)
	}
	if len(want) != 0 {
		t.Errorf("conformance is missing HPKE Ciphersuite bindings: %v", want)
	}
}

// TestK6HPKECiphersuitesAgreeWithSwift calls every newly admitted getter and
// compares its VWT-sized storage with a fresh Swift program's answer. The five
// distinct values make a getter routed to a sibling's symbol an assertion
// failure rather than a successful call with the wrong identity.
func TestK6HPKECiphersuitesAgreeWithSwift(t *testing.T) {
	want := k6SwiftCiphersuiteOracle(t)
	h := k1Open(t)
	defer h.Close()

	seen := make(map[string]string)
	for _, test := range k6Ciphersuites() {
		t.Run(test.name, func(t *testing.T) {
			v, err := test.get(h)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := v.Close(); err != nil {
					t.Error(err)
				}
			}()
			size, err := v.Size()
			if err != nil {
				t.Fatal(err)
			}
			storage, err := v.StorageBytes()
			if err != nil {
				t.Fatal(err)
			}
			if len(storage) != size {
				t.Errorf("StorageBytes returned %d bytes, VWT size is %d", len(storage), size)
			}
			got := hex.EncodeToString(storage)
			if got != want[test.name] {
				t.Errorf("Go binding = %s, Swift = %s", got, want[test.name])
			}
			seen[got] = test.name
		})
	}
	if len(seen) != len(k6Ciphersuites()) {
		t.Fatalf("%d distinct Go results for %d distinct Swift constants: %v", len(seen), len(k6Ciphersuites()), seen)
	}
}

func k6SwiftCiphersuiteOracle(t *testing.T) map[string]string {
	t.Helper()
	swiftc, err := exec.LookPath("swiftc")
	if err != nil {
		t.Fatalf("swiftc is required for the HPKE Ciphersuite oracle: %v", err)
	}
	const source = `import CryptoKit

let hexdigits = Array("0123456789abcdef")
func hex(_ value: HPKE.Ciphersuite) -> String {
  withUnsafeBytes(of: value) { bytes in
    var out = ""
    for b in bytes {
      out.append(hexdigits[Int(b >> 4)])
      out.append(hexdigits[Int(b & 15)])
    }
    return out
  }
}
print("P256_SHA256_AES_GCM_256 " + hex(.P256_SHA256_AES_GCM_256))
print("P384_SHA384_AES_GCM_256 " + hex(.P384_SHA384_AES_GCM_256))
print("P521_SHA512_AES_GCM_256 " + hex(.P521_SHA512_AES_GCM_256))
print("Curve25519_SHA256_ChachaPoly " + hex(.Curve25519_SHA256_ChachaPoly))
if #available(macOS 26.0, *) {
  print("XWingMLKEM768X25519_SHA256_AES_GCM_256 " + hex(.XWingMLKEM768X25519_SHA256_AES_GCM_256))
}
`
	dir := t.TempDir()
	path := filepath.Join(dir, "main.swift")
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "oracle")
	if out, err := exec.Command(swiftc, "-Onone", "-target", "arm64-apple-macos26.0", "-o", bin, path).CombinedOutput(); err != nil {
		t.Fatalf("swiftc: %v\n%s", err, out)
	}
	out, err := exec.Command(bin).CombinedOutput()
	if err != nil {
		t.Fatalf("run Swift oracle: %v\n%s", err, out)
	}
	want := make(map[string]string)
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			t.Fatalf("malformed Swift oracle line %q", line)
		}
		if _, dup := want[fields[0]]; dup {
			t.Fatalf("duplicate Swift oracle row %q", fields[0])
		}
		want[fields[0]] = fields[1]
	}
	if len(want) != len(k6Ciphersuites()) {
		t.Fatalf("Swift oracle returned %d rows, want %d: %s", len(want), len(k6Ciphersuites()), fmt.Sprint(want))
	}
	return want
}
