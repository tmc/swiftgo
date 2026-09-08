//go:build darwin && arm64

package cryptokit

import (
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftgen"
)

type k7PEMPrivateKey interface {
	PemRepresentation() (string, error)
	Close() error
}

type k7PrivateKeyCase struct {
	name, swiftType, curve string
	newKey                 func(*Handle) (k7PEMPrivateKey, error)
	// publicPEM reads key.publicKey.pemRepresentation through the owned
	// value the publicKey getter answers. The generated differential
	// cannot compare that row (its Swift side would derive the public key
	// of a different random private key), so the getter is an external
	// property of verify_samples.json and this gate is its witness.
	publicPEM func(k7PEMPrivateKey) (string, error)
}

func k7PublicPEM[P interface {
	PemRepresentation() (string, error)
	Close() error
}](public P, err error) (string, error) {
	if err != nil {
		return "", err
	}
	defer public.Close()
	return public.PemRepresentation()
}

func k7PrivateKeys() []k7PrivateKeyCase {
	return []k7PrivateKeyCase{
		{"P256.KeyAgreement.PrivateKey", "P256.KeyAgreement.PrivateKey", "P-256", func(h *Handle) (k7PEMPrivateKey, error) {
			return h.NewP256KeyAgreementPrivateKeyWithCompactRepresentable(true)
		}, func(key k7PEMPrivateKey) (string, error) {
			return k7PublicPEM(key.(*P256KeyAgreementPrivateKey).PublicKey())
		}},
		{"P256.Signing.PrivateKey", "P256.Signing.PrivateKey", "P-256", func(h *Handle) (k7PEMPrivateKey, error) {
			return h.NewP256SigningPrivateKeyWithCompactRepresentable(true)
		}, func(key k7PEMPrivateKey) (string, error) {
			return k7PublicPEM(key.(*P256SigningPrivateKey).PublicKey())
		}},
		{"P384.KeyAgreement.PrivateKey", "P384.KeyAgreement.PrivateKey", "P-384", func(h *Handle) (k7PEMPrivateKey, error) {
			return h.NewP384KeyAgreementPrivateKeyWithCompactRepresentable(true)
		}, func(key k7PEMPrivateKey) (string, error) {
			return k7PublicPEM(key.(*P384KeyAgreementPrivateKey).PublicKey())
		}},
		{"P384.Signing.PrivateKey", "P384.Signing.PrivateKey", "P-384", func(h *Handle) (k7PEMPrivateKey, error) {
			return h.NewP384SigningPrivateKeyWithCompactRepresentable(true)
		}, func(key k7PEMPrivateKey) (string, error) {
			return k7PublicPEM(key.(*P384SigningPrivateKey).PublicKey())
		}},
		{"P521.KeyAgreement.PrivateKey", "P521.KeyAgreement.PrivateKey", "P-521", func(h *Handle) (k7PEMPrivateKey, error) {
			return h.NewP521KeyAgreementPrivateKeyWithCompactRepresentable(true)
		}, func(key k7PEMPrivateKey) (string, error) {
			return k7PublicPEM(key.(*P521KeyAgreementPrivateKey).PublicKey())
		}},
		{"P521.Signing.PrivateKey", "P521.Signing.PrivateKey", "P-521", func(h *Handle) (k7PEMPrivateKey, error) {
			return h.NewP521SigningPrivateKeyWithCompactRepresentable(true)
		}, func(key k7PEMPrivateKey) (string, error) {
			return k7PublicPEM(key.(*P521SigningPrivateKey).PublicKey())
		}},
	}
}

