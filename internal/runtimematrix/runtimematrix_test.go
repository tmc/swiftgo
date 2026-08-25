package runtimematrix

import (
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
		r.Commands = append(r.Commands, CommandResult{Command: c, Exit: 0})
	}
	for i := 1; i <= expectedOperations; i++ {
		r.Artifact = append(r.Artifact, OperationStatus{
			Name:         strings.Repeat("op", 1) + string(rune('a'+i%26)) + "_" + itoa(i),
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
	shortArtifact.Artifact = shortArtifact.Artifact[:expectedOperations-1]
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
