package runtimematrix

import (
	"github.com/tmc/swiftgo/swiftui"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// validRecord is a complete, passing record for the macOS 26.6.1 arm64 row:
// the only host reachable today. Tests copy and mutate it.
func validRecord() Record {
	r := Record{
		Status:         StatusComplete,
		ProductVersion: "26.6.1",
		Build:          "25G74",
		Hardware:       "Mac16,9",
		SDK:            "MacOSX26.5.sdk",
		SwiftRuntime:   "Apple Swift version 6.4 (swiftlang-6.4.0.31.4 clang-2100.3.31.1)",
		GoVersion:      "go1.27.0",
	}
	for _, c := range requiredCommands {
		cr := CommandResult{Command: c, Exit: 0}
		if cr.RunsTests() {
			// A real run reports on at least one package. Leaving this zero
			// is the "exited 0 having run nothing" case, exercised below.
			cr.Packages = 1
		}
		r.Commands = append(r.Commands, cr)
	}
	// Names come from the generated inventory. Synthesised names satisfied the
	// old length-only check while covering no real operation, which is how a
	// record that could never exist passed for a valid one.
	for _, op := range swiftui.Supported {
		r.Artifact = append(r.Artifact, OperationStatus{
			Name:         op.Name,
			OraclePass:   true,
			MutationPass: true,
		})
	}
	r.Physical = PhysicalObservation{
		Add:           "counter incremented on screen",
		Reset:         "counter returned to zero",
		AddAfterReset: "increment after reset observed",
		Quit:          "app quit cleanly",
		FinalTeardown: "no window remained; process exited",
		ObservedBy:    "operator at keyboard",
	}
	return r
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func writeRecords(t *testing.T, dir string, records ...Record) []string {
	t.Helper()
	var names []string
	for i, r := range records {
		name := "row" + itoa(i) + ".json"
		data, err := MarshalRecord(&r)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	return names
}

// TestValidateAcceptsCompleteRow requires a full record from the reachable
// host to pass: if this failed, the schema would be refusing real evidence.
func TestValidateAcceptsCompleteRow(t *testing.T) {
	r := validRecord()
	if err := r.Validate(); err != nil {
		t.Fatalf("complete record rejected: %v", err)
	}
}

// TestValidateNamesDefects mutates one field at a time — an empty identity
// field, a failing command, a short artifact, one false flag, one missing
// physical observation — and requires each RED to name its defect rather than
// fail generically.
func TestValidateNamesDefects(t *testing.T) {
	// Each variant starts from a fresh record: Commands shares a backing
	// array across struct copies, so a per-variant fresh call keeps the
	// mutations independent.
	empty := validRecord()
	empty.Hardware = ""
	err := empty.Validate()
	if err == nil || !strings.Contains(err.Error(), "hardware") {
		t.Fatalf("empty hardware: got %v, want named-field failure", err)
	}

	failedCmd := validRecord()
	failedCmd.Commands[3].Exit = 1
	err = failedCmd.Validate()
	if err == nil || !strings.Contains(err.Error(), "CGO_ENABLED=0") {
		t.Fatalf("failing command: got %v, want named-command failure", err)
	}

	shortArtifact := validRecord()
	shortArtifact.Artifact = shortArtifact.Artifact[:expectedOperations()-1]
	err = shortArtifact.Validate()
	if err == nil || !strings.Contains(err.Error(), "operations") {
		t.Fatalf("short artifact: got %v, want count failure", err)
	}

	noMutation := validRecord()
	noMutation.Artifact[5].MutationPass = false
	err = noMutation.Validate()
	if err == nil || !strings.Contains(err.Error(), noMutation.Artifact[5].Name) {
		t.Fatalf("false mutation flag: got %v, want operation-named failure", err)
	}

	noObservation := validRecord()
	noObservation.Physical.Quit = ""
	err = noObservation.Validate()
	if err == nil || !strings.Contains(err.Error(), "physical.quit") {
		t.Fatalf("missing observation: got %v, want named-field failure", err)
	}
}

// TestDistinctRowsCountsHostsNotFiles requires K to count distinct rows: two
// measurements of one host are still K=1, which is what keeps a duplicate file
// from manufacturing the second runtime row the roadmap demands.
func TestDistinctRowsCountsHostsNotFiles(t *testing.T) {
	one := validRecord()
	sameAgain := one
	if DistinctRows([]*Record{&one, &sameAgain}) != 1 {
		t.Fatal("duplicate measurement of one host raised K")
	}
	other := validRecord()
	other.ProductVersion = "27.0"
	other.Build = "different-build"
	other.Hardware = "Mac17,2"
	if DistinctRows([]*Record{&one, &other}) != 2 {
		t.Fatal("two distinct hosts did not raise K to 2")
	}
}

// TestLoadDirStrictSchema requires an unknown field to be refused with the
// file named: a runner writing a field this package does not validate is a
// record nobody checked, not a record that passed.
func TestLoadDirStrictSchema(t *testing.T) {
	dir := t.TempDir()
	good := validRecord()
	bad := validRecord()
	badJSON, err := MarshalRecord(&bad)
	if err != nil {
		t.Fatal(err)
	}
	badJSON = append(badJSON[:len(badJSON)-2], []byte(", \"unexpected\": 1}\n")...)
	if err := os.WriteFile(filepath.Join(dir, "bad.json"), badJSON, 0o644); err != nil {
		t.Fatal(err)
	}
	writeRecords(t, filepath.Join(dir, "ignored-subdir"))
	if _, err := LoadDir(dir); err == nil || !strings.Contains(err.Error(), "bad.json") {
		t.Fatalf("LoadDir = %v; want unknown-field refusal naming bad.json", err)
	}

	clean := t.TempDir()
	writeRecords(t, clean, good)
	records, err := LoadDir(clean)
	if err != nil || len(records) != 1 {
		t.Fatalf("LoadDir clean dir = %d records, %v", len(records), err)
	}
	if records[0].SourceFile != "row0.json" {
		t.Fatalf("SourceFile = %q", records[0].SourceFile)
	}
}

// TestArtifactSizeIsDerivedNotPinned is the regression arm for the defect that
// made clause 1 impossible.
//
// expectedOperations was `const = 23` from 4547196 until 2026-08-27, while
// swiftui.Supported already held 48 operations on the day it was written. Every
// honest artifact this tree can produce covers the inventory, so Validate
// refused all of them, and clause 1 was reported as blocked on an operator's
// physical observations for weeks while the binding constraint was a stale
// integer nobody could satisfy.
//
// The two arms below are the ones the old check could not have: an artifact of
// the historical length is refused, and an artifact of the RIGHT length whose
// names do not cover the inventory is refused too. The second is why this
// compares names rather than restoring a bigger number -- a count describes one
// tree, and re-deriving a stale pin only buys time until the next change.
func TestArtifactSizeIsDerivedNotPinned(t *testing.T) {
	if expectedOperations() != len(swiftui.Supported) {
		t.Fatalf("expectedOperations() = %d, len(swiftui.Supported) = %d", expectedOperations(), len(swiftui.Supported))
	}
	if len(swiftui.Supported) == 23 {
		t.Skip("inventory is 23 today; this arm cannot distinguish derived from pinned")
	}

	historical := validRecord()
	historical.Artifact = historical.Artifact[:23]
	err := historical.Validate()
	if err == nil {
		t.Fatalf("a 23-operation artifact was accepted; the pin is back, and clause 1 is impossible again")
	}
	if !strings.Contains(err.Error(), "want "+itoa(len(swiftui.Supported))) {
		t.Fatalf("23-operation artifact: got %v, want a failure naming %d", err, len(swiftui.Supported))
	}

	renamed := validRecord()
	renamed.Artifact[7].Name = "NotASupportedOperation"
	err = renamed.Validate()
	if err == nil {
		t.Fatal("an artifact of the right length covering the wrong operations was accepted")
	}
	if !strings.Contains(err.Error(), "does not cover") {
		t.Fatalf("renamed operation: got %v, want a coverage failure", err)
	}
	t.Logf("artifact size derives from len(swiftui.Supported) = %d, not a constant", len(swiftui.Supported))
}

// TestEmptyTestRunIsNotAPassingRun plants both directions of the package-count
// guard. A `go test` invocation whose pattern matches nothing exits 0 and
// reports on no packages, which is indistinguishable from success by exit
// status alone -- the shape this repository has now found in several gates.
//
// The two arms are asymmetric on purpose: zeroing a *test* command must go RED
// and name the command, while zeroing a non-test command must stay green,
// because `sw_vers` and `go vet` have no package count and never will. Without
// the second arm the guard could be "fixed" by demanding a count from every
// command, which would refuse every honest record instead.
func TestEmptyTestRunIsNotAPassingRun(t *testing.T) {
	for _, cmd := range []string{
		"go test -count=1 ./...",
		"go test -count=1 -tags swiftuioracle ./swiftui/",
	} {
		r := validRecord()
		for i := range r.Commands {
			if r.Commands[i].Command == cmd {
				r.Commands[i].Packages = 0
			}
		}
		err := r.Validate()
		if err == nil {
			t.Fatalf("%s: exit 0 with no packages accepted; an empty run passes as a green one", cmd)
		}
		if !strings.Contains(err.Error(), cmd) {
			t.Errorf("%s: error does not name the command: %v", cmd, err)
		}
		if !strings.Contains(err.Error(), "no packages") {
			t.Errorf("%s: error does not say what was wrong: %v", cmd, err)
		}
	}

	// Null control: the guard must not spread to commands that run no tests.
	r := validRecord()
	for i := range r.Commands {
		if !r.Commands[i].RunsTests() {
			r.Commands[i].Packages = 0
		}
	}
	if err := r.Validate(); err != nil {
		t.Fatalf("non-test command with no package count rejected: %v", err)
	}
}

// TestRunsTestsClassifiesTheGate pins which of the handoff's eight commands
// the package-count guard applies to. If a future edit to requiredCommands
// changed the split -- or RunsTests were narrowed to a literal string -- the
// guard would quietly stop covering a command while every test above still
// passed.
func TestRunsTestsClassifiesTheGate(t *testing.T) {
	want := map[string]bool{
		"sw_vers":                      false,
		"uname -m":                     false,
		"go build ./...":               false,
		"CGO_ENABLED=0 go build ./...": false,
		"go test -count=1 ./...":       true,
		"go test -count=1 -tags swiftuioracle ./swiftui/":               true,
		"go test -count=1 -tags swiftuioracle ./example/swiftuicounter": true,
		"go vet ./swiftui/": false,
	}
	if len(want) != len(requiredCommands) {
		t.Fatalf("expectation covers %d commands, gate has %d", len(want), len(requiredCommands))
	}
	tests := 0
	for _, c := range requiredCommands {
		w, ok := want[c]
		if !ok {
			t.Fatalf("required command %q has no expectation", c)
		}
		if got := (CommandResult{Command: c}).RunsTests(); got != w {
			t.Errorf("RunsTests(%q) = %v, want %v", c, got, w)
		}
		if w {
			tests++
		}
	}
	if tests == 0 {
		t.Fatal("no command classified as running tests; the guard covers nothing")
	}
}