func TestK7NestedPrivateKeysAreCommitted(t *testing.T) {
	data, err := os.ReadFile("conformance.json")
	if err != nil {
		t.Fatal(err)
	}
	var conformance swiftgen.Conformance
	if err := json.Unmarshal(data, &conformance); err != nil {
		t.Fatal(err)
	}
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
		"CryptoKit.P256.KeyAgreement.PrivateKey.init(compactRepresentable: Swift.Bool)": "$s9CryptoKit4P256O12KeyAgreementO07PrivateD0V20compactRepresentableAGSb_tcfC",
		"CryptoKit.P256.KeyAgreement.PrivateKey.pemRepresentation.getter":               "$s9CryptoKit4P256O12KeyAgreementO07PrivateD0V17pemRepresentationSSvg",
		"CryptoKit.P256.Signing.PrivateKey.init(compactRepresentable: Swift.Bool)":      "$s9CryptoKit4P256O7SigningO10PrivateKeyV20compactRepresentableAGSb_tcfC",
		"CryptoKit.P256.Signing.PrivateKey.pemRepresentation.getter":                    "$s9CryptoKit4P256O7SigningO10PrivateKeyV17pemRepresentationSSvg",
		"CryptoKit.P384.KeyAgreement.PrivateKey.init(compactRepresentable: Swift.Bool)": "$s9CryptoKit4P384O12KeyAgreementO07PrivateD0V20compactRepresentableAGSb_tcfC",
		"CryptoKit.P384.KeyAgreement.PrivateKey.pemRepresentation.getter":               "$s9CryptoKit4P384O12KeyAgreementO07PrivateD0V17pemRepresentationSSvg",
		"CryptoKit.P384.Signing.PrivateKey.init(compactRepresentable: Swift.Bool)":      "$s9CryptoKit4P384O7SigningO10PrivateKeyV20compactRepresentableAGSb_tcfC",
		"CryptoKit.P384.Signing.PrivateKey.pemRepresentation.getter":                    "$s9CryptoKit4P384O7SigningO10PrivateKeyV17pemRepresentationSSvg",
		"CryptoKit.P521.KeyAgreement.PrivateKey.init(compactRepresentable: Swift.Bool)": "$s9CryptoKit4P521O12KeyAgreementO07PrivateD0V20compactRepresentableAGSb_tcfC",
		"CryptoKit.P521.KeyAgreement.PrivateKey.pemRepresentation.getter":               "$s9CryptoKit4P521O12KeyAgreementO07PrivateD0V17pemRepresentationSSvg",
		"CryptoKit.P521.Signing.PrivateKey.init(compactRepresentable: Swift.Bool)":      "$s9CryptoKit4P521O7SigningO10PrivateKeyV20compactRepresentableAGSb_tcfC",
		"CryptoKit.P521.Signing.PrivateKey.pemRepresentation.getter":                    "$s9CryptoKit4P521O7SigningO10PrivateKeyV17pemRepresentationSSvg",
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
		t.Errorf("conformance is missing nested private-key bindings: %v", want)
	}

	samplesData, err := os.ReadFile("verify_samples.json")
	if err != nil {
		t.Fatal(err)
	}
	var samples swiftgen.VerifySamples
	if err := json.Unmarshal(samplesData, &samples); err != nil {
		t.Fatal(err)
	}
	// Two oracles per private key: its own pemRepresentation getter and
	// its publicKey getter, whose owned-value rows this gate witnesses.
	if len(samples.ExternalProperties) != 2*len(k7PrivateKeys()) {
		t.Fatalf("external property oracles = %d, want %d", len(samples.ExternalProperties), 2*len(k7PrivateKeys()))
	}
	wantExternal := make(map[string]bool, 2*len(k7PrivateKeys()))
	for _, test := range k7PrivateKeys() {
		wantExternal["CryptoKit."+test.name+".pemRepresentation.getter"] = true
		wantExternal["CryptoKit."+test.name+".publicKey.getter"] = true
	}
	for _, oracle := range samples.ExternalProperties {
		if !wantExternal[oracle.Identity] {
			t.Errorf("unexpected external property oracle %q", oracle.Identity)
			continue
		}
		delete(wantExternal, oracle.Identity)
		if !strings.Contains(oracle.Source, "TestK7NestedPrivateKeysAgreeWithGoAndSwift") {
			t.Errorf("external oracle %s source = %q, want the committed K7 gate", oracle.Identity, oracle.Source)
		}
	}
	if len(wantExternal) != 0 {
		t.Errorf("external property oracles are missing %v", wantExternal)
	}
}

