//go:build darwin && swiftgenmutation

package swiftgen

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestT2aExistentialMutationTeeth is T2a's gate over the generated existential
// bindings.
//
// Every mutation here is silent in the differential's terms: the call still
// returns the right number. Two of them are ownership mistakes the count gate
// is the only witness to, and the third is the one indirection the
// specification's section 3.2 is about. A tooth that only required "the
// differential failed" would credit a build error, so the runner these use
// rejects one, and requires a named generated test to have run.
func TestT2aExistentialMutationTeeth(t *testing.T) {
	runMutationTeeth(t, []mutation{
		{
			// The container arrives from Swift at +1 and the caller
			// owes exactly one destroy. Dropping it changes no
			// value any call returns: every number in the package
			// is still right, and only T2axTracker's deinit count
			// is different. This is the leak half of the slice's
			// real risk.
			name: "the container's destroy dropped",
			old: `func (v *T2axValueExistential) Close() error {
	if v == nil || v.lib == nil || v.value == nil {
		return nil
	}
	err := v.value.Destroy()`,
			new: `func (v *T2axValueExistential) Close() error {
	if v == nil || v.lib == nil || v.value == nil {
		return nil
	}
	var err error`,
		},
		{
			// A copy and a take differ in exactly one thing: a copy
			// leaves the source owning its value and a take does
			// not. Both answer every call correctly. Confusing them
			// is one owner too few, which the ledger sees as the
			// deinit arriving one destroy early.
			name: "a copy that is a take",
			old: `func (v *T2axValueExistential) Copy() (*T2axValueExistential, error) {
	if err := v.check(nil); err != nil {
		return nil, err
	}
	dup, err := v.value.Copy()`,
			new: `func (v *T2axValueExistential) Copy() (*T2axValueExistential, error) {
	if err := v.check(nil); err != nil {
		return nil, err
	}
	dup, err := v.value.Take()`,
		},
		{
			// An "any P" parameter is the address of the container,
			// not the container's first word and not an address one
			// word into it. Displacing it makes the callee read the
			// second word as the payload and the witness table word
			// as the metadata.
			name: "the container's argument address displaced by one word",
			old:  "\targs = append(args, swiftcall.Int(a.pointer()))\n\tresult, err := planT2axCall.Execute(lib.symT2axCall",
			new:  "\targs = append(args, swiftcall.Int(a.pointer()+8))\n\tresult, err := planT2axCall.Execute(lib.symT2axCall",
		},
	})
}

// TestT2aResidencyMutationTeeth is the gate over the decision this slice
// exists to get right, and it cannot be run against the generated package: the
// residency decision lives in swiftexistential and swiftruntime, which the
// generated code calls rather than contains.
//
// So each case mutates a copy of the whole tree — a tar copy, never a checkout,
// so nothing beside the mutation is touched — and runs the swiftexistential
// gates in that copy. The null control runs first: an unmutated copy must be
// green, or a red mutated one says nothing.
func TestT2aResidencyMutationTeeth(t *testing.T) {
	runTreeMutationTeeth(t, "./swiftexistential/", []treeMutation{
		{
			// The whole slice in one line. T2axWeak is sixteen bytes
			// and boxed; T2axInline is sixteen bytes and inline. A
			// size rule sorts the first one wrong, and the mistake
			// returns the box address as the payload — a plausible
			// integer, no fault.
			name: "residency decided by size instead of the value witness flag",
			file: "swiftruntime/swiftruntime.go",
			gate: "TestT2aBothResidencies",
			old:  "\t\tInline:           vwt.Flags&isNonInline == 0,",
			new:  "\t\tInline:           vwt.Size <= 24,",
		},
		{
			// The skipped destroy, at the level the destroy actually
			// happens. Discard releases the buffer without running
			// the witness, which is exactly a leak and not a crash.
			name: "the existential destroy skipped",
			file: "swiftexistential/swiftexistential.go",
			gate: "TestT2aOwnershipLedger",
			old:  "\terr := v.mv.Destroy()\n\tv.mv = nil",
			new:  "\tv.mv.Discard()\n\tvar err error\n\tv.mv = nil",
		},
		{
			// The doubled destroy. A take that leaves the source
			// naming the value gives two containers one obligation,
			// and destroying both releases the payload twice.
			name: "a take that leaves the source owning the value",
			file: "swiftexistential/swiftexistential.go",
			gate: "TestT2aOwnershipLedger",
			old:  "\tv.mv.Discard()\n\tv.mv = nil\n\treturn dst, nil",
			new:  "\treturn dst, nil",
		},
	})
}

