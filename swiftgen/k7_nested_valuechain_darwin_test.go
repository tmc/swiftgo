//go:build darwin && arm64

package swiftgen

import (
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

var k7NestedValueChainGains = map[string]map[string][]string{
	"P256.KeyAgreement.PrivateKey": {
		"CryptoKit.P256.KeyAgreement.PrivateKey.init(compactRepresentable: Swift.Bool)": {"$s9CryptoKit4P256O12KeyAgreementO07PrivateD0V20compactRepresentableAGSb_tcfC"},
		"CryptoKit.P256.KeyAgreement.PrivateKey.pemRepresentation.getter":               {"$s9CryptoKit4P256O12KeyAgreementO07PrivateD0V17pemRepresentationSSvg"},
	},
	"P256.Signing.PrivateKey": {
		"CryptoKit.P256.Signing.PrivateKey.init(compactRepresentable: Swift.Bool)": {"$s9CryptoKit4P256O7SigningO10PrivateKeyV20compactRepresentableAGSb_tcfC"},
		"CryptoKit.P256.Signing.PrivateKey.pemRepresentation.getter":               {"$s9CryptoKit4P256O7SigningO10PrivateKeyV17pemRepresentationSSvg"},
	},
	"P384.KeyAgreement.PrivateKey": {
		"CryptoKit.P384.KeyAgreement.PrivateKey.init(compactRepresentable: Swift.Bool)": {"$s9CryptoKit4P384O12KeyAgreementO07PrivateD0V20compactRepresentableAGSb_tcfC"},
		"CryptoKit.P384.KeyAgreement.PrivateKey.pemRepresentation.getter":               {"$s9CryptoKit4P384O12KeyAgreementO07PrivateD0V17pemRepresentationSSvg"},
	},
	"P384.Signing.PrivateKey": {
		"CryptoKit.P384.Signing.PrivateKey.init(compactRepresentable: Swift.Bool)": {"$s9CryptoKit4P384O7SigningO10PrivateKeyV20compactRepresentableAGSb_tcfC"},
		"CryptoKit.P384.Signing.PrivateKey.pemRepresentation.getter":               {"$s9CryptoKit4P384O7SigningO10PrivateKeyV17pemRepresentationSSvg"},
	},
	"P521.KeyAgreement.PrivateKey": {
		"CryptoKit.P521.KeyAgreement.PrivateKey.init(compactRepresentable: Swift.Bool)": {"$s9CryptoKit4P521O12KeyAgreementO07PrivateD0V20compactRepresentableAGSb_tcfC"},
		"CryptoKit.P521.KeyAgreement.PrivateKey.pemRepresentation.getter":               {"$s9CryptoKit4P521O12KeyAgreementO07PrivateD0V17pemRepresentationSSvg"},
	},
	"P521.Signing.PrivateKey": {
		"CryptoKit.P521.Signing.PrivateKey.init(compactRepresentable: Swift.Bool)": {"$s9CryptoKit4P521O7SigningO10PrivateKeyV20compactRepresentableAGSb_tcfC"},
		"CryptoKit.P521.Signing.PrivateKey.pemRepresentation.getter":               {"$s9CryptoKit4P521O7SigningO10PrivateKeyV17pemRepresentationSSvg"},
	},
}

func TestK7NestedValueChainCandidatesMoveExactlyTwelveDeclarations(t *testing.T) {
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
			Module: "CryptoKit", Package: "cryptokit", Library: k5CryptoKitLibrary,
			Interface: iface, Header: parsed.Header, Require: &require, MinimumMacOS: "26.0",
			Decls: parsed.Decls, Protocols: parsed.Protocols, Typealiases: parsed.Typealiases,
			Probe: probe, ValueChains: chains, skipSoleMetrics: true,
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
	baseChains := []string{"SHA256", "SHA384", "SHA512", "SHA3_256", "SHA3_384", "SHA3_512", "Insecure.SHA1", "Insecure.MD5", "HPKE.Ciphersuite"}
	base := generate(baseChains)
	k5RequireAccepted(t, "baseline", len(base.Accepted), len(base.Refused), 71)
	withoutMovementControl := generate(baseChains[:len(baseChains)-1])
	k5RequireAccepted(t, "movement-control", len(withoutMovementControl.Accepted), len(withoutMovementControl.Refused), 66)
	fabricated := generate(append(append([]string(nil), baseChains...), "Fabricated.Nested.Value"))
	k5RequireAcceptedDelta(t, base.Accepted, fabricated.Accepted, map[string][]string{})

	// The nested-in-extension admission at 9247d78 superseded K7: all twelve
	// declarations K7 used to gain are now in the baseline without selecting
	// their nested value chains. Keep the old gain set as an asserted baseline
	// set so the withdrawal cannot silently turn into deletion.
	baseByIdentity := make(map[string][]string, len(base.Accepted))
	for _, accepted := range base.Accepted {
		baseByIdentity[accepted.Identity] = accepted.Symbols
	}
	for _, gains := range k7NestedValueChainGains {
		for identity, symbols := range gains {
			if got := baseByIdentity[identity]; !reflect.DeepEqual(got, symbols) {
				t.Fatalf("withdrawn K7 gain %q baseline symbols = %q, want %q", identity, got, symbols)
			}
		}
	}

	selected := make(map[string]bool, len(baseChains))
	for _, name := range baseChains {
		selected[name] = true
	}
	candidateSet := make(map[string]bool)
	for i := range parsed.Decls {
		d := &parsed.Decls[i]
		if d.Scope == swiftinterface.ScopeType && d.ParentType != "" && !selected[d.ParentType] {
			candidateSet[d.ParentType] = true
		}
	}
	var candidates []string
	for candidate := range candidateSet {
		candidates = append(candidates, candidate)
	}
	sort.Strings(candidates)
	if len(candidates) != 91 {
		t.Fatalf("candidate population = %d, want 91", len(candidates))
	}

	for _, candidate := range candidates {
		after := generate(append(append([]string(nil), baseChains...), candidate))
		k5RequireAcceptedDelta(t, base.Accepted, after.Accepted, map[string][]string{})
	}
}
