//go:build darwin

package swiftgen

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/swiftinterface"
)

// availabilitySource declares one function per availability outcome. It is
// compiled by swiftc so that the clauses under test are the ones swiftc prints
// rather than the ones this test would like it to print.
const availabilitySource = `
@available(macOS 26.0, *)
public func recent(_ x: Swift.Int) -> Swift.Int { return x + 1 }

public func always(_ x: Swift.Int) -> Swift.Int { return x + 2 }

@available(macOS, unavailable)
public func never(_ x: Swift.Int) -> Swift.Int { return x + 3 }
`

// buildAvailabilityFixture compiles availabilitySource as a resilient module
// and returns the interface path and the library path.
func buildAvailabilityFixture(t *testing.T) (iface, lib string) {
	t.Helper()
	if _, err := exec.LookPath("swiftc"); err != nil {
		t.Skip("swiftc not installed")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "availfixture.swift")
	if err := os.WriteFile(src, []byte(availabilitySource), 0o644); err != nil {
		t.Fatal(err)
	}
	iface = filepath.Join(dir, "availfixture.swiftinterface")
	lib = filepath.Join(dir, "libavailfixture.dylib")
	cmd := exec.Command("swiftc",
		"-language-mode", "5",
		"-emit-library", "-enable-library-evolution",
		"-module-name", "availfixture",
		"-emit-module", "-emit-module-path", filepath.Join(dir, "availfixture.swiftmodule"),
		"-emit-module-interface", "-emit-module-interface-path", iface,
		"-o", lib, src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("swiftc: %v\n%s", err, out)
	}
	return iface, lib
}

// conformance is the accounting swiftgo publishes for one module. It is read
// back from the generated file rather than from the Result in memory, because
// the accounting that matters is the one a reader can check.
type conformance struct {
	Module   string `json:"module"`
	Total    int    `json:"total"`
	Accepted []struct {
		Index    int    `json:"index"`
		Identity string `json:"identity"`
	} `json:"accepted"`
	Refused []struct {
		Index    int    `json:"index"`
		Identity string `json:"identity"`
		Name     string `json:"name"`
		Reason   string `json:"reason"`
	} `json:"refused"`
}

// generateAt generates against the interface at the given macOS target and
// returns the accounting, read back from the file on disk.
func generateAt(t *testing.T, iface, lib, target string) conformance {
	t.Helper()
	parsed, err := swiftinterface.ParseModuleFile(iface, "availfixture")
	if err != nil {
		t.Fatal(err)
	}
	for i := range parsed.Decls {
		parsed.Decls[i].Module = "availfixture"
		swiftinterface.Classify(&parsed.Decls[i], 0)
	}
	probe, err := ProbeImage(lib)
	if err != nil {
		t.Fatal(err)
	}
	g := Generator{
		Module:       "availfixture",
		Library:      lib,
		Header:       parsed.Header,
		MinimumMacOS: target,
		Decls:        parsed.Decls,
		Probe:        probe,
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("Generate at macOS %s: %v", target, err)
	}
	path := filepath.Join(t.TempDir(), "conformance.json")
	if err := os.WriteFile(path, res.Files["conformance.json"], 0o644); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var c conformance
	if err := json.Unmarshal(data, &c); err != nil {
		t.Fatalf("read back %s: %v", path, err)
	}
	if len(c.Accepted)+len(c.Refused) != c.Total {
		t.Fatalf("accounting at macOS %s: %d accepted + %d refused != %d total",
			target, len(c.Accepted), len(c.Refused), c.Total)
	}
	seen := map[int]bool{}
	for _, a := range c.Accepted {
		seen[a.Index] = true
	}
	for _, r := range c.Refused {
		if seen[r.Index] {
			t.Fatalf("index %d is both accepted and refused", r.Index)
		}
		seen[r.Index] = true
	}
	if len(seen) != c.Total {
		t.Fatalf("%d distinct indices for %d declarations", len(seen), c.Total)
	}
	return c
}

func acceptedNames(c conformance) []string {
	var out []string
	for _, a := range c.Accepted {
		if i := strings.Index(a.Identity, ":"); i != -1 {
			out = append(out, a.Identity[:i])
		} else {
			out = append(out, a.Identity)
		}
	}
	sort.Strings(out)
	return out
}

func refusalFor(c conformance, name string) string {
	for _, r := range c.Refused {
		if r.Name == name {
			return r.Reason
		}
	}
	return ""
}

// TestAvailabilityDecidesEligibility is the gate: the same interface, read at
// two targets, accepts different declarations, and the one that moved names
// the version it needs and the target it was measured against.
func TestAvailabilityDecidesEligibility(t *testing.T) {
	iface, lib := buildAvailabilityFixture(t)

	atTarget := generateAt(t, iface, lib, "26.0")
	if got, want := acceptedNames(atTarget), []string{"availfixture..always", "availfixture..recent"}; !equalStrings(got, want) {
		t.Errorf("at macOS 26.0 accepted %v, want %v", got, want)
	}
	if got := refusalFor(atTarget, "never"); got != "unavailable: unavailable on macOS" {
		t.Errorf("never refused with %q", got)
	}

	// A declaration unavailable on macOS is refused at every target, and a
	// declaration introduced at the target is eligible at it: neither is
	// what this milestone changes.
	earlier := generateAt(t, iface, lib, "15.0")
	if got, want := acceptedNames(earlier), []string{"availfixture..always"}; !equalStrings(got, want) {
		t.Errorf("at macOS 15.0 accepted %v, want %v", got, want)
	}
	const wantReason = "unavailable: introduced in macOS 26.0; the target is macOS 15.0"
	if got := refusalFor(earlier, "recent"); got != wantReason {
		t.Errorf("recent refused with %q, want %q", got, wantReason)
	}

	// The tooth: moving the target across the introduced version must move
	// the accounting. Equal counts here would mean the target was read and
	// then ignored.
	if len(atTarget.Accepted) == len(earlier.Accepted) {
		t.Fatalf("the same %d declarations were accepted at both targets", len(atTarget.Accepted))
	}
}

// TestDeletingAnAvailabilityClauseGoesRed is the second tooth. Removing the
// clause from the interface on disk must make the pinned refusal disappear:
// if it survived, the refusal above would be resting on something other than
// the clause it names.
func TestDeletingAnAvailabilityClauseGoesRed(t *testing.T) {
	iface, lib := buildAvailabilityFixture(t)

	before := generateAt(t, iface, lib, "15.0")
	if refusalFor(before, "recent") == "" {
		t.Fatal("recent is not refused at macOS 15.0, so deleting its clause proves nothing")
	}

	original, err := os.ReadFile(iface)
	if err != nil {
		t.Fatal(err)
	}
	mutated := strings.Replace(string(original), "@available(macOS 26.0, *)\n", "", 1)
	if mutated == string(original) {
		t.Fatal("the clause is not in the interface; this mutation never applied")
	}
	if err := os.WriteFile(iface, []byte(mutated), 0o644); err != nil {
		t.Fatal(err)
	}

	after := generateAt(t, iface, lib, "15.0")
	if got := refusalFor(after, "recent"); got != "" {
		t.Errorf("recent is still refused with %q after its clause was deleted", got)
	}
	if len(after.Accepted) != len(before.Accepted)+1 {
		t.Errorf("accepted %d before and %d after deleting the clause", len(before.Accepted), len(after.Accepted))
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
