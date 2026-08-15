//go:build darwin && arm64

package swiftarray_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestB3cMutationTeeth breaks one measured Array fact at a time and requires a
// named gate to go red by disagreeing, not by failing to build.
//
// Three things make a tooth mean something, and all three are enforced here.
//
// The anchor must exist. A rewrite that never landed makes an unmeasured fact
// look measured, so the old text is required in the file and the new text is
// read back from disk before the child run is believed.
//
// The unmutated copy must pass. Without that null control a scratch tree that
// cannot build at all scores exactly like a caught mutation. Each case runs its
// gate in the copy before mutating and fails loudly if it is not already green.
//
// The failure must be a disagreement. `go test` exits non-zero for a build
// error too, so the mutated run has to print "--- FAIL: <gate>" and must not
// print a build failure. A run that only crashes or only fails to compile is
// reported as such and not credited.
func TestB3cMutationTeeth(t *testing.T) {
	if _, err := exec.LookPath("swiftc"); err != nil {
		t.Skip("swiftc not installed")
	}
	if testing.Short() {
		t.Skip("rebuilds the tree")
	}

	mutations := []struct {
		name, file, old, new string
		// gates are the test names the mutation must make fail. The
		// child run is filtered to their union and at least one of them
		// must report "--- FAIL".
		gates []string
	}{
		{
			// The element count lives past the two-word HeapObject.
			// Read one word early and it is the refcount, which is
			// a plausible small number.
			name:  "count read from the wrong offset",
			file:  "swiftarray/swiftarray.go",
			old:   "\tCount            int\n\tCapacityAndFlags uint",
			new:   "\tCapacityAndFlags uint\n\tCount            int",
			gates: []string{"TestB3cRepresentation"},
		},
		{
			// Swift has one shared empty-array storage. Allocating
			// for a count of zero produces a buffer that behaves
			// like an empty Array and is not the one Swift makes.
			name:  "empty array allocated instead of shared",
			file:  "swiftarray/value_darwin_arm64.go",
			old:   "\tword, elements, err := b.alloc.Allocate(b.elem, count)",
			new:   "\tn := count\n\tif n == 0 {\n\t\tn = 1\n\t}\n\tword, elements, err := b.alloc.Allocate(b.elem, n)",
			gates: []string{"TestB3cEmptySingleton"},
		},
		{
			// An Array this package owns owes exactly one release.
			// Dropping it leaks the buffer and every element in it,
			// and no value any binding returns changes.
			name:  "release dropped on an owned Array",
			file:  "swiftarray/value_darwin_arm64.go",
			old:   "\terr := v.typ.Destroy(unsafe.Pointer(&word))",
			new:   "\tvar err error",
			gates: []string{"TestB3cParameterIsBorrowed", "TestB3cResultIsOwned"},
		},
		{
			// The stride comes from the element's value witness
			// table. Assuming a word is right for Int and Double
			// and wrong for Float.
			name:  "element stride assumed to be a word",
			file:  "swiftarray/value_darwin_arm64.go",
			old:   "\tstride := elem.Layout().Stride",
			new:   "\tstride := uintptr(8)",
			gates: []string{"TestB3cFloatStride"},
		},
		{
			// A copy of an Array is a retain of its buffer. Copying
			// the word without running the copy witness produces a
			// second Value that owes a release nothing took.
			name:  "copy does not retain",
			file:  "swiftarray/value_darwin_arm64.go",
			old:   "if err := v.typ.Copy(unsafe.Pointer(&dst), unsafe.Pointer(&src)); err != nil {",
			new:   "if err := func() error { dst = src; return nil }(); err != nil {",
			gates: []string{"TestB3cCopyIsARetain", "TestB3cCopyDoesNotDuplicateElements"},
		},
		{
			// A take moves the one reference. Running the copy
			// witness instead retains, and the reference the
			// moved-from Value stopped owing is then leaked.
			name:  "take retains instead of moving",
			file:  "swiftarray/value_darwin_arm64.go",
			old:   "if err := v.typ.Take(unsafe.Pointer(&dst), unsafe.Pointer(&src)); err != nil {",
			new:   "if err := v.typ.Copy(unsafe.Pointer(&dst), unsafe.Pointer(&src)); err != nil {",
			gates: []string{"TestB3cTakeMovesWithoutRetaining"},
		},
		{
			// The moved-from Value must stop naming the buffer.
			// Leaving the word in place makes the pair a double
			// free the first release does not reveal.
			name:  "take leaves the source naming the buffer",
			file:  "swiftarray/value_darwin_arm64.go",
			old:   "\tmoved := Value{word: dst, typ: v.typ, stride: v.stride}\n\tv.word = 0",
			new:   "\tmoved := Value{word: dst, typ: v.typ, stride: v.stride}",
			gates: []string{"TestB3cTakeMovesWithoutRetaining"},
		},
		{
			// The copy-on-write control pair differs in one line:
			// whether a second reference is alive when the append
			// runs. Dropping that reference makes the shared case
			// unique, and the buffer then stays put — which is the
			// gate's other half, so the pair is measuring sharing
			// and not reallocation on growth.
			name:  "the shared Array's second reference dropped",
			file:  "internal/fixture/fixture.swift",
			old:   "    b3cxHeldInts = a\n",
			new:   "",
			gates: []string{"TestB3cUniqueBufferIsMutatedInPlace"},
		},
	}

	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range mutations {
		t.Run(m.name, func(t *testing.T) {
			dir := copyWorkTree(t, root)
			filter := "^(" + strings.Join(m.gates, "|") + ")$"

			// Null control: the gate must already pass in this copy.
			// Everything below reads a non-zero exit as evidence, and
			// that reading is only valid if zero was reachable.
			if ok, out := runGate(t, dir, filter); !ok {
				t.Fatalf("null control RED: %s does not pass in an unmutated copy, "+
					"so a failure after mutation proves nothing:\n%s", filter, out)
			}

			path := filepath.Join(dir, m.file)
			src, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(src), m.old) {
				t.Fatalf("%s does not contain %q, so this mutation never applied and proves nothing", m.file, m.old)
			}
			if err := os.WriteFile(path, []byte(strings.Replace(string(src), m.old, m.new, 1)), 0o644); err != nil {
				t.Fatal(err)
			}
			check, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(check), m.new) {
				t.Fatalf("mutation %q is not in the file on disk", m.new)
			}

			ok, out := runGate(t, dir, filter)
			if ok {
				t.Fatalf("%s passed against a mutated tree, so it has no teeth:\n%s", filter, out)
			}
			if buildFailed(out) {
				t.Fatalf("%s did not build against the mutated tree, which is a compile "+
					"error and not a caught mutation:\n%s", filter, out)
			}
			if !namesFailingGate(out, m.gates) {
				t.Fatalf("the mutated run failed without any of %v reporting \"--- FAIL\", "+
					"so the failure is not this gate disagreeing:\n%s", m.gates, out)
			}
		})
	}
}

