//go:build darwin && arm64

package swiftgen

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// blanketPropertyReason is the verdict [swiftinterface.Classify] gives every
// non-static var before any symbol is named, and the reason the census reports
// for one the generator did not accept. It is the single largest refusal in
// the SDK-wide census and it names a blocker that does not exist: nothing in
// this decomposition is refused because an accessor could not be mangled.
const blanketPropertyReason = "unmeasured: property; no accessor symbol is mangled or called"

// blockerCounts is the committed decomposition of the blanket refusal, keyed
// by the bucket TestInstanceExtensionPropertyBlocker derives.
type blockerCounts struct {
	SDK        string         `json:"sdk"`
	Population int            `json:"population"`
	Buckets    map[string]int `json:"buckets"`
	Symbols    map[string]int `json:"symbols"`
}

// TestInstanceExtensionPropertyBlocker decomposes the blanket property
// refusal into the step that actually refused each declaration.
//
// The refusal's own sentence says the accessor symbol is neither mangled nor
// called, and for an instance extension var that sentence is false twice
// over. It is not a fact about the property: [swiftinterface.Classify] writes
// it for every non-static var in the SDK before a nominal, a module or a type
// has been looked at, and [Generator.Generate] reports it for any such
// declaration a receiver did not accept, discarding the reason the receiver
// path gave. And it is not a fact about the symbol: the getter this test
// mangles for these very declarations resolves in the shipping image for most
// of them, which is measured here rather than asserted.
//
// What refuses them is receiver construction. A member written in an
// extension joins an existing receiver group and never creates one, so a
// nominal with no body member has no group at all, and a group whose
// initializers do not bind builds no receiver for its members to hang off.
// Those two steps hold four fifths of the population. Only the remainder
// reaches [Generator.propertyBindingRefusal], where the extension arm and the
// property's own type answer it.
//
// The name-perturbation arm is the control. Every getter that resolves must
// stop resolving when one letter pair is appended to the property name; a
// probe that keeps answering yes is answering about the image and not about
// the symbol, and the resolving count would then be worth nothing.
func TestInstanceExtensionPropertyBlocker(t *testing.T) {
	sdkOut, err := exec.Command("xcrun", "--show-sdk-path").Output()
	if err != nil {
		t.Skipf("xcrun --show-sdk-path: %v", err)
	}
	sdk := strings.TrimSpace(string(sdkOut))
	sdkVersion, _ := exec.Command("xcrun", "--show-sdk-version").Output()
	found, err := exec.Command("sh", "-c",
		"find "+sdk+"/System/Library/Frameworks -name arm64e-apple-macos.swiftinterface").Output()
	if err != nil {
		t.Skipf("finding swiftinterfaces: %v", err)
	}
	interfaces := strings.Split(strings.TrimSpace(string(found)), "\n")
	sort.Strings(interfaces)

	got := blockerCounts{
		SDK:     strings.TrimSpace(string(sdkVersion)),
		Buckets: map[string]int{},
		Symbols: map[string]int{},
	}
	frameworks, perturbedResolved := 0, 0
	for _, iface := range interfaces {
		if iface == "" {
			continue
		}
		module := strings.TrimSuffix(filepath.Base(filepath.Dir(iface)), ".swiftmodule")
		g, ok := blockerGenerator(iface, module)
		if !ok {
			continue
		}
		res, err := g.Generate()
		if err != nil {
			continue
		}
		frameworks++
		blanket := make(map[int]bool)
		for _, ref := range res.Refused {
			if ref.Reason == blanketPropertyReason {
				blanket[ref.Index] = true
			}
		}
		receivers, _ := g.receiverBindings()
		built := make(map[string]bool, len(receivers))
		for _, r := range receivers {
			built[r.TypeName] = true
		}
		for i := range g.Decls {
			d := &g.Decls[i]
			if d.Kind != swiftinterface.KindVar || d.Scope != swiftinterface.ScopeExtension || d.IsStatic || !blanket[i] {
				continue
			}
			got.Population++
			got.Buckets[g.blockerBucket(d, built)]++
			got.Symbols[g.blockerGetterSymbol(d)]++
			perturbed := *d
			perturbed.Name = d.Name + "Zq"
			if g.blockerGetterSymbol(&perturbed) == symbolResolves {
				perturbedResolved++
				t.Errorf("%s: a getter for the name %q resolves; the probe is not naming this property",
					declIdentity(d), perturbed.Name)
			}
		}
	}

	// A walk that generated nothing satisfies every count below for free.
	t.Logf("%d frameworks generated, %d blanket instance extension vars", frameworks, got.Population)
	if frameworks == 0 || got.Population == 0 {
		t.Fatalf("empty population: %d frameworks, %d declarations", frameworks, got.Population)
	}
	if got.Symbols[symbolResolves] == 0 {
		t.Fatalf("no getter resolved at all; the perturbation arm below proves nothing against a probe that always says no")
	}
	if perturbedResolved != 0 {
		t.Fatalf("%d perturbed names resolved", perturbedResolved)
	}
	for bucket := range got.Buckets {
		if strings.Contains(bucket, "not mangled") {
			t.Errorf("bucket %q: a declaration was refused for a mangling failure, which the decomposition records none of", bucket)
		}
	}

	path := filepath.Join("testdata", "extension-property-blocker.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	var want blockerCounts
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatalf("parsing %s: %v", path, err)
	}
	if want.SDK != got.SDK {
		t.Fatalf("%s records SDK %s, this host has %s; re-pin before reading the counts", path, want.SDK, got.SDK)
	}
	if diff := blockerDiff(want, got); diff != "" {
		encoded, _ := json.MarshalIndent(got, "", "\t")
		t.Fatalf("%s is stale:\n%s\nre-pin with:\n%s", path, diff, encoded)
	}
}

