//go:build darwin && swiftgenmutation

package swiftgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestT1aGenericMutationTeeth proves the T1a gates discriminate.
//
// T1a is a parse and a classification, so there is no generated artifact to
// rewrite: every other tooth in this suite mutates generated Go and reads the
// differential back. These mutate a scratch copy of the swiftinterface package
// instead, the way TestC2cGenerationMutationTeeth mutates a copy of
// swiftclosure, because that is where the defect each one models would live.
//
// The copy is inside this module, so its imports resolve exactly as the
// original's do. It is a copy: nothing under swiftinterface/ is written.
func TestT1aGenericMutationTeeth(t *testing.T) {
	cases := []struct{ name, gate, file, old, new string }{
		{
			// The refusal for a requirement kind falls back to the
			// unconstrained message, so a caller is told the
			// declaration is generic and not which requirement
			// stopped it. This is the defect the whole slice is
			// against, and before T1a it was the shipped behaviour.
			name: "requirement refusal falls back to the generic message",
			gate: "TestT1aEveryRequirementKindHasItsOwnRefusal",
			file: "swiftinterface.go",
			old: "\t\t\tif r, ok := unhonouredRequirement(d); ok {\n" +
				"\t\t\t\td.Verdict = VerdictGenericRuntime\n" +
				"\t\t\t\td.Reason = requirementReason(r)\n" +
				"\t\t\t\treturn\n" +
				"\t\t\t}\n",
			new: "\t\t\t_ = unhonouredRequirement\n",
		},
		{
			// Two kinds answered with one message. The kinds have
			// separate unblock paths, so a caller told the
			// conformance answer for a same-type constraint is told
			// to go and find a witness table that would not help.
			name: "two requirement kinds share one message",
			gate: "TestT1aEveryRequirementKindHasItsOwnRefusal",
			file: "generic.go",
			old:  "\t\treturn \"same-type requirement \" + r.String() + \"; no substitution map is formed\"",
			new:  "\t\treturn \"conformance requirement \" + r.String() + \"; no witness table is acquired\"",
		},
		{
			// The where clause found anywhere on the line rather
			// than at top level. @_specialize spells one inside its
			// own parentheses, so this reads an optimization hint as
			// a constraint the declaration states.
			name: "where clause read out of an attribute",
			gate: "TestT1aAttributeWhereIsNotARequirement",
			file: "generic.go",
			old:  "\ti := findTop(line, \" where \")",
			new:  "\ti := strings.Index(line, \" where \")",
		},
		{
			// The superclass resolution never fires, so "T : C"
			// where C is a class is reported as a conformance and
			// the caller is sent after a witness table for a class.
			name: "superclass constraint left read as a conformance",
			gate: "TestT1aEveryRequirementKindHasItsOwnRefusal",
			file: "generic.go",
			old:  "\t\t\tif r.Kind == RequirementConformance && classes[r.Object] {",
			new:  "\t\t\tif r.Kind == RequirementSuperclass && classes[r.Object] {",
		},
		{
			// The metatype spelling read as a dependent member.
			// "T.Type" is written as a member of a type parameter
			// and names no associated type, so recording it reports
			// a dependent member the declaration does not have.
			name: "metatype spelling recorded as a dependent member",
			gate: "TestT1aGenericSignatureParse",
			file: "generic.go",
			old:  "\t\tif n := len(parts); n > 1 && (parts[n-1] == \"Type\" || parts[n-1] == \"Protocol\") {",
			new:  "\t\tif n := len(parts); n > 1 && parts[n-1] == \"Metatype\" {",
		},
	}

	// Null control. A mutation below is read as evidence only if the same
	// gate passes in an unmutated copy of the same package in the same
	// place. Each distinct gate is controlled once.
	clean := copySwiftinterface(t)
	controlled := map[string]bool{}
	for _, c := range cases {
		if controlled[c.gate] {
			continue
		}
		controlled[c.gate] = true
		ok, out := runPackageTest(t, clean, c.gate)
		if !ok || !strings.Contains(out, "--- PASS: "+c.gate) {
			t.Fatalf("null control RED: %s does not pass in an unmutated copy, so the mutations prove nothing:\n%s", c.gate, out)
		}
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := copySwiftinterface(t)
			path := filepath.Join(dir, c.file)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(data), c.old) {
				t.Fatalf("%s does not contain %q, so this mutation never applied and proves nothing", c.file, c.old)
			}
			if err := os.WriteFile(path, []byte(strings.Replace(string(data), c.old, c.new, 1)), 0o644); err != nil {
				t.Fatal(err)
			}
			check, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(check), c.new) || strings.Contains(string(check), c.old) {
				t.Fatal("the mutation is not in the file on disk")
			}

			ok, out := runPackageTest(t, dir, c.gate)
			if ok {
				t.Fatalf("the copy still passes with %s mutated, so %s has no teeth:\n%s", c.name, c.gate, out)
			}
			for _, marker := range []string{"[build failed]", "[setup failed]", "build constraints exclude", "typecheck"} {
				if strings.Contains(out, marker) {
					t.Fatalf("%s: this is a build error rather than a caught mutation:\n%s", marker, out)
				}
			}
			if !strings.Contains(out, "=== RUN   "+c.gate) {
				t.Fatalf("%s never ran under this mutation:\n%s", c.gate, out)
			}
			if !strings.Contains(out, "--- FAIL: "+c.gate) {
				t.Fatalf("%s passed under this mutation; something else failed instead:\n%s", c.gate, out)
			}
		})
	}
}

// copySwiftinterface copies the swiftinterface package into a fresh directory
// under this package's testdata, which is inside the module and so resolves the
// same imports. Its testdata comes with it: the fuzz corpus is read from a path
// relative to the package directory.
func copySwiftinterface(t *testing.T) string {
	t.Helper()
	if err := os.MkdirAll("testdata", 0o755); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp("testdata", "swiftinterfacecopy")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	root := filepath.Join("..", "swiftinterface")
	err = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if info.IsDir() {
			return os.MkdirAll(filepath.Join(dir, rel), 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dir, rel), data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dir
}
