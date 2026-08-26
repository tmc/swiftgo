//go:build darwin && arm64

package swiftgen

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

var k6HPKECiphersuiteGains = map[string][]string{
	"CryptoKit.HPKE.Ciphersuite.P256_SHA256_AES_GCM_256.getter":                {"$s9CryptoKit4HPKEO11CiphersuiteV23P256_SHA256_AES_GCM_256AEvgZ"},
	"CryptoKit.HPKE.Ciphersuite.P384_SHA384_AES_GCM_256.getter":                {"$s9CryptoKit4HPKEO11CiphersuiteV23P384_SHA384_AES_GCM_256AEvgZ"},
	"CryptoKit.HPKE.Ciphersuite.P521_SHA512_AES_GCM_256.getter":                {"$s9CryptoKit4HPKEO11CiphersuiteV23P521_SHA512_AES_GCM_256AEvgZ"},
	"CryptoKit.HPKE.Ciphersuite.Curve25519_SHA256_ChachaPoly.getter":           {"$s9CryptoKit4HPKEO11CiphersuiteV28Curve25519_SHA256_ChachaPolyAEvgZ"},
	"CryptoKit.HPKE.Ciphersuite.XWingMLKEM768X25519_SHA256_AES_GCM_256.getter": {"$s9CryptoKit4HPKEO11CiphersuiteV38XWingMLKEM768X25519_SHA256_AES_GCM_256AEvgZ"},
}

func TestK6HPKECiphersuiteMovesExactlyFiveDeclarations(t *testing.T) {
	sdk, err := exec.Command("xcrun", "--show-sdk-path").Output()
	if err != nil {
		t.Fatalf("xcrun --show-sdk-path: %v", err)
	}
	iface := filepath.Join(strings.TrimSpace(string(sdk)), "System/Library/Frameworks/CryptoKit.framework/Versions/A/Modules/CryptoKit.swiftmodule/arm64e-apple-macos.swiftinterface")
	parsed, err := swiftinterface.ParseModuleFile(iface, "CryptoKit")
	if err != nil {
		t.Fatal(err)
	}
	for i := range parsed.Decls {
		parsed.Decls[i].Module = "CryptoKit"
		swiftinterface.Classify(&parsed.Decls[i], 0)
	}
	require, err := RequirementsFor("CryptoKit", "arm64e")
	if err != nil {
		t.Fatal(err)
	}
	probe, err := ProbeImage(k5CryptoKitLibrary)
	if err != nil {
		t.Fatal(err)
	}
	generate := func(chains []string) *Result {
		t.Helper()
		g := Generator{
			Module:       "CryptoKit",
			Package:      "cryptokit",
			Library:      k5CryptoKitLibrary,
			Interface:    iface,
			Header:       parsed.Header,
			Require:      &require,
			MinimumMacOS: "26.0",
			Decls:        parsed.Decls,
			Protocols:    parsed.Protocols,
			Typealiases:  parsed.Typealiases,
			Probe:        probe,
			ValueChains:  chains,
		}
		res, err := g.Generate()
		if err != nil {
			t.Fatal(err)
		}
		return res
	}

	// CryptoKit's total fell 522 -> 517 with the path-b brace-tracker fix:
	// five decls (aesGCMOverhead, chachaPolyOverhead, hasher x2 and one
	// unnamed init) were invented from inlinable bodies. Accepted is
	// unchanged, so every movement this gate measures is unaffected.
	baseChains := []string{"SHA256", "SHA384", "SHA512", "SHA3_256", "SHA3_384", "SHA3_512", "Insecure.SHA1", "Insecure.MD5"}
	base := generate(baseChains)
	if got := [2]int{len(base.Accepted), len(base.Refused)}; got != [2]int{54, 463} {
		t.Fatalf("parser correction alone accepted/refused = %v, want [54 463]", got)
	}
	selected := generate(append(append([]string(nil), baseChains...), "HPKE.Ciphersuite"))
	if got := [2]int{len(selected.Accepted), len(selected.Refused)}; got != [2]int{59, 458} {
		t.Fatalf("selected Ciphersuite accepted/refused = %v, want [59 458]", got)
	}
	k5RequireAcceptedDelta(t, base.Accepted, selected.Accepted, k6HPKECiphersuiteGains)
}