// blockerGenerator builds the census's own generator for one framework, and
// reports false for a framework the census itself skips.
func blockerGenerator(iface, module string) (Generator, bool) {
	parsed, err := swiftinterface.ParseModuleFile(iface, module)
	if err != nil {
		return Generator{}, false
	}
	for i := range parsed.Decls {
		parsed.Decls[i].Module = module
		swiftinterface.Classify(&parsed.Decls[i], 0)
	}
	library := "/System/Library/Frameworks/" + module + ".framework/" + module
	probe, err := ProbeImage(library)
	if err != nil {
		return Generator{}, false
	}
	require, err := RequirementsFor(module, "arm64e")
	if err != nil {
		require = Requirements(module)
	}
	return Generator{
		Module: module, Library: library, Interface: iface, Header: parsed.Header,
		MinimumMacOS: "26.0", Decls: parsed.Decls, Protocols: parsed.Protocols,
		Typealiases: parsed.Typealiases, Probe: probe, Require: &require,
		skipSoleMetrics: true,
	}, true
}

// The steps that refuse an instance extension var, in the order the generator
// takes them. The first three are about the receiver and not about the
// property: a member of an extension joins a group built from the nominal's
// own body members and is refused with the group.
const (
	blockerUnresolved = "extension provenance unresolved"
	blockerNoGroup    = "no receiver group for the nominal"
	blockerNoInit     = "receiver group has no bindable initializer"
	blockerNoMetadata = "receiver group's metadata accessor does not resolve"
	blockerInitsFail  = "every initializer of the receiver group refused"
	blockerProperty   = "receiver built; property refused: "
)