// TestK7NestedPrivateKeysAgreeWithGoAndSwift calls every newly admitted
// initializer and getter. Go's x509 implementation parses each returned PKCS#8
// key and checks its curve; a fresh Swift program parses that same PEM with the
// exact CryptoKit nominal, re-emits it byte-for-byte, and checks that the true
// compactRepresentable argument produced a compact-representable public key.
func TestK7NestedPrivateKeysAgreeWithGoAndSwift(t *testing.T) {
	h := k1Open(t)
	defer h.Close()

	keys := k7PrivateKeys()
	pems := make([]string, len(keys))
	for i, test := range keys {
		t.Run(test.name, func(t *testing.T) {
			key, err := test.newKey(h)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := key.Close(); err != nil {
					t.Error(err)
				}
			}()
			text, err := key.PemRepresentation()
			if err != nil {
				t.Fatal(err)
			}
			block, rest := pem.Decode([]byte(text))
			if block == nil || block.Type != "PRIVATE KEY" || len(rest) != 0 {
				t.Fatalf("PEM block = %#v with %d trailing bytes", block, len(rest))
			}
			parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
			if err != nil {
				t.Fatalf("crypto/x509 rejected the Go-returned PEM: %v", err)
			}
			private, ok := parsed.(*ecdsa.PrivateKey)
			if !ok {
				t.Fatalf("crypto/x509 returned %T, want *ecdsa.PrivateKey", parsed)
			}
			if got := private.Curve.Params().Name; got != test.curve {
				t.Errorf("curve = %s, want %s", got, test.curve)
			}
			publicText, err := test.publicPEM(key)
			if err != nil {
				t.Fatal(err)
			}
			publicBlock, rest := pem.Decode([]byte(publicText))
			if publicBlock == nil || publicBlock.Type != "PUBLIC KEY" || len(rest) != 0 {
				t.Fatalf("public PEM block = %#v with %d trailing bytes", publicBlock, len(rest))
			}
			parsedPublic, err := x509.ParsePKIXPublicKey(publicBlock.Bytes)
			if err != nil {
				t.Fatalf("crypto/x509 rejected the Go-returned public PEM: %v", err)
			}
			if !private.PublicKey.Equal(parsedPublic) {
				t.Errorf("publicKey.pemRepresentation is not the public key of the private PEM the same handle returned")
			}
			pems[i] = text
		})
	}
	for i, text := range pems {
		if text == "" {
			t.Fatalf("%s produced no PEM", keys[i].name)
		}
	}
	k7SwiftPrivateKeyOracle(t, keys, pems)
}

func k7SwiftPrivateKeyOracle(t *testing.T, keys []k7PrivateKeyCase, pems []string) {
	t.Helper()
	swiftc, err := exec.LookPath("swiftc")
	if err != nil {
		t.Fatalf("swiftc is required for the nested private-key oracle: %v", err)
	}
	var src strings.Builder
	src.WriteString(`import CryptoKit
import Foundation

func pem(_ encoded: String) -> String {
  String(data: Data(base64Encoded: encoded)!, encoding: .utf8)!
}

`)
	for i, test := range keys {
		encoded := base64.StdEncoding.EncodeToString([]byte(pems[i]))
		fmt.Fprintf(&src, "let pem%d = pem(%s)\n", i, strconv.Quote(encoded))
		fmt.Fprintf(&src, "do {\n  let key = try %s(pemRepresentation: pem%d)\n", test.swiftType, i)
		fmt.Fprintf(&src, "  print(%s + \" \" + ((key.pemRepresentation == pem%d && key.publicKey.compactRepresentation != nil) ? \"ok\" : \"mismatch\"))\n", strconv.Quote(test.name), i)
		fmt.Fprintf(&src, "} catch { print(%s + \" error \" + String(describing: error)) }\n", strconv.Quote(test.name))
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "main.swift")
	if err := os.WriteFile(path, []byte(src.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "oracle")
	cmd := exec.Command(swiftc, "-Onone", "-target", "arm64-apple-macos26.0", "-o", bin, path)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("swiftc: %v\n%s\n--- program ---\n%s", err, out, src.String())
	}
	out, err := exec.Command(bin).CombinedOutput()
	if err != nil {
		t.Fatalf("run Swift private-key oracle: %v\n%s", err, out)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) != len(keys) {
		t.Fatalf("Swift oracle printed %d lines for %d keys:\n%s", len(lines), len(keys), out)
	}
	for i, test := range keys {
		if want := test.name + " ok"; lines[i] != want {
			t.Errorf("Swift oracle row %d = %q, want %q", i, lines[i], want)
		}
	}
}
