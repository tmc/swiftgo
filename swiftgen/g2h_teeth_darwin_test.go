//go:build darwin && swiftgenmutation

package swiftgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// G2h's gates are named tests in the generated package rather than the
// differential: a handle that loads at import, one that shares its symbols
// with another, or one whose generation is not checked all still call Swift
// correctly, so the differential cannot see any of them. Each mutation below
// therefore names the gate it must turn red, and the runner requires that
// exact "--- FAIL: <gate>" line.

// A gateMutation rewrites the generated package and names the test that must
// fail because of it.
type gateMutation struct {
	name string
	gate string
	// fault says the mutation may be caught by the process dying rather
	// than by an assertion: a call that branches to a value that is not
	// code faults inside Swift, and no Go frame is left to report it. A
	// fault counts only when the gate started and did not pass, which is
	// still a caught mutation and not a build error.
	fault bool
	steps []rewrite
}

// A rewrite is one anchored substitution in the generated source. It applies
// to the first occurrence unless all is set, which is what a rule emitted once
// per binding needs: mutating one binding leaves the rest to keep the gate
// green.
type rewrite struct {
	old, new string
	all      bool
}

// TestG2hHandleMutationTeeth is the handle contract's mutation gate. It
// restores the shape G2h removed — loading at import, state shared between
// handles, a generation that is not dropped or not checked — and requires the
// named gate to go red for each.
func TestG2hHandleMutationTeeth(t *testing.T) {
	mutations := []gateMutation{
		{
			// The shape before G2h: the package resolves its image in an
			// init, so importing it loads.
			name: "init-time image loading restored",
			gate: "TestImportOpensNothing",
			steps: []rewrite{{
				old: "func Open(path string) (*Handle, error) {",
				new: "func init() { _, _ = swiftcall.Open(libraryPath) }\n\nfunc Open(path string) (*Handle, error) {",
			}},
		},
		{
			// The shape before G2h: one place holds the resolved symbols,
			// so a second Open is the same state as the first and closing
			// either closes both.
			name: "handle state shared between opens",
			gate: "TestHandlesAreIndependent",
			steps: []rewrite{
				{
					old: "func Open(path string) (*Handle, error) {",
					new: "var cachedHandle *Handle\n\nfunc Open(path string) (*Handle, error) {",
				},
				{
					old: "\tlib := &Handle{image: image, gen: handleGen.Add(1)}\n",
					new: "\tif cachedHandle != nil {\n\t\treturn cachedHandle, nil\n\t}\n\tlib := &Handle{image: image, gen: handleGen.Add(1)}\n\tcachedHandle = lib\n",
				},
			},
		},
		{
			name: "Close does not drop the handle generation",
			gate: "TestCallAfterClose",
			steps: []rewrite{{
				old: "\tlib.gen = 0\n\treturn nil\n}",
				new: "\t_ = lib.gen\n\treturn nil\n}",
			}},
		},
		{
			name: "handle generation not checked",
			gate: "TestCallAfterClose",
			steps: []rewrite{{
				old: "func (lib *Handle) check() error {\n\tif lib == nil || lib.gen == 0 {",
				new: "func (lib *Handle) check() error {\n\tif lib == nil {",
			}},
		},
		{
			// A value keeps the generation it was created in. Without that
			// comparison a value outlives the handle that owns it.
			name: "value generation not checked",
			gate: "TestValueOutlivesItsHandle",
			steps: []rewrite{{
				old: "func (v *AccClass) check(lib *Handle) error {\n\tif v == nil || v.lib == nil || v.object == 0 {\n\t\treturn fmt.Errorf(\"swiftfixture: AccClass: %w\", swiftcall.ErrClosed)\n\t}\n\tif lib != nil && v.lib != lib {\n\t\treturn fmt.Errorf(\"swiftfixture: AccClass: %w\", swiftcall.ErrForeignHandle)\n\t}\n\tif v.lib.gen == 0 || v.gen != v.lib.gen {",
				new: "func (v *AccClass) check(lib *Handle) error {\n\tif v == nil || v.lib == nil || v.object == 0 {\n\t\treturn fmt.Errorf(\"swiftfixture: AccClass: %w\", swiftcall.ErrClosed)\n\t}\n\tif lib != nil && v.lib != lib {\n\t\treturn fmt.Errorf(\"swiftfixture: AccClass: %w\", swiftcall.ErrForeignHandle)\n\t}\n\tif false {",
			}},
		},
		{
			// Two handles over one image resolve the same symbols, so a
			// value passed to the wrong one calls Swift perfectly well.
			// Only the identity check separates them.
			name: "value handle identity not checked",
			gate: "TestCrossHandleValue",
			steps: []rewrite{{
				old: "func (v *AccS1) check(lib *Handle) error {\n\tif v == nil || v.lib == nil || v.value == nil {\n\t\treturn fmt.Errorf(\"swiftfixture: AccS1: %w\", swiftcall.ErrClosed)\n\t}\n\tif lib != nil && v.lib != lib {",
				new: "func (v *AccS1) check(lib *Handle) error {\n\tif v == nil || v.lib == nil || v.value == nil {\n\t\treturn fmt.Errorf(\"swiftfixture: AccS1: %w\", swiftcall.ErrClosed)\n\t}\n\tif false {",
			}},
		},
		{
			// The shape G2h shipped with: a value whose handle was
			// closed first fails the call-generation check, Close
			// returns nil, and the Swift object it still owns is
			// never released. Restoring it must move a named
			// tracker, not merely crash.
			name: "class Close refused after its handle closed",
			gate: "TestG2hCloseOrderHandleThenValue",
			steps: []rewrite{{
				old: "func (v *AccClass) Close() error {\n\tif v == nil || v.lib == nil || v.object == 0 {\n\t\treturn nil\n\t}\n",
				new: "func (v *AccClass) Close() error {\n\tif err := v.check(nil); err != nil {\n\t\treturn nil\n\t}\n",
			}},
		},
		{
			// The same defect on the resilient side: the value's
			// destroy witness is never run, so the DestroyTracker
			// it holds never deinits.
			name: "resilient value Close refused after its handle closed",
			gate: "TestG2hCloseOrderHandleThenValue",
			steps: []rewrite{{
				old: "func (v *NonTrivialValue) Close() error {\n\tif v == nil || v.lib == nil || v.value == nil {\n\t\treturn nil\n\t}\n",
				new: "func (v *NonTrivialValue) Close() error {\n\tif err := v.check(nil); err != nil {\n\t\treturn nil\n\t}\n",
			}},
		},
	}

	runGateTeeth(t, mutations)
}

