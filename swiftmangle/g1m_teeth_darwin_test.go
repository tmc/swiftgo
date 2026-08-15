//go:build darwin

package swiftmangle

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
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
		t.Skip("swiftc not installed")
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
			cmd := exec.Command("go", "test", "-count=1",
				"-run", "TestG1mSignaturesAgainstCompiler|TestG1mInitializerAgainstCompiler",
				"./swiftmangle/")
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), fixtureDylibEnv+"="+lib)
			out, err := cmd.CombinedOutput()
			if err == nil {
				t.Fatalf("the gate passed against a mutated encoder, so it has "+
					"no teeth:\n%s", out)
			}
		})
	}
}

// copyTree copies the working tree, less its git directory, to a scratch
// directory. The mutation is applied there so that the checkout under test is
// never modified.
func copyTree(t *testing.T, root string) string {
	t.Helper()
	dir := t.TempDir()
	cmd := exec.Command("cp", "-R", root+"/.", dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("cp: %v\n%s", err, out)
	}
	if err := os.RemoveAll(filepath.Join(dir, ".git")); err != nil {
		t.Fatal(err)
	}
	return dir
}
