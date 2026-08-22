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

	"github.com/tmc/swiftgo/internal/fixture"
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
		fixture.SkipOrFail(t, "swiftc not installed")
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

	// The accounting is compared element-wise, and the identity expected to
	// arrive is the one the refusal named rather than one spelled here: what
	// the clause was holding out is exactly what deleting it must let in.
	//
	// A count would not carry that. len(after) == len(before)+1 is satisfied
	// by any change that gains one identity and loses another, and identities
	// are derived (declIdentity at swiftgen.go:2241), so a change in how one
	// is spelled moves every one of them at once while the total is preserved.
	// That is the shape this comparison exists to see.
	want := identityOf(before.Refused, "recent")
	if want == "" {
		t.Fatal("recent's refusal carries no identity, so there is nothing to require the deletion to gain")
	}
	gained, lost := identityDiff(acceptedIdentities(before), acceptedIdentities(after))
	if len(lost) != 0 {
		t.Errorf("deleting recent's clause LOST %v; only recent may move", lost)
	}
	if !equalStrings(gained, []string{want}) {
		t.Errorf("deleting recent's clause gained %v, want exactly [%s]", gained, want)
	}
}

// identityOf returns the identity the accounting recorded for the refused
// declaration named name, or "" when it is not refused.
func identityOf(refused []struct {
	Index    int    `json:"index"`
	Identity string `json:"identity"`
	Name     string `json:"name"`
	Reason   string `json:"reason"`
}, name string) string {
	for _, r := range refused {
		if r.Name == name {
			return r.Identity
		}
	}
	return ""
}

// identityDiff reports the identities in after and not before, and in before
// and not after. Both inputs are sorted; both outputs are.
func identityDiff(before, after []string) (gained, lost []string) {
	in := func(set []string, s string) bool {
		for _, x := range set {
			if x == s {
				return true
			}
		}
		return false
	}
	for _, a := range after {
		if !in(before, a) {
			gained = append(gained, a)
		}
	}
	for _, b := range before {
		if !in(after, b) {
			lost = append(lost, b)
		}
	}
	return gained, lost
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

// extensionAvailabilitySource is the defect F0 recorded and F1 fixed: a
// framework states a whole block's availability once, on the extension header,
// and the members inside it write no clause of their own. CoreAI's
// deviceArchitectureName is exactly this shape.
//
// The second extension is the control. It carries no clause, so its member is
// available at every target — which is what the buggy parser reported for both,
// and what a "fix" that simply refused every extension member would break.
const extensionAvailabilitySource = `
public struct Host { public init() {} }

@available(macOS 26.0, *)
extension Host {
  public static var gatedByTheHeader: Swift.Int { return 7 }
}

extension Host {
  public static var ungated: Swift.Int { return 9 }
}
`

func buildExtensionAvailabilityFixture(t *testing.T) (iface, lib string) {
	t.Helper()
	if _, err := exec.LookPath("swiftc"); err != nil {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "availfixture.swift")
	if err := os.WriteFile(src, []byte(extensionAvailabilitySource), 0o644); err != nil {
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

// TestF1ExtensionHeaderAvailabilityGatesItsMembers is the gate over F0's first
// recorded defect.
//
// Before F1 the header's clause reached nothing: both members below were bound
// at every target, so a generated binding could carry no version gate its own
// declaration states. The control in the same block is what keeps the fix from
// being a blanket refusal — the ungated member must stay bound at the low
// target, and only the one under the header may move.
func TestF1ExtensionHeaderAvailabilityGatesItsMembers(t *testing.T) {
	iface, lib := buildExtensionAvailabilityFixture(t)

	// The header's clause is written on the extension and nowhere else, so
	// a member read without it looks unrestricted. Read the file to be sure
	// the shape under test is the shape swiftc printed.
	raw, err := os.ReadFile(iface)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, "@available(macOS 26.0, *)") {
		t.Fatalf("swiftc did not print the header clause, so this test measures nothing:\n%s", text)
	}
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "gatedByTheHeader") && strings.Contains(line, "@available") {
			t.Fatalf("swiftc repeated the clause on the member line %q, so the header is no longer the only place it is stated", line)
		}
	}

	low := generateAt(t, iface, lib, "15.0")
	if got, want := acceptedIdentities(low), []string{"availfixture.ext:Host.ungated.getter"}; !equalStrings(got, want) {
		t.Errorf("at macOS 15.0 accepted %v, want %v", got, want)
	}
	if got, want := refusalFor(low, "gatedByTheHeader"),
		"unavailable: introduced in macOS 26.0; the target is macOS 15.0"; got != want {
		t.Errorf("gatedByTheHeader refused with %q, want %q", got, want)
	}

	high := generateAt(t, iface, lib, "26.0")
	if got, want := acceptedIdentities(high), []string{
		"availfixture.ext:Host.gatedByTheHeader.getter",
		"availfixture.ext:Host.ungated.getter",
	}; !equalStrings(got, want) {
		t.Errorf("at macOS 26.0 accepted %v, want %v", got, want)
	}
}

// acceptedIdentities is acceptedNames without the truncation at the first
// colon: an extension member's identity carries one, and truncating it leaves
// every member of every extension spelled "availfixture.ext".
func acceptedIdentities(c conformance) []string {
	var out []string
	for _, a := range c.Accepted {
		out = append(out, a.Identity)
	}
	sort.Strings(out)
	return out
}
