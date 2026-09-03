//go:build darwin && arm64

package swiftgen

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

const lwcrLibrary = "/System/Library/Frameworks/LightweightCodeRequirements.framework/LightweightCodeRequirements"

func TestPlan013LWCRRoundTrip(t *testing.T) {
	sdk, err := exec.Command("xcrun", "--show-sdk-path").Output()
	if err != nil {
		t.Skipf("xcrun --show-sdk-path: %v", err)
	}
	iface := filepath.Join(strings.TrimSpace(string(sdk)), "System/Library/Frameworks/LightweightCodeRequirements.framework/Versions/A/Modules/LightweightCodeRequirements.swiftmodule/arm64e-apple-macos.swiftinterface")
	parsed, err := swiftinterface.ParseModuleFile(iface, "LightweightCodeRequirements")
	if err != nil {
		t.Skipf("parse %s: %v", iface, err)
	}
	for i := range parsed.Decls {
		parsed.Decls[i].Module = "LightweightCodeRequirements"
		swiftinterface.Classify(&parsed.Decls[i], 0)
	}
	require, err := RequirementsFor("LightweightCodeRequirements", "arm64e")
	if err != nil {
		t.Fatal(err)
	}
	probe, err := ProbeImage(lwcrLibrary)
	if err != nil {
		t.Skipf("probe %s: %v", lwcrLibrary, err)
	}
	g := Generator{
		Module:       "LightweightCodeRequirements",
		Library:      lwcrLibrary,
		Interface:    iface,
		Header:       parsed.Header,
		Require:      &require,
		MinimumMacOS: "26.0",
		Decls:        parsed.Decls,
		Protocols:    parsed.Protocols,
		Probe:        probe,
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	want := map[string]bool{
		"LightweightCodeRequirements.ProcessCodeSigningFlags.ValueSet.rawValue.getter":             true,
		"LightweightCodeRequirements.ProcessCodeSigningFlags.ValueSet.init(rawValue: Swift.Int64)": true,
		"LightweightCodeRequirements.OnDiskCodeSigningFlags.ValueSet.rawValue.getter":              true,
		"LightweightCodeRequirements.OnDiskCodeSigningFlags.ValueSet.init(rawValue: Swift.Int64)":  true,
		// K8 (docs/specs/owned-value-props-2026-09-03.md): the two Int64
		// rawValue getters on init-less structs held as owned values.
		"LightweightCodeRequirements.PlatformType.Value.rawValue.getter":       true,
		"LightweightCodeRequirements.ValidationCategory.Value.rawValue.getter": true,
	}
	// The four rawValue members were exactly what the module bound until the
	// value chain was admitted by shape; the 41 others are members of the
	// module's conforming resilient structs, and nothing outside such a
	// struct may join them.
	// 45 -> 47: the two owned-value rawValue getters named above.
	if len(res.Accepted) != 47 {
		t.Fatalf("accepted = %d, want exactly 47", len(res.Accepted))
	}
	for _, accepted := range res.Accepted {
		if want[accepted.Identity] {
			delete(want, accepted.Identity)
			continue
		}
		if d := &parsed.Decls[accepted.Index]; !g.valueChain(d.ParentType) {
			t.Errorf("unexpected accepted identity %q outside the value chain", accepted.Identity)
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing accepted identities %v", want)
	}

	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	tmp := filepath.Join(home, "tmp", "agent-tmp")
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(tmp, "swiftgo-lwcrgen-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	mod := "module swiftgo-lwcrgen\n\ngo 1.27\n\nrequire github.com/tmc/swiftgo v0.0.0\n\nreplace github.com/tmc/swiftgo => " + root + "\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(mod), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, content := range res.Files {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const testName = "TestDifferential"
	cmd := namedGoTestCommand(dir, testName, "-mod=mod")
	out, err := runNamedGoTest(cmd, testName)
	if err != nil {
		t.Fatalf("generated package: %v\n%s", err, out)
	}
	t.Logf("required nested test %s ran and passed:\n%s", testName, out)
}