// A treeMutation rewrites one span of one file of a copy of this repository.
type treeMutation struct {
	// name is the case's name in the mutation manifest.
	name string
	// file is the path, relative to the repository root, that is rewritten.
	file string
	// gate is the test that must go red. It must have run: a copy that
	// failed to build is a build error, not a caught mutation.
	gate string
	// old and new are the exact text rewritten on disk.
	old, new string
}

// runTreeMutationTeeth copies the repository, applies each mutation to the
// copy, and requires the named gate to fail there.
//
// The copy is a tar copy of the working tree with .git left out, so the
// mutation cannot reach the tree being shipped and no checkout is involved.
// The null control runs first and must be green.
func runTreeMutationTeeth(t *testing.T, pkg string, mutations []treeMutation) {
	t.Helper()
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := exec.LookPath("swiftc"); err != nil {
		t.Fatalf("swiftc is not installed, so the gates below would skip and a skip is not evidence")
	}

	control := copyRepoTree(t, root)
	out, ok := runTreeGate(t, control, pkg, "")
	if !ok {
		t.Fatalf("null control RED: an unmutated copy of the tree does not pass %s, "+
			"so no mutation below proves anything:\n%s", pkg, out)
	}
	for _, m := range mutations {
		t.Run(m.name, func(t *testing.T) {
			dir := copyRepoTree(t, root)
			path := filepath.Join(dir, filepath.FromSlash(m.file))
			src, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(src), m.old) {
				t.Fatalf("%s does not contain %q, so this mutation never applied and proves nothing", m.file, m.old)
			}
			mutated := strings.Replace(string(src), m.old, m.new, 1)
			if err := os.WriteFile(path, []byte(mutated), 0o644); err != nil {
				t.Fatal(err)
			}
			// Read the artifact back before believing anything: a
			// rewrite that never landed makes an untested decision
			// look tested.
			check, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(check), m.new) {
				t.Fatalf("mutation %q is not in the file on disk", m.new)
			}
			out, ok := runTreeGate(t, dir, pkg, m.gate)
			if ok {
				t.Fatalf("%s still passed against the mutated tree, so it has no teeth:\n%s", m.gate, out)
			}
			if treeGateNeverRan(out, m.gate) {
				t.Fatalf("the mutated tree failed before %s ran, so this is a build error "+
					"rather than a caught mutation:\n%s", m.gate, out)
			}
			if strings.Contains(out, "--- FAIL: "+m.gate) {
				t.Log("caught by an assertion")
			} else {
				t.Log("caught by a fault during the gate, not by an assertion")
			}
		})
	}
}

// copyRepoTree tar-copies the working tree, without .git, into a temporary
// directory and returns it.
func copyRepoTree(t *testing.T, root string) string {
	t.Helper()
	dir := t.TempDir()
	cmd := exec.Command("sh", "-c", "tar -cf - --exclude ./.git . | (cd "+shellQuote(dir)+" && tar -xf -)")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("copy tree: %v\n%s", err, out)
	}
	return dir
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// runTreeGate runs one package's tests in a copy of the tree. An empty gate
// runs the whole package, which is what the null control needs.
func runTreeGate(t *testing.T, dir, pkg, gate string) (string, bool) {
	t.Helper()
	args := []string{"test", "-count=1", "-v"}
	if gate != "" {
		args = append(args, "-run", gate)
	}
	args = append(args, pkg)
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return string(out), err == nil
}

// treeGateNeverRan reports whether the run never reached the gate: a build
// failure, a vet failure, or a package whose constraints excluded it. Each of
// those exits non-zero, so a tooth that credited any non-zero exit would credit
// them too.
func treeGateNeverRan(out, gate string) bool {
	for _, marker := range []string{"[build failed]", "[setup failed]", "build constraints exclude", "typecheck"} {
		if strings.Contains(out, marker) {
			return true
		}
	}
	if strings.Contains(out, "--- SKIP: "+gate) {
		return true
	}
	return !strings.Contains(out, "=== RUN   "+gate)
}
