//go:build darwin

package swiftgen

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// ownedPropertyDisclosure is one framework's pair: how many owned-value
// property getters the generator admits from the SDK, and how many of
// those carry a differential row of their own.
type ownedPropertyDisclosure struct {
	admitted, differentiated int
}

// TestOwnedValuePropertyDifferentiationIsDisclosed pins, per framework, the
// number of owned-value property getters admitted against the number that
// [Generator.ownedPropertyWitnesses] can differentiate. The comment on
// ownedPropertyWitnesses used to claim every bound owned-value property was
// differentiated; measured, 89 of 96 were not (87 of 102 on the
// integration branch), and this test is what makes
// the corrected comment refutable. A slice that adds witnesses moves the
// second column and must repin it here; a slice that admits more getters
// without witnesses moves the first and must say so.
func TestOwnedValuePropertyDifferentiationIsDisclosed(t *testing.T) {
	sdkOut, err := exec.Command("xcrun", "--show-sdk-path").Output()
	if err != nil {
		t.Fatal(err)
	}
	sdk := strings.TrimSpace(string(sdkOut))
	want := map[string]ownedPropertyDisclosure{
		// 13/7 -> 15/9: the Data direct-result admission binds
		// URL.dataRepresentation and
		// CharacterSet.bitmapRepresentation, and both are
		// differentiated, because the Data receiver generated into the
		// same package carries a scalar count property for the row to
		// compare.
		// 31/25 -> 34/28: URLResourceValues.contentAccessDate,
		// .contentModificationDate and .creationDate, admitted at b8addf87
		// and differentiated by the predicate already in place. No getter
		// is lost and the predicate is not widened.
		"Foundation": {34, 28},
		"Symbols":    {68, 0},
		// 8/0 on the slice's own branch. On the integration branch the
		// throwing-initializer slice admits the four ML-DSA/ML-KEM
		// publicKey getters (12), and the six NIST publicKey getters
		// have a pemRepresentation witness on their answer type (6).
		// Those six rows compare a randomized key against another
		// randomized key, so verify_samples.json external_properties
		// routes them to the hand-written K7 test instead; the count
		// here says a witness exists, not that the generated
		// differential runs it.
		"CryptoKit":         {12, 6},
		"RealityFoundation": {4, 0},
		"SwiftData":         {2, 0},
		"SwiftUI":           {2, 0},
	}
	total := ownedPropertyDisclosure{}
	for fw, w := range want {
		iface := findSDKInterface(t, sdk, fw)
		res, g := generateSDKFramework(t, fw, iface, "/System/Library/Frameworks/"+fw+".framework/"+fw)
		got := ownedPropertyDisclosure{}
		var undifferentiated []string
		for _, r := range res.Receivers {
			for _, p := range r.Properties {
				if p.ValueResult == "" {
					continue
				}
				got.admitted++
				if len(g.ownedPropertyWitnesses(res.Receivers, p)) > 0 {
					got.differentiated++
				} else {
					undifferentiated = append(undifferentiated, r.GoName+"."+p.GoName)
				}
			}
		}
		t.Logf("%s: admitted %d, differentiated %d; undifferentiated: %s", fw, got.admitted, got.differentiated, strings.Join(undifferentiated, " "))
		if got != w {
			t.Errorf("%s: admitted/differentiated = %d/%d, want %d/%d", fw, got.admitted, got.differentiated, w.admitted, w.differentiated)
		}
		total.admitted += got.admitted
		total.differentiated += got.differentiated
	}
	if total != (ownedPropertyDisclosure{122, 34}) {
		t.Errorf("total admitted/differentiated = %d/%d, want 122/34", total.admitted, total.differentiated)
	}
}

func findSDKInterface(t *testing.T, sdk, framework string) string {
	t.Helper()
	dir := filepath.Join(sdk, "System/Library/Frameworks", framework+".framework")
	out, err := exec.Command("find", dir, "-name", "arm64e-apple-macos.swiftinterface").Output()
	if err != nil {
		t.Fatalf("find %s: %v", dir, err)
	}
	iface := strings.TrimSpace(string(out))
	if iface == "" || strings.Contains(iface, "\n") {
		t.Fatalf("%s: want exactly one arm64e interface, got %q", framework, iface)
	}
	return iface
}

// generateSDKFramework runs the generator over one SDK framework the way
// cmd/sdkcensus does, with the sole-cause metrics off.
func generateSDKFramework(t *testing.T, module, iface, dylib string) (*Result, Generator) {
	t.Helper()
	parsed, err := swiftinterface.ParseModuleFile(iface, module)
	if err != nil {
		t.Fatal(err)
	}
	for i := range parsed.Decls {
		parsed.Decls[i].Module = module
		swiftinterface.Classify(&parsed.Decls[i], 0)
	}
	req, err := RequirementsFor(module, "arm64e")
	if err != nil {
		req = Requirements(module)
	}
	probe, err := ProbeImage(dylib)
	if err != nil {
		t.Fatal(err)
	}
	g := Generator{
		Module: module, Library: dylib, Interface: iface, Header: parsed.Header,
		MinimumMacOS: "26.0", Decls: parsed.Decls, Protocols: parsed.Protocols,
		Typealiases: parsed.Typealiases, Probe: probe, Require: &req, skipSoleMetrics: true,
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatal(err)
	}
	return res, g
}
