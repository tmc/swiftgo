package census

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// checkS6RDenominator is THE shrink/growth checker for the S6-R freeze: the
// single authority both the integrity gate and the shrink tooth call. It
// returns an error instead of calling t.Errorf so it is testable — a checker
// that can only report through *testing.T cannot be proven to fire.
//
// Shrinkage (live < frozen) is an error: a frozen denominator may grow but
// never shrink. Growth returns an informational notice the caller surfaces.
func checkS6RDenominator(name string, frozen, live int) (string, error) {
	switch {
	case live == frozen:
		return fmt.Sprintf("%s = %d (matches)", name, frozen), nil
	case live > frozen:
		return fmt.Sprintf("%s grew %d -> %d since freeze — growth, not corruption; cut a new freeze to adopt", name, frozen, live), nil
	default:
		return "", fmt.Errorf("S6-R freeze denominator %s SHRANK %d -> %d — a frozen denominator may grow but never shrink; shrinkage means loss or miscount", name, frozen, live)
	}
}

// TestS6RFreezeIntegrity validates the S6-R freeze artifact against the
// manifests it names. This is the gate that makes the S6-R ratio a ratio
// against a FIXED denominator: it reads the freeze file, re-derives each
// number from its cited source at HEAD, and requires them to agree.
//
// Deliberate design (per completion-map task #11): the freeze is a committed
// artifact the gate READS, not a live recomputation. When a live manifest
// grows past the freeze, that is expected growth — the test reports it as an
// informational mismatch naming both numbers, not as red, and the correct
// action is to cut a NEW freeze commit (bumping freeze_id), never to edit
// this one.
func TestS6RFreezeIntegrity(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "s6r-freeze-20260825.json"))
	if err != nil {
		t.Fatalf("read freeze: %v", err)
	}
	var freeze struct {
		FreezeID       string `json:"freeze_id"`
		FrozenAtCommit string `json:"frozen_at_commit"`
		Denominators   struct {
			Operations int `json:"operations"`
			S1Calls    int `json:"s1_calls"`
			S1Lookups  int `json:"s1_lookups"`
		} `json:"denominators"`
		CensusFrozenCommit string `json:"census_frozen_commit"`
	}
	if err := json.Unmarshal(raw, &freeze); err != nil {
		t.Fatalf("parse freeze: %v", err)
	}
	if freeze.FreezeID == "" || freeze.FrozenAtCommit == "" {
		t.Fatal("freeze file missing identity fields")
	}

	// Live values at HEAD.
	liveCalls := jsonNumber(t, "../swiftuiprobe/testdata/s1/callplans.json", "calls")
	liveLookups := jsonNumber(t, "../swiftuiprobe/testdata/s1/callplans.json", "lookups")
	liveOps := jsonNumber(t, "../swiftuiprobe/testdata/v2/operations.json", "")

	report := func(name string, frozen, live int) {
		note, err := checkS6RDenominator(name, frozen, live)
		if err != nil {
			t.Errorf("S6-R freeze %s: %v", freeze.FreezeID, err)
			return
		}
		// Growth is not a failure but must be visible without -v.
		if strings.Contains(note, "grew") {
			fmt.Fprintf(os.Stderr, "gateledger notice: S6-R freeze %s: %s\n", freeze.FreezeID, note)
		}
		t.Logf("S6-R freeze %s: %s", freeze.FreezeID, note)
	}
	report("operations", freeze.Denominators.Operations, liveOps)
	report("s1_calls", freeze.Denominators.S1Calls, liveCalls)
	report("s1_lookups", freeze.Denominators.S1Lookups, liveLookups)

	var manifest struct {
		FrozenCommit string `json:"frozenCommit"`
	}
	mraw, err := os.ReadFile(filepath.Join("testdata", "swiftui-census-manifest.json"))
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	if err := json.Unmarshal(mraw, &manifest); err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	if manifest.FrozenCommit != freeze.CensusFrozenCommit {
		t.Errorf("freeze cites census commit %s but manifest says %s", freeze.CensusFrozenCommit, manifest.FrozenCommit)
	}
}

func jsonNumber(t *testing.T, relPath, key string) int {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", strings.TrimPrefix(relPath, "../")))
	if err != nil {
		t.Fatalf("read %s: %v", relPath, err)
	}
	if key == "" {
		var arr []any
		if err := json.Unmarshal(raw, &arr); err != nil {
			t.Fatalf("parse %s as array: %v", relPath, err)
		}
		return len(arr)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse %s: %v", relPath, err)
	}
	arr, ok := doc[key].([]any)
	if !ok {
		t.Fatalf("%s: key %q is not an array", relPath, key)
	}
	return len(arr)
}

// TestS6RFreezeShrinkTooth drives THE gate's real checker
// (checkS6RDenominator) with an inflated frozen value and observes the real
// verdict fire. In-run proof — no manual mutation of testdata required.
//
// The inflated value exceeds the FROZEN value by one. If live has grown past
// that, the control stops firing and this test fails loudly ("shrink control
// did not fire") rather than silently — loud failure is acceptable here.
func TestS6RFreezeShrinkTooth(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "s6r-freeze-20260825.json"))
	if err != nil {
		t.Fatalf("read freeze: %v", err)
	}
	var freeze struct {
		Denominators struct {
			Operations int `json:"operations"`
		} `json:"denominators"`
	}
	if err := json.Unmarshal(raw, &freeze); err != nil {
		t.Fatal(err)
	}
	live := jsonNumber(t, "../swiftuiprobe/testdata/v2/operations.json", "")
	inflated := max(freeze.Denominators.Operations, live) + 1 // guaranteed to exceed BOTH frozen and live
	if _, err := checkS6RDenominator("operations", inflated, live); err == nil {
		t.Fatal("shrink control did not fire — gate cannot go red")
	}
}
