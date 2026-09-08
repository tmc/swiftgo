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
)

// censusHygieneSource is a resilient module with the three shapes the
// census-hygiene slice relabels: a nested struct (a declaration, not a
// call), a getter typed Never (a call that does not return), and, as the
// control, an Int getter beside it.
const censusHygieneSource = `
public struct Outer {
    public init() {}
    public struct Nested {
        public init() {}
        public var depth: Swift.Int { 1 }
    }
    public var body: Swift.Never { fatalError("never") }
    public var count: Swift.Int { 7 }
}
`

// TestCensusHygieneSwiftOracle is the differential witness: the Swift
// compiler is the oracle for what each relabel asserts. It emits the
// module's interface and its assembly and checks both sides.
//
//   - The interface declares Outer.Nested as a struct at type scope, and
//     the receiver refusal switch names it "not a function"; the same
//     switch names Outer.Nested.depth and Outer.count by their call
//     shape, so the relabel touched no callable.
//   - The getter of body is refused "noreturn result", and in the
//     assembly swiftc emitted for it there is no ret between its label
//     and the next symbol: the body traps. count's getter does ret.
func TestCensusHygieneSwiftOracle(t *testing.T) {
	if _, err := exec.LookPath("swiftc"); err != nil {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "hyg.swift")
	if err := os.WriteFile(src, []byte(censusHygieneSource), 0o644); err != nil {
		t.Fatal(err)
	}
	iface := filepath.Join(dir, "hyg.swiftinterface")
	lib := filepath.Join(dir, "libhyg.dylib")
	cmd := exec.Command("swiftc", "-language-mode", "5", "-emit-library", "-enable-library-evolution",
		"-module-name", "hyg", "-emit-module", "-emit-module-path", filepath.Join(dir, "hyg.swiftmodule"),
		"-emit-module-interface", "-emit-module-interface-path", iface, "-o", lib, src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("swiftc: %v\n%s", err, out)
	}
	asmPath := filepath.Join(dir, "hyg.s")
	cmd = exec.Command("swiftc", "-language-mode", "5", "-enable-library-evolution", "-module-name", "hyg", "-O", "-emit-assembly", "-o", asmPath, src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("swiftc -emit-assembly: %v\n%s", err, out)
	}
	asmBytes, err := os.ReadFile(asmPath)
	if err != nil {
		t.Fatal(err)
	}
	asm := string(asmBytes)

	parsed, err := swiftinterface.ParseModuleFile(iface, "hyg")
	if err != nil {
		t.Fatal(err)
	}
	for i := range parsed.Decls {
		parsed.Decls[i].Module = "hyg"
		swiftinterface.Classify(&parsed.Decls[i], 0)
	}
	g := Generator{Module: "hyg"}
	want := map[string]string{
		"hyg.Outer.Nested":              "not a function; only functions are bound",
		"hyg.Outer.body.getter":         noreturnResultReason,
		"hyg.Outer.count.getter":        "property accessor is unresolved or unsupported",
		"hyg.Outer.Nested.depth.getter": "property accessor is unresolved or unsupported",
	}
	seen := 0
	for i := range parsed.Decls {
		d := &parsed.Decls[i]
		id := declIdentity(d)
		w, ok := want[id]
		if !ok {
			continue
		}
		seen++
		if receiverMemberOf(d) == "" {
			t.Errorf("%s: not a receiver member (scope %q); the relabel arm is never reached", id, d.Scope)
		}
		if got := g.receiverRefusalKind(d, false); got != w {
			t.Errorf("%s: reason = %q, want %q", id, got, w)
		}
	}
	if seen != len(want) {
		ids := make([]string, 0, len(parsed.Decls))
		for i := range parsed.Decls {
			ids = append(ids, declIdentity(&parsed.Decls[i]))
		}
		t.Fatalf("saw %d of %d identities in the interface: %v", seen, len(want), ids)
	}

	// Assembly: the Never getter's body has no ret; the Int getter's has.
	// The symbols are the getters' mangled names, read as labels.
	const neverGetter = "$s3hyg5OuterV4bodys5NeverOvg"
	const intGetter = "$s3hyg5OuterV5countSivg"
	if !fnHasRet(t, asm, intGetter) {
		t.Fatalf("control: %s has no ret in its body", intGetter)
	}
	if fnHasRet(t, asm, neverGetter) {
		t.Fatalf("FALSIFIED: %s returns; a Never getter was expected to trap", neverGetter)
	}
}

// fnHasRet reports whether the function labeled sym in asm executes a ret
// before the next global symbol's label.
func fnHasRet(t *testing.T, asm, sym string) bool {
	t.Helper()
	label := "\n_" + sym + ":"
	i := strings.Index(asm, label)
	if i < 0 {
		t.Fatalf("symbol %s not found in the assembly", sym)
	}
	body := asm[i+len(label):]
	lines := strings.Split(body, "\n")
	for _, line := range lines[1:] {
		// The next global symbol starts with an underscore at column
		// 0; a local block label (Lloh0:, LBB1_2:) does not end the
		// function.
		if strings.HasPrefix(line, "_") && strings.Contains(line, ":") {
			break
		}
		if strings.TrimSpace(line) == "ret" {
			return true
		}
	}
	return false
}
