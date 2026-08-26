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
	if got := [2]int{len(base.Accepted), len(base.Refused)}; got != [2]int{59, 458} {
		t.Fatalf("baseline accepted/refused = %v, want [59 458]", got)
	}
	withoutMovementControl := generate(baseChains[:len(baseChains)-1])
	if got := [2]int{len(withoutMovementControl.Accepted), len(withoutMovementControl.Refused)}; got != [2]int{54, 463} {
		t.Fatalf("movement-control accepted/refused = %v, want [54 463]", got)
	}
	fabricated := generate(append(append([]string(nil), baseChains...), "Fabricated.Nested.Value"))
	k5RequireAcceptedDelta(t, base.Accepted, fabricated.Accepted, map[string][]string{})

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

	var winners []string
	for _, candidate := range candidates {
		after := generate(append(append([]string(nil), baseChains...), candidate))
		want := k7NestedValueChainGains[candidate]
		if want == nil {
			want = map[string][]string{}
		} else {
			winners = append(winners, candidate)
		}
		k5RequireAcceptedDelta(t, base.Accepted, after.Accepted, want)
	}
	wantWinners := []string{
		"P256.KeyAgreement.PrivateKey", "P256.Signing.PrivateKey",
		"P384.KeyAgreement.PrivateKey", "P384.Signing.PrivateKey",
		"P521.KeyAgreement.PrivateKey", "P521.Signing.PrivateKey",
	}
	if !reflect.DeepEqual(winners, wantWinners) {
		t.Fatalf("winning candidates = %q, want %q", winners, wantWinners)
	}

	combinedChains := append(append([]string(nil), baseChains...), winners...)
	combined := generate(combinedChains)
	if got := [2]int{len(combined.Accepted), len(combined.Refused)}; got != [2]int{71, 446} {
		t.Fatalf("combined accepted/refused = %v, want [71 446]", got)
	}
	combinedGains := make(map[string][]string)
	for _, gains := range k7NestedValueChainGains {
		for identity, symbols := range gains {
			combinedGains[identity] = symbols
		}
	}
	k5RequireAcceptedDelta(t, base.Accepted, combined.Accepted, combinedGains)
}