// blockerBucket names the first step that refused d.
func (g *Generator) blockerBucket(d *swiftinterface.Decl, built map[string]bool) string {
	switch {
	case !d.ExtensionResolved:
		return blockerUnresolved
	case built[d.ExtensionNominal]:
		kind, isClass := swiftmangle.Struct, false
		if gr := g.unwrappedGroups[d.ExtensionNominal]; gr != nil {
			kind, isClass = gr.kind, gr.isClass
		}
		_, why := g.propertyBindingRefusal(d, kind, isClass)
		// The refused type is the whole tail of that reason and there
		// are dozens of them; the step is what this counts.
		if strings.HasPrefix(why, "unsupported property type") {
			why = "unsupported property type"
		}
		return blockerProperty + why
	}
	gr := g.unwrappedGroups[d.ExtensionNominal]
	if gr == nil {
		return blockerNoGroup
	}
	if len(gr.inits) == 0 {
		return blockerNoInit
	}
	typeName := receiverNominalName(gr.inits[0])
	if gr.manglingModule == "" {
		return blockerNoMetadata
	}
	metadata, err := swiftmangle.MangleMetadataAccessor(gr.manglingModule, typeName, gr.kind,
		g.manglingTypeKinds(gr.manglingModule, typeName, nil))
	if err != nil || g.Probe(metadata) != nil {
		return blockerNoMetadata
	}
	return blockerInitsFail
}

// The three answers blockerGetterSymbol gives.
const (
	symbolResolves   = "getter mangled and resolves"
	symbolUnresolved = "getter mangled, resolves under no nominal kind"
	symbolUnmangled  = "getter not mangled under any nominal kind"
)

// blockerGetterSymbol mangles the direct getter symbol for an instance
// extension property and reports whether it resolves in the framework image.
//
// The interface does not say whether the extended nominal is a struct, a class
// or an enum here, and the letter is in the symbol, so all three are tried and
// resolving under any one of them counts. The answer is about the image the
// declaration was parsed out of: for a member whose mangling module is another
// framework's the probe is looking in the wrong image, which can only
// understate the resolving count.
func (g *Generator) blockerGetterSymbol(d *swiftinterface.Decl) string {
	if len(d.Results) != 1 {
		return symbolUnmangled
	}
	module := g.extensionManglingModuleOf(d)
	if module == "" {
		return symbolUnmangled
	}
	nominalModule := d.ExtensionModule
	if nominalModule == module {
		nominalModule = ""
	}
	mangled := false
	for _, kind := range []swiftmangle.Nominal{swiftmangle.Struct, swiftmangle.Class, swiftmangle.Enum} {
		symbol, err := swiftmangle.MangleAccessor(swiftmangle.Property{
			Module: module, Nominal: d.ExtensionNominal, NominalKind: kind,
			TypeKinds:     g.manglingTypeKinds(module, d.ExtensionNominal, []string{d.Results[0]}),
			NominalModule: nominalModule, Name: d.Name, Type: d.Results[0],
		}, swiftmangle.Get)
		if err != nil {
			continue
		}
		mangled = true
		if g.Probe(symbol) == nil {
			return symbolResolves
		}
	}
	if !mangled {
		return symbolUnmangled
	}
	return symbolUnresolved
}

// blockerDiff reports every count that moved, or "" when none did.
func blockerDiff(want, got blockerCounts) string {
	var lines []string
	if want.Population != got.Population {
		lines = append(lines, fmt.Sprintf("population %d, want %d", got.Population, want.Population))
	}
	for _, pair := range []struct {
		label     string
		want, got map[string]int
	}{{"bucket", want.Buckets, got.Buckets}, {"symbol", want.Symbols, got.Symbols}} {
		keys := map[string]bool{}
		for k := range pair.want {
			keys[k] = true
		}
		for k := range pair.got {
			keys[k] = true
		}
		var sorted []string
		for k := range keys {
			sorted = append(sorted, k)
		}
		sort.Strings(sorted)
		for _, k := range sorted {
			if pair.want[k] != pair.got[k] {
				lines = append(lines, fmt.Sprintf("%s %q: %d, want %d", pair.label, k, pair.got[k], pair.want[k]))
			}
		}
	}
	return strings.Join(lines, "\n")
}
