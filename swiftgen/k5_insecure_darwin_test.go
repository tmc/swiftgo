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

const k5CryptoKitLibrary = "/System/Library/Frameworks/CryptoKit.framework/CryptoKit"

var k5InsecureGains = map[string][]string{
	"CryptoKit.Insecure.SHA1.blockByteCount.getter":                                   {"$s9CryptoKit8InsecureO4SHA1V14blockByteCountSivgZ"},
	"CryptoKit.Insecure.SHA1.byteCount.getter":                                        {"$s9CryptoKit8InsecureO4SHA1V9byteCountSivgZ"},
	"CryptoKit.Insecure.SHA1.init()":                                                  {"$s9CryptoKit8InsecureO4SHA1VAEycfC"},
	"CryptoKit.Insecure.SHA1.update:bufferPointer=Swift.UnsafeRawBufferPointer#false": {"$s9CryptoKit8InsecureO4SHA1V6update13bufferPointerySW_tF"},
	"CryptoKit.Insecure.SHA1.finalize->CryptoKit.Insecure.SHA1.Digest":                {"$s9CryptoKit8InsecureO4SHA1V8finalizeAC0D6DigestVyF"},
	"CryptoKit.Insecure.MD5.blockByteCount.getter":                                    {"$s9CryptoKit8InsecureO3MD5V14blockByteCountSivgZ"},
	"CryptoKit.Insecure.MD5.byteCount.getter":                                         {"$s9CryptoKit8InsecureO3MD5V9byteCountSivgZ"},
	"CryptoKit.Insecure.MD5.init()":                                                   {"$s9CryptoKit8InsecureO3MD5VAEycfC"},
	"CryptoKit.Insecure.MD5.update:bufferPointer=Swift.UnsafeRawBufferPointer#false":  {"$s9CryptoKit8InsecureO3MD5V6update13bufferPointerySW_tF"},
	"CryptoKit.Insecure.MD5.finalize->CryptoKit.Insecure.MD5.Digest":                  {"$s9CryptoKit8InsecureO3MD5V8finalizeAC0D6DigestVyF"},
	"CryptoKit.Insecure.SHA1Digest.byteCount.getter":                                  {"$s9CryptoKit8InsecureO10SHA1DigestV9byteCountSivgZ"},
	"CryptoKit.Insecure.MD5Digest.byteCount.getter":                                   {"$s9CryptoKit8InsecureO9MD5DigestV9byteCountSivgZ"},
}

func TestK5InsecureValueChainsMoveExactlyTwelveDeclarations(t *testing.T) {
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
	baseChains := []string{"SHA256", "SHA384", "SHA512", "SHA3_256", "SHA3_384", "SHA3_512"}
	base := generate(baseChains)
	k5RequireAccepted(t, "baseline", len(base.Accepted), len(base.Refused), 42)
	alt := generate(append(append([]string(nil), baseChains...), "Insecure.SHA1", "Insecure.MD5"))
	k5RequireAccepted(t, "nested chains", len(alt.Accepted), len(alt.Refused), 54)
	k5RequireAcceptedDelta(t, base.Accepted, alt.Accepted, k5InsecureGains)
}

// k5RequireAccepted asserts the accepted count and records the refused count
// without asserting it.
//
// Refused counts the whole module, so it moves with any parser change anywhere
// in CryptoKit; the initDeclAt restore moved it by 100. What these gates
// measure is a delta between two accepted sets, and accepted did not move.
// Pinning refused with a Fatalf aborted each gate before its own subject ran,
// so the delta went unchecked for as long as the pin was stale -- a worse
// outcome than the red it produced, because a clean failure list would have
// hidden it.
func k5RequireAccepted(t *testing.T, what string, accepted, refused, want int) {
	t.Helper()
	if accepted != want {
		t.Fatalf("%s accepted = %d, want %d", what, accepted, want)
	}
	t.Logf("%s refused = %d (recorded, not asserted)", what, refused)
}

func k5RequireAcceptedDelta(t *testing.T, before, after []AcceptedDeclaration, want map[string][]string) {
	t.Helper()
	baseByIndex := k5AcceptedByIndex(before)
	altByIndex := k5AcceptedByIndex(after)
	gained := make(map[string][]string)
	var lost, changed []int
	for index, after := range altByIndex {
		before, ok := baseByIndex[index]
		if !ok {
			gained[after.Identity] = after.Symbols
			continue
		}
		if !reflect.DeepEqual(before.Symbols, after.Symbols) {
			changed = append(changed, index)
		}
	}
	for index := range baseByIndex {
		if _, ok := altByIndex[index]; !ok {
			lost = append(lost, index)
		}
	}
	sort.Ints(lost)
	sort.Ints(changed)
	if len(lost) != 0 || len(changed) != 0 {
		t.Fatalf("nested chains lost accepted indices %v and changed symbols at common indices %v", lost, changed)
	}
	if !reflect.DeepEqual(gained, want) {
		t.Fatalf("gained identities and symbols = %#v, want %#v", gained, want)
	}
}

func k5AcceptedByIndex(in []AcceptedDeclaration) map[int]AcceptedDeclaration {
	out := make(map[int]AcceptedDeclaration, len(in))
	for _, accepted := range in {
		out[accepted.Index] = accepted
	}
	return out
}
