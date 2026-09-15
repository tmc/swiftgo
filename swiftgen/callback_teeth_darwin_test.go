//go:build darwin && swiftgenmutation

package swiftgen

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// C2c's gates are named tests in the generated package rather than the
// differential: c2cxInstall answers 0 whether the callback dispatches or not,
// and every property this slice is about happens after the installing call
// has returned. Each mutation below therefore names the gate it must turn
// red, and runGateTeeth requires that exact "--- FAIL: <gate>" line after
// proving the same gate passes unmutated.

// TestC2cCallbackMutationTeeth is the escaping-callback contract's mutation
// gate over the generated package.
func TestC2cCallbackMutationTeeth(t *testing.T) {
	// Every rewrite below is "all": the package emits one callback type per
	// Swift function type, so the rule each mutation removes is emitted
	// twice. Mutating the first occurrence only would redden whichever
	// type sorts first and leave the named gate green.
	mutations := []gateMutation{
		{
			// The nonescaping treatment applied to an escaping
			// parameter: the callback is revoked when the binding
			// that installed it returns. Every call still succeeds
			// and the installing call still answers 0; only a later
			// invocation can tell.
			name: "escaping callback revoked when the installing call returns",
			gate: "TestC2cCallbackSurvivesTheInstallingCall",
			steps: []rewrite{{
				old: "func (lib *Handle) C2cxInstall(a *CallbackIntInt) (int, error) {\n\tif err := lib.check(); err != nil {",
				new: "func (lib *Handle) C2cxInstall(a *CallbackIntInt) (int, error) {\n\tdefer a.Close()\n\tif err := lib.check(); err != nil {",
			}},
		},
		{
			// A closed callback is admitted by the call it is
			// passed to. The two words are still a valid closure
			// value, so Swift stores it and the call answers
			// normally; what is lost is the named error.
			name: "closed callback admitted by a binding",
			gate: "TestC2cCallbackAfterCloseIsANamedError",
			steps: []rewrite{{
				old: "\tif c.closed || lib.gen == 0 || lib.gen != c.gen {\n\t\treturn ErrCallbackRevoked\n\t}",
				new: "\tif lib.gen == 0 || lib.gen != c.gen {\n\t\treturn ErrCallbackRevoked\n\t}",
				all: true,
			}},
		},
		{
			// Close marks the callback closed but never revokes the
			// registration, so an invocation that arrives from
			// Swift afterwards still reaches the Go func. This is
			// the revocation half of the reissue gate: the func
			// that must not run, runs.
			name: "Close marks the callback without revoking it",
			gate: "TestC2cReissuedSlotDoesNotDispatchToTheRevoked",
			steps: []rewrite{{
				old: "\tc.closed = true\n\tc.esc.Close()\n\treturn nil\n}",
				new: "\tc.closed = true\n\t_ = c.esc\n\treturn nil\n}",
				all: true,
			}},
		},
		{
			// The handle stops tracking what it issued, so Close
			// revokes nothing. Every other case still passes: a
			// caller that closes its own callbacks never notices.
			name: "handle does not record the callbacks it issued",
			gate: "TestC2cHandleCloseRevokesItsCallbacks",
			steps: []rewrite{{
				old: "\tlib.callbacks = append(lib.callbacks, c)\n\treturn c, nil",
				new: "\treturn c, nil",
				all: true,
			}},
		},
		{
			// Close leaves the callback marked but never gives up
			// this package's reference to the context, so the
			// context outlives the last reference the callee had.
			// Only the tracker sees it: every call still works.
			name: "Close does not release the context reference",
			gate: "TestC2cCallbackContextBalance",
			steps: []rewrite{{
				old: "\tc.closed = true\n\tc.esc.Close()\n\treturn nil\n}",
				new: "\tc.closed = true\n\tif c.gen == 0 {\n\t\tc.esc.Close()\n\t}\n\treturn nil\n}",
				all: true,
			}},
		},
		{
			// Two handles over one image resolve the same symbols,
			// so another handle's callback would call perfectly
			// well. Only the identity check separates them.
			name: "callback handle identity not checked",
			gate: "TestC2cCrossHandleCallbackRefused",
			steps: []rewrite{{
				old: "\tif c.lib != lib {\n\t\treturn swiftcall.ErrForeignHandle\n\t}",
				new: "\tif false {\n\t\treturn swiftcall.ErrForeignHandle\n\t}",
				all: true,
			}},
		},
		{
			// The generation the lent func checks is captured from
			// the wrong place, so a callback whose handle closed
			// still runs its Go func when Swift invokes it. The
			// foreign-thread gate is where that shows: it is the
			// case that invokes after a Close from a thread Go did
			// not create.
			name: "lent func does not check the handle generation",
			gate: "TestC2cForeignThreadAfterCloseIsRevoked",
			steps: []rewrite{
				{
					old: "\t\tif lib.gen == 0 || lib.gen != gen {\n\t\t\treturn 0\n\t\t}\n\t\treturn fn(v)",
					new: "\t\treturn fn(v)",
				},
				{
					old: "\tc.closed = true\n\tc.esc.Close()\n\treturn nil\n}",
					new: "\tc.closed = true\n\treturn nil\n}",
					all: true,
				},
			},
		},
	}

	runGateTeeth(t, mutations)
}

