//go:build darwin

package swiftgen

// The tree-mutation harness's shared parts live here, untagged, and so does the
// null control's own gate.
//
// They were in the tagged file with the teeth that use them. Moving them means
// the control that EVERY tree tooth rests on is checked by the ordinary go test
// rather than only under -tags swiftgenmutation, which is where a check this
// load-bearing belongs: the tagged suite is not built by the ordinary command,
// so a control that broke there would go unnoticed until someone ran the tag.

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/treecopy"
)

// controlGatesAreGreen is the null control: every gate a mutation below will
// require to go red must be green, and must have RUN, in the unmutated copy.
//
// It checks the gates rather than the package, and the difference is not a
// refinement -- it is the whole point. The control used to run the package whole
// on the rationale that a null control needs everything, which is wrong in both
// directions. It is too broad: a red anywhere in the package disarms every tooth
// in it, so eight teeth across three runners went unexercised on both rows
// because internal/coreaidelegates was knowingly red for a reason no tooth here
// touches, and any unrelated red from any slice would have done the same. And it
// is too weak, because passing the whole package never established that the
// specific gate about to be mutated ran at all.
//
// The "did it run" half is the check runRemoteTreeMutationTeeth already had and
// this one lacked. Without it a gate name that matches nothing -- a typo, or a
// test since renamed -- yields a green control that ran nothing, and every
// mutation afterwards is measured against a gate that was never there. A control
// that cannot fail is not a control.
func controlGatesAreGreen(t *testing.T, control, pkg string, mutations []treeMutation) error {
	t.Helper()
	seen := make(map[string]bool)
	var gates []string
	for _, m := range mutations {
		if m.gate == "" {
			return fmt.Errorf("a mutation in %s names no gate, so nothing states what it must break", pkg)
		}
		if !seen[m.gate] {
			seen[m.gate] = true
			gates = append(gates, m.gate)
		}
	}
	if len(gates) == 0 {
		return fmt.Errorf("no mutation names a gate in %s, so this control would check nothing", pkg)
	}
	for _, gate := range gates {
		out, ok := runTreeGate(t, control, pkg, "^"+gate+"$")
		// Asked in this order deliberately: a copy that did not build
		// also does not pass, and reporting that as "does not pass"
		// sends the reader looking for a broken gate instead of a
		// broken build.
		if treeGateNeverRan(out, gate) {
			return fmt.Errorf("%s never ran in an unmutated copy of %s, so nothing here is a "+
				"statement about the gate: it did not build, was excluded, or does not exist, "+
				"and every mutation below would be measured against a gate that was not there:\n%s",
				gate, pkg, out)
		}
		if !ok {
			return fmt.Errorf("%s does not pass in an unmutated copy of %s, so no mutation "+
				"requiring it to go red proves anything:\n%s", gate, pkg, out)
		}
		t.Logf("null control GREEN: %s ran and passed in %s", gate, pkg)
	}
	return nil
}

// runTreeGate runs one package's tests in a copy of the tree. An empty gate runs
// the whole package; the null control does NOT want that, see
// [controlGatesAreGreen].
func runTreeGate(t *testing.T, dir, pkg, gate string) (string, bool) {
	t.Helper()
	// -timeout=90m, not the 600s default: an empty gate runs the whole
	// package in the copied tree, and the parent's own -timeout does not
	// reach a child. namedGoTestCommand chose the same budget.
	args := []string{"test", "-count=1", "-timeout=90m", "-v"}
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

// copyRepoTree copies the working tree into a temporary directory and returns
// it.
//
// It used to shell out to tar with --exclude ./.git, which is the shape
// internal/treecopy exists to replace: tar has no vocabulary for the other
// volatile regions and no tolerance for an entry that disappears between
// readdir and open. It exits non-zero and every tooth resting on this copier
// fails for a reason that has nothing to do with the mutation it was
// measuring. The regions are real -- a concurrent `go test ./...` creates and
// deletes throwaway packages under swiftgen/testdata, and .claude/worktrees
// holds a half-finished copy of every generated package per concurrent agent.
//
// treecopy.KeepTestdata rather than the module-root rule: six of the teeth
// below run `go test ./swiftgen/` in the copy, and that package's //go:embed
// directives name files under its testdata, so a copy that pruned testdata
// wholesale would not build.
func copyRepoTree(t *testing.T, root string) string {
	t.Helper()
	dir := t.TempDir()
	res, err := treecopy.Copier{Prune: treecopy.KeepTestdata}.Copy(root, dir)
	if err != nil {
		t.Fatalf("copy tree: %v", err)
	}
	if len(res.Vanished) > 0 {
		t.Logf("copyRepoTree skipped %d entry(s) that disappeared mid-copy: %v",
			len(res.Vanished), res.Vanished)
	}
	return dir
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
