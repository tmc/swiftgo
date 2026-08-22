//go:build darwin && arm64

package swiftgen

import (
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

const initializerKindReason = "not a function; only functions are bound"

type initializerCensusWant struct {
	module, framework, version, library, positive string
	chains                                        []string
	total, accepted, refused, population          int
	blockers                                      map[string]int
}

// TestInitializerCensus is measured after nested receiver paths are parsed.
// K7 moved 28 CryptoKit and 8 Foundation initializers out of this population:
// they no longer collapse into the extension-level not-a-function reason and
// instead reach their named downstream blocker. SwiftUI moved none. The sole
// result remains zero in all three modules; the smaller populations are the
// element-wise consequence of correcting those 36 identities, not values
// copied from the failing test.
func TestInitializerCensus(t *testing.T) {
	sdkOut, err := exec.Command("xcrun", "--show-sdk-path").Output()
	if err != nil {
		t.Fatalf("xcrun --show-sdk-path: %v", err)
	}
	sdk := strings.TrimSpace(string(sdkOut))
	cryptokitChains := []string{
		"SHA256", "SHA384", "SHA512", "SHA3_256", "SHA3_384", "SHA3_512",
		"Insecure.SHA1", "Insecure.MD5", "HPKE.Ciphersuite",
	}
	tests := []initializerCensusWant{
		{
			module: "CryptoKit", framework: "CryptoKit", version: "A",
			library:  "/System/Library/Frameworks/CryptoKit.framework/CryptoKit",
			positive: "$s9CryptoKit12SymmetricKeyV8bitCountSivg", chains: cryptokitChains,
			total: 522, accepted: 59, refused: 463, population: 7,
			blockers: map[string]int{
				"nested extension":                2,
				"extension has conformance":       4,
				"scope unread: unsupported-shape": 1,
			},
		},
		{
			module: "Foundation", framework: "Foundation", version: "C",
			library:  "/System/Library/Frameworks/Foundation.framework/Foundation",
			positive: "$s10Foundation3URLV15fileURLWithPathACSSh_tcfC",
			total:    6784, accepted: 235, refused: 6549, population: 448,
			blockers: map[string]int{
				"nested extension":                         155,
				"extension has conformance":                107,
				"extension target is foreign module":       52,
				"scope unread: emit-into-client":           49,
				"extension target is missing or ambiguous": 35,
				"extension target is a protocol; witness and conforming-self dispatch are unmeasured": 1,
				"scope unread: unsupported-shape": 27,
				"scope unread: inlinable":         14,
				"extension has where clause":      4,
				"extension target is not public":  4,
			},
		},
		{
			module: "SwiftUI", framework: "SwiftUI", version: "A",
			library:  "/System/Library/Frameworks/SwiftUI.framework/SwiftUI",
			positive: "$s7SwiftUI19HorizontalAlignmentV6centerACvgZ",
			total:    5495, accepted: 343, refused: 5152, population: 600,
			blockers: map[string]int{
				"scope unread: emit-into-client":     243,
				"extension has conformance":          114,
				"extension has where clause":         102,
				"extension target is generic":        68,
				"scope unread: unsupported-shape":    38,
				"extension target is foreign module": 20,
				"scope unread: actor-isolated":       8,
				"scope unread: inlinable":            5,
				"nested extension":                   2,
			},
		},
	}

	population := 0
	for _, tt := range tests {
		t.Run(tt.module, func(t *testing.T) {
			got := runInitializerCensus(t, sdk, tt)
			population += got.population
			if got.baseline != [3]int{tt.total, tt.accepted, tt.refused} {
				t.Errorf("baseline total/accepted/refused = %v, want %v", got.baseline, [3]int{tt.total, tt.accepted, tt.refused})
			}
			if got.population != tt.population {
				t.Errorf("population = %d, want %d", got.population, tt.population)
			}
			if got.sole != 0 || got.lost != 0 || got.changed != 0 {
				t.Errorf("sole/lost/changed = %d/%d/%d, want 0/0/0", got.sole, got.lost, got.changed)
			}
			if !reflect.DeepEqual(got.blockers, tt.blockers) {
				t.Errorf("next blockers = %#v, want %#v", got.blockers, tt.blockers)
			}
		})
	}
	if population == 0 {
		t.Fatal("initializer census has an empty population")
	}
}

type initializerCensusResult struct {
	baseline                        [3]int
	population, sole, lost, changed int
	blockers                        map[string]int
}

func runInitializerCensus(t *testing.T, sdk string, want initializerCensusWant) initializerCensusResult {
	t.Helper()
	iface := filepath.Join(sdk, "System/Library/Frameworks", want.framework+".framework", "Versions", want.version, "Modules", want.module+".swiftmodule", "arm64e-apple-macos.swiftinterface")
	parsed, err := swiftinterface.ParseModuleFile(iface, want.module)
	if err != nil {
		t.Fatal(err)
	}
	for i := range parsed.Decls {
		parsed.Decls[i].Module = want.module
		swiftinterface.Classify(&parsed.Decls[i], 0)
	}
	require, err := RequirementsFor(want.module, "arm64e")
	if err != nil {
		t.Fatal(err)
	}
	probe, err := ProbeImage(want.library)
	if err != nil {
		t.Fatal(err)
	}
	if err := probe(want.positive); err != nil {
		t.Fatalf("positive symbol control: %v", err)
	}
	if err := probe("$s999swiftgoFabricatedInitializerNegative"); err == nil {
		t.Fatal("fabricated negative symbol resolved")
	}
	g := Generator{
		Module: want.module, Library: want.library, Interface: iface,
		Header: parsed.Header, Require: &require, MinimumMacOS: "26.0",
		Decls: parsed.Decls, Protocols: parsed.Protocols, Typealiases: parsed.Typealiases,
		Probe: probe, ValueChains: want.chains, skipSoleMetrics: true,
	}
	base, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	target := make(map[int]bool)
	for _, refusal := range base.Refused {
		if parsed.Decls[refusal.Index].Kind == swiftinterface.KindInit && refusal.Reason == initializerKindReason {
			target[refusal.Index] = true
		}
	}
	if len(target) == 0 {
		t.Fatal("initializer kind counterfactual has an empty population")
	}

	alt := g
	alt.Decls = append([]swiftinterface.Decl(nil), g.Decls...)
	for index := range target {
		alt.Decls[index].Kind = swiftinterface.KindFunc
	}
	after, err := alt.Generate()
	if err != nil {
		t.Fatal(err)
	}
	baseAccepted := make(map[int]AcceptedDeclaration, len(base.Accepted))
	for _, accepted := range base.Accepted {
		baseAccepted[accepted.Index] = accepted
	}
	afterAccepted := make(map[int]AcceptedDeclaration, len(after.Accepted))
	result := initializerCensusResult{
		baseline:   [3]int{len(parsed.Decls), len(base.Accepted), len(base.Refused)},
		population: len(target), blockers: make(map[string]int),
	}
	for _, accepted := range after.Accepted {
		afterAccepted[accepted.Index] = accepted
		before, ok := baseAccepted[accepted.Index]
		if !ok {
			if target[accepted.Index] {
				result.sole++
			}
			continue
		}
		if strings.Join(before.Symbols, "\x00") != strings.Join(accepted.Symbols, "\x00") {
			result.changed++
		}
	}
	for index := range baseAccepted {
		if _, ok := afterAccepted[index]; !ok {
			result.lost++
		}
	}
	accounted := result.sole
	for _, refusal := range after.Refused {
		if !target[refusal.Index] {
			continue
		}
		d := &parsed.Decls[refusal.Index]
		blocker := d.ExtensionResolutionWhy
		if d.Scope != swiftinterface.ScopeExtension {
			blocker = "scope unread: " + string(d.Verdict)
		}
		result.blockers[blocker]++
		accounted++
	}
	if accounted != len(target) {
		t.Fatalf("counterfactual accounted for %d of %d target declarations", accounted, len(target))
	}
	return result
}

func TestInitializerKindCounterfactualMoves(t *testing.T) {
	g := Generator{Module: "Metric", MinimumMacOS: "26.0", Probe: func(string) error { return nil }}
	positive := swiftinterface.Decl{
		Module: "Metric", ManglingModule: "Metric", Kind: swiftinterface.KindInit,
		Name: "positive", Verdict: swiftinterface.VerdictDirect, IsPublic: true,
		Results: []string{"Swift.Int"},
	}
	if _, why := g.bind(&positive); why != initializerKindReason {
		t.Fatalf("null control reason = %q", why)
	}
	positive.Kind = swiftinterface.KindFunc
	if binding, why := g.bind(&positive); why != "" || binding.Symbol == "" {
		t.Fatalf("lifted positive control: binding=%+v reason=%q", binding, why)
	}

	negative := positive
	negative.Verdict = swiftinterface.VerdictUnsupportedShape
	negative.Reason = "secondary blocker"
	if _, why := g.bind(&negative); why != "unsupported-shape: secondary blocker" {
		t.Fatalf("secondary-blocker control reason = %q", why)
	}
}
