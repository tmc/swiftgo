//go:build darwin

package swiftgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftinterface"
)

// TestGenerateRefusesTheHeaderOnDisk is the tooth for the interface envelope.
// Each case edits the header of the interface swiftc actually emitted for the
// fixture, reads it back from disk, and requires generation to refuse it
// without consulting the image at all: a file that describes the wrong target,
// or that describes nothing, is refused for what it says, not for which of its
// symbols happen to resolve. The probe fails the test if it is called, so an
// implementation that checked symbols first would go RED here.
func TestGenerateRefusesTheHeaderOnDisk(t *testing.T) {
	if fixtureIface == "" {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	original, err := os.ReadFile(fixtureIface)
	if err != nil {
		t.Fatal(err)
	}
	// The triple is read from the interface rather than written down here.
	// swiftc derives it from the SDK it selects, so a host whose xcrun points
	// at a newer SDK emits macosx27.0 where this file used to say macosx26.0,
	// and a mutation naming the literal finds nothing to replace. That is not
	// a pass: the case below refuses a mutation that never applied, so the
	// tooth went red on the second row for want of a string rather than for
	// anything about the generator. The mutation is "corrupt the triple", and
	// the header already says which triple it has.
	fixture, err := swiftinterface.ParseModuleFile(fixtureIface, "swiftfixture")
	if err != nil {
		t.Fatal(err)
	}
	triple := fixture.Header.Target
	if triple == "" {
		t.Fatal("the fixture interface names no -target, so the triple mutation has nothing to corrupt")
	}
	tests := []struct {
		name, old, new, want string
	}{
		{
			name: "library evolution removed",
			old:  " -enable-library-evolution",
			want: "was built without -enable-library-evolution",
		},
		{
			name: "target architecture corrupted",
			old:  "-target arm64-apple",
			new:  "-target x86_64-apple",
			want: "swiftgo generates for arm64 only",
		},
		{
			name: "target triple corrupted",
			old:  "-target " + triple,
			new:  "-target arm64",
			want: "is not an architecture-vendor-os triple",
		},
		{
			name: "provenance removed",
			old:  "// swift-interface-format-version",
			new:  "// swiftgo-was-here",
			want: "no swift-interface-format-version line",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := strings.Replace(string(original), tt.old, tt.new, 1)
			if src == string(original) {
				t.Fatalf("%q is not in the interface, so this mutation never applied and proves nothing", tt.old)
			}
			path := filepath.Join(t.TempDir(), "swiftfixture.swiftinterface")
			if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			parsed, err := swiftinterface.ParseModuleFile(path, "swiftfixture")
			if err != nil {
				t.Fatalf("parse mutated interface: %v", err)
			}
			g := Generator{
				Module:       "swiftfixture",
				Library:      fixtureLib,
				Header:       parsed.Header,
				MinimumMacOS: "26.0",
				Decls:        fixtureDecls,
				Probe: func(symbol string) error {
					t.Errorf("probed %s; the header should have been refused first", symbol)
					return nil
				},
			}
			_, err = g.Generate()
			if err == nil {
				t.Fatal("Generate accepted an interface whose header was mutated")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Generate: %v\nwant it to mention %q", err, tt.want)
			}
		})
	}

	// The unedited interface still generates, so the cases above failed on
	// their edit rather than on something the fixture always had wrong.
	if err := fixture.Header.Validate(Requirements("swiftfixture")); err != nil {
		t.Fatalf("the fixture's own header: %v", err)
	}
}
