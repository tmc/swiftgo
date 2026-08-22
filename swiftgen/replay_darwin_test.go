//go:build darwin

package swiftgen

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/tmc/swiftgo/internal/fixture"
	"github.com/tmc/swiftgo/swiftinterface"
)

// generateFromInterface parses the interface at path the way the fixture is
// parsed in TestMain, runs the generator over its declarations with the
// fixture's real symbol probe, and returns the conformance read back from the
// generated file on disk.
func generateFromInterface(t *testing.T, iface string) Conformance {
	t.Helper()
	parsed, err := swiftinterface.ParseModuleFile(iface, "swiftfixture")
	if err != nil {
		t.Fatal(err)
	}
	decls := parsed.Decls
	for i := range decls {
		decls[i].Module = "swiftfixture"
		swiftinterface.Classify(&decls[i], 0)
	}
	g := Generator{
		Module:       "swiftfixture",
		Library:      fixtureLib,
		Header:       parsed.Header,
		MinimumMacOS: "26.0",
		Decls:        decls,
		Probe:        fixtureProbe,
	}
	res, err := g.Generate()
	if err != nil {
		t.Fatalf("Generate from %s: %v", iface, err)
	}
	path := filepath.Join(t.TempDir(), "conformance.json")
	if err := os.WriteFile(path, res.Files["conformance.json"], 0o644); err != nil {
		t.Fatal(err)
	}
	return readConformanceFromDisk(t, path)
}

// TestC6ReplayFromRecordedInputs is the compatibility C6 replay gate: the
// complete fixture generation matrix reproduces from the recorded inputs, and
// the reproduction is byte-stable across two fresh runs.
func TestC6ReplayFromRecordedInputs(t *testing.T) {
	if fixtureLib == "" {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	// Two fresh generations from the recorded inputs must be byte-identical
	// before either is compared to the recorded expectation. A generator
	// that shuffled its output would pass a single comparison by luck.
	_, outDir1 := generate(t)
	_, outDir2 := generate(t)
	first, err := os.ReadFile(filepath.Join(outDir1, "conformance.json"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := os.ReadFile(filepath.Join(outDir2, "conformance.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Fatal("two fresh generations from the same recorded inputs are not byte-identical")
	}

	// The reproduction must match the recorded expectation read back from
	// disk. This is the same gate B0 froze; C6 replays it as the recorded
	// matrix rather than as a one-off census.
	ledger := readLedgerFromDisk(t)
	conformance := readConformanceFromDisk(t, filepath.Join(outDir1, "conformance.json"))
	if err := ledger.Check(conformance); err != nil {
		t.Fatalf("replay from recorded inputs diverged from the recorded expectation: %v", err)
	}
}

// TestC6ReplayMutationTeeth is the compatibility C6 tooth. A denominator
// change must require a reviewed parser or input change, not an adjusted
// expected number. The two mutations alter a recorded input and a recorded
// expectation in separate tests; replay must fail on both.
func TestC6ReplayMutationTeeth(t *testing.T) {
	if fixtureLib == "" {
		fixture.SkipOrFail(t, "swiftc not installed")
	}
	_, outDir := generate(t)
	ledger := readLedgerFromDisk(t)
	conformance := readConformanceFromDisk(t, filepath.Join(outDir, "conformance.json"))
	if err := ledger.Check(conformance); err != nil {
		t.Fatalf("baseline replay is already red: %v", err)
	}

	t.Run("altered recorded input", func(t *testing.T) {
		// Delete the declaration for swiftfixture.add from a scratch copy of
		// the interface the parser reads. The declaration is recorded in the
		// frozen ledger as accepted, so losing it must make the replay fail
		// on the denominator before any expectation is touched.
		original, err := os.ReadFile(fixtureIface)
		if err != nil {
			t.Fatal(err)
		}
		// The interface spelling varies by swiftc version (Swift.Int versus
		// Swift::Int), so the line is located by what it declares rather than
		// by an exact text.
		var declLine string
		for _, line := range strings.Split(string(original), "\n") {
			if strings.Contains(line, "func add(") {
				declLine = line
				break
			}
		}
		if declLine == "" {
			t.Fatalf("no func add line in the interface, so this mutation never applied and proves nothing")
		}
		mutated := strings.Replace(string(original), declLine+"\n", "", 1)
		if mutated == string(original) {
			t.Fatalf("removing %q did not change the interface", declLine)
		}
		path := filepath.Join(t.TempDir(), "swiftfixture.swiftinterface")
		if err := os.WriteFile(path, []byte(mutated), 0o644); err != nil {
			t.Fatal(err)
		}
		// Read the file back before believing the mutation: a rewrite that
		// never landed makes an untested input look tested.
		check, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(check), declLine) {
			t.Fatalf("%q is still in the interface on disk", declLine)
		}
		got := generateFromInterface(t, path)
		if err := ledger.Check(got); err == nil {
			t.Fatalf("replay stayed green after the recorded input lost %q", declLine)
		}
	})

	t.Run("altered recorded expectation", func(t *testing.T) {
		// Adjust the recorded expectation's denominator without touching
		// the input. The conformance is the true reproduction, so a ledger
		// that no longer asks for it must fail the check: an adjusted
		// expected number is not a reviewed input change.
		data, err := os.ReadFile(fixtureLedgerPath)
		if err != nil {
			t.Fatal(err)
		}
		old := `"total": ` + strconv.Itoa(ledger.Total)
		new := `"total": ` + strconv.Itoa(ledger.Total+1)
		if !strings.Contains(string(data), old) {
			t.Fatalf("%q is not in the ledger, so this mutation never applied and proves nothing", old)
		}
		mutated := strings.Replace(string(data), old, new, 1)
		if mutated == string(data) {
			t.Fatalf("changing %q did not change the ledger", old)
		}
		path := filepath.Join(t.TempDir(), "mutated.ledger.json")
		if err := os.WriteFile(path, []byte(mutated), 0o644); err != nil {
			t.Fatal(err)
		}
		back, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(back), new) {
			t.Fatalf("the mutated denominator %q is not on disk", new)
		}
		adjusted, err := LedgerUnmarshal(back)
		if err != nil {
			t.Fatalf("parse mutated ledger: %v", err)
		}
		if err := adjusted.Check(conformance); err == nil {
			t.Fatalf("replay stayed green after the recorded expectation's denominator was adjusted to %d", ledger.Total+1)
		}
	})
}
