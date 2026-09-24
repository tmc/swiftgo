//go:build darwin && arm64 && swiftgenmutation

package swiftgen

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func testURLMethodOwnership(t *testing.T, original, genPath, genDir string, run func(string) ([]byte, error)) {
	t.Helper()
	write := func(path, s string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const lifetimeWork = "URL method lifetime work: orders=6 survivor_reads=6 cleanup=12"
	for _, arm := range []struct{ name, source, want, work string }{
		{"fixed", original, "PASS", lifetimeWork},
		{"null", original, "PASS", lifetimeWork},
	} {
		write(genPath, arm.source)
		out, err := run("TestURLMethodLifetime")
		if got := mutationChildOutcome(out, err, "TestURLMethodLifetime", arm.work); got != arm.want {
			t.Fatalf("lifetime %s: %s, want %s: %v\n%s", arm.name, got, arm.want, err, out)
		}
		t.Logf("method lifetime %s: %s", arm.name, arm.want)
	}
	// The matched compiler must confirm the complete sibling convention before
	// these symbol swaps earn semantic credit. All three return owned URL values.
	probe := `import Foundation
@inline(never) public func parent(_ u: URL) -> URL { u.deletingLastPathComponent() }
@inline(never) public func stem(_ u: URL) -> URL { u.deletingPathExtension() }
@inline(never) public func resolve(_ u: URL) -> URL { u.resolvingSymlinksInPath() }
`
	dir := filepath.Dir(genDir)
	probePath, irPath := filepath.Join(dir, "method-caller.swift"), filepath.Join(dir, "method-caller.ll")
	write(probePath, probe)
	if out, err := exec.Command("swiftc", "-Onone", "-emit-ir", probePath, "-o", irPath).CombinedOutput(); err != nil {
		t.Fatalf("method ABI probe: %v\n%s", err, out)
	}
	ir, err := os.ReadFile(irPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, symbol := range []string{"$s10Foundation3URLV25deletingLastPathComponentACyF", "$s10Foundation3URLV21deletingPathExtensionACyF", "$s10Foundation3URLV23resolvingSymlinksInPathACyF"} {
		decl := "declare swiftcc void @\"" + symbol + "\"(ptr noalias sret(%swift.opaque), ptr noalias swiftself)"
		if !strings.Contains(string(ir), decl) {
			t.Fatalf("unqualified method convention: missing %s", decl)
		}
	}
	alias := original
	for _, method := range []struct{ name, sibling string }{
		{"DeletingLastPathComponent", "DeletingPathExtension"},
		{"DeletingPathExtension", "DeletingLastPathComponent"},
		{"ResolvingSymlinksInPath", "DeletingPathExtension"},
	} {
		header := "func (v *URL) " + method.name + "() (*URL, error) {"
		mutated := mutateGenFunc(t, original, header, "Execute(v.lib.symURL"+method.name+",", "Execute(v.lib.symURL"+method.sibling+",")
		write(genPath, mutated)
		for _, check := range []struct{ name, work string }{
			{"TestURLValueChain", "URL method work: comparisons=8 cleanup=9"},
			{"TestURLMethodLifetime", lifetimeWork},
		} {
			out, err := run(check.name)
			if got := mutationChildOutcome(out, err, check.name, check.work); got != "SEMANTIC-FAIL" {
				t.Fatalf("sibling %s %s: %s: %v\n%s", method.name, check.name, got, err, out)
			}
		}
		t.Logf("method sibling %s: SEMANTIC-FAIL with full value and lifetime work", method.name)
		alias = mutateGenFunc(t, alias, header, "return &URL{lib: v.lib, gen: v.lib.gen, value: result}, nil", "return &URL{lib: v.lib, gen: v.lib.gen, value: v.value}, nil")
	}
	write(genPath, alias)
	out, runErr := run("TestURLMethodLifetime")
	const aliasWork = "URL method lifetime work: orders=6 survivor_reads=0 cleanup=12"
	if got := mutationChildOutcome(out, runErr, "TestURLMethodLifetime", aliasWork); got != "SEMANTIC-FAIL" {
		t.Fatalf("lifetime alias diagnostic: %s: %v\n%s", got, runErr, out)
	}
	t.Log("method lifetime alias: ordinary ownership diagnostic, not valid semantic kill")

	leak := mutateGenFunc(t, original, "func (v *URL) Close() error {", "err := v.value.Destroy()", "retainedMethodValues = append(retainedMethodValues, v.value); var err error") + "\nvar retainedMethodValues []*swiftruntime.ManagedValue\n"
	const balanceWork = "URL method release work: balanced_pairs=1728 held_results=1536 closed_results=1536"
	for _, arm := range []struct{ name, source, want string }{
		{"fixed", original, "PASS"}, {"omitted destroy", leak, "SEMANTIC-FAIL"}, {"null", original, "PASS"},
	} {
		write(genPath, arm.source)
		out, err := run("TestURLMethodReleaseBalance")
		if got := mutationChildOutcome(out, err, "TestURLMethodReleaseBalance", balanceWork); got != arm.want {
			t.Fatalf("release %s: %s, want %s: %v\n%s", arm.name, got, arm.want, err, out)
		}
		t.Logf("method release %s: %s", arm.name, arm.want)
	}
	child := filepath.Join(genDir, "urlchain_test.go")
	write(child, urlChainChildTest+mutateGenSpan(t, urlMethodOwnershipChild, "for i := 0; i < balancedCycles; i++ {", "for i := 0; i < 0; i++ {"))
	out, err = run("TestURLMethodReleaseBalance")
	if got := mutationChildOutcome(out, err, "TestURLMethodReleaseBalance", balanceWork); got != "UNSCREENED" {
		t.Fatalf("skipped balance work: %s: %v\n%s", got, err, out)
	}
	t.Log("method release skipped work: UNSCREENED")
	write(child, urlChainChildTest+urlMethodOwnershipChild)
	write(genPath, original)
}

const urlMethodOwnershipChild = `
var urlOwnedMethods = []struct {
 name string
 input func(string, string) string
 get func(*URL) (*URL, error)
 want, receiver int
}{
 {"DeletingLastPathComponent", func(base, link string) string { return base + "/a/b/c.txt" }, (*URL).DeletingLastPathComponent, 0, 8},
 {"DeletingPathExtension", func(base, link string) string { return base + "/a/b/c.txt" }, (*URL).DeletingPathExtension, 1, 8},
 {"ResolvingSymlinksInPath", func(base, link string) string { return link }, (*URL).ResolvingSymlinksInPath, 4, 9},
}

// TestURLMethodLifetime reads the survivor after closing each side of
// a receiver/result pair. An invalid ownership control is diagnosed before
// it can pass destroyed storage to Swift.
func TestURLMethodLifetime(t *testing.T) {
	requireImage(t)
	data, err := os.ReadFile("urlchain.json")
	if err != nil {
		t.Fatal(err)
	}
	var w struct {
		Base string
		Link string
		Want []string
	}
	if err := json.Unmarshal(data, &w); err != nil {
		t.Fatal(err)
	}
	if len(w.Want) != 10 {
		t.Fatalf("oracle observations = %d, want 10", len(w.Want))
	}
	orders, reads, closed := 0, 0, 0
	for _, operation := range urlOwnedMethods {
		for _, receiverFirst := range []bool{true, false} {
			u, err := lib.NewURLWithFileURLWithPath(operation.input(w.Base, w.Link))
			if err != nil {
				t.Fatal(err)
			}
			a, err := operation.get(u)
			if err != nil {
				t.Fatal(err)
			}
			// Save pointers while both wrappers are live. Close clears value.
			up, ap := u.value.Pointer(), a.value.Pointer()
			if up == nil || ap == nil {
				t.Fatal("construction returned empty storage")
			}
			if up == ap {
				t.Errorf("ownership mismatch: receiver and result alias")
			}
			first, survivor := u, a
			if !receiverFirst {
				first, survivor = a, u
			}
			if err := first.Close(); err != nil {
				t.Fatal(err)
			}
			closed++
			orders++
			if survivor.value == nil || survivor.value.Pointer() == nil {
				t.Errorf("semantic mismatch: receiverFirst=%v closing one wrapper invalidated its survivor", receiverFirst)
			} else {
				got, err := survivor.Path()
				if err != nil {
					t.Fatal(err)
				}
				reads++
				want := w.Want[operation.receiver]
				if receiverFirst {
					want = w.Want[operation.want]
				}
				if got != want {
					t.Errorf("semantic mismatch: receiverFirst=%v survivor = %q, swift oracle printed %q", receiverFirst, got, want)
				}
			}
			if err := survivor.Close(); err != nil {
				t.Fatal(err)
			}
			closed++
		}
	}
	t.Logf("URL method lifetime work: orders=%d survivor_reads=%d cleanup=%d", orders, reads, closed)
}

// TestURLMethodReleaseBalance measures the native malloc-zone signal
// from holding returned URLs after receiver Close, then releasing them.
func TestURLMethodReleaseBalance(t *testing.T) {
	requireImage(t)
	data, err := os.ReadFile("urlchain.json")
	if err != nil {
		t.Fatal(err)
	}
	var w struct {
		Base string
		Link string
		Want []string
	}
	if err := json.Unmarshal(data, &w); err != nil {
		t.Fatal(err)
	}
	if len(w.Want) != 10 {
		t.Fatal("missing oracle observations")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	blocks := func() int { t.Helper(); n, err := swiftgen.LiveBlocks(); must(err); return n }
	balancedPairs, heldResults, closedResults := 0, 0, 0
	for _, operation := range urlOwnedMethods {
		pair := func() (*URL, *URL) {
			t.Helper()
			u, err := lib.NewURLWithFileURLWithPath(operation.input(w.Base, w.Link))
			must(err)
			a, err := operation.get(u)
			must(err)
			return u, a
		}
		read := func(a *URL) {
			t.Helper()
			got, err := a.Path()
			must(err)
			if got != w.Want[operation.want] {
				t.Errorf("semantic mismatch: survivor = %q, want %q", got, w.Want[operation.want])
			}
		}
		for i := 0; i < 32; i++ {
			u, a := pair()
			must(u.Close())
			read(a)
			must(a.Close())
		}
		// The balanced and recovered phases are judged on the floor over
		// eight windows of n/8 pairs, not on one window against a slack.
		// Measured 2026-09-11: closing every held result left 102 native
		// blocks at n=256 and 102 again at n=1024, and the residue moved
		// between operations and phases across runs. A per-call leak
		// cannot do that; one-time growth landing in whichever window it
		// falls in can, and a leak is paid for in every window while
		// that growth is in a few.
		const n = 512
		failed := t.Failed()
		balancedFloor, balancedWindows := swiftgen.Footprint(t, n, func(balancedCycles int) {
			for i := 0; i < balancedCycles; i++ {
				u, a := pair()
				must(u.Close())
				read(a)
				must(a.Close())
				balancedPairs++
			}
		})
		held := make([]*URL, 0, n)
		leakBefore := blocks()
		for i := 0; i < n; i++ {
			u, a := pair()
			must(u.Close())
			read(a)
			held = append(held, a)
			heldResults++
		}
		leaked := blocks()
		if leaked-leakBefore < n {
			t.Errorf("semantic mismatch: holding %d results moved native blocks by only %d; observer lacks required reach", n, leaked-leakBefore)
		}
		for _, a := range held {
			must(a.Close())
			closedResults++
		}
		// Recovery is a cycle too: hold a window of results past their
		// receivers' Close, then close them. Its floor is zero.
		recoveredFloor, recoveredWindows := swiftgen.Footprint(t, n, func(cycles int) {
			held := make([]*URL, 0, cycles)
			for i := 0; i < cycles; i++ {
				u, a := pair()
				must(u.Close())
				read(a)
				held = append(held, a)
			}
			for _, a := range held {
				must(a.Close())
			}
		})
		// Footprint reports in its own words; the release arms score a
		// caught mutant by this marker.
		if !failed && t.Failed() {
			t.Errorf("semantic mismatch: %s footprint balanced_floor=%d recovered_floor=%d", operation.name, balancedFloor, recoveredFloor)
		}
		t.Logf("%s native blocks: balanced_floor=%d balanced_windows=%v held=%d recovered_floor=%d recovered_windows=%v", operation.name, balancedFloor, balancedWindows, leaked-leakBefore, recoveredFloor, recoveredWindows)
	}
	t.Logf("URL method release work: balanced_pairs=%d held_results=%d closed_results=%d", balancedPairs, heldResults, closedResults)
}
`
