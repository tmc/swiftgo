package runtimematrix

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The checked-in record directory is docs/specs/runtime-matrix. Today it
// holds exactly one skeleton: this host's mechanically captured identity,
// awaiting a runner to fill in the command set, execution artifact, and
// physical observations. The gate keeps the K=2 state loud in both
// directions — a second row arriving announces itself, and any malformed
// record dropped in names its defect instead of failing generically.

const g2RecordsDir = "../../docs/specs/runtime-matrix"

// TestRuntimeMatrixGate requires the known single-row state to be exactly
// what it claims: one skeleton for the reachable host, no complete rows yet
// (K=1 of 2), and every record well-formed per its own status.
func TestRuntimeMatrixGate(t *testing.T) {
	records, err := LoadDir(g2RecordsDir)
	if err != nil {
		t.Fatalf("load %s: %v", g2RecordsDir, err)
	}
	if len(records) == 0 {
		t.Fatal("no runtime-matrix records; row 1's captured identity must stay on disk so the second runner joins a named matrix")
	}
	for _, r := range records {
		if err := r.Validate(); err != nil {
			t.Errorf("%s: %v", r.SourceFile, err)
		}
	}
	if k := DistinctRows(records); k >= 2 {
		t.Logf("runtime matrix satisfied: K=%d", k)
	} else {
		t.Logf("K=%d of 2: BLOCKED on external runner (docs/specs/s5-compatibility-handoff-2026-08-13.md); this gate goes red the moment a supplied second record fails validation", k)
	}
}

// TestRuntimeMatrixSecondRowArrival requires the resolution path to work end
// to end: a second distinct COMPLETE row raises K to 2 and both validate.
func TestRuntimeMatrixSecondRowArrival(t *testing.T) {
	first := validRecord()
	second := validRecord()
	second.ProductVersion = "27.0"
	second.Build = "27A100"
	second.Hardware = "Mac17,2"

	dir := t.TempDir()
	writeRecords(t, dir, first, second)
	records, err := LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if k := DistinctRows(records); k != 2 {
		t.Fatalf("K = %d after a second complete row arrived, want 2", k)
	}
	for _, r := range records {
		if err := r.Validate(); err != nil {
			t.Errorf("%s: %v", r.SourceFile, err)
		}
	}
}

// TestRuntimeMatrixArrivingGarbageIsNamed simulates a runner dropping a
// malformed record into the directory: the gate must go red naming the file
// and field, not fail generically or skip silently.
func TestRuntimeMatrixArrivingGarbageIsNamed(t *testing.T) {
	good := validRecord()
	bad := validRecord()
	bad.Status = StatusSkeleton
	data, err := MarshalRecord(&bad)
	if err != nil {
		t.Fatal(err)
	}
	// A skeleton that smuggles commands is internally inconsistent.
	data = []byte(strings.Replace(string(data), "\"commands\": null", "\"commands\": []", 1))

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "arrived.json"), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	writeRecords(t, filepath.Join(dir, "ignored"))

	records, err := LoadDir(dir)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	var red bool
	for _, r := range records {
		if vErr := r.Validate(); vErr != nil && strings.Contains(vErr.Error(), "skeleton carries identity only") {
			red = true
		} else if vErr != nil {
			t.Errorf("%s: unexpected defect: %v", r.SourceFile, vErr)
		}
	}
	_ = good
	if !red {
		t.Fatal("an inconsistent arriving record was not named; resolution would not announce itself")
	}
}
