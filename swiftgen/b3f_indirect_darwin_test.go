//go:build darwin

package swiftgen

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
)

// TestB3fIndirectEnumIsRefusedForItsOwnReason requires the generator to give an
// indirect enum a refusal that is not the one it gives a direct-payload enum.
//
// Both are still refused, and this test does not change that. What it holds is
// that the two are DISTINGUISHED. Before Decl.Indirect existed they could not
// be: swiftc prints indirect as a modifier rather than an attribute, the parser
// dropped it, and swiftfixture.B3fList and swiftfixture.B3aPayload arrived here
// as the same thing -- kind enum, one payload case, attributes [@frozen].
//
// The difference is not cosmetic. A direct payload's layout depends on the
// payload's spare bits, which is unmeasured. An indirect payload is behind a
// box, so the value is one refcounted word whatever the payload contains; that
// IS measured, in internal/b3release. Refusing both for "layout is unmeasured"
// states something false about the second, and a false refusal reason is how a
// reachable shape stays unreachable: the reason is what the next slice reads to
// decide what to build.
func TestB3fIndirectEnumIsRefusedForItsOwnReason(t *testing.T) {
	if fixtureLib == "" {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	_, outDir := generate(t)
	conformance := readConformanceFromDisk(t, filepath.Join(outDir, "conformance.json"))

	reasons := make(map[string]string)
	for _, d := range conformance.Refused {
		if n := d.Identity; strings.Contains(n, "b3fxSum") || strings.Contains(n, "b3axTakePayload") {
			reasons[declBaseName(n)] = d.Reason
		}
	}

	// The control. Both declarations must be present and refused; if the
	// fixture stopped declaring either, every assertion below would hold
	// vacuously and read as "the two are distinguished".
	indirect, ok := reasons["b3fxSum"]
	if !ok {
		t.Fatalf("control: b3fxSum is not among the refused declarations, so this test cannot "+
			"say anything about how an indirect enum is refused: %v", reasons)
	}
	direct, ok := reasons["b3axTakePayload"]
	if !ok {
		t.Fatalf("control: b3axTakePayload is not among the refused declarations, so there is "+
			"nothing to distinguish the indirect one from: %v", reasons)
	}

	if indirect == direct {
		t.Errorf("an indirect enum and a direct-payload enum are refused for the identical "+
			"reason %q; the model has lost the difference between a boxed payload and one "+
			"laid out in spare bits", indirect)
	}
	if !strings.Contains(indirect, "indirect") {
		t.Errorf("b3fxSum is refused with %q, which does not say the enum is indirect; the "+
			"refusal reason is what the next slice reads to decide what to build", indirect)
	}
	if strings.Contains(indirect, "layout is unmeasured") {
		t.Errorf("b3fxSum is refused for an unmeasured layout, but that layout IS measured "+
			"(internal/b3release: size 8, stride 8, align 8, non-trivial, bitwise-takable): %q", indirect)
	}
	// And the other direction, so a change that simply reworded both
	// reasons does not pass: the direct enum must keep the reason that is
	// true of it.
	if !strings.Contains(direct, "layout is unmeasured") {
		t.Errorf("b3axTakePayload is refused with %q; a direct payload's layout really is "+
			"unmeasured and that is the reason it must keep", direct)
	}
}

// declBaseName returns the declaration name out of a conformance identity of
// the form "module..name:=params->result".
func declBaseName(identity string) string {
	_, rest, ok := strings.Cut(identity, "..")
	if !ok {
		return identity
	}
	name, _, _ := strings.Cut(rest, ":")
	return name
}