// TestC2cGenerationMutationTeeth is the tooth for the half of the reissue
// gate the generated package cannot express. A registry slot is reused, and
// what tells a live registration from the revoked predecessor that named the
// same slot is the generation stored beside it. That check lives in
// swiftclosure, not in generated code, so this tooth mutates a scratch copy
// of the swiftclosure package rather than the generated one.
//
// The copy is inside this module, so its imports resolve exactly as the
// original's do. It is a copy: nothing under swiftclosure/ is written.
func TestC2cGenerationMutationTeeth(t *testing.T) {
	const src = "escaping_darwin_arm64.go"
	cases := []struct{ name, gate, old, new string }{{
		name: "registry generation not checked",
		gate: "TestReissuedSlotAfterAnInterveningLendIsNotConfused",
		old:  "\t\tif s.gen == gen {\n\t\t\tfn, owner = s.fn, s.current\n\t\t}",
		new:  "\t\t_ = gen\n\t\tfn, owner = s.fn, s.current",
	}}

	// Null control. A mutation below is read as evidence only if the same
	// gate passes in an unmutated copy of the same package in the same
	// place.
	clean := copySwiftclosure(t)
	for _, c := range cases {
		ok, out := runPackageTest(t, clean, c.gate)
		if !ok || !strings.Contains(out, "--- PASS: "+c.gate) {
			t.Fatalf("null control RED: %s does not pass in an unmutated copy, so the mutation proves nothing:\n%s", c.gate, out)
		}
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := copySwiftclosure(t)
			path := filepath.Join(dir, src)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(data), c.old) {
				t.Fatalf("%s does not contain %q, so this mutation never applied and proves nothing", src, c.old)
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

// copySwiftclosure copies the swiftclosure package into a fresh directory
// under this package's testdata, which is inside the module and so resolves
// the same imports. Its testdata comes with it: the probes are built from
// paths relative to the package directory.
func copySwiftclosure(t *testing.T) string {
	t.Helper()
	if err := os.MkdirAll("testdata", 0o755); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp("testdata", "swiftclosurecopy")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	root := filepath.Join("..", "swiftclosure")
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

// runPackageTest runs one named test in a copied package and reports whether
// it passed, along with the output.
func runPackageTest(t *testing.T, dir, gate string) (bool, string) {
	t.Helper()
	cmd := exec.Command("go", "test", "-timeout=900s", "-count=1", "-v", "-run", gate, ".")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return err == nil, string(out)
}