// runGateTeeth regenerates the fixture package for each mutation, applies it
// to the generated source, reads the file back from disk, and requires the
// named gate to fail. A mutation whose anchor is absent, one that only stops
// the package compiling, and one whose gate never ran are each failures in
// themselves: none of them is evidence about the gate.
func runGateTeeth(t *testing.T, mutations []gateMutation) {
	t.Helper()

	// Null control. Every case below reads a failing gate as evidence, and
	// that reading is valid only if the same gate passes unmutated.
	_, outDir := generate(t)
	ok, out := runDifferential(t, outDir)
	if !ok {
		t.Fatalf("null control RED: the unmutated generated package does not pass, "+
			"so no mutation below proves anything:\n%s", out)
	}
	for _, m := range mutations {
		if !strings.Contains(out, "--- PASS: "+m.gate) {
			t.Fatalf("null control RED: %s does not pass in the unmutated package, "+
				"so turning it red proves nothing:\n%s", m.gate, out)
		}
	}

	for _, m := range mutations {
		t.Run(m.name, func(t *testing.T) {
			_, outDir := generate(t)
			path := filepath.Join(outDir, "swiftfixture.gen.go")
			src, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			mutated := string(src)
			for _, step := range m.steps {
				if !strings.Contains(mutated, step.old) {
					t.Fatalf("the generated package does not contain %q, so this "+
						"mutation never applied and proves nothing", step.old)
				}
				n := 1
				if step.all {
					n = -1
				}
				mutated = strings.Replace(mutated, step.old, step.new, n)
			}
			if err := os.WriteFile(path, []byte(mutated), 0o644); err != nil {
				t.Fatal(err)
			}
			// Read the file back before believing anything: a rewrite that
			// never landed makes an untested rule look tested.
			check, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			for _, step := range m.steps {
				if !strings.Contains(string(check), step.new) {
					t.Fatalf("mutation %q is not in the file on disk", step.new)
				}
			}
			ok, out := runDifferential(t, outDir)
			if ok {
				t.Fatalf("the generated package still passes with %s mutated, so "+
					"%s has no teeth:\n%s", m.name, m.gate, out)
			}
			// A non-zero exit is only evidence if the named gate is what
			// failed. A mutation that stops the package compiling scores
			// exactly like a caught one otherwise.
			if gateNeverRan(out, m.gate) {
				t.Fatalf("%s never ran under this mutation, so this is a build "+
					"error rather than a caught mutation:\n%s", m.gate, out)
			}
			if !strings.Contains(out, "--- FAIL: "+m.gate) {
				if m.fault && faulted(out) && !strings.Contains(out, "--- PASS: "+m.gate) {
					return
				}
				t.Fatalf("%s passed under this mutation; something else failed "+
					"instead:\n%s", m.gate, out)
			}
			// The observed RED, quoted, so a reader does not have
			// to take the runner's word for what it saw.
			t.Logf("observed RED: %s", firstLineWithPrefix(out, "--- FAIL: "+m.gate))
		})
	}
}

// firstLineWithPrefix returns the first line of out beginning with prefix, or
// a marker naming what was looked for. It is only called after the caller has
// already established the line is there.
func firstLineWithPrefix(out, prefix string) string {
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, prefix) {
			return strings.TrimRight(line, "\r")
		}
	}
	return "(no line beginning " + prefix + ")"
}

// faulted reports whether the run died rather than returning: a fault in
// foreign code leaves no Go frame to fail a test from, so the process is what
// reports it. It is only read for a mutation that declares itself capable of
// faulting, and only after gateNeverRan has ruled out a build error.
func faulted(out string) bool {
	for _, marker := range []string{"SIGSEGV", "SIGBUS", "SIGILL", "fatal error:", "unexpected fault address"} {
		if strings.Contains(out, marker) {
			return true
		}
	}
	return false
}

// gateNeverRan reports whether the named gate did not execute: a build error,
// a vet failure or a package that produced no such test. Each of those exits
// non-zero, so a tooth that credits any non-zero exit credits them too.
func gateNeverRan(out, gate string) bool {
	for _, marker := range []string{"[build failed]", "[setup failed]", "build constraints exclude", "typecheck"} {
		if strings.Contains(out, marker) {
			return true
		}
	}
	return !strings.Contains(out, "=== RUN   "+gate)
}
