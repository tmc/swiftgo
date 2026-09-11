//go:build darwin

package swiftgen

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftinterface"
	"github.com/tmc/swiftgo/swiftmangle"
)

// TestV1NestedTypeSpelling is the two halves of naming a nested type, kept
// apart because only one of them can be gated against the compiler.
//
// The first half is the SPELLING. Some SDK interfaces qualify every component
// of a nested type separately, so CoreAIDelegates.AIModelCache.Policy — the
// type of specialize's fourth argument — prints as
// "CoreAIDelegates::AIModelCache.CoreAIDelegates::Policy". Replacing "::" with
// "." alone gave "CoreAIDelegates.AIModelCache.CoreAIDelegates.Policy", which
// reads as a type Policy nested in a type CoreAIDelegates nested in
// AIModelCache and names nothing. That rule is READ off the file: swiftc's own
// -emit-module-interface on this host prints "NLib.NOuter.Policy" with no "::"
// at all, so the printing mode that produces the doubled form could not be
// reproduced here and this half is [READ], not [PROVED].
//
// The second half is the MANGLING, and it is gated: a nested type spelled the
// canonical way mangles to the symbol swiftc emitted for a fixture with the
// same shape.
func TestV1NestedTypeSpelling(t *testing.T) {
	// The spelling half, over the exact string the CoreAI interface holds.
	for _, tc := range []struct{ in, want string }{
		{"CoreAIDelegates::AIModelCache.CoreAIDelegates::Policy", "CoreAIDelegates.AIModelCache.Policy"},
		{"Foundation::URL", "Foundation.URL"},
		{"CoreAIDelegates::SpecializationOptions", "CoreAIDelegates.SpecializationOptions"},
		{"A::B.A::C.A::D", "A.B.C.D"},
		{"Swift::Int", "Swift.Int"},
		// A spelling with no qualifier at all is left alone.
		{"NLib.NOuter.Policy", "NLib.NOuter.Policy"},
	} {
		if got := swiftinterface.CanonicalTypeSpelling(tc.in); got != tc.want {
			t.Errorf("CanonicalTypeSpelling(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	// The mangling half, against the compiler.
	if _, err := exec.LookPath("swiftc"); err != nil {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "nest.swift")
	if err := os.WriteFile(src, []byte(`
public struct NOuter {
    public enum Policy { case a, b }
    public struct Inner { public enum Deep { case x } }
    public var n: Swift.Int
    public init(n: Swift.Int) { self.n = n }
}
public func nTake(_ p: NOuter.Policy) -> Swift.Int { return p == .a ? 1 : 2 }
public func nDeep(_ d: NOuter.Inner.Deep) -> Swift.Int { return 3 }
public func nBoth(_ o: NOuter, _ p: NOuter.Policy) -> Swift.Int { return o.n }
`), 0o644); err != nil {
		t.Fatal(err)
	}
	lib := filepath.Join(dir, "libNLib.dylib")
	cmd := exec.Command("swiftc", "-emit-library", "-enable-library-evolution",
		"-module-name", "NLib", "-swift-version", "5", "-O",
		"-emit-module", "-emit-module-path", filepath.Join(dir, "NLib.swiftmodule"),
		"-o", lib, src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("swiftc: %v\n%s", err, out)
	}
	out, err := exec.Command("nm", "-gU", lib).Output()
	if err != nil {
		t.Fatalf("nm: %v", err)
	}
	exported := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		if f := strings.Fields(line); len(f) == 3 {
			exported[strings.TrimPrefix(f[2], "_")] = true
		}
	}
	kinds := map[string]swiftmangle.Nominal{
		"NLib.NOuter":            swiftmangle.Struct,
		"NLib.NOuter.Policy":     swiftmangle.Enum,
		"NLib.NOuter.Inner":      swiftmangle.Struct,
		"NLib.NOuter.Inner.Deep": swiftmangle.Enum,
	}
	for _, tc := range []struct {
		name   string
		params []string
		want   string
	}{
		{"nTake", []string{"NLib.NOuter.Policy"}, "$s4NLib5nTakeySiAA6NOuterV6PolicyOF"},
		{"nDeep", []string{"NLib.NOuter.Inner.Deep"}, "$s4NLib5nDeepySiAA6NOuterV5InnerV0B0OF"},
		{"nBoth", []string{"NLib.NOuter", "NLib.NOuter.Policy"}, "$s4NLib5nBothySiAA6NOuterV_AD6PolicyOtF"},
	} {
		labels := make([]string, len(tc.params))
		got, err := swiftmangle.MangleFunc(swiftmangle.Func{
			Module: "NLib", Name: tc.name,
			Params: tc.params, Labels: labels, Result: "Swift.Int",
			TypeKinds: kinds,
		})
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if got != tc.want {
			t.Errorf("%s mangled %s, want %s", tc.name, got, tc.want)
		}
		if !exported[got] {
			t.Errorf("%s mangled %s, which the compiler did not export", tc.name, got)
		}
	}
}
