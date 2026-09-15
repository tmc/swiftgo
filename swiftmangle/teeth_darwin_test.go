//go:build darwin

package swiftmangle

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/internal/treecopy"
)

// TestG1mMutationTeeth breaks one production of the encoder at a time and
// requires the gate to go red.
//
// The mutation is applied to a scratch copy of the repository on disk and the
// file is read back before the child run is believed, because a rewrite that
// never landed makes an unmeasured production look measured. A production that
// can be broken without the gate noticing was never measured, which is how the
// dead emitters of the previous slice reached a handoff.
func TestG1mMutationTeeth(t *testing.T) {
	if _, err := exec.LookPath("swiftc"); err != nil {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	lib := buildG1mFixture(t)

	mutations := []struct{ name, old, new string }{
		{
			// An entity number names which earlier entity a
			// back-reference stands for. Off by one, the symbol
			// still demangles and names a different type.
			name: "entity number",
			old:  "b.WriteByte(byte('A' + refs[i].index))",
			new:  "b.WriteByte(byte('A' + refs[i].index + 1))",
		},
		{
			// A bound generic written without its last argument is
			// a different type: Dictionary<String, Int> becomes
			// Dictionary<String>.
			name: "generic argument dropped",
			old:  "\tfor _, a := range t.args {\n\t\tif err := s.appendType(a); err != nil {",
			new:  "\tfor _, a := range t.args[:len(t.args)-1] {\n\t\tif err := s.appendType(a); err != nil {",
		},
		{
			// Writing a repeated type out in full instead of
			// back-referencing it is the shape the previous
			// encoder refused rather than guessed.
			name: "repeated-type back-reference suppressed",
			old:  "\tkey := \"ty:\" + t.String()\n\tif i, ok := s.subst[key]; ok {\n\t\treturn s.appendRef(i)\n\t}",
			new:  "\tkey := \"ty:\" + t.String()\n\tif i, ok := s.subst[key]; ok && t.name == \"\" {\n\t\treturn s.appendRef(i)\n\t}",
		},
		{
			// Without word compression, AccF2 inside b2xTakeF2 is
			// written 5AccF2 where Swift writes 03AccD0.
			name: "declaration-name word compression disabled",
			old:  "\t\t\treturn i, i < maxIndex",
			new:  "\t\t\treturn i, false",
		},
	}

	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range mutations {
		t.Run(m.name, func(t *testing.T) {
			dir := copyTree(t, root)

			// Null control. Without it every reading below is
			// unfounded: the verdict is a non-zero child exit, and a
			// copy that cannot build, a missing fixture dylib, or an
			// unrelated panic all produce one. Exit zero alone is not
			// enough either, because a child whose every test skipped
			// also exits zero, so the control requires a "--- PASS"
			// line from a named gate.
			ok, out := runG1mGate(t, dir, lib)
			if !ok {
				t.Fatalf("null control RED: the gates do not pass in an unmutated "+
					"copy, so a failure after mutation proves nothing:\n%s", out)
			}
			if g := namesG1mGate(out, "SKIP"); g != "" {
				t.Skipf("null control: %s SKIPPED in the unmutated copy, so this "+
					"host cannot measure this mutation. Reported as a skip, not "+
					"a pass:\n%s", g, out)
			}
			if namesG1mGate(out, "PASS") == "" {
				t.Fatalf("null control: the unmutated copy exited zero but no gate "+
					"reported \"--- PASS\", so nothing was measured:\n%s", out)
			}

			path := filepath.Join(dir, "swiftmangle", "symbol.go")
			src, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(src), m.old) {
				t.Fatalf("swiftmangle/symbol.go does not contain %q, so this "+
					"mutation never applied and proves nothing", m.old)
			}
			mutated := strings.Replace(string(src), m.old, m.new, 1)
			if err := os.WriteFile(path, []byte(mutated), 0o644); err != nil {
				t.Fatal(err)
			}
			check, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(check), m.new) {
				t.Fatalf("mutation %q is not in the file on disk", m.new)
			}
			ok, out = runG1mGate(t, dir, lib)
			if ok {
				t.Fatalf("the gate passed against a mutated encoder, so it has "+
					"no teeth:\n%s", out)
			}
			// A non-zero exit is not yet a caught mutation. go test
			// exits non-zero for a build error, and this file's
			// verdict used to be exit-code alone, so any unrelated
			// breakage in the copy read as a pass.
			if g1mBuildFailed(out) {
				t.Fatalf("the mutated copy did not build, which is a compile error "+
					"and not a caught mutation:\n%s", out)
			}
			if namesG1mGate(out, "FAIL") == "" {
				t.Fatalf("the mutated run failed without either gate reporting "+
					"\"--- FAIL\", so the failure is not the gate disagreeing "+
					"with the mutated encoder:\n%s", out)
			}
		})
	}
}

// g1mGates are the gates a mutation of the encoder must make disagree.
var g1mGates = []string{
	"TestG1mSignaturesAgainstCompiler",
	"TestG1mInitializerAgainstCompiler",
}

// runG1mGate runs the gates in the copied tree and reports whether they passed,
// along with the combined output. It runs verbosely because the callers read
// per-test result lines rather than the exit code alone.
func runG1mGate(t *testing.T, dir, lib string) (bool, string) {
	t.Helper()
	cmd := exec.Command("go", "test", "-count=1", "-v", "-timeout=900s",
		"-run", "^("+strings.Join(g1mGates, "|")+")$", "./swiftmangle/")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), fixtureDylibEnv+"="+lib)
	out, err := cmd.CombinedOutput()
	return err == nil, string(out)
}

// namesG1mGate returns the first gate the output reports with the given result
// ("PASS", "FAIL" or "SKIP"), or "".
func namesG1mGate(out, result string) string {
	for _, g := range g1mGates {
		if regexp.MustCompile(`(?m)^\s*--- ` + result + `: ` + regexp.QuoteMeta(g)).MatchString(out) {
			return g
		}
	}
	return ""
}

// g1mBuildFailed reports whether the output is a build or vet failure rather
// than a test result. Such a run exits non-zero without anything having
// disagreed.
func g1mBuildFailed(out string) bool {
	for _, marker := range []string{"[build failed]", "build constraints exclude", "[setup failed]", "typecheck"} {
		if strings.Contains(out, marker) {
			return true
		}
	}
	return false
}

// copyTree copies the working tree to a scratch directory. The mutation is
// applied there so that the checkout under test is never modified. treecopy
// prunes the regions a live checkout writes to underneath a reader -- see
// internal/treecopy.
func copyTree(t *testing.T, root string) string {
	t.Helper()
	dir := t.TempDir()
	res, err := treecopy.Copy(root, dir)
	if err != nil {
		t.Fatalf("copy tree: %v", err)
	}
	t.Logf("copied %s: pruned %v, vanished %v", root, res.Pruned, res.Vanished)
	return dir
}