// runGate runs the named tests in the copied tree and reports whether they
// passed, along with the combined output.
func runGate(t *testing.T, dir, filter string) (bool, string) {
	t.Helper()
	cmd := exec.Command("go", "test", "-count=1", "-v", "-run", filter, "./swiftarray/")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return err == nil, string(out)
}

// buildFailed reports whether the go test output is a build or vet failure
// rather than a test result. Such a run exits non-zero without any test having
// disagreed with anything.
func buildFailed(out string) bool {
	for _, marker := range []string{"[build failed]", "build constraints exclude", "[setup failed]", "typecheck"} {
		if strings.Contains(out, marker) {
			return true
		}
	}
	return false
}

// namesFailingGate reports whether the output contains a "--- FAIL" line for
// one of the named gates. A panic elsewhere, or a different test failing, does
// not count.
func namesFailingGate(out string, gates []string) bool {
	for _, g := range gates {
		if regexp.MustCompile(`(?m)^\s*--- FAIL: ` + regexp.QuoteMeta(g)).MatchString(out) {
			return true
		}
	}
	return false
}

// copyWorkTree copies the working tree, less its git directory, to a scratch
// directory, so that a mutation never touches the checkout under test.
func copyWorkTree(t *testing.T, root string) string {
	t.Helper()
	dir := t.TempDir()
	if out, err := exec.Command("cp", "-R", root+"/.", dir).CombinedOutput(); err != nil {
		t.Fatalf("cp: %v\n%s", err, out)
	}
	if err := os.RemoveAll(filepath.Join(dir, ".git")); err != nil {
		t.Fatal(err)
	}
	return dir
}
