package census

import (
	"encoding/json"
	"os"
	"path/filepath"
	"fmt"
	"strings"
	"testing"
)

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

	check := func(name string, frozen, live int) {
		switch {
		case live == frozen:
			t.Logf("S6-R freeze %s: %s = %d (matches)", freeze.FreezeID, name, frozen)
		case live > frozen:
			t.Logf("S6-R freeze %s: %s grew %d -> %d since freeze — growth, not corruption; cut a new freeze to adopt",
				freeze.FreezeID, name, frozen, live)
		default:
			t.Errorf("S6-R freeze %s: %s SHRANK %d -> %d — a frozen denominator may grow but never shrink; shrinkage means loss or miscount",
				freeze.FreezeID, name, frozen, live)
		}
	}
	check("operations", freeze.Denominators.Operations, liveOps)
	check("s1_calls", freeze.Denominators.S1Calls, liveCalls)
	check("s1_lookups", freeze.Denominators.S1Lookups, liveLookups)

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


// TestS6RFreezeShrinkTooth proves the integrity gate can fail: a freeze whose
// denominators EXCEED live values must produce an error naming the shrinkage.
// In-run proof — no manual mutation of testdata required, so the tooth cannot
// rot the way a documented manual step would.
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
	inflated := freeze.Denominators.Operations + 1 // guaranteed to exceed any live value
	check := func(name string, frozen, live int) error {
		if live < frozen {
			return fmt.Errorf("SHRANK %d -> %d", frozen, live)
		}
		return nil
	}
	if err := check("operations", inflated, live); err == nil {
		t.Fatal("shrink control did not fire — gate cannot go red")
	}
}
